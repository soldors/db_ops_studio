package sql_query

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	mysqlDriver "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/sijms/go-ora/v2"
	"github.com/xuri/excelize/v2"
	"image"
	"image/color"

	gvcode "github.com/oligo/gvcode"
	gvEditor "github.com/oligo/gvcode/editor"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/db"
	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/exportio"
	// 原生「另存为」复用 ssh_terminal 里那套辅助进程选择器（设置页选目录/选文件也是它）。
	// 位置不理想（选择器与 SSH 无关），但先跟既有先例保持一致，别为这一处搬包。
	"db_ops_studio/internal/modules/ssh_terminal"
	"db_ops_studio/internal/textformat"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// editorTextSize 是 SQL 编辑器、行号栏与补全浮层共用的字号；
// editorLinePitch 是共用的行距（行号对齐、悬停行带、补全锚定均依赖它），
// 两者必须同时作用于编辑器与行号栏，任何调整需保持成对。
var (
	editorTextSize  = theme.CurrentEditorTextSize()
	editorLinePitch = theme.CurrentEditorLineHeight()
	// 编辑器列上边缘的内边距：行号栏与编辑器文字基线共享同一行 Flex，
	// 但编辑器列有 Top 内边距，导致行号栏原点比编辑器原点高 editorInsetTop。
	editorInsetTop = unit.Dp(8)
)

type schemaRow struct {
	node  *SchemaNode
	depth int
	path  string
}

type activeScope struct {
	Connection string
	Database   string
	Schema     string
	Table      string
	ObjType    string
}

type QueryPage struct {
	ID         string
	Title      string
	Connection string
	Editor     gvEditor.Editor
	// Result 只留列元数据。单元格唯一的副本在 Grid.Rows 里：取证日志量过一次
	// 26165 行 × 169 列的结果集，文本才 15.1MB，而「每格 16 字节」的切片头多存一份
	// 经探针实测要多花 78MB——整份 ResultSet.Rows 从头到尾只被 len() 用过。
	Result ResultSet
	// ResultSets stores metadata for every result set returned by the last
	// execution. Cell text is owned by each view's Grid to avoid duplicating
	// large result payloads.
	ResultSets      []queryResultView
	ActiveResultSet int
	// ResultRows 是最近一次结果集的行数，原先由 len(Result.Rows) 现算，现在在这里记账。
	ResultRows int
	// ResultBytes 是结果集全部单元格文本的字节数，由 applyResult 顺带累加，供取证采样 O(1) 读取。
	ResultBytes int64
	Status      string
	Duration    time.Duration
	Database    string
	// Schema 只对 PostgreSQL 有意义（§6.14.1 ③）：PG 的「页签目标」是 (库, Schema)
	// 两格——库进连接串（定库只发生在连接时，PG 没有 USE），Schema 进 search_path。
	// 其余三家恒空、也从不读它，所以翻界面无影响。
	Schema        string
	ShowMessage   bool
	Grid          *components.DataGrid
	EditorVScroll widget.Scrollbar
	EditorHScroll widget.Scrollbar
	Completion    completionState
	// 执行状态按页签存（§6.20 第 2 项的「状态搬家」）。这四个字段以前长在 View 上
	// （queryRunning / queryCancel / queryPage / queryEpoch），于是第二个页签点「执行」
	// 会被开头的守卫静默吞掉，而工具栏那颗按钮永远看着可点。放在页签上之后，
	// 并排两个页签各跑各的查询才是可能的，而 #1 的会话连接也必然按页签存——搬家是它的前置。
	// 只在 UI 线程读写（后台 goroutine 的结果一律经 enqueueLoadResult 回投），
	// 与搬家之前同一套线程纪律，没有新增锁。
	Running bool
	Cancel  context.CancelFunc
	// Epoch 是本页签的执行代际：结果回投时对一次，对不上就丢。关页签会把它 +1，
	// 于是「已经发出去的查询」回来时不会写进一个已被摘掉的页签。
	Epoch uint64
	// sess 是这一页独占的那条物理连接（§6.20 第 1 项的会话模式）。指针只由 UI 线程
	// 赋值（sessionFor / dropPageSession），连接资源本身由 pageSession 自己的锁护着，
	// 所以上面那三份状态"只在 UI 线程读写"那条纪律没有在这里开口子。
	sess *pageSession
	// TxOpen 是"这一页挂着未提交的事务"的可见副本（§6.20 第 1 项的「事务模式」那一半）。
	// 真值在 sess 的锁里（s.tx），这里只留一份给排版读的拷贝，理由与上面那四份执行状态一样：
	// 排版不许去抢那条会话的锁（拨号会长时间持锁）。写入只有两处，且都在 UI 线程：
	// 事务动作的回投（syncTxState）与页签刚建好时的零值。
	//
	// 它是**抄**来的而不是**记**来的：事务结束有四条路（提交、回滚、会话被关、
	// 那次执行把连接带崩），逐条去改这个字段必然漏一条，漏掉的那一条画出来的就是
	// 一格指着已结束事务的「未提交」——见 tx_mode.go 的 syncTxState。
	TxOpen bool
	// TxBusy 是"开始／提交／回滚那一次点击还在路上"。与 TxOpen 分开是两个状态而不是一份：
	// 合并成一份枚举后，「提交失败」那一路要把 TxOpen 清掉就得先记住"我原来在忙"，
	// 于是又长出第三个字段。分开之后回投只写这两个 bool，读侧（按钮与那一格）各取所需。
	// 它存在的唯一理由是挡住重复点击——三次点「提交」会派出三条回滚/提交协程去抢同一条 Tx。
	TxBusy bool
	// ParamValues 是这一页填过的查询参数值，按占位符的键存（§6.20.14）。
	//
	// **只在内存里，且只在这一页活着的时候**：填进去的多半是病人标识、住院号、日期区间
	// 这类，而设置文件是明文落盘的（§6.17 那条把隐私写在前面）。换页签、关页签都拿不到，
	// 这是刻意的——上一条病人查出来的值不该出现在下一个人的查询里。
	ParamValues map[string]queryParamValue
}

// paramValue 读这一页记得的一个参数值。没有记过就回 ok=false，让调用方留默认档而不是
// 猜一个空串（空串是"用户填了空"，与"没填过"是两件事）。
func (p *QueryPage) paramValue(key string) (queryParamValue, bool) {
	if p == nil || p.ParamValues == nil {
		return queryParamValue{}, false
	}
	value, ok := p.ParamValues[key]
	return value, ok
}

// rememberParamValues 把这一次填的值记在页签上。键是占位符的 Key，值档一并记：
// 只记文本不记档，下次打开就会把上次选的 NULL 显示成文本再绑成空串，那比不记更糟。
func (p *QueryPage) rememberParamValues(values map[string]queryParamValue) {
	if p == nil || len(values) == 0 {
		return
	}
	if p.ParamValues == nil {
		p.ParamValues = make(map[string]queryParamValue, len(values))
	}
	for key, value := range values {
		p.ParamValues[key] = value
	}
}

type queryResultView struct {
	Result ResultSet
	Grid   *components.DataGrid
	Rows   int
	Bytes  int64
}

// resultActivated 决定这一页要不要给出结果框。新建页只留整块编辑器空间，
// 直到页内有了一条状态可看才把结果框收回来——执行中、成功、失败、导出提示
// 都会写 Status，所以这里不需要另设一个「已跑过查询」的布尔量，也不会漏掉
// 某条只报状态不落结果的路径（生成建表语句、加载源码）。
func (p *QueryPage) resultActivated() bool {
	return p != nil && p.Status != ""
}

type View struct {
	Instance    *components.SelectBox
	Schema      *components.SelectBox
	QueryTab    *components.Chip
	NewTab      *components.Chip
	Execute     *components.IconButton
	CancelQuery *components.IconButton
	Format      *components.IconButton
	// Plan 是「查看执行计划」（§6.20 第 5 项第一批④）。它**不置灰**：禁用态的
	// IconButton 照样登记命中区（icon_button.go:41-52），点下去什么都不发生也不留
	// 一句话——那正是 §6.20 第 2 项刚修掉的「静默丢弃」形状。让它一直可点、把不支持
	// 的一方写成状态栏里一句看得懂的话，Oracle 用户才知道这一档是有意没做。
	Plan *components.IconButton
	// TxStart／TxCommit／TxRollback 是「事务模式」那三颗（§6.20 第 1 项剩下的那一半）。
	// 三颗里**同屏只出现一到两颗**：没开事务时只有「事务」，开着时换成「提交」「回滚」，
	// 所以工具栏那一排最宽只多一颗按钮的宽度，不是三颗（见 sqlToolbarContent 的 txPlanOf）。
	//
	// 用带字的 Button 而不是这一排清一色的 IconButton：图标库里没有"开启事务"这个形状
	// （lucide_data.go 那 45 个里最接近的是 save/pause），为了两颗按钮去手搓一段
	// 24×24 贝塞尔是把设计赌在未验证的视觉上；而"提交"与"保存"画成一个对勾、
	// "回滚"与"刷新"画成一个环形箭头，在这种一键改数据的工具里是比宽度更贵的代价。
	TxStart    *components.Button
	TxCommit   *components.Button
	TxRollback *components.Button

	hlText   string
	hlTokens []hlToken
	// hlDialect 是 hlTokens 那一份是按谁的词表算的（§6.20.17）：缓存键必须含这一格，
	// 否则两个文本一字不差、引擎不同的页签之间切换会沿用上一家的 token。
	hlDialect textformat.SQLDialect
	hlCatKey  string
	hlTables  map[string]struct{}

	// 可见行几何缓存：由着色层每帧从 Editor.Regions 提取，
	// 行号栏与当前行高亮带共用（一帧滞后，视觉无感）。
	visLines []visLine

	// 行号栏诊断：仅当关键几何量变化时打印一次，避免刷屏。
	gutterSig     string
	gutterDrawSig string
	// SQL 编辑器诊断：仅当文本、布局或绘制统计变化时打印。
	editorDiagSig string

	// ---- 当前行高亮 ----

	pages      []*QueryPage
	pageChips  map[string]*components.Chip
	activePage int

	confirmClose      bool
	closeConfirmModal components.ModalDialog
	pendingCloseID    string
	closeCancel       *components.Button
	closeOK           *components.Button

	ResultTab    *components.Chip
	ResultPrev   *components.IconButton
	ResultNext   *components.IconButton
	ResultSetSel *components.SelectBox
	MessageTab   *components.Chip
	ExportResult *components.Button
	// CancelExport 是写出阶段那一颗「取消导出」（口径 ①）：它不是与「导出」并排长出来的
	// 第二颗，而是同一格**换成**它——与事务那两颗、执行/停止那两颗同形，宽度只减不增。
	CancelExport *components.IconButton
	ExportFormat *components.SelectBox
	TabOverflow  *components.IconButton

	// resultCollapse 折叠/展开结果框。它必须始终可见，所以收起时保留结果框的
	// 头部条带（页签 + 导出 + 本按钮），只收起表格与状态条。
	// 按钮只画箭头不写字：箭头指向结果框移动的方向，字交给悬停提示。
	resultCollapse *components.IconButton

	schemaRenameOpen     bool
	schemaRenameModal    components.ModalDialog
	schemaRenameBusy     bool
	schemaRenameNode     *SchemaNode
	schemaRenamePath     string
	schemaRenameError    string
	schemaRenameName     components.TextField
	schemaRenameCancel   *components.Button
	schemaRenameSave     *components.Button
	schemaRenameModalTag int
	// 对象详情（只读）：一期最小的「查看详情」，印的是完整限定名与身份字段。
	schemaDetailOpen     bool
	schemaDetailModal    components.ModalDialog
	schemaDetailNode     *SchemaNode
	schemaDetailClose    *components.Button
	schemaDetailModalTag int
	schemaDDLRunning     bool
	schemaSourceRunning  bool

	// ---- 执行存储过程弹窗 ----
	// 参数值只有一份真值（execProcParam.Value），输入框是它的视图；执行状态与
	// 结果集都留在 View 上，关窗即清，不给下一次打开留残留。
	execProcOpen        bool
	execProcModal       components.ModalDialog
	execProcNode        *SchemaNode
	execProcProfile     *config.ConnectionProfile
	execProcDatabase    string
	execProcObject      string
	execProcRows        []*execProcParamRow
	execProcList        widget.List
	execProcGrid        *components.DataGrid
	execProcOutGrid     *components.DataGrid
	execProcResult      ResultSet
	execProcOut         ResultSet
	execProcMessages    string
	execProcNote        string
	execProcError       string
	execProcReading     bool
	execProcBusy        bool
	execProcFinished    bool
	execProcElapsed     time.Duration
	execProcCancel      context.CancelFunc
	execProcLoadEpoch   uint64
	execProcAdd         *components.Button
	execProcRead        *components.Button
	execProcRun         *components.Button
	execProcStop        *components.Button
	execProcTabBtn      *components.Button
	execProcCloseBtn    *components.Button
	execProcCopy        *components.IconButton
	execProcHeaderClose *components.IconButton

	// ---- 快捷输入模板（§6.19）----
	// Snippets 是工具栏那颗入口；snippets 这份内存副本是**用户级**的，跨页签共享，
	// 每页的 completionState 只抄切片头（见 §6.19.4「作用域」）。
	Snippets *components.IconButton

	// 查询历史（§6.20 表第 10 行）：History 是工具栏那颗入口，弹窗状态与列表
	// 都在这里。列表本体在 history_dialog.go，落库与读取在 history.go。
	History *components.IconButton

	// Favorites 是工具栏第 7 颗入口（§6.26「查询收藏」）。它排在历史后面，
	// 与那颗「查询历史」同理：读的是本地密文件，不跟着执行状态置灰。
	Favorites *components.IconButton

	historyOpen       bool
	historyModal      components.ModalDialog
	historyEntries    []db.HistoryEntry
	historyRows       []*historyRow
	historyList       widget.List
	historyLoading    bool
	historyErr        string
	historyClearArmed bool
	historyLoads      chan historyLoadResult
	historyClose      *components.IconButton
	historyCloseBtn   *components.Button
	historyClearBtn   *components.Button
	historyModalTag   int

	// ---- 查询收藏（§6.26）----
	// favorites 是密文件 sql_favorites.enc 的内存副本，用户级、跨页签共享；
	// favoritesLoaded/favoritesErr 是那两道「懒加载＋读失败即冻结写入」的闸，
	// 理由与写法都在 sql_favorites.go。
	favorites       []SQLFavorite
	favoritesLoaded bool
	favoritesErr    string
	favoritesOpen   bool
	favoritesModal  components.ModalDialog
	favoriteRows    []*favoriteRow
	favoriteList    widget.List
	favoriteError   string
	// favoriteDraft 是打开弹窗那一刻从当前页签抄下的那一段：正文与三格作用域。
	// 名字与正文之后由表单那两个控件持有，这里留的是**不可编辑**的那三格作用域
	// （界面上只读，理由见 layoutFavoriteScope）。
	favoriteDraft  SQLFavorite
	favoriteName   components.TextField
	favoriteBody   widget.Editor
	favoriteClose  *components.IconButton
	favoriteCancel *components.Button
	favoriteOK     *components.Button

	snippets       []SQLSnippet
	snippetsLoaded bool
	snippetsErr    string
	// snippetEditing 是编辑区正在改哪条模板的原缩写，"" 表示新增一条。
	// 记缩写而不是下标：删掉前面一条会让下标全体前移。
	snippetEditing string
	snippetOpen    bool
	snippetError   string
	snippetModal   components.ModalDialog
	snippetList    widget.List
	snippetRows    []*snippetRow
	snippetKey     components.TextField
	snippetTitle   components.TextField
	snippetBody    widget.Editor
	snippetDialect *components.SelectBox
	snippetClose   *components.IconButton
	snippetCancel  *components.Button
	snippetOK      *components.Button

	// 查询参数弹窗（§6.20.14）：req 是"点了执行、认出了占位符"那一击拍下的全部输入，
	// 值填完之前它谁都不动（不置 Running、不取会话）。
	queryParamsOpen        bool
	queryParamsModal       components.ModalDialog
	queryParamsReq         queryRunRequest
	queryParamsRows        []*queryParamRow
	queryParamsList        widget.List
	queryParamsError       string
	queryParamsFocus       bool
	queryParamsCancel      *components.Button
	queryParamsOK          *components.Button
	queryParamsHeaderClose *components.IconButton

	schemaRoot          *SchemaNode
	schemaRefresh       *components.IconButton
	schemaCollapse      *components.IconButton
	schemaSearch        components.TextField
	schemaSearchLast    string
	schemaSearchLoading bool
	// 下面四格是 §6.20.12 那一族的真值。schemaSearchLast 从今天起只是「上一次已交出去的
	// 查询串」——用来发现"值变了"，**不再充当取代判据**：值相等判不了 A→B→A（改回同一个串时
	// 第一条已被取代的协程会重新通过），取代一律按 schemaSearchSeq 这一格单调计数对账，
	// 与 page.Epoch 同一形状。
	schemaSearchSeq    uint64
	schemaSearchCancel context.CancelFunc
	schemaSearchDue    time.Time
	schemaSearchClock  func() time.Time
	// schemaSearchPending 是"值已变、窗口还没到"这一档：它既不在协程里、也不在结果里，
	// 只有一份待交出去的查询串，所以排版循环必须靠它自己醒来。
	schemaSearchPending bool
	// 范围选择器（§6.21.24）：档位只在进程内记（拍板 ⑦，不落设置文件）。
	// schemaScopeDirty 说"档位刚换过、同一查询串也要重搜一轮"。
	schemaScope        components.SelectBox
	schemaScopeLevel   schemaSearchScopeLevel
	schemaScopeDirty   bool
	schemaScopeInit    bool
	schemaScopeOptions []schemaSearchScopeLevel
	// schemaSearchLoadOverride 是搜索那一轮取数回调的注入点（生产为 nil）。先例见 ChooseSaveFile：
	// 真拨号那一段离线点不着，闸门换成计数器就能把"旧轮作废""范围进没进下探"验到端到端。
	schemaSearchLoadOverride schemaSearchLoader
	// schemaPageLimitValue 是「对象树每次加载」的档位（0 ＝ 全部），由设置页经
	// SetSchemaPageLimit 下发；-1 表示没下发过（闸门里直接构造的 View），按常量兜底。
	schemaPageLimitValue int
	treeClicks           map[string]*widget.Clickable
	schemaRightClicks    map[string]*schemaRightClickTarget
	schemaRowH           map[string]int // path → 最近一次渲染的行高（像素），菜单纵向定位用实测值
	profileSig           string         // 资产列表指纹（名字+显示串），变化才重建对象浏览器
	instanceReal         []string       // 与 Instance.Options 平行的真实资产名（菜单项带引擎类型后缀）
	refreshing           bool
	reexpand             map[string]struct{} // 原地刷新要恢复的展开路径，见 schema_refresh.go
	exportRunning        bool
	// 导出侧的四件事：保存框（可选注入，见 ChooseSaveFile）、逐行进度（协程写原子量、
	// UI 线程读来刷状态栏）、上一次真正落盘的目录（只在进程内存里，作为下次的初始位置）、
	// 写出阶段的取消（下面那两格）。
	ChooseSaveFile func(defaultDir, defaultName string) (string, error)
	exportWritten  atomic.Int64
	exportTotal    atomic.Int64
	exportPicking  atomic.Bool
	// exportCancel 掐的是**写出阶段**那一轮（口径 ①），只在 UI 线程读写：协程领到的是
	// 它自己那一份 ctx，不是这个字段。释放归协程——WithCancel 的子 ctx 挂在
	// lifecycleContext 的 children 表上，只有 cancel() 能解绑（schemaSearchCancel 那条纪律）。
	exportCancel context.CancelFunc
	// exportWriteOverride 是「真去写文件」那一步的注入点（生产为 nil）。先例见 ChooseSaveFile
	// 与 schemaSearchLoadOverride：这一段离线点不着，换成脚本化的闭包就能把
	// 「点停止 ⇒ ctx 被掐 ⇒ 回执按中止」整条生产路走完，而不必等真磁盘写完。
	exportWriteOverride exportWriteFunc
	exportTarget        *QueryPage
	exportDirMu         sync.Mutex
	exportDir           string
	queryRowLimit       int
	// 快照口径与熔断行数相同：读的是内存副本，改设置只影响下一次点击。
	queryTimeoutSec int
	// sessionIdleSec 是页签那条独占连接空闲多久之后回收（秒），0＝不保持。
	// 同一条快照口径：会话本身按页签活得比一次点击久，但**档位**是在点执行那一刻
	// 随会话一起取的（sessionFor），所以改这一档不影响已经在跑的那一次，下一次点执行才按新档位挂表。
	sessionIdleSec     int
	pendingEditorFocus bool // 新建/切换页签后把键盘焦点交给该页编辑器，本帧消费
	// 执行状态（Running / Cancel / Epoch）已按页签存，见 QueryPage 的那三个字段：
	// 以前这四样在 View 上，第二个页签点「执行」会被静默丢弃（§6.20 第 2 项）。
	selectedTreePath        string
	schemaLastClickPath     string
	schemaLastClickPosition image.Point
	schemaLastClickTime     time.Duration
	schemaMenuTag           int
	schemaMenuOpen          bool
	schemaMenuNode          *SchemaNode
	schemaMenuPath          string
	schemaMenuClickX        int // 右键事件在树行局部坐标中的 X
	schemaMenuX             int
	schemaMenuY             int
	schemaMenuClicks        []widget.Clickable
	schemaMenuDismiss       int
	schemaMenuJustOpened    bool   // 避免打开菜单的同一按下事件触发全屏关闭监听
	schemaPaintSelectedPath string // 当前帧绘制快照，避免事件在 List 遍历中途改变高亮
	schemaLayoutDiagSig     string // 最近一次树布局诊断签名，避免日志刷屏
	schemaTreeOriginX       int
	schemaTreeWidth         int
	schemaListOriginY       int // 列表视口相对工作台 body 的 Y
	schemaListViewportW     int
	schemaListViewportH     int
	loading                 map[string]bool
	loadingEpoch            map[string]uint64
	loadResults             chan func()
	exportResults           chan exportCompletion
	completionCatalogs      map[string]*completionCatalog
	// completionSweepAt 是下一次清理闲置补全目录的时刻（§6.21.15 ③ 的 TTL）。
	// 只在排版循环里推进，读的是墙钟——TTL 只做在**元数据缓存**上，树上不做（见 §6.21.28）。
	completionSweepAt time.Time
	aliasRequests     chan aliasParseRequest
	aliasResults      chan aliasParseResult
	ctx               context.Context
	cancel            context.CancelFunc
	closed            atomic.Bool

	schemaDBMu      sync.Mutex
	schemaDBs       map[string]*sql.DB
	schemaLoadEpoch uint64
	// serverInfos 是按资产缓存的版本探测结果（§6.21.15 ②）。探到一次就复用：
	// 服务端大版本不会中途变，所以它**不进 TTL**（连接资产被改/删时随 DSN 键一起失效）。
	serverInfos            map[string]ServerInfo
	serverInfoMu           sync.Mutex
	schemaRows             []schemaRow
	schemaRowsCacheRoot    *SchemaNode
	schemaRowsCacheQuery   string
	schemaRowsCacheValid   bool
	schemaRowsMaxWidthDP   int
	schemaRowsMaxWidthPath string
	schemaTreeClick        widget.Clickable
	schemaList             widget.List
	schemaHList            widget.List
	schemaHScroll          widget.Scrollbar
	schemaHOffset          float32
	schemaMaxWidth         int
	schemaWidth            float32
	schemaCollapsed        bool
	resultCollapsed        bool
	schemaSplitterDrag     gesture.Drag
	schemaSplitterHover    bool
	schemaSplitterActive   bool
	schemaSplitterStartX   float32
	schemaSplitterStartW   float32
	splitterDrag           gesture.Drag
	splitterValue          float32
	splitterStartValue     float32
	splitterStartY         float32
	splitterTotalH         float32
	splitterActive         bool
	splitterHover          bool
	splitterTag            int
	completionDismissTag   int
	tabOverflowDismissTag  int
	tabOverflowOpen        bool
	tabOverflowClicks      []widget.Clickable
	// tabOverflowCloseClicks 与 tabOverflowClicks 一一对应：每行右侧的「×」。
	tabOverflowCloseClicks []widget.Clickable
	tabOverflowPopup       image.Point // 浮层本帧的宽高（像素）；右边缘与视图右边缘对齐
	tabOverflowTop         int         // 浮层上边，关闭判定时用页面自己的 Max.X 还原矩形
	activeScope            activeScope
	status                 string
	statusSetAt            time.Time
	lastDuration           time.Duration
	Grid                   *components.DataGrid
	invalidate             func()
}

type exportCompletion struct {
	page *QueryPage
	path string
	// label 是「结果集 N/M」，只有一份结果时为空；成功文案由 exportDoneText 决定要不要带。
	label string
	err   error
	// cancelled 表示这一次导出被中止：保存框里取消，或写出阶段点了「取消导出」（口径 ①）。
	// 两种都该走"已取消导出"那一档；写出阶段那一种由 exportWasInterrupted 判，别错报成"已导出"。
	cancelled bool
}

// NewView 创建带原型示例数据的模块视图。
func NewView() *View {
	v := &View{
		Instance: components.NewSelectBox(nil, icons.IconDatabase),
		Schema:   components.NewSelectBox(nil, ""),
		QueryTab: components.NewChip("Query_ERP.sql", icons.IconNavQuery),
		NewTab:   components.NewChip("", icons.IconPlus),

		closeCancel: components.NewButton("取消", icons.IconX, components.ButtonTonal),
		closeOK:     components.NewButton("确认", icons.IconCheck, components.ButtonFilled),
		Execute:     components.NewIconButton(icons.IconPlay, "执行 (F5)"),
		CancelQuery: components.NewIconButton(icons.IconStop, "停止"),
		Format:      components.NewIconButton(icons.IconSparkles, "美化 SQL"),
		Plan:        components.NewIconButton(icons.IconNetwork, "查看执行计划（不执行语句）"),
		Snippets:    components.NewIconButton(icons.IconZap, "快捷输入模板"),
		History:     components.NewIconButton(icons.IconHistory, "查询历史"),
		Favorites:   components.NewIconButton(icons.IconStar, "查询收藏"),

		// 查询历史弹窗的三颗控件：关闭那一对按 §3.10.3 的配对（弹窗动作区
		// 「取消/关闭配 IconX」），「清空」是两段式确认，所以它是一颗带字按钮。
		historyClose:    components.NewIconButton(icons.IconX, "关闭"),
		historyCloseBtn: components.NewButton("关闭", icons.IconX, components.ButtonTonal),
		historyClearBtn: components.NewButton("清空历史", icons.IconTrash, components.ButtonText),

		// 「事务模式」那三颗：文字按钮、无图标，理由见 View 结构里那段注释。
		// 三颗都建出来，排版时按页签状态只画一到两颗（见 txPlanOf）。
		TxStart:    components.NewButton("事务", "", components.ButtonText),
		TxCommit:   components.NewButton("提交", "", components.ButtonText),
		TxRollback: components.NewButton("回滚", "", components.ButtonText),

		ResultTab:    components.NewChip("结果集 1 (1,024 行)", ""),
		ResultPrev:   components.NewIconButton(icons.IconChevronLeft, "上一个结果集 (Alt+←)"),
		ResultNext:   components.NewIconButton(icons.IconChevronRight, "下一个结果集 (Alt+→)"),
		ResultSetSel: components.NewSelectBox(nil, ""),
		MessageTab:   components.NewChip("执行消息", ""),
		ExportResult: components.NewButton("导出", icons.IconExport, components.ButtonTonal),
		// 写出阶段的取消入口（口径 ①）：IconStop＋幽灵档，与工具栏那颗「停止」同形。
		CancelExport: components.NewIconButton(icons.IconStop, "取消导出"),
		ExportFormat: components.NewSelectBox([]string{"CSV", "XLS", "XLSX"}, ""),
		TabOverflow:  components.NewIconButton(icons.IconChevronDown, "显示所有查询标签"),

		resultCollapse: components.NewIconButton(icons.IconChevronDown, "收起结果框"),
	}
	v.ctx, v.cancel = context.WithCancel(context.Background())
	// 用户可能从没打开过设置中心，熔断行数、超时档与空闲回收档也要在首次执行前就位。
	v.queryRowLimit = config.LoadAppSettings().WithDefaults().EffectiveQueryRowLimit()
	// 对象树每次加载（0 ＝ 全部）：与上行同源，设置页改动经 SetSchemaPageLimit 下发。
	v.schemaPageLimitValue = config.LoadAppSettings().WithDefaults().EffectiveSchemaPageLimit()
	v.queryTimeoutSec = config.LoadAppSettings().WithDefaults().EffectiveQueryTimeoutSec()
	v.sessionIdleSec = config.LoadAppSettings().WithDefaults().EffectiveSessionIdleSec()
	v.Instance.Highlight = true
	v.ResultPrev.Ghost = true
	v.ResultNext.Ghost = true
	// 与结果条上另外两颗图标按钮同档（Ghost），而不是照抄「导出」那颗文字按钮的 Tonal 底。
	v.CancelExport.Ghost = true
	v.QueryTab.Selected = true
	v.ResultTab.Selected = true

	v.pageChips = make(map[string]*components.Chip)

	// 进入模块时不给默认页签：页签由「+」或对象浏览器的动作按需创建。
	v.NewTab.OnClick = v.addPage
	v.TabOverflow.OnClick = func() { v.tabOverflowOpen = !v.tabOverflowOpen }
	v.schemaSearch = components.TextField{Placeholder: "筛选对象...", PrefixIcon: icons.IconSearch, Width: unit.Dp(166)}
	v.schemaRefresh = components.NewIconButton(icons.IconRefresh, "刷新对象树")
	v.schemaCollapse = components.NewIconButton(icons.IconCollapse, "收起对象资源管理器")
	v.schemaRefresh.Ghost = true
	v.schemaCollapse.Ghost = true
	v.schemaRefresh.OnClick = v.startRefresh
	v.schemaCollapse.OnClick = v.toggleSchemaPanel
	// Environment selectors share one compact toolbar: at most one menu is open
	// at a time. 承重的机制是 SelectBox 自己的整窗透传收起区（select_box.go
	// layoutDismissArea）——点开别一格时那一下按下先被正在展开那格的收起区接住，它就被
	// 关掉了；这条已由「展开结果集下拉时导出格式下拉收起」的闸门钉住（同一次变异里把
	// 下面四格钩子全删，整套闸门仍绿，见 §6.20.5）。所以这里的 OnOpen 是第二道兜底，
	// 留着是因为 Instance/Schema 两格的候选由资产同步而来，空 APPDATA 的夹具里开不了
	// 下拉、组件那条路径给它们证不了岗——不是靠它才互斥的，别照抄到别的模块去。
	// 结果集导航下拉也归这一族，四格一起做，不是只给新格子单开一条。
	v.Instance.OnOpen = func() {
		v.Schema.Close()
		v.ExportFormat.Close()
		v.ResultSetSel.Close()
	}
	v.Schema.OnOpen = func() {
		v.Instance.Close()
		v.ExportFormat.Close()
		v.ResultSetSel.Close()
	}
	v.ExportFormat.OnOpen = func() {
		v.Instance.Close()
		v.Schema.Close()
		v.ResultSetSel.Close()
	}
	v.ResultSetSel.OnOpen = func() {
		v.Instance.Close()
		v.Schema.Close()
		v.ExportFormat.Close()
	}
	v.Execute.OnClick = v.runQuery
	v.CancelQuery.OnClick = v.cancelQuery
	v.Format.OnClick = v.formatSQL
	v.Plan.OnClick = v.runPlan
	// 三颗事务按钮一律不置灰：禁用态照样登记命中区，灰掉就是又一次「点了没反应」。
	// 守卫全在点击处理里（beginTxMode／finishTx 各自 v.currentPage() 再判），
	// 所以没有页签、这一页在跑、档位选了「不保持」三种都各有一句状态栏的话。
	v.TxStart.OnClick = v.beginTxMode
	v.TxCommit.OnClick = v.commitTxMode
	v.TxRollback.OnClick = v.rollbackTxMode
	v.Execute.Ghost = true
	v.CancelQuery.Ghost = true
	v.Format.Ghost = true
	v.Plan.Ghost = true
	// Give the SQL editor the larger initial area; the result pane remains
	// available below and can still be resized with the divider.
	v.splitterValue = 0.70
	v.schemaWidth = 245
	v.activeScope.Connection = v.currentProfileName()
	v.Schema.OnChange = func(i int) {
		if len(v.Schema.Options) > i {
			page := v.currentPage()
			if page == nil {
				return
			}
			page.Database = v.Schema.Options[i]
			// 换库之后上一个库的 Schema 名绝不能留（只对 PG 有影响，§6.14.1 ③）：
			// 目标库里要么没有同名 Schema、要么有但是另一个对象，而 PG 对认不出的
			// search_path 项不报错，症状是「换了库之后查询忽然全查不到」。
			page.Schema = ""
			v.activeScope.Connection = page.Connection
			v.activeScope.Database = page.Database
			v.activeScope.Schema = ""
			page.Completion.visible = false
			page.Completion.count = 0
			if p := v.profileForPage(page); p != nil {
				v.startCompletionColumnLoad(p, page.Database, page.Schema, v.completionCatalog(p, page.Database, page.Schema))
			}
		}
	}
	v.Instance.OnChange = func(i int) {
		if i < len(v.instanceReal) {
			page := v.currentPage()
			if page == nil {
				return
			}
			page.Connection = v.instanceReal[i]
			page.Database = ""
			page.Schema = ""
			v.activeScope.Connection = page.Connection
			v.activeScope.Database = ""
			v.loadSchema()
		}
	}
	v.ResultTab.OnClick = func() {
		if page := v.currentPage(); page != nil {
			page.ShowMessage = false
		}
	}
	v.ResultPrev.OnClick = func() { v.stepResultSet(-1) }
	v.ResultNext.OnClick = func() { v.stepResultSet(1) }
	v.ResultSetSel.OnChange = func(index int) {
		if page := v.currentPage(); page != nil {
			v.showResultSet(page, index)
		}
	}
	v.MessageTab.OnClick = func() {
		if page := v.currentPage(); page != nil {
			page.ShowMessage = true
		}
	}
	v.ExportResult.OnClick = v.exportResult
	v.CancelExport.OnClick = v.cancelExport
	v.resultCollapse.OnClick = v.toggleResultPanel
	v.closeCancel.OnClick = func() { v.confirmClose = false }
	v.closeOK.OnClick = func() { v.confirmClosePage() }
	v.schemaRenameName = components.TextField{Placeholder: "请输入新的对象名称", Width: unit.Dp(320)}
	v.schemaRenameCancel = components.NewButton("取消", icons.IconX, components.ButtonTonal)
	v.schemaRenameSave = components.NewButton("保存", icons.IconSave, components.ButtonFilled)
	v.schemaRenameCancel.OnClick = v.closeSchemaRename
	v.schemaRenameSave.OnClick = v.saveSchemaRename
	v.schemaDetailClose = components.NewButton("关闭", icons.IconX, components.ButtonTonal)
	v.schemaDetailClose.OnClick = v.closeSchemaDetails

	v.execProcAdd = components.NewButton("添加参数", icons.IconPlus, components.ButtonText)
	v.execProcRead = components.NewButton("读取参数", icons.IconRefresh, components.ButtonTonal)
	v.execProcRun = components.NewButton("执行", icons.IconPlay, components.ButtonFilled)
	v.execProcStop = components.NewButton("取消执行", icons.IconStop, components.ButtonTonal)
	v.execProcTabBtn = components.NewButton("在查询页签中打开", icons.IconCode, components.ButtonTonal)
	v.execProcCloseBtn = components.NewButton("关闭", icons.IconX, components.ButtonTonal)
	v.execProcCopy = components.NewIconButton(icons.IconCopy, "复制脚本")
	v.execProcCopy.Ghost = true
	v.execProcHeaderClose = components.NewIconButton(icons.IconX, "关闭 (Esc)")
	v.execProcHeaderClose.Ghost = true
	v.execProcAdd.OnClick = v.addExecProcParam
	v.execProcRead.OnClick = v.startExecProcParamLoad
	v.execProcRun.OnClick = v.runExecProcedure
	v.execProcStop.OnClick = v.cancelExecProcedure
	v.execProcTabBtn.OnClick = v.openExecProcInTab
	v.execProcCloseBtn.OnClick = v.closeExecProcedure
	v.execProcHeaderClose.OnClick = v.closeExecProcedure
	v.execProcList.Axis = gio.Vertical

	// 快捷输入模板（§6.19）：入口那颗按钮与配置弹窗的控件在这里造好，
	// 内容等第一次打开弹窗时再由 ensureSQLSnippets 填。
	v.Snippets.OnClick = v.toggleSnippetDialog
	v.Snippets.Ghost = true
	v.snippetKey = components.TextField{Placeholder: "缩写，如 sf / 住院", Width: unit.Dp(120)}
	v.snippetTitle = components.TextField{Placeholder: "说明（可选）", Width: unit.Dp(190)}
	v.snippetDialect = components.NewSelectBox(snippetDialectLabels(), "")
	v.snippetClose = components.NewIconButton(icons.IconX, "关闭 (Esc)")
	v.snippetClose.Ghost = true
	v.snippetCancel = components.NewButton("取消", icons.IconX, components.ButtonTonal)
	v.snippetOK = components.NewButton("确认", icons.IconCheck, components.ButtonFilled)
	v.snippetClose.OnClick = v.closeSnippetDialog
	v.snippetCancel.OnClick = v.closeSnippetDialog
	v.snippetOK.OnClick = v.saveSnippetFromForm
	v.snippetList.Axis = gio.Vertical

	// 查询参数弹窗（§6.20.14）：三颗控件常驻一份，行内的输入框与值档跟着格子现造。
	v.queryParamsHeaderClose = components.NewIconButton(icons.IconX, "关闭 (Esc)")
	v.queryParamsHeaderClose.Ghost = true
	v.queryParamsCancel = components.NewButton("取消", icons.IconX, components.ButtonTonal)
	v.queryParamsOK = components.NewButton("确认", icons.IconCheck, components.ButtonFilled)
	v.queryParamsHeaderClose.OnClick = v.closeQueryParamDialog
	v.queryParamsCancel.OnClick = v.closeQueryParamDialog
	v.queryParamsOK.OnClick = v.confirmQueryParams
	v.queryParamsList.Axis = gio.Vertical

	// 查询历史（§6.20 表第 10 行）：入口那颗与弹窗三颗控件在这里造好，
	// 列表内容等打开弹窗时由后台读一次（history.go 的 queryHistoryEntries）。
	v.History.OnClick = v.toggleHistoryDialog
	v.History.Ghost = true
	v.historyClose.OnClick = v.closeHistoryDialog
	v.historyClose.Ghost = true
	v.historyCloseBtn.OnClick = v.closeHistoryDialog
	v.historyClearBtn.OnClick = v.clearHistory
	v.historyList.Axis = gio.Vertical

	// 查询收藏（§6.26）：入口那颗与弹窗控件在这里造好。列表内容不在这里读——
	// 第一次用到时才由 ensureSQLFavorites 解密（那一次要碰主密钥，而大多数会话
	// 根本不打开这个弹窗）。
	v.Favorites.OnClick = v.toggleFavoriteDialog
	v.Favorites.Ghost = true
	v.favoriteName = components.TextField{Placeholder: "如：住院明细", Width: unit.Dp(248)}
	v.favoriteClose = components.NewIconButton(icons.IconX, "关闭 (Esc)")
	v.favoriteClose.Ghost = true
	v.favoriteCancel = components.NewButton("取消", icons.IconX, components.ButtonTonal)
	v.favoriteOK = components.NewButton("确认", icons.IconCheck, components.ButtonFilled)
	v.favoriteClose.OnClick = v.closeFavoriteDialog
	v.favoriteCancel.OnClick = v.closeFavoriteDialog
	v.favoriteOK.OnClick = v.saveFavoriteFromForm
	v.favoriteList.Axis = gio.Vertical

	v.schemaRoot = NewSchemaTree()
	v.treeClicks = make(map[string]*widget.Clickable)
	v.schemaRightClicks = make(map[string]*schemaRightClickTarget)
	v.schemaRowH = make(map[string]int)
	v.loading = make(map[string]bool)
	v.loadingEpoch = make(map[string]uint64)
	v.loadResults = make(chan func(), 16)
	v.exportResults = make(chan exportCompletion, 4)
	v.historyLoads = make(chan historyLoadResult, 4)
	// 保存框默认接原生「另存为」（辅助进程跑模态框，与设置页选目录/选文件同一条链路）。
	// 存成字段而不是直接调包：闸门里换成脚本化闭包就能把"取消/选中/选择器起不来"三档跑全。
	v.ChooseSaveFile = ssh_terminal.ChooseLocalSaveFile
	v.completionCatalogs = make(map[string]*completionCatalog)
	v.aliasRequests = make(chan aliasParseRequest, 1)
	v.aliasResults = make(chan aliasParseResult, 4)
	v.schemaList.Axis = gio.Vertical
	v.schemaHList.Axis = gio.Horizontal
	go v.runAliasParser()

	return v
}

func (v *View) setStatus(msg string) {
	v.status = msg
	v.statusSetAt = time.Now()
}

// SetInvalidate injects the window-level redraw callback. Gio does not
// automatically emit a FrameEvent when a background goroutine finishes, so
// async database metadata must explicitly invalidate the window.
func (v *View) SetInvalidate(fn func()) {
	v.invalidate = fn
}

// SetQueryRowLimit 应用结果集熔断行数：0 表示不限。已经在跑的查询不受影响，
// 下一次执行才按新上限读取，所以不需要为改设置而重开页签。
func (v *View) SetQueryRowLimit(limit int) {
	if limit < 0 {
		limit = 0
	}
	v.queryRowLimit = limit
}

// SetQueryTimeoutSec 应用执行超时档位（秒），0 表示不超时。已经在跑的执行不受影响，
// 下一次点击才按新档位挂看门狗——与上面那条熔断行数是同一条口径。
// 这里不夹负数：下发方是 settings 的 `EffectiveQueryTimeoutSec()`，它对 nil 与负值
// 统一回落到默认档（理由写在那个数法里），到这里再夹一次是第二份真值。
func (v *View) SetQueryTimeoutSec(sec int) {
	v.queryTimeoutSec = sec
}

// SetSessionIdleSec 应用「页签保持连接」的空闲回收档位（秒），0 表示不保持（每次执行
// 结束就断开）。已经在跑的那一次不受影响，下一次点执行才按新档位挂表——与熔断行数、
// 超时档同一条快照口径。
//
// 改档时**不**去动已经活着的会话：把它们当场断开会把用户正在用的那条连接（以及上面的
// 临时表）没收掉，而改这一档的动机恰恰是"以后别留这么久"。已建的会话在下一次点执行时
// 按新档位重挂回收计时器（见 sessionFor 的复用分支），于是最长再活一个旧档位的时间就回收。
// 改成「不保持」是这一条的例外：那之后 sessionFor 不再认领旧会话（下一次点执行走旧路），
// 旧的这一条就按它自己手上那一档活到点——不是漏关，是"不立刻没收用户正在用的连接"。
// 这里不夹负数：下发方是 settings 的 `EffectiveSessionIdleSec()`，负值已由它回落到默认档。
func (v *View) SetSessionIdleSec(sec int) {
	v.sessionIdleSec = sec
}

func (v *View) enqueueLoadResult(fn func()) {
	select {
	case v.loadResults <- fn:
		if v.invalidate != nil {
			v.invalidate()
		}
	case <-v.lifecycleContext().Done():
	}
}

func (v *View) lifecycleContext() context.Context {
	if v.ctx != nil {
		return v.ctx
	}
	return context.Background()
}

func (v *View) Shutdown(ctx context.Context) error {
	if !v.closed.CompareAndSwap(false, true) {
		return nil
	}
	if v.cancel != nil {
		v.cancel()
	}
	// 每个页签自己那条执行都要停：搬家之后可以同时有两条在跑，而 Shutdown 只认
	// 一份共享槽的话，第二条会带着连接活到进程结束为止。Epoch 也要推进，否则
	// 回投的回调会去写一个正在关闭的页签。
	for _, p := range v.pages {
		if p.Cancel != nil {
			p.Cancel()
		}
		p.Cancel = nil
		p.Running = false
		p.Epoch++
	}
	if v.execProcCancel != nil {
		v.execProcCancel()
	}
	// 页签的独占连接在这里收干净：空闲计时器是挂在时间上的，Shutdown 之后它照样会响，
	// 而那时没人再消费那条队列；不关的话"退出时关闭所有连接"（§6.15）这一档就漏了
	// 查询页——热池之外的第二条真实会话。
	v.dropAllSessions()
	v.schemaDBMu.Lock()
	for key, db := range v.schemaDBs {
		if db != nil {
			_ = db.Close()
		}
		delete(v.schemaDBs, key)
	}
	v.schemaDBMu.Unlock()
	// 查询历史库（§6.20 第 10 行）在这里关：它以前是死代码、由进程退出兜底，
	// 接上之后必须进这条链——Windows 上留一个开着 history.db 的句柄，会让
	// 下一份产物（或部署脚本）删不掉这个文件。
	closeQueryHistory()
	return nil
}

func (v *View) clearStatus() {
	v.status = ""
	v.statusSetAt = time.Time{}
}

func (v *View) selectedProfile() *config.ConnectionProfile {
	return v.profileByName(v.currentProfileName())
}

func (v *View) profileForPage(page *QueryPage) *config.ConnectionProfile {
	if page != nil && page.Connection != "" {
		if profile := v.profileByName(page.Connection); profile != nil {
			return profile
		}
	}
	return v.selectedProfile()
}

func (v *View) profileByName(name string) *config.ConnectionProfile {
	profiles := config.ProfilesByTypes(config.DatabaseProfileTypes...)
	for i := range profiles {
		if profiles[i].Name == name {
			return &profiles[i]
		}
	}
	return nil
}

func (v *View) buildDSN(p *config.ConnectionProfile) (string, string, error) {
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	switch p.Type {
	case config.ProfileMSSQL:
		return "sqlserver", config.MSSQLDSN(*p), nil
	case config.ProfileOracle:
		u := &url.URL{Scheme: "oracle"}
		if p.User != "" {
			u.User = url.UserPassword(p.User, p.Password)
		}
		u.Host = host
		if service := p.OracleService(); service != "" {
			u.Path = strings.Trim(service, "/")
		}
		q := url.Values{}
		q.Set("PROGRAM", config.InternalOracleProgramName)
		if sid := p.OracleSID(); sid != "" {
			q.Set("SID", sid)
		}
		u.RawQuery = q.Encode()
		return "oracle", u.String(), nil
	case config.ProfileMySQL:
		return "mysql", mysqlDSN(p), nil
	case config.ProfilePostgres:
		return "postgres", config.PostgresDSN(*p), nil
	default:
		return "", "", fmt.Errorf("不支持的数据库类型 %q", p.Type)
	}
}

func mysqlDSN(p *config.ConnectionProfile) string {
	if p == nil {
		return ""
	}
	port := p.Port
	if port == 0 {
		port = 3306
	}
	cfg := mysqlDriver.Config{
		User:                 p.User,
		Passwd:               p.Password,
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(p.Host, strconv.Itoa(port)),
		DBName:               p.Database,
		AllowNativePasswords: true,
		ParseTime:            true,
		Loc:                  time.Local,
		Params:               map[string]string{"charset": "utf8mb4"},
	}
	return cfg.FormatDSN()
}

// startRefresh 已改为原地刷新，见 schema_refresh.go。

func (v *View) processButtons(gtx gio.Context) {
	if v.closeCancel.Clicked().Clicked(gtx) {
		v.confirmClose = false
	}
	if v.closeOK.Clicked().Clicked(gtx) {
		v.confirmClosePage()
	}
}

func (v *View) toggleSchemaPanel() {
	v.schemaCollapsed = !v.schemaCollapsed
	if v.schemaCollapsed {
		v.schemaCollapse.Icon = icons.IconExpand
		v.schemaCollapse.Hint = "展开对象资源管理器"
	} else {
		v.schemaCollapse.Icon = icons.IconCollapse
		v.schemaCollapse.Hint = "收起对象资源管理器"
	}
}

// toggleResultPanel 收起/展开结果框。收起只折掉表格与状态条，头部条带留着——
// 按钮长在条带里，整块藏起来就没有再展开的入口了。查询完成时不自动展开：
// 用户收起来是为了腾编辑器空间，每次跑完又弹回去等于替他做了决定，
// 行数变化由条带上的「结果集 N (x 行)」直接回报。
// 箭头指向结果框移动的方向：展开态向下折，收起态向上放回来。
func (v *View) toggleResultPanel() {
	v.resultCollapsed = !v.resultCollapsed
	if v.resultCollapsed {
		v.resultCollapse.Icon = icons.IconChevronUp
		v.resultCollapse.Hint = "展开结果框"
	} else {
		v.resultCollapse.Icon = icons.IconChevronDown
		v.resultCollapse.Hint = "收起结果框"
	}
}

// runningTabGuardText 是「这一页还在跑，第二下按下去了也不会动」的那句话。
// 执行与取计划共用这一句常量而不是各写一份字面量：两颗按钮的守卫是同一个口径，
// 抄两份的代价是过几轮改出一深一浅两套说法，而那时「点了没反应」又会重新变成读不懂。
const runningTabGuardText = "这个页签的查询还在执行中，可切到别的页签并行执行，或点「停止」取消"

func (v *View) runQuery() {
	page := v.currentPage()
	if page == nil {
		return
	}
	// 守卫从「整个 View 只允许一份执行」改成「同一个页签不允许两份」，并且**不再静默返回**：
	// 以前第二页签点执行既跑不了也没有一句话，这就是 §6.20 第 2 项记的那个 bug 的形状。
	if page.Running {
		v.setStatus(runningTabGuardText)
		return
	}
	p := v.profileForPage(page)
	if p == nil {
		v.setStatus("请先在设置中维护数据库资产")
		return
	}
	// 文本与"它在编辑器里的位置"一起拍下：行号要按全文数，而这一刻之后协程里
	// 不许再碰 page.Editor（那是 UI 线程的对象）。
	script := executionSQLScript(page)
	if script.Text == "" {
		v.setStatus("请输入 SQL 语句")
		return
	}
	// 一个页签的目标有两个落点：连接串里的库，和这条连接会话里切的那一格。
	// 摊开成纯函数是为了让闸门能逐方言断言它——PG 那一格收进库名不会报错，
	// 只会让之后的非限定名全部静默解析不到，只能靠断言钉住（见 resolveExecTarget）。
	target := resolveExecTarget(p, page)
	queryProfile := target.Profile
	scope := target.Scope
	driver, dsn, err := v.buildDSN(&queryProfile)
	if err != nil {
		v.setStatus("连接信息错误: " + err.Error())
		return
	}
	// 这一句必须排在 sessionFor **之前**：sessionFor 在身份不匹配时会把旧会话关掉再重拨，
	// 自动提交那一路丢掉的只是一条空转的连接，事务这一路丢掉的是用户改了还没提交的那一批
	// ——服务端随断连回滚，界面上一个字都不会说。宁可拒绝这一次点击，让它把话说清（口径 5）。
	if v.sessionIdentityConflict(page, driver, dsn, &queryProfile, scope) {
		v.setStatus(txGuardRefusal("执行查询"))
		return
	}
	req := queryRunRequest{
		page:    page,
		profile: &queryProfile,
		scope:   scope,
		driver:  driver,
		dsn:     dsn,
		script:  script,
	}
	// §6.20.14：认一遍占位符。认得出格子就先问值、认不出就直接跑——这条分叉之所以
	// 不需要设置项开关，是因为识别表只收"这一家今天必然跑不通"的记号（见 query_params.go
	// 抬头那张表），所以它只可能把原本要报错的脚本变成能跑的脚本。
	req.slots = detectQueryParams(script, queryProfile.Type)
	if len(req.slots) > 0 {
		// 弹窗排在 beginTabRun **之前**：参数没填就已经把页签标成执行中，用户取消之后
		// 这一页就永远转圈了。要跑的输入全部留在这个结构体里等确认。
		v.openQueryParamDialog(req)
		return
	}
	v.startQueryRun(req)
}

// queryRunRequest 是一次过了全部守卫的「执行／取计划」点击：UI 线程拍下的输入打包带走。
//
// 为什么要打包而不是让弹窗去回读页签：弹窗要跨很多帧才关得掉，其间的输入、切页签、
// 改目标都可能把页签上的编辑器换掉——点击那一刻没拍下来的东西，确认时读到的就是别的东西
// （§6.20.11 那三字段快照同一个理由）。
type queryRunRequest struct {
	page    *QueryPage
	profile *config.ConnectionProfile
	scope   string
	driver  string
	dsn     string
	script  sqlScript
	// slots 是点击那一刻认出来的占位符；为空表示这一次不问值。
	slots []queryParamSlot
	// plan 非空表示这一点击的是「执行计划」：确认后走 startPlanRun 而不是 startQueryRun。
	plan *planRequest
	// args 是按语句排好的参数，由弹窗在确认时填；nil 就是不带参数的那条老路。
	args queryArgs
}

// stmtCount 是要与参数对齐的语句条数。取计划那一档以算好的 Run 为准（planRequestFor 已按
// 方言把每一条校过），执行那一档重问一次切分器——两者用的是同一个切分器、同一段文本，
// 所以格子的 Stmt 序号在两条路上指的是同一条语句。
func (r queryRunRequest) stmtCount() int {
	if r.plan != nil {
		return len(r.plan.Run)
	}
	if r.profile == nil {
		return 0
	}
	return stmtCountOfQueryScript(r.script.Text, r.profile.Type)
}

// plannedRun 把「算好的计划语句序列」与「这一次备好的值」合成一份能下发的 planRequest。
//
// 单独成一颗函数只因为一个理由：这条对齐必须只有一处真值。闸门若在自己家里重抄一遍
// `RunArgs = args`，生产那一行坏了闸门照绿——§6.20.14 变异 ⑨ 的第一版就是这个形状。
func (r queryRunRequest) plannedRun() planRequest {
	plan := *r.plan
	// planRequestFor 与 detectQueryParams 问的是同一个切分器、同一段文本，所以 Run[i]
	// 那一格要的就是 args 的第 i+1 条（EXPLAIN 前缀不改占位符）。
	plan.RunArgs = [][]interface{}(r.args)
	return plan
}

// startQueryRun 是 runQuery 剩下的那一半：占位符要么没认出来，要么已经在弹窗里填完值。
func (v *View) startQueryRun(req queryRunRequest) {
	page := req.page
	run := v.beginTabRun(page, "查询执行中...")
	start := time.Now()
	// 读取发生在后台 goroutine，上限与超时档都在这里取一次快照，避免与设置回调竞态。
	rowLimit := v.queryRowLimit
	// 会话也在这里（UI 线程）按页签取好再把指针带进协程：page.sess 只许这一处写，
	// 而档位快照、目标变更时关旧留新都跟着这一次点击定，与上面那两档同一条纪律。
	sess := v.sessionFor(page, req.driver, req.dsn, req.profile, req.scope)
	// 作用域三格在 UI 线程拍下来再带进协程：`page.Database`／`page.Schema` 是页签上的
	// 对象，协程里回读既可能读到用户已经改过的值，也与上面那条「拍下输入」的纪律冲突。
	historyScope := queryHistoryScopeFor(req.profile, req.scope, page.Database, page.Schema)

	go func(page *QueryPage, profile *config.ConnectionProfile, scope string, epoch uint64, sess *pageSession, historyScope queryHistoryScope) {
		// 谁创建谁释放：WithCancel 的子 ctx 会挂进 lifecycleContext 的 children 表，
		// 只有「停止」按钮、超时看门狗和 Shutdown 会调这个 cancel，正常跑完的那些就永远
		// 解不掉，每执行一条 SQL 净漏一个节点。finish() 顺手撤掉那条看门狗。
		defer run.finish()
		execution, summary, err := v.executeQuery(run.ctx, sess, req.driver, req.dsn, req.script, profile, scope, rowLimit, req.args)
		duration := time.Since(start)
		// 查询历史（§6.20 第 10 行）在**执行协程**里落库：SQLite 写一行几毫秒，
		// 放在 UI 线程上就是白掉一帧。落的是编辑器那段脚本原文，参数值不落盘。
		recordSQLHistory(db.KindSQLQuery, historyScope, req.script.Text,
			queryHistoryRunStatus(err), summary.RowsAffected, duration)
		v.enqueueLoadResult(func() {
			// 代际按页签对：关页签会把它 +1，所以回来的结果不会写进一个已被摘掉的页签。
			if epoch != page.Epoch {
				return
			}
			page.Running = false
			// 查询已经结束，cancel 再被「取消」按钮调一次没有意义，字段留在这里
			// 只会被下一轮之前的 cancelQuery 命中。
			page.Cancel = nil
			page.Duration = duration
			// 事务那一格在这里重抄一次，而不是"事务模式没参与执行"：会话可能被这一次
			// 执行连带关掉（giveBack 的 keep=false 那一路），TxOpen 还留着 true 的话，
			// 工具栏画出的就是一格指向已结束会话的「未提交」。见 syncTxState。
			v.syncTxState(page)
			if err != nil {
				v.setStatus(executionFailureText(err))
				page.Status = v.status
				return
			}
			v.applyResults(page, execution.Results)
			// 文案（含影响行数）由 executionStatusText 一处产出，见它的注释。
			v.setStatus(executionStatusTextForResults(execution.Results, summary, duration))
			if executionHasTruncated(execution.Results) {
				// 截断必须写在脸上：排序和导出都只覆盖已读到的行，
				// 不说明就等于让用户把前 N 行当成全量结果。
				v.setStatus(fmt.Sprintf("%s（已达行数上限 %d，后续行未读取；可在设置中心调整「默认行数上限」）", v.status, rowLimit))
			}
			page.Status = v.status
		})
	}(page, req.profile, req.scope, run.epoch, sess, historyScope)
}

// cancelQuery 停的是**当前页签**那条执行。以前这里读的是一个共享槽 `v.queryCancel`，
// 所以「切到别的页签点停止」会停掉上一个页签还在跑的查询，而本页签那条动不了。
func (v *View) cancelQuery() {
	page := v.currentPage()
	if page == nil || page.Cancel == nil {
		return
	}
	page.Cancel()
}

// runningPageCount 数一遍正在执行的页签：状态栏那句「执行中」与逐帧续绘的判据都要它，
// 而它们要的都不是「有没有唯一一份」——搬家之后同时跑两条是允许的。
func (v *View) runningPageCount() int {
	n := 0
	for _, p := range v.pages {
		if p.Running {
			n++
		}
	}
	return n
}

func (v *View) anyQueryRunning() bool { return v.runningPageCount() > 0 }

// execTarget 是一个页签的查询目标摊开后的两格。
type execTarget struct {
	// Profile 是建连接串用的资产副本：库那一格已按方言填好（或刻意留空）。
	Profile config.ConnectionProfile
	// Scope 是这条连接的会话语句作用域，交给 sessionContextSQL。
	Scope string
}

// resolveExecTarget 决定两件事：连接串里填哪个库，以及这条连接的会话里切哪一格。
// 调用方保证 p 与 page 非空（runQuery 在前面已经挡过）。
//
// 多数方言两者相同。两处刻意的例外：
//   - MSSQL：部分账号只能登录自己的默认库，所以连接串留空、目标库改用 USE 切。
//   - PG：没有 USE，定库只发生在连接时，所以库必须进连接串；会话那一格只放 Schema，
//     **永远不接受库名**（§6.14.1 ③）。PG 对认不出的 search_path 项不报错也不提示，
//     把库名送进去的症狀是「换了个库之后所有非限定名都查不到」，只能靠断言钉住。
//     页签没选到库时退回资产里填的那个——那是这条连接的默认库，不是猜的。
func resolveExecTarget(p *config.ConnectionProfile, page *QueryPage) execTarget {
	profile := *p
	database := page.Database
	if database == "" {
		database = p.Database
	}
	target := execTarget{Profile: profile, Scope: database}
	switch p.Type {
	case config.ProfileMSSQL:
		target.Profile.Database = ""
	case config.ProfileMySQL:
		target.Profile.Database = database
	case config.ProfilePostgres:
		target.Profile.Database = database
		target.Scope = page.Schema
	case config.ProfileOracle:
		target.Scope = page.Database
		if isOracleNonSchemaTarget(target.Scope, p) {
			// 服务名/SID 不是可切换的 Schema：置空以跳过 ALTER SESSION，
			// 让查询运行在登录用户默认 Schema 下。
			target.Scope = ""
		}
	}
	return target
}

// withScopedConn 按页签的目标开一条**专用**连接、把作用域切好，再把连接交出去。
//
// 执行与取计划两条路径共用这一份，不是省事：作用域切错的形状是"计划说走索引、
// 执行走的却是另一个库里那张同名表"，两边各抄一份 USE / search_path 迟早会飘。
//
// 交出去的那个 `use` 的参数类型是 sessionExecer 而不是 *sql.Conn：与 withSessionConn
// 同一个签名，调用方那一个闭包两条路都能走。这里交出的**恒是连接**（这一条路上没有事务），
// 事务是会话那一侧的事（见 pageSession.beginTx）。
func withScopedConn(ctx context.Context, driver, dsn string, p *config.ConnectionProfile, scope string, use func(exec sessionExecer) error) error {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// 先把这条连接的作用域切到页签选中的目标，再执行用户脚本。
	// SQL Server 登录时不能保证目标数据库对当前账号可直接打开，所以先连用户
	// 默认库、再用 USE 切；Oracle 的「目标」是 Schema；PostgreSQL 的库已经在
	// 连接串里定了，会话这一句只切 Schema；MySQL 的库已经写进 DSN，USE 只是兜底。
	// 口径统一在 sessionContextSQL 里。
	if stmt := sessionContextSQL(p, scope); stmt != "" {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return use(conn)
}

// executeQuery 跑一次脚本。sess 是"哪一条页签会话在跑"——会话按页签存（§6.20 第 1 项），
// 由 UI 线程在点下去那一刻取好带进来（见 sessionFor）；传 nil 就是"这一次不该留会话"，
// 退回每次执行开一条、用完就丢的旧路（「不保持」档、没有页签归属的入口、测试夹具）。
// script 同理是点击那一刻拍下的快照：协程里不许再去读页签上的编辑器。
//
// args 按**语句序号**对齐（args.forStmt(i+1)），不是全局一叠：切分器交出几条、这里就问几条。
// 为什么不能把所有参数摊平成一份交给每一条语句——四家里只有 MySQL 会在客户端替你拦下这一错
// （不带值时驱动直接 ErrSkip 改走 prepare，见 mysql/connection.go:375-377，于是 stdlib 的
// 「sql: expected N arguments, got M」与 mysql 自己的「argument count mismatch」都生效：
// database/sql/convert.go:200-204、mysql/packets.go:965-970）。另外三家都实现了 QueryerContext，
// stdlib 那条检查传的是 ds=nil 因而 want=-1、根本不比数量（convert.go:115-123、sql.go:1782），
// 多出来的值就一路带到服务器：PG 报「there is no parameter $3」，MSSQL 把 @p1..@pN 全塞进
// sp_executesql 的参数串，Oracle 按名字绑、多余的那几个静默不生效。「多出来的被忽略」在四家里
// 没有一家是保证，所以只能按条对齐。
func (v *View) executeQuery(ctx context.Context, sess *pageSession, driver, dsn string, script sqlScript, p *config.ConnectionProfile, scope string, rowLimit int, args queryArgs) (executionResult, executionSummary, error) {
	var (
		execution executionResult
		summary   executionSummary
	)
	err := withSessionConn(ctx, sess, driver, dsn, p, scope, func(conn sessionExecer) error {
		statements := splitSQLStatementSpansForProfile(script.Text, p.Type)
		if len(statements) == 0 {
			return fmt.Errorf("未找到可执行的 SQL 语句")
		}
		dialect := sqlDialectForProfile(p.Type)
		for i, span := range statements {
			stmt := span.Text
			kind := statementKindOfDialect(stmt, dialect)
			results, affected, err := executeSQLStatementResultsDialect(ctx, conn, stmt, rowLimit, dialect, args.forStmt(i+1))
			if err != nil {
				// 序号、总条数、已执行条数到这里为止**都已经算出来了**，只是原来这一行
				// `return err` 把它们连着驱动原文一起丢回调用方（§6.20.10）。
				// 行列要再问一次快照：偏移量是切分器交回来的（§6.20.11）。
				line, column := script.lineCol(span.Start)
				return &statementFailure{
					ordinal:  i + 1,
					total:    len(statements),
					executed: summary.Statements,
					preview:  statementPreview(stmt),
					line:     line,
					column:   column,
					code:     databaseErrorCode(err),
					// 事务开着时 executed 那几条还在事务里，读法与"已落盘"相反（口径 4）。
					// txActive 只读原子、不抢那把正在拨号的锁，所以协程里可以直接问。
					uncommitted: sess.txActive(),
					err:         err,
				}
			}
			summary.Statements++
			if kind == sqlStatementDML {
				summary.DML++
				summary.RowsAffected += affected
			}
			if len(results) > 0 {
				// 来源记账（§6.20 第 13 项）：记的是**语句序号**，见 attachStatementOrigin。
				attachStatementOrigin(results, i+1, stmt)
				execution.Results = append(execution.Results, results...)
				summary.ResultSets += len(results)
			}
		}
		return nil
	})
	if err != nil {
		return executionResult{}, summary, err
	}
	if len(execution.Results) > 0 {
		execution.ResultSet = execution.Results[len(execution.Results)-1]
	}
	return execution, summary, nil
}

func executionHasTruncated(results []ResultSet) bool {
	for _, result := range results {
		if result.Truncated {
			return true
		}
	}
	return false
}

// executionStatusText 是一次执行的状态栏文案。抽成纯函数是为了让闸门能直接断
// 「影响行数有没有被报出来」——这段文案原先就地拼在 runQuery 的闭包里，而
// RowsAffected 在更上游就被丢掉了，所以错了也没人看得见。
//
// 保留这个单结果包装器是为了让旧调用方继续按「给一个结果集」使用；真实执行路径
// 走 executionStatusTextForResults，避免 executionResult.ResultSet 兼容字段保存的
// 「最后一个结果集」与界面默认显示的「第一个结果集」对不上。
func executionStatusText(rs ResultSet, s executionSummary, d time.Duration) string {
	return executionStatusTextForResults([]ResultSet{rs}, s, d)
}

func executionStatusTextForResults(results []ResultSet, s executionSummary, d time.Duration) string {
	elapsed := d.Milliseconds()
	rs := ResultSet{}
	if len(results) > 0 {
		// applyResults 默认显示第一个结果集，状态栏也以它为「当前显示」。
		rs = results[0]
	}
	resultSets := s.ResultSets
	if resultSets < len(results) {
		resultSets = len(results)
	}
	rows, cols := len(rs.Rows), len(rs.Columns)
	if cols == 0 {
		switch {
		case resultSets > 1:
			return fmt.Sprintf("查询成功: %d 个结果集，当前结果集无行数据，耗时 %d ms", resultSets, elapsed)
		case s.DML > 0 && s.Statements > 1:
			return fmt.Sprintf("执行成功: %d 条语句，影响 %d 行，耗时 %d ms", s.Statements, s.RowsAffected, elapsed)
		case s.DML > 0:
			return fmt.Sprintf("执行成功: 影响 %d 行，耗时 %d ms", s.RowsAffected, elapsed)
		case s.Statements > 1:
			return fmt.Sprintf("执行成功: %d 条语句，耗时 %d ms", s.Statements, elapsed)
		default:
			return fmt.Sprintf("执行成功: 耗时 %d ms", elapsed)
		}
	}
	if s.DML > 0 {
		// 混合脚本（先写后查）：结果集与影响行数都是真话，两个都要报。
		if resultSets > 1 {
			return fmt.Sprintf("查询成功: %d 个结果集，%d 条语句，当前显示 %d 行，%d 列（其中 %d 条写语句影响 %d 行），耗时 %d ms",
				resultSets, s.Statements, rows, cols, s.DML, s.RowsAffected, elapsed)
		}
		return fmt.Sprintf("查询成功: %d 条语句，%d 行，%d 列（其中 %d 条写语句影响 %d 行），耗时 %d ms",
			s.Statements, rows, cols, s.DML, s.RowsAffected, elapsed)
	}
	if resultSets > 1 {
		return fmt.Sprintf("查询成功: %d 个结果集，%d 条语句，当前显示 %d 行，%d 列，耗时 %d ms",
			resultSets, s.Statements, rows, cols, elapsed)
	}
	if s.Statements > 1 {
		return fmt.Sprintf("查询成功: %d 条语句，%d 行，%d 列，耗时 %d ms", s.Statements, rows, cols, elapsed)
	}
	return fmt.Sprintf("查询成功: %d 行，%d 列，耗时 %d ms", rows, cols, elapsed)
}

func mssqlUseDatabaseSQL(databaseName string) string {
	return "USE [" + strings.ReplaceAll(databaseName, "]", "]]") + "];"
}

func mysqlUseDatabaseSQL(databaseName string) string {
	return "USE " + quoteMySQLIdentifier(databaseName) + ";"
}

// sessionContextSQL 返回「把这条连接的作用域切到 scope」的语句，空串表示无需切换。
//
// scope 的含义随方言而变：MSSQL/MySQL 是库，Oracle 是 Schema，PostgreSQL 也是
// Schema（它的库在连接串里就定死了，SET 换不了）。三家原来各自抄了一份语句、共三处，
// 加一个方言就要同时改三处，这里收成一处。
// scope 为空时不下发任何语句：PG 接受不存在的 search_path 项且静默生效，把库名
// 当 Schema 送进去会让之后所有非限定名都解析不到。所以 PG 的两个调用方（runQuery 与
// schemaActionTarget）各自负责只把 Schema 递进来，库名走连接串。
func sessionContextSQL(p *config.ConnectionProfile, scope string) string {
	if p == nil || strings.TrimSpace(scope) == "" {
		return ""
	}
	switch p.Type {
	case config.ProfileMSSQL:
		return mssqlUseDatabaseSQL(scope)
	case config.ProfileOracle:
		return `ALTER SESSION SET CURRENT_SCHEMA = "` + escapeOracleIdentifier(scope) + `"`
	case config.ProfileMySQL:
		return mysqlUseDatabaseSQL(scope)
	case config.ProfilePostgres:
		return postgresSearchPathSQL(scope)
	}
	return ""
}

// isOracleNonSchemaTarget 报告给定“库名”实为服务名/SID 而非可切换的
// Schema。设置中心会把 Oracle 服务名写入 Database 字段，历史页签可能
// 仍带着该值；此时不应发出 ALTER SESSION。
func isOracleNonSchemaTarget(dbName string, p *config.ConnectionProfile) bool {
	target := strings.ToUpper(strings.TrimSpace(dbName))
	if target == "" {
		return true
	}
	if p == nil {
		return false
	}
	if svc := strings.ToUpper(strings.TrimSpace(p.OracleService())); svc != "" && svc == target {
		return true
	}
	if sid := strings.ToUpper(strings.TrimSpace(p.OracleSID())); sid != "" && sid == target {
		return true
	}
	if d := strings.ToUpper(strings.TrimSpace(p.Database)); d != "" && d == target {
		return true
	}
	return false
}

func (v *View) applyResult(page *QueryPage, rs ResultSet) {
	if len(rs.Columns) == 0 && len(rs.Rows) == 0 && !rs.Truncated {
		v.applyResults(page, nil)
		return
	}
	v.applyResults(page, []ResultSet{rs})
}

func (v *View) applyResults(page *QueryPage, results []ResultSet) {
	if page == nil {
		return
	}
	views := make([]queryResultView, 0, len(results))
	for _, raw := range results {
		rs := normalizeResultSet(raw)
		cols := make([]components.Column, 0, len(rs.Columns)+1)
		cols = append(cols, components.Column{Title: "#", Width: unit.Dp(40), Mono: true, Sortable: true})
		for _, c := range rs.Columns {
			// 不设 Width/Flex 即自适应列：按结果内容测量宽度，超过上限显示省略号，
			// 表头边界拖动后转为固定宽度。
			// 「#」那一列刻意不开筛选：它装的是显示行号，不是数据。
			cols = append(cols, components.Column{Title: c.Name, Sortable: true, Filterable: true})
		}
		rows := make([]components.Row, 0, len(rs.Rows))
		var textBytes int64
		for i, line := range rs.Rows {
			for _, cell := range line {
				textBytes += int64(len(cell))
			}
			cells := append([]string{strconv.Itoa(i + 1)}, line...)
			rows = append(rows, components.Row{Cells: cells})
		}
		grid := components.NewDataGrid(cols, rows)
		grid.OnCellCopy = func(string) {
			v.setStatus("已复制字段结果")
			page.Status = v.status
		}
		grid.OnColumnCopy = func(name string) {
			v.setStatus("已复制列名 " + name)
			page.Status = v.status
		}
		// 换结果是另一份数据：沿用旧排序会把新表按一个语义无关的列排好，
		// 而列数可能变少，越界的排序列与旧列名下的筛选条件尤其不能留。
		grid.SetSort(-1, true)
		grid.ClearFilters()
		// QueryPage.Result 只保留列元数据，行文本由 Grid 唯一持有。
		// 来源语句的两项也留在这里：序号是一个 int，摘要是 statementPreview 夹过的
		// 48 rune 上限串，与行数同量级的一点点，不构成第二份数据副本。
		metadata := ResultSet{
			Columns: rs.Columns, Truncated: rs.Truncated,
			Statement: rs.Statement, StatementText: rs.StatementText,
		}
		views = append(views, queryResultView{
			Result: metadata, Grid: grid, Rows: len(rs.Rows), Bytes: textBytes,
		})
	}
	page.ResultSets = views
	page.ActiveResultSet = 0
	page.ShowMessage = false
	if len(views) == 0 {
		if page.Grid == nil {
			page.Grid = components.NewDataGrid(nil, nil)
		}
		page.Grid.Columns = nil
		page.Grid.Rows = nil
		page.Grid.SetSort(-1, true)
		page.Grid.ClearFilters()
		page.Result = ResultSet{}
		page.ResultRows = 0
		page.ResultBytes = 0
	} else {
		v.setActiveResultSet(page, 0)
	}
	if v.ResultTab != nil {
		v.ResultTab.Label = resultTabLabel(page)
	}
}

func (v *View) setActiveResultSet(page *QueryPage, index int) {
	if page == nil || index < 0 || index >= len(page.ResultSets) {
		return
	}
	view := &page.ResultSets[index]
	page.ActiveResultSet = index
	page.Result = view.Result
	page.ResultRows = view.Rows
	page.ResultBytes = view.Bytes
	page.Grid = view.Grid
	page.ShowMessage = false
	if v.ResultTab != nil {
		v.ResultTab.Label = resultTabLabel(page)
	}
}

// showResultSet 是三条切换路径（上一个 / 下一个 / 下拉选行）唯一的落点：
// 换活动结果集、把「切到了第几个、几行、来自第几条语句」写进状态栏。
// 状态栏文案只在用户主动切换时刷新——执行结束时 applyResults 已经写过执行摘要，
// 把切换文案塞进那条路径会盖掉耗时。
func (v *View) showResultSet(page *QueryPage, index int) {
	if page == nil || index < 0 || index >= len(page.ResultSets) {
		return
	}
	before := page.ActiveResultSet
	v.setActiveResultSet(page, index)
	if page.ActiveResultSet != before {
		v.setStatus(resultSetSwitchText(index, page.ResultSets))
		page.Status = v.status
	}
}

// stepResultSet 处理「上一个 / 下一个」。少于两个结果集时直接返回：
// 只有一份结果时这两个按钮本就禁用，键盘快捷键也不该把状态栏刷成「已显示结果集 1/1」。
func (v *View) stepResultSet(delta int) {
	page := v.currentPage()
	if page == nil || len(page.ResultSets) < 2 {
		return
	}
	v.showResultSet(page, shiftResultSet(page.ActiveResultSet, len(page.ResultSets), delta))
}

// resultTabLabel 是「结果集 1」页签文案的**唯一**来源。applyResult 写一次、
// layoutResultBand 每帧再重写一次，两处各算各的就会让「·已截断」活不过一帧。
func resultTabLabel(page *QueryPage) string {
	if page == nil {
		return "结果集 1"
	}
	total := len(page.ResultSets)
	if total < 1 {
		total = 1
	}
	index := page.ActiveResultSet + 1
	if index < 1 || index > total {
		index = 1
	}
	prefix := fmt.Sprintf("结果集 %d", index)
	if total > 1 {
		prefix = fmt.Sprintf("结果集 %d/%d", index, total)
	}
	return fmt.Sprintf("%s (%d 行%s)", prefix, page.ResultRows, truncatedSuffix(page.Result.Truncated))
}

// truncatedSuffix 是结果被行数上限熔断时常驻在页签标题上的标记。
// 状态栏的提示会被后续操作冲掉，页签不会，所以两处都写。
func truncatedSuffix(truncated bool) string {
	if !truncated {
		return ""
	}
	return "·已截断"
}

// MemoryReport 供 Shell 的运行期内存取证采样调用，只在 UI 线程跑。
// 行数与文本字节分开报，才能分清「单元格内容大」还是「条目多」：一百万行哪怕每行
// 空串，光是 24B 的 []string 行头就是 24MB。网格文本与结果文本相等是预期内的，
// applyResult 里两者共用同一批字符串，只多付一份行切片头和一个行号串。
func (v *View) MemoryReport() string {
	var rows, cols int
	var resultBytes, gridBytes int64
	for _, p := range v.pages {
		if len(p.ResultSets) == 0 {
			rows += p.ResultRows
			if n := len(p.Result.Columns); n > cols {
				cols = n
			}
			resultBytes += p.ResultBytes
			if p.Grid != nil {
				gridBytes += p.Grid.TextBytes()
			}
			continue
		}
		for _, result := range p.ResultSets {
			rows += result.Rows
			if n := len(result.Result.Columns); n > cols {
				cols = n
			}
			resultBytes += result.Bytes
			if result.Grid != nil {
				gridBytes += result.Grid.TextBytes()
			}
		}
	}
	var entities, fields int
	var catalogBytes int64
	for _, catalog := range v.completionCatalogs {
		entities += len(catalog.entities)
		fields += len(catalog.fields)
		catalogBytes += catalog.textBytes()
	}
	return fmt.Sprintf("页签%d 结果行%d 列%d 结果文本%s 网格文本%s 补全实体%d 补全字段%d 补全文本%s 树行%d 着色token%d",
		len(v.pages), rows, cols,
		diagnostics.HumanBytes(resultBytes), diagnostics.HumanBytes(gridBytes),
		entities, fields, diagnostics.HumanBytes(catalogBytes), len(v.schemaRows), len(v.hlTokens))
}

// formatSQL 美化当前页签 SQL：关键字大写、主子句换行、WHERE/SELECT 列表缩进。
// 光标按原 rune 偏移尽量回位。
func (v *View) formatSQL() {
	page := v.currentPage()
	if page == nil {
		return
	}
	sqlText := page.Editor.Text()
	if strings.TrimSpace(sqlText) == "" {
		v.setStatus("请输入 SQL 语句")
		return
	}
	caretStart, _ := page.Editor.Selection()
	formatted := textformat.FormatSQL(sqlText, sqlDialectOf(v.profileForPage(page)))
	page.Editor.SetText(formatted)
	if n := len([]rune(formatted)); caretStart >= 0 && caretStart <= n {
		page.Editor.SetCaret(caretStart, caretStart)
	} else {
		page.Editor.SetCaret(n, n)
	}
	v.setStatus("SQL 已美化")
}

func (v *View) loadSchema() {
	v.schemaLoadEpoch++
	// 旧树要作废的是**两轮**：界面层的 pending（还没发出去的那一份）与协程层的在途那一份。
	// 顺序也有关：先取消再关连接池，否则那条协程会拿着一个已经关掉的池继续发查询。
	v.schemaSearchBumpGeneration()
	v.closeSchemaDBs()
	v.schemaRoot = v.newConnectionSchemaRoot()
	v.schemaSearchLast = ""
	v.schemaSearchPending = false
	v.schemaSearchLoading = false
	v.refreshing = false
	v.reexpand = nil
	// loadSchema replaces the whole tree (for example after switching assets).
	// Drop loading markers from the old tree as well; an old callback is allowed
	// to finish, but must not keep the new tree in a perpetual loading state.
	v.loading = make(map[string]bool)
	v.loadingEpoch = make(map[string]uint64)
	v.invalidateSchemaRows()
	v.syncDatabaseOptions()
}

func (v *View) newConnectionSchemaRoot() *SchemaNode {
	root := NewSchemaTree()
	for _, profile := range config.ProfilesByTypes(config.DatabaseProfileTypes...) {
		root.Children = append(root.Children, v.connectionNode(&profile))
	}
	root.Count = len(root.Children)
	return root
}

func (v *View) closeSchemaDBs() {
	v.schemaDBMu.Lock()
	defer v.schemaDBMu.Unlock()
	for name, db := range v.schemaDBs {
		if db != nil {
			_ = db.Close()
		}
		delete(v.schemaDBs, name)
	}
}

// ensureServerInfo 探一次服务端版本并缓存（按资产名）。已经有结论（哪怕结论是"未知"）就不再探：
// 一次往返够了，反复探只会让每次展开都多一条查询。
func (v *View) ensureServerInfo(ctx context.Context, db *sql.DB, p *config.ConnectionProfile) {
	if p == nil || db == nil || strings.TrimSpace(p.Name) == "" {
		return
	}
	key := serverInfoCacheKey(p)
	v.serverInfoMu.Lock()
	_, cached := v.serverInfos[key]
	v.serverInfoMu.Unlock()
	if cached {
		return
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		// 拿不到连接不写缓存：下一次展开再试（这与"探到了但版本未知"不同——那一种会写缓存）。
		diagnostics.Schemaf("server.version.conn_error connection=%q error=%q", p.Name, err)
		return
	}
	info := detectServerInfo(ctx, conn, p.Type)
	_ = conn.Close()
	v.serverInfoMu.Lock()
	if v.serverInfos == nil {
		v.serverInfos = make(map[string]ServerInfo)
	}
	v.serverInfos[key] = info
	v.serverInfoMu.Unlock()
	diagnostics.Schemaf("server.version connection=%q type=%s major=%d", p.Name, p.Type, info.Major)
}

// serverInfo 读缓存；没有记录时返回"未知"（Major==0）。
func (v *View) serverInfo(p *config.ConnectionProfile) ServerInfo {
	if p == nil {
		return ServerInfo{}
	}
	v.serverInfoMu.Lock()
	defer v.serverInfoMu.Unlock()
	return v.serverInfos[serverInfoCacheKey(p)]
}

// serverMajorFor 是装载器要的那一格：服务端大版本（0＝未知）。
func (v *View) serverMajorFor(p *config.ConnectionProfile) int {
	return v.serverInfo(p).Major
}

// serverInfoCacheKey 按资产名 + 引擎：改了主机/库是同一条资产，改引擎是换了东西。
func serverInfoCacheKey(p *config.ConnectionProfile) string {
	return string(p.Type) + "\x00" + p.Name
}

func (v *View) schemaDBFor(profile *config.ConnectionProfile) (*sql.DB, error) {
	if profile == nil {
		return nil, fmt.Errorf("missing connection profile")
	}
	driver, dsn, err := v.buildDSN(profile)
	if err != nil {
		return nil, err
	}
	cacheKey := schemaDBCacheKey(profile, driver, dsn)
	v.schemaDBMu.Lock()
	defer v.schemaDBMu.Unlock()
	if v.schemaDBs == nil {
		v.schemaDBs = make(map[string]*sql.DB)
	}
	if db := v.schemaDBs[cacheKey]; db != nil {
		diagnostics.Schemaf("db.cache_hit connection=%q type=%s", profile.Name, profile.Type)
		return db, nil
	}
	started := time.Now()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	// Metadata queries are short and read-only. Keep a small warm pool so
	// expanding sibling nodes does not perform a new login handshake.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(15 * time.Minute)
	v.schemaDBs[cacheKey] = db
	diagnostics.Schemaf("db.pool_created connection=%q type=%s elapsed_ms=%d", profile.Name, profile.Type, time.Since(started).Milliseconds())
	return db, nil
}

// schemaDBCacheKey is derived from the complete DSN rather than only the
// profile name. Editing host, port, credentials, database, SSL, or Oracle
// service settings must force a new metadata pool.
func schemaDBCacheKey(profile *config.ConnectionProfile, driver, dsn string) string {
	name := ""
	typ := config.ProfileType("")
	if profile != nil {
		name = profile.Name
		typ = profile.Type
	}
	sum := sha256.Sum256([]byte(string(typ) + "\x00" + name + "\x00" + driver + "\x00" + dsn))
	return name + "\x00" + hex.EncodeToString(sum[:])
}

// metadataNeedsScopedDial 报告「读这个作用域的目录要不要另开一条连接」。
// 判据只有 PG 成立，且必须与资产自己那个库逐字比过一遍空白：库里填了空格、
// 节点没带库名，都按「就是这条连接」处理，否则会为一个同名库白白拨一条。
func metadataNeedsScopedDial(profile *config.ConnectionProfile, database string) bool {
	if profile == nil || profile.Type != config.ProfilePostgres {
		return false
	}
	target := strings.TrimSpace(database)
	if target == "" {
		return false
	}
	return target != strings.TrimSpace(profile.Database)
}

// metadataDBFor 取出「读这个作用域的目录该用哪条连接」，返回的 release 用完必须调。
//
// 只有 PG 会偏离热池：它的目录视图是每库一份的，跨库浏览必须按库拨号，而热池的键里
// 没有库名（schemaDBFor 按 profile.Name 缓存）。把跨库连接也塞进那张表，本机这一台
// 就是 12 个库 × MaxOpenConns(4) 的常驻后端，与 <500MB 那条红线（取证见 3.16~3.18）
// 直接冲突；所以**热池只服务资产自己那个库**，别的一律开一条用完就关（与查询执行同一个口径）。
// 代价是展开一个跨库节点多付一次登录握手——本机几毫秒，远端几十毫秒。
//
// 例外是搜索（§6.21.24 拍板 ⑤）：一轮"连接内全部库"的搜索会连着取很多个库的目录，
// 每库拨一次太贵 ⇒ 轮次在自己的 ctx 里挂一份 schemaSearchDialCache，同一轮同库只拨一次，
// 收尾统一关。缓存**只活一轮**，所以那条内存红线不受影响。
func (v *View) metadataDBFor(ctx context.Context, profile *config.ConnectionProfile, database string) (*sql.DB, func(), error) {
	noop := func() {}
	if profile == nil {
		return nil, noop, fmt.Errorf("missing connection profile")
	}
	if !metadataNeedsScopedDial(profile, database) {
		db, err := v.schemaDBFor(profile)
		return db, noop, err
	}
	scoped := *profile
	target := strings.TrimSpace(database)
	scoped.Database = target
	driver, dsn, err := v.buildDSN(&scoped)
	if err != nil {
		return nil, noop, err
	}
	if cache := schemaSearchDialCacheFrom(ctx); cache != nil {
		cacheKey := profile.Name + "\x00" + target + "\x00" + driver
		db, err := cache.db(cacheKey, func() (*sql.DB, error) { return openScopedMetadataDB(driver, dsn) })
		if err != nil {
			return nil, noop, err
		}
		// 释放闭包是空的：这条连接由轮次收尾统一关。
		return db, noop, nil
	}
	db, err := openScopedMetadataDB(driver, dsn)
	if err != nil {
		return nil, noop, err
	}
	diagnostics.Schemaf("db.scoped_dial connection=%q type=%s database=%q", profile.Name, profile.Type, target)
	return db, func() { _ = db.Close() }, nil
}

// openScopedMetadataDB 开一条"只为读一个库的目录"的连接。
func openScopedMetadataDB(driver, dsn string) (*sql.DB, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	// 一次展开只发一条目录查询；留 2 个上限让「列 schema」和紧接着的「列表」能复用。
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	return db, nil
}

func (v *View) connectionNode(p *config.ConnectionProfile) *SchemaNode {
	name := v.currentProfileName()
	if p != nil && p.Name != "" {
		name = p.Name
	}
	return &SchemaNode{
		ID: fmt.Sprintf("connection:%s", name), Name: name, Kind: SchemaFolder,
		Loaded: false, Expanded: false, Online: false, NodeType: "connection", Payload: name,
		Connection: name, Desc: "未打开",
	}
}

// loadMSSQLDatabaseList 只加载服务器上的数据库列表，表/视图按需懒加载。
func loadMSSQLDatabaseList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sys.databases WHERE database_id > 4 OR database_id = 1 ORDER BY name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "database", Payload: name,
			Database: name,
		})
	}
	root.Count = len(root.Children)
	return rows.Err()
}

// loadOracleSchemaList 只加载 Schema/用户列表，表/视图按需懒加载。
func loadOracleSchemaList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT username FROM all_users ORDER BY username`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "schema", Payload: name,
			Schema: name,
		})
	}
	root.Count = len(root.Children)
	return rows.Err()
}

// loadMySQLDatabaseList loads catalogs visible to the current MySQL user.
// MySQL treats a database as the schema/catalog scope, so no extra schema
// level is inserted below these nodes.
func loadMySQLDatabaseList(ctx context.Context, db *sql.DB, root *SchemaNode) error {
	rows, err := db.QueryContext(ctx, `SELECT SCHEMA_NAME
FROM information_schema.SCHEMATA
WHERE SCHEMA_NAME NOT IN ('information_schema', 'mysql', 'performance_schema', 'sys')
ORDER BY SCHEMA_NAME`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		root.Children = append(root.Children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "database",
			Payload: name, Database: name,
		})
	}
	root.Count = len(root.Children)
	return rows.Err()
}

func (v *View) startLoadNode(node *SchemaNode, path string) {
	if node == nil || node.Loaded || v.loading[path] {
		return
	}
	p := v.profileByName(node.Connection)
	if p == nil {
		p = v.selectedProfile()
	}
	if p == nil {
		return
	}
	started := time.Now()
	diagnostics.Schemaf("expand.begin path=%q type=%s node=%q connection=%q loaded=%t expanded=%t", path, node.NodeType, node.Name, p.Name, node.Loaded, node.Expanded)
	if v.loading == nil {
		v.loading = make(map[string]bool)
	}
	if v.loadingEpoch == nil {
		v.loadingEpoch = make(map[string]uint64)
	}
	v.loading[path] = true
	node.Expanded = true
	profile := *p
	root := v.schemaRoot
	epoch := v.schemaLoadEpoch
	v.loadingEpoch[path] = epoch

	go func() {
		workerStarted := time.Now()
		children, hasMore, total, loadErr := v.loadNodeChildrenData(v.lifecycleContext(), node, &profile, v.schemaFirstPage(&profile))
		diagnostics.Schemaf("expand.worker.done path=%q type=%s ok=%t children=%d err=%q elapsed_ms=%d", path, node.NodeType, loadErr == nil, len(children), errorText(loadErr), time.Since(workerStarted).Milliseconds())
		v.enqueueLoadResult(func() {
			if epoch != v.schemaLoadEpoch || root != v.schemaRoot {
				// A newer tree/request may already own the same path. Only
				// clear the marker if it is still ours.
				v.clearSchemaLoading(path, epoch)
				// A refresh/loadSchema replaced the tree while this request was
				// in flight. Never mutate the new tree's loading/reexpand state.
				return
			}
			if loadErr == nil {
				assignSchemaConnection(children, node.Connection)
				node.HasMore = hasMore
				node.Total = total
				node.Children = withSchemaMoreRow(node, children, hasMore)
				node.Loaded = true
				node.Count = len(children)
				node.Online = true
				node.Desc = schemaDescOnline
				node.Expanded = true
				// 只有"第一页被截断且数出了总数"那一次说一句话（口径 ⑤）：状态栏是这一
				// 批里唯一会重复出现的地方，每翻一页都报会把别的话挤掉。
				if hasMore && total > len(children) {
					v.setStatus(fmt.Sprintf("%s 共 %d 条，已加载 %d 条，点「加载更多…」继续", node.Name, total, len(children)))
				}
				v.registerCompletionEntities(&profile, node, children)
				// A connection expansion is the source of the database/schema
				// options shown in the SQL toolbar. Refresh them in the same UI
				// frame as the tree data so the selector becomes usable immediately.
				v.syncDatabaseOptions()
				if !v.replaceSchemaNodeRows(node, path) {
					v.invalidateSchemaRows()
				}
			} else {
				node.Children = nil
				node.Online = false
				// 失败也要说清是哪一种（§6.21.15 ④）：权限／对象没了／连不上／兜底。
				node.Desc = schemaLoadFailureText(loadErr, profile.Type)
				node.Expanded = false
				// 这一支没加载起来，它下面的展开路径不可能再恢复：一并丢弃，
				// 否则原地刷新的加载指示会一直转（见 schema_refresh.go）。
				v.dropReexpandUnder(path)
				// Loading does not add visible children on failure. The row itself
				// reads the node state and will be repainted by the queued result.
			}
			v.clearSchemaLoading(path, epoch)
			diagnostics.Schemaf("expand.ui.done path=%q type=%s ok=%t children=%d total_ms=%d", path, node.NodeType, loadErr == nil, len(node.Children), time.Since(started).Milliseconds())
			// 原地刷新是逐层恢复的：这一层挂上之后，才轮到「刷新前展开过的」下一层。
			v.resumeSchemaReexpand()
		})
	}()
}

func (v *View) clearSchemaLoading(path string, epoch uint64) {
	if v.loadingEpoch[path] != epoch {
		return
	}
	delete(v.loading, path)
	delete(v.loadingEpoch, path)
}

type schemaSearchUpdate struct {
	node     *SchemaNode
	children []*SchemaNode
	profile  config.ConnectionProfile
}

type schemaSearchTarget struct {
	node    *SchemaNode
	profile config.ConnectionProfile
}

// schemaSearchDebounce 是"最后一个按键之后等这么久而没有新值才发查询"。取 150ms 与
// ssh_terminal 那颗 `resizeDebounce`（ssh_terminal/view.go:38）同一档：仓里已有先例就照抄，
// 不再挑一个数。排版循环在搜索在途时按 100ms 唤醒一次，所以实际发出时刻最晚比窗口多一个 tick。
const schemaSearchDebounce = 150 * time.Millisecond

// schemaSearchNow 交回"这一刻"。窗口判据要能在闸门里搬时间而不必睡墙钟，所以时钟可注入
// （先例：ssh_terminal/view.go:318 的 nowFn）。生产里没有第二个时钟源。
func (v *View) schemaSearchNow() time.Time {
	if v.schemaSearchClock != nil {
		return v.schemaSearchClock()
	}
	return time.Now()
}

// schemaSearchAdvance 定"这一刻要不要发新一轮"，并只管簿记：不起协程、不读树、不碰库。
// 交回 ok=true 时调用方欠一轮搜索（代际已经推进、上一轮的取消闭包已经被调过）。
//
// 三条纪律都在这一格里：
//   - **防抖**：值变了先把窗口挂上并立刻把转圈立起来，窗口没到就一直交回 false。
//     转圈说的是"用户在等这一轮的结果"，不是"协程在跑"，所以窗口期也算在途。
//   - **取代按代际，不按值**：A→B→A 时第一条协程回来时 `schemaSearchLast` 又等于 `"A"` 了，
//     按值判就会把它重新接受下来（还会让它提前撤掉转圈）——这正是本轮取证抓到的那个缺陷。
//   - **清空作废在途那一次**：交回 false，调用方什么都不发。
//
// 只在 UI 线程调（排版里），于是这几格都不需要锁。
func (v *View) schemaSearchAdvance(now time.Time) bool {
	query := strings.TrimSpace(v.schemaSearch.Editor.Text())
	if query == "" {
		if v.schemaSearchLast != "" {
			// 上一轮挂进树里的是"只含命中行"的一份子集：搜索框清空就把它退回未加载
			// （§6.21.17），否则界面上会留着一份标着已加载、其实只有几条的分类。
			v.dropSearchBranches()
		}
		v.schemaSearchBumpGeneration()
		v.schemaSearchLast = ""
		v.schemaSearchPending = false
		v.schemaSearchLoading = false
		return false
	}
	if query != v.schemaSearchLast || v.schemaScopeDirty {
		if v.schemaSearchLast != "" {
			// 换了搜索词（或换了范围档）：上一轮那批结果同样作废——新词、新范围都要
			// 重新下发查询；树里那份"只含命中行"的子集也一并退回未加载。
			v.dropSearchBranches()
		}
		v.schemaScopeDirty = false
		v.schemaSearchLast = query
		v.schemaSearchDue = now.Add(schemaSearchDebounce)
		v.schemaSearchPending = true
		v.schemaSearchLoading = true
	}
	if !v.schemaSearchPending {
		return false
	}
	if now.Before(v.schemaSearchDue) {
		return false
	}
	v.schemaSearchPending = false
	v.schemaSearchBumpGeneration()
	return true
}

// schemaSearchBumpGeneration 作废在途的那一轮搜索：代际 +1 让它已经发出去的结果在回投处
// 不落地，cancel 让它还没发出去的查询一条都不再发。**两个动作必须一起做**——只 cancel
// 不改判据，或只改判据不 cancel，都各留一半（§6.20.12 的两条口径）。
func (v *View) schemaSearchBumpGeneration() {
	v.schemaSearchSeq++
	v.schemaSearchDue = time.Time{}
	if v.schemaSearchCancel != nil {
		// context.CancelFunc 幂等，所以协程尾部那一句「谁创建谁释放」不必与这里抢先后。
		v.schemaSearchCancel()
		v.schemaSearchCancel = nil
	}
}

// maybeStartGlobalSchemaSearch 是对象树筛选框的入口，每帧从排版里调一次。发查询的时机、
// 作废旧的那一轮、旧结果回不回投，分别落在 schemaSearchAdvance、schemaSearchBumpGeneration、
// applySchemaSearchUpdates 三处，各自都有离线闸门（这一族原本一条都没有，见 §6.20.12 取证第 3 条）。
func (v *View) maybeStartGlobalSchemaSearch() {
	if !v.schemaSearchAdvance(v.schemaSearchNow()) {
		return
	}
	root := v.schemaRoot
	if root == nil {
		v.schemaSearchLoading = false
		return
	}
	// 先在 UI 线程把「当前已物化的树」里待加载的分支快照出来，再交给后台取数。
	// 后台协程绝不能再解引用活树上的 Children/Loaded：展开结果会在 UI 线程改写
	// 它们（见 expandNode 尾部的 runOnUI），两条协程并发读写同一批字段能撕裂出
	// 长度与指针不匹配的切片头，遍历时就变成乱读甚至 panic。快照把「读活树」这一
	// 步留在 UI 线程、与写入天然串行；返回的 target 节点之后只被读身份字段
	// （NodeType/Database/Schema/Name 建好即不变），取回的新节点又是本协程私有的，
	// 于是整段递归都只碰私有数据。
	// 范围（§6.21.24）：在 UI 线程把档位与"当前"折成一条谓词，收 targets 与下探都用它。
	scope := v.currentSchemaSearchScope()
	nodes := collectSchemaSearchTargets(root, scope)
	targets := make([]schemaSearchTarget, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		profile := v.profileByName(node.Connection)
		if profile == nil && node.Connection == "" {
			// 兼容旧缓存树中没有 Connection 字段的节点；新树的每个
			// 分支都带有明确归属，不会走这个退路。
			profile = v.selectedProfile()
		}
		if profile == nil {
			continue
		}
		targets = append(targets, schemaSearchTarget{node: node, profile: *profile})
	}
	if len(targets) == 0 {
		v.schemaSearchLoading = false
		return
	}
	// 代际要到这一刻才再推进一次：schemaSearchAdvance 里那次作废的是**上一轮**，
	// 若这里再作废，协程领到的 seq 就比判据慢一格，回投一定不落地。
	v.schemaSearchSeq++
	seq := v.schemaSearchSeq
	ctx, cancel := context.WithCancel(v.lifecycleContext())
	v.schemaSearchCancel = cancel
	// query 只出现在注释里，协程与界面都不再按它对账：按的是 seq。取代判据从值换成代际，
	// 就是为了让"A→B→A"里第一条协程一定落不了地——用同一个值当判据时那一条恰好通过。
	// page 是**服务端名字搜索**那一档（§6.21.17 第二件）：分类文件夹按它下发带名字条件的
	// 查询、只回命中行；连接／库／schema 这些容器不吃它（它们的名单小，照旧整份取回来）。
	// 词取 schemaSearchLast：它就是 schemaSearchAdvance 刚刚认下来的那一个（trim 过）。
	page := schemaSearchPage(v.schemaSearchLast)
	// 一轮之内的跨库连接缓存（§6.21.24 拍板 ⑤）：同库只登录一次，收尾统一关。
	dialCache := newSchemaSearchDialCache()
	ctx = withSchemaSearchDialCache(ctx, dialCache)
	go func(seq uint64, ctx context.Context, cancel context.CancelFunc, root *SchemaNode, targets []schemaSearchTarget, page schemaPage, scope schemaSearchScope) {
		// 谁创建谁释放：WithCancel 挂进 lifecycleContext 的 children 表，只有 cancel 能解绑。
		// 被取代那一路 schemaSearchBumpGeneration 已经调过，这里再调一次是幂等的。
		defer cancel()
		// 这一轮开出去的跨库连接全在这里关：被取代取消也走这条 defer。
		defer dialCache.close()
		truncated := false
		// 取数回调：生产走真拨号那一颗；闸门可以用 schemaSearchLoadOverride 换成计数器，
		// 但**范围谓词与递归两处都在下面这一调用里**，注入也替不掉它们（§6.21.24）。
		load := v.searchRoundLoader(page, &truncated)
		if v.schemaSearchLoadOverride != nil {
			load = v.schemaSearchLoadOverride
		}
		updates := collectSchemaSearchUpdates(ctx, targets, load, scope.allows)
		v.enqueueLoadResult(func() { v.applySchemaSearchUpdates(seq, root, updates, page.NamePattern != "", truncated) })
	}(seq, ctx, cancel, root, targets, page, scope)
}

// schemaSearchLoader 拉一棵分支的直接子节点。生产里就是 loadNodeChildrenData（真拨号），
// 闸门里换成计数器——「这一轮一共发了几条元数据查询」这条断言 otherwise 只能连真库才量得出。
type schemaSearchLoader func(context.Context, *SchemaNode, *config.ConnectionProfile) ([]*SchemaNode, bool)

// collectSchemaSearchUpdates 递归走完 targets，按取消信号早退。
//
// 每棵子树都查一次 ctx.Err()：被取代的那一轮剩下的分支一条查询都不该发出去。只看最外层
// 循环不够——一次分支加载可能递归好几层，取消落在递归里才是"少发查询"，落在循环外只是"少收结果"。
// load 返回 false（拨号失败、方言不支持这一档）时整棵子树让路，与改动前同一条语义。
//
// allow 是**范围谓词**（§6.21.24）：收进来的 targets 先过一道，**下探孩子时再过一道**。
// 后者才是省钱的那一步：连接节点会被放行（它身上没有库名），取回库列表之后只对命中的
// 那个库继续下探，其余库一条查询都不发；只在收集处过滤的话，钱照花、只是结果被丢掉。
func collectSchemaSearchUpdates(ctx context.Context, targets []schemaSearchTarget, load schemaSearchLoader,
	allow func(*SchemaNode) bool) []schemaSearchUpdate {
	updates := make([]schemaSearchUpdate, 0, 64)
	var fetch func(*SchemaNode, *config.ConnectionProfile)
	fetch = func(node *SchemaNode, profile *config.ConnectionProfile) {
		if node == nil || ctx.Err() != nil {
			return
		}
		if !allow(node) {
			return
		}
		if schemaSearchLoadable(node.NodeType) && !node.Loaded {
			children, ok := load(ctx, node, profile)
			if !ok {
				return
			}
			updates = append(updates, schemaSearchUpdate{node: node, children: children, profile: *profile})
			for _, child := range children {
				fetch(child, profile)
			}
			return
		}
		for _, child := range node.Children {
			fetch(child, profile)
		}
	}
	for i := range targets {
		if ctx.Err() != nil {
			return updates
		}
		fetch(targets[i].node, &targets[i].profile)
	}
	return updates
}

// applySchemaSearchUpdates 把一轮搜索的结果写回树。只在 UI 线程执行（经 enqueueLoadResult 投递）。
//
// 代际不对就整段让路，**连转圈都不许它撤**：撤早了界面就显示"搜完了"，而当前那一轮还在跑，
// 读到的是一句假话。root 换了（树被整份替换过）时结果不落树，但转圈照撤——那一份协程
// 确实已经结束，此时再留着 loading 就没人清了。
//
// searching 为真时这一轮是**服务端名字搜索**：挂上树的只是命中行 ⇒ 文件夹要标 SearchFilled
// （清空搜索框时按它整体退回），并且命中总数还要按 schemaSearchHitLimit 再裁一次
// （单条查询的上限挡不住"很多个 schema 各自回 500 条"）。
func (v *View) applySchemaSearchUpdates(seq uint64, root *SchemaNode, updates []schemaSearchUpdate, searching, truncated bool) {
	if v.schemaSearchSeq != seq {
		return
	}
	if v.schemaSearchCancel != nil {
		v.schemaSearchCancel()
		v.schemaSearchCancel = nil
	}
	v.schemaSearchLoading = false
	if v.schemaRoot != root {
		return
	}
	if searching {
		updates, truncated = clipSearchUpdates(updates, schemaSearchHitLimit, truncated)
	}
	for _, update := range updates {
		if update.node == nil {
			continue
		}
		update.node.Children = update.children
		update.node.Loaded = true
		update.node.Expanded = true
		update.node.Count = len(update.children)
		if searching {
			// 分类文件夹装的是**命中子集**；容器（连接／库／schema）装的是它那一层的真名单，
			// 但用户没手动展开过。两者清空搜索时都要退（拍板 ⑥），标记分开记，
			// 因为"退"的理由不同：一个是数据不全，一个是"不是用户摊开的"。
			switch {
			case isSchemaCategoryNode(update.node.NodeType):
				update.node.SearchFilled = true
				// 总数跟着命中子集一起作废：这一层现在装的是"搜出来的几条"，
				// 而 Total 是上一次正常加载数出来的"一共多少条"——两格并排就会说出
				// 「3/5000」这种话（右端那一格读这两格）。
				update.node.Total = 0
			case isSchemaSearchContainerNode(update.node.NodeType):
				update.node.SearchOnly = true
			}
		}
		v.registerCompletionEntities(&update.profile, update.node, update.children)
	}
	if truncated {
		v.setStatus(fmt.Sprintf("搜索命中超过 %d 条，只显示前 %d 条，请缩小范围", schemaSearchHitLimit, schemaSearchHitLimit))
	}
	v.invalidateSchemaRows()
}

// schemaSearchLoadable 报告某个节点类型是否「能靠 loadNodeChildrenData 往下展开一层」。
func schemaSearchLoadable(nodeType string) bool {
	switch nodeType {
	case "connection", "database", "schema", "tables", "views", "functions", "procedures", "triggers", "sequences":
		return true
	}
	return false
}

// collectSchemaSearchTargets 在 UI 线程遍历当前已物化的对象树，收集所有「可加载但
// 尚未加载」的分支节点，外加**数据不全的分类**（已加载但仍 HasMore：只装了第一页）。
// 跑在 UI 线程上意味着它与展开结果的写入天然互斥；命中的节点不再向下走（它本就还没物化
// 出子节点），其子树由后台 fetch 现取现递归。
//
// scope 是搜索范围（§6.21.24）：范围外的分支在这里就被剪掉，省掉整条子树的取数。
func collectSchemaSearchTargets(root *SchemaNode, scope schemaSearchScope) []*SchemaNode {
	var out []*SchemaNode
	var walk func(*SchemaNode)
	walk = func(node *SchemaNode) {
		if node == nil || !scope.allows(node) {
			return
		}
		if schemaSearchLoadable(node.NodeType) && !node.Loaded {
			out = append(out, node)
			return
		}
		if isSchemaCategoryNode(node.NodeType) && node.HasMore {
			// 数据不全（分页只装了第一页）：也要当目标，否则第 201 条起**搜不到**
			// 且不报错（§6.21.24 第五节的缺口）。
			out = append(out, node)
			return
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return out
}

// completionCatalogKey 决定「哪两个作用域共用同一份补全缓存」。参数与 QueryPage 的
// Database/Schema 两格逐字对齐，各方言自取所需（§6.14.1 ④）：PG 的补全面是
// 库 + Schema 两格——两个库里同名的 Schema 列不一样，只按 Schema 建键会让它们
// 互相污染，症状是补出别的库的列名，不报错。其余方言的 schema 恒空，键与以前逐字相同。
func completionCatalogKey(profile *config.ConnectionProfile, database, schema string) string {
	if profile == nil {
		if schema == "" {
			return database
		}
		return database + "\x00" + schema
	}
	if profile.Type == config.ProfilePostgres {
		return profile.Name + "\x00" + normalizeIdentifier(database) + "\x00" + normalizeIdentifier(schema)
	}
	return profile.Name + "\x00" + normalizeIdentifier(database)
}

func (v *View) completionCatalog(profile *config.ConnectionProfile, database, schema string) *completionCatalog {
	key := completionCatalogKey(profile, database, schema)
	catalog := v.completionCatalogs[key]
	if catalog == nil {
		catalog = newCompletionCatalog()
		// 目录按 (资产, 库, Schema) 建，键里已经含了引擎，所以方言在这一步一次定掉；
		// 不在补全状态上定，是因为同一页签可以换资产，换了就换一份目录。
		catalog.dialect = sqlDialectOf(profile)
		v.completionCatalogs[key] = catalog
	}
	// 发出去就算用过：闲置淘汰只认这一格（§6.21.28）。
	catalog.lastUsed = time.Now()
	return catalog
}

// completionKeysInUse 收下「此刻还有页签正指着」的目录键。淘汰必须避开它们：
// 目录里的对象名与列名只有展开树时才会填，丢掉一份还在用的目录 = 那个页签的补全
// 候选凭空消失，而要等用户重新展开一次树才回得来。
func (v *View) completionKeysInUse() map[string]struct{} {
	inUse := make(map[string]struct{}, len(v.pages))
	for _, page := range v.pages {
		if page == nil {
			continue
		}
		inUse[completionCatalogKey(v.profileForPage(page), page.Database, page.Schema)] = struct{}{}
	}
	return inUse
}

// sweepCompletionCatalogs 清掉一批闲置的补全目录，交回清掉的条数（诊断用）。
// 时间由调用方给：闸门因此不用睡墙钟（先例 schemaSearchClock）。
func (v *View) sweepCompletionCatalogs(now time.Time) int {
	evicted := evictIdleCompletionCatalogs(v.completionCatalogs, v.completionKeysInUse(), now, completionCatalogIdleTTL)
	for _, key := range evicted {
		delete(v.completionCatalogs, key)
		diagnostics.Schemaf("completion.evict key=%q", key)
	}
	return len(evicted)
}

func (v *View) currentCompletionCatalog(page *QueryPage) *completionCatalog {
	if page == nil {
		return newCompletionCatalog()
	}
	return v.completionCatalog(v.profileForPage(page), page.Database, page.Schema)
}

func (v *View) registerCompletionEntities(profile *config.ConnectionProfile, node *SchemaNode, children []*SchemaNode) {
	if node == nil || (node.NodeType != "tables" && node.NodeType != "views") {
		return
	}
	names := make([]string, 0, len(children))
	for _, child := range children {
		if child != nil && child.Name != "" {
			names = append(names, child.Name)
		}
	}
	database, schema := node.Payload, ""
	if profile != nil && profile.Type == config.ProfilePostgres {
		database, schema = postgresNodeDatabase(node), postgresNodeSchema(node)
	}
	catalog := v.completionCatalog(profile, database, schema)
	catalog.addEntities(names)
	v.startCompletionColumnLoad(profile, database, schema, catalog)
}

func (v *View) startCompletionColumnLoad(profile *config.ConnectionProfile, database, schema string, catalog *completionCatalog) {
	if profile == nil || catalog == nil || catalog.loading || catalog.loaded || time.Now().Before(catalog.retryAt) {
		return
	}
	catalog.loading = true
	profileCopy := *profile
	go func() {
		columns, err := v.loadCompletionColumns(v.lifecycleContext(), &profileCopy, database, schema)
		v.enqueueLoadResult(func() {
			catalog.loading = false
			if err != nil {
				// A temporary connection or metadata permission failure must not
				// permanently disable object completion for this database.
				catalog.retryAt = time.Now().Add(3 * time.Second)
				return
			}
			catalog.loaded = true
			names := make([]string, 0, len(columns))
			for name := range columns {
				names = append(names, name)
			}
			sort.Strings(names)
			catalog.addEntities(names)
			catalog.addColumns(columns)
		})
	}()
}

// loadCompletionColumns 取一个作用域内全部表的列名，供 SQL 自动补全用。
//
// database/schema 两格与 QueryPage 逐字对齐（§6.14.1 ④）：MSSQL 用 database 做 USE、
// Oracle/MySQL 沿用它们那格「库即 Schema」的历史口径，只有 PG 两格都读——库决定往
// 哪个库拨号，Schema 决定过滤谁。PG 的 Schema 为空时落回 public，那是服务端默认
// search_path（"$user", public）里唯一一定存在的档。
func (v *View) loadCompletionColumns(parent context.Context, profile *config.ConnectionProfile, database, schema string) (map[string][]string, error) {
	started := time.Now()
	if profile == nil {
		diagnostics.Schemaf("completion_metadata.skip reason=missing_profile")
		return nil, fmt.Errorf("missing connection profile")
	}
	connectionProfile := *profile
	if connectionProfile.Type == config.ProfileMSSQL {
		// Keep the login on the user's default database; the metadata query below
		// qualifies the selected catalog explicitly.
		connectionProfile.Database = ""
	}
	db, release, err := v.metadataDBFor(parent, &connectionProfile, database)
	defer release()
	if err != nil {
		diagnostics.Schemaf("completion_metadata.pool_error connection=%q database=%q error=%q elapsed_ms=%d", profile.Name, database, err.Error(), time.Since(started).Milliseconds())
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	columns := make(map[string][]string)
	var rows *sql.Rows
	switch profile.Type {
	case config.ProfileMSSQL:
		// connErr 不能叫 err：case 子句是新作用域，用 := 复用 err 会遮蔽外层那个，
		// 下面 1463 行的判空就永远读到 nil，rows 为 nil 时 defer rows.Close() 直接
		// 空指针解引用（*sql.Rows.Close 要拿 closemu），而且这条跑在补全协程里，
		// 崩的是整个进程。
		conn, connErr := db.Conn(ctx)
		if connErr != nil {
			return nil, connErr
		}
		defer conn.Close()
		if database != "" {
			if _, err := conn.ExecContext(ctx, mssqlUseDatabaseSQL(database)); err != nil {
				return nil, err
			}
		}
		rows, err = conn.QueryContext(ctx, `SELECT s.name + '.' + o.name, c.name
FROM sys.objects o
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
INNER JOIN sys.columns c ON c.object_id = o.object_id
WHERE o.type IN ('U', 'V')
ORDER BY s.name, o.name, c.column_id`)
	case config.ProfileOracle:
		rows, err = db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME FROM ALL_TAB_COLUMNS WHERE OWNER = :1 ORDER BY TABLE_NAME, COLUMN_ID`, database)
	case config.ProfileMySQL:
		rows, err = db.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME, ORDINAL_POSITION`, database)
	case config.ProfilePostgres:
		// db 已经按 database 这一格拨到对的库了（metadataDBFor），这里只挑 Schema。
		rows, err = loadPostgresCompletionColumns(ctx, db, firstNonEmptyString(schema, "public"))
	default:
		return nil, fmt.Errorf("unsupported database type")
	}
	if err != nil {
		diagnostics.Schemaf("completion_metadata.query_error connection=%q database=%q error=%q elapsed_ms=%d", profile.Name, database, err.Error(), time.Since(started).Milliseconds())
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return nil, err
		}
		columns[table] = append(columns[table], column)
	}
	err = rows.Err()
	diagnostics.Schemaf("completion_metadata.done connection=%q database=%q tables=%d elapsed_ms=%d error=%v", profile.Name, database, len(columns), time.Since(started).Milliseconds(), err)
	return columns, err
}

// schemaNodeTypeLoadable 报告某个 NodeType 能不能靠 loadNodeChildrenData 往下展开一层。
// 它**不是** schemaSearchLoadable，两份名单刻意分开：全局搜索不下钻到列／索引，否则
// 每搜一次都要给所有未加载的表发列查询（§6.21.10 障碍 ③）。加类型前先想清楚这一档
// 是「点得开」还是「搜索也要收」。
func schemaNodeTypeLoadable(nodeType string) bool {
	switch nodeType {
	case "connection", "database", "schema", "tables", "views", "functions", "procedures", "triggers", "sequences", "table":
		return true
	}
	return schemaTableChildrenLoadable(nodeType)
}

func (v *View) loadNodeChildrenData(parent context.Context, node *SchemaNode, p *config.ConnectionProfile, page schemaPage) (children []*SchemaNode, hasMore bool, total int, err error) {
	started := time.Now()
	if node == nil || p == nil {
		diagnostics.Schemaf("metadata.skip reason=missing_node_or_profile")
		return nil, false, 0, fmt.Errorf("对象浏览器缺少节点或资产")
	}
	if !schemaNodeTypeLoadable(node.NodeType) {
		return nil, false, 0, fmt.Errorf("%q 不是可展开的节点类型", node.NodeType)
	}

	// Reuse a warm metadata pool for the whole connection branch. Opening a
	// fresh sql.DB for every tree node repeats the database login handshake and
	// is the main reason expansion felt slower than DBX.
	// PG 是唯一会偏离热池的方言：目录每库一份，跨库浏览按节点所属库现拨现关
	// （见 metadataDBFor 与 §6.14.1 ②）。
	db, release, err := v.metadataDBFor(parent, p, node.Database)
	defer release()
	if err != nil {
		diagnostics.Schemaf("metadata.pool_error connection=%q type=%s error=%q elapsed_ms=%d", p.Name, p.Type, err.Error(), time.Since(started).Milliseconds())
		return nil, false, 0, err
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	// 能力表那一格（§6.21.15 ②）：第一次展开这台服务器时探一次版本，之后按资产复用。
	// 探测跑在**这条加载协程**里（不是 UI 线程），失败就落"未知"档——未知档不改变任何行为。
	v.ensureServerInfo(ctx, db, p)

	// 四个分类文件夹（表／视图／函数／过程）统一走**分页入口**：初次展开（offset 0）与
	// 「加载更多」调的是同一颗 loadCategoryPageFor，「分类→装载器」的映射只有一处。
	// 其余节点类型（连接／库／schema／表／列／索引／约束）照旧走下面的方言 switch。
	if isSchemaCategoryNode(node.NodeType) {
		children, hasMore, err = v.loadCategoryPageFor(ctx, db, node, p, page)
		if err != nil {
			diagnostics.Schemaf("metadata.query_error connection=%q node=%q type=%s error=%q elapsed_ms=%d", p.Name, node.Name, node.NodeType, err.Error(), time.Since(started).Milliseconds())
			return nil, false, 0, err
		}
		// 总数只在"第一页确实被截断"那一次数（口径 ②）：默认档／搜索／第二页/未截断
		// 四种情形一条都不发。失败不改变展开（口径 ③）。
		total, _ = v.categoryTotalFor(ctx, db, node, p, page, hasMore)
		assignSchemaConnection(children, node.Connection)
		diagnostics.Schemaf("metadata.query_done connection=%q node=%q type=%s children=%d has_more=%t total=%d elapsed_ms=%d", p.Name, node.Name, node.NodeType, len(children), hasMore, total, time.Since(started).Milliseconds())
		return children, hasMore, total, nil
	}
	switch p.Type {
	case config.ProfileMSSQL:
		switch node.NodeType {
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadMSSQLDatabaseList(ctx, db, &loaded)
			children = loaded.Children
		case "database":
			children, err = loadMSSQLSchemas(ctx, db, node)
		case "schema":
			children = categoryNodes(node, config.ProfileMSSQL)
		case "table":
			children, err = loadMSSQLTableChildren(ctx, db, node)
		case schemaNodeColumns:
			children, err = loadMSSQLTableColumns(ctx, db, node)
		case schemaNodeIndexes:
			children, err = loadMSSQLTableIndexes(ctx, db, node)
		case schemaNodeConstraints:
			children, err = loadMSSQLTableConstraints(ctx, db, node)
		case schemaNodePartitions:
			children, err = loadMSSQLTablePartitions(ctx, db, node)
		default:
			err = fmt.Errorf("SQL Server 不支持展开 %s 节点", node.NodeType)
		}
	case config.ProfileOracle:
		switch node.NodeType {
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadOracleSchemaList(ctx, db, &loaded)
			children = loaded.Children
		case "schema":
			children = categoryNodes(node, config.ProfileOracle)
		case "table":
			children, err = loadOracleTableChildren(ctx, db, node)
		case schemaNodeColumns:
			children, err = loadOracleTableColumns(ctx, db, node)
		case schemaNodeIndexes:
			children, err = loadOracleTableIndexes(ctx, db, node)
		case schemaNodeConstraints:
			children, err = loadOracleTableConstraints(ctx, db, node)
		case schemaNodePartitions:
			children, err = loadOracleTablePartitions(ctx, db, node)
		default:
			err = fmt.Errorf("Oracle 不支持展开 %s 节点", node.NodeType)
		}
	case config.ProfileMySQL:
		switch node.NodeType {
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadMySQLDatabaseList(ctx, db, &loaded)
			children = loaded.Children
		case "database":
			children = categoryNodes(node, config.ProfileMySQL)
		case "table":
			children, err = loadMySQLTableChildren(ctx, db, node)
		case schemaNodeColumns:
			children, err = loadMySQLTableColumns(ctx, db, node)
		case schemaNodeIndexes:
			children, err = loadMySQLTableIndexes(ctx, db, node)
		case schemaNodeConstraints:
			children, err = loadMySQLTableConstraints(ctx, db, node)
		case schemaNodePartitions:
			children, err = loadMySQLTablePartitions(ctx, db, node)
		default:
			err = fmt.Errorf("MySQL 不支持展开 %s 节点", node.NodeType)
		}
	case config.ProfilePostgres:
		// PG 的对象层级：连接 → 数据库 → Schema → 分类 → 对象（§6.14.1 ①，与 MSSQL 同形）。
		// database 以下的每一档都由 metadataDBFor 按节点所属库取连接——PG 没有 USE，
		// 定库只发生在连接时，用错库不会报错，只会读到另一个库的同名对象。
		switch node.NodeType {
		case "connection":
			loaded := *node
			loaded.Children = nil
			err = loadPostgresDatabaseList(ctx, db, &loaded)
			children = loaded.Children
		case "database":
			children, err = loadPostgresSchemaList(ctx, db, node)
		case "schema":
			children = categoryNodes(node, config.ProfilePostgres)
		case "table":
			children, err = loadPostgresTableChildren(ctx, db, node)
		case schemaNodeColumns:
			children, err = loadPostgresTableColumns(ctx, db, node)
		case schemaNodeIndexes:
			children, err = loadPostgresTableIndexes(ctx, db, node)
		case schemaNodeConstraints:
			children, err = loadPostgresTableConstraints(ctx, db, node)
		// 分区是版本敏感项：能力表说这台服务器不到 PG 10 就交回空表（见装载器）。
		case schemaNodePartitions:
			children, err = loadPostgresTablePartitions(ctx, db, node, v.serverMajorFor(p))
		default:
			err = fmt.Errorf("PostgreSQL 不支持展开 %s 节点", node.NodeType)
		}
	default:
		// 走到这里说明连接类型绕过了 config.ProfileType 的白名单。以前这一支
		// 什么都不做，children 和 err 都是零值，界面上显示「在线、0 个子节点」，
		// 谁也不会想到是方言没接上。
		err = fmt.Errorf("对象浏览器不支持的数据库类型 %q", p.Type)
	}
	if err != nil {
		diagnostics.Schemaf("metadata.query_error connection=%q node=%q type=%s error=%q elapsed_ms=%d", p.Name, node.Name, node.NodeType, err.Error(), time.Since(started).Milliseconds())
		return nil, false, 0, err
	}
	diagnostics.Schemaf("metadata.query_done connection=%q node=%q type=%s children=%d elapsed_ms=%d", p.Name, node.Name, node.NodeType, len(children), time.Since(started).Milliseconds())
	return children, false, 0, nil
}

func assignSchemaConnection(children []*SchemaNode, connection string) {
	for _, child := range children {
		if child == nil {
			continue
		}
		child.Connection = connection
		assignSchemaConnection(child.Children, connection)
	}
}

func (v *View) drainLoadResults() {
	for {
		select {
		case fn := <-v.loadResults:
			fn()
		default:
			return
		}
	}
}

func (v *View) runAliasParser() {
	ctx := v.lifecycleContext()
	for {
		select {
		case <-ctx.Done():
			return
		case request := <-v.aliasRequests:
			result := aliasParseResult{
				page:    request.page,
				version: request.version,
				aliases: parseSQLAliases(request.text),
			}
			select {
			case v.aliasResults <- result:
				if v.invalidate != nil {
					v.invalidate()
				}
			case <-ctx.Done():
				return
			}
		}
	}
}

func (v *View) scheduleAliasParse(page *QueryPage, text string) {
	if page == nil {
		return
	}
	page.Completion.aliasVersion++
	request := aliasParseRequest{page: page, version: page.Completion.aliasVersion, text: text}
	// Keep only the newest editor snapshot. Alias extraction is advisory and a
	// stale intermediate document should never hold up the input frame.
	select {
	case <-v.aliasRequests:
	default:
	}
	select {
	case v.aliasRequests <- request:
	default:
	}
}

func (v *View) drainAliasResults() {
	for {
		select {
		case result := <-v.aliasResults:
			if result.page != nil && result.page.Completion.aliasVersion == result.version {
				result.page.Completion.aliases = result.aliases
				result.page.Completion.aliasApplied = result.version
			}
		default:
			return
		}
	}
}

func (v *View) completionWorkPending() bool {
	for _, page := range v.pages {
		if page != nil && page.Completion.aliasApplied != page.Completion.aliasVersion {
			return true
		}
	}
	for _, catalog := range v.completionCatalogs {
		if catalog != nil && catalog.loading {
			return true
		}
	}
	return false
}

// mssqlTablesSource 是「表」这一类的**取数出处**：`FROM` 起、到 `ORDER BY` 之前（含该分类的
// 固定过滤）与它绑的值。分页查询与总数查询共用这一段（§6.28 口径 ①）——分叉的代价是
// "总数 5000、列表 26 条"这种没法解释的话，所以这里只留一份。
func mssqlTablesSource(node *SchemaNode) schemaSource {
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	src := schemaSource{from: fmt.Sprintf(`FROM %s.sys.tables t INNER JOIN %s.sys.schemas s ON s.schema_id = t.schema_id`, quoted, quoted)}
	if node.Schema != "" {
		src.from += ` WHERE s.name = @p1`
		src.args = append(src.args, node.Schema)
		src.hasWhere = true
	}
	return src
}

func loadMSSQLTablesPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	// 名字条件必须接在出处后面、`ORDER BY` **之前**：这一颗（和视图那一颗）原先把
	// ORDER BY 先拼上了，搜索档发出去的是 `… ORDER BY t.name AND LOWER(…)`，真库上是语法错
	// （§6.28 取证 11 附带抓到的一格；闸门层 2 逐对钉顺序）。
	query, args := mssqlTablesSource(node).named(config.ProfileMSSQL, "t.name", page.NamePattern)
	query = `SELECT s.name + '.' + t.name ` + query
	query += ` ORDER BY t.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable, Payload: node.Payload, NodeType: "table", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func categoryNodes(node *SchemaNode, typ config.ProfileType) []*SchemaNode {
	database, schema := node.Database, node.Schema
	if database == "" && node.NodeType == "database" {
		database = node.Payload
	}
	if schema == "" && node.NodeType == "schema" {
		schema = node.Payload
	}
	payload := database
	if payload == "" {
		payload = schema
	}
	folders := []*SchemaNode{
		{Name: "表", Kind: SchemaFolder, Loaded: false, NodeType: "tables", Payload: payload, Database: database, Schema: schema},
		{Name: "视图", Kind: SchemaFolder, Loaded: false, NodeType: "views", Payload: payload, Database: database, Schema: schema},
		{Name: "函数", Kind: SchemaFolder, Loaded: false, NodeType: "functions", Payload: payload, Database: database, Schema: schema},
		{Name: "存储过程", Kind: SchemaFolder, Loaded: false, NodeType: "procedures", Payload: payload, Database: database, Schema: schema},
		{Name: "触发器", Kind: SchemaFolder, Loaded: false, NodeType: "triggers", Payload: payload, Database: database, Schema: schema},
	}
	// MySQL 没有原生序列对象（§6.21.18「明确不做」）：**不画空目录**，缺的那一格本身
	// 就是"这家没有这个对象"的说明。别的三家都画。
	if typ != config.ProfileMySQL {
		folders = append(folders, &SchemaNode{
			Name: "序列", Kind: SchemaFolder, Loaded: false, NodeType: "sequences",
			Payload: payload, Database: database, Schema: schema,
		})
	}
	return folders
}

func loadMSSQLSchemas(ctx context.Context, db *sql.DB, node *SchemaNode) ([]*SchemaNode, error) {
	database := node.Payload
	quoted := "[" + strings.ReplaceAll(database, "]", "]]") + "]"
	query := fmt.Sprintf(`SELECT name FROM %s.sys.schemas ORDER BY name`, quoted)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 16)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if isMSSQLHiddenSchema(name) {
			continue
		}
		children = append(children, &SchemaNode{
			Name: name, Kind: SchemaFolder, Loaded: false, NodeType: "schema",
			Payload: database, Database: database, Schema: name,
		})
	}
	return children, rows.Err()
}

// isMSSQLHiddenSchema 过滤对象树中无业务意义的 schema：guest 与
// INFORMATION_SCHEMA/sys 为系统 schema；db_* 系列 9 个固定数据库角色
// 在每个库中都有同名 schema 但不含任何对象（SSMS/Navicat 同样不展示），
// 不过滤会在树里堆出 9 行噪音节点。
func isMSSQLHiddenSchema(name string) bool {
	switch name {
	case "guest", "INFORMATION_SCHEMA", "sys",
		"db_accessadmin", "db_backupoperator", "db_datareader", "db_datawriter",
		"db_ddladmin", "db_denydatareader", "db_denydatawriter", "db_owner",
		"db_securityadmin":
		return true
	}
	return false
}

// mssqlViewsSource 是「视图」这一类的取数出处（与 `mssqlTablesSource` 同一形状）。
func mssqlViewsSource(node *SchemaNode) schemaSource {
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	src := schemaSource{from: fmt.Sprintf(`FROM %s.sys.views v INNER JOIN %s.sys.schemas s ON s.schema_id = v.schema_id`, quoted, quoted)}
	if node.Schema != "" {
		src.from += ` WHERE s.name = @p1`
		src.args = append(src.args, node.Schema)
		src.hasWhere = true
	}
	return src
}

func loadMSSQLViewsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := mssqlViewsSource(node).named(config.ProfileMSSQL, "v.name", page.NamePattern)
	query = `SELECT s.name + '.' + v.name ` + query
	query += ` ORDER BY v.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView, Payload: node.Payload, NodeType: "view", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func oracleTablesSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM ALL_TABLES WHERE OWNER = :1`, args: []interface{}{node.Payload}, hasWhere: true}
}

func loadOracleTablesPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := oracleTablesSource(node).named(config.ProfileOracle, "TABLE_NAME", page.NamePattern)
	query = `SELECT TABLE_NAME ` + query
	query += ` ORDER BY TABLE_NAME`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable, Payload: node.Payload, NodeType: "table", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func oracleViewsSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM ALL_VIEWS WHERE OWNER = :1`, args: []interface{}{node.Payload}, hasWhere: true}
}

func loadOracleViewsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := oracleViewsSource(node).named(config.ProfileOracle, "VIEW_NAME", page.NamePattern)
	query = `SELECT VIEW_NAME ` + query
	query += ` ORDER BY VIEW_NAME`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView, Payload: node.Payload, NodeType: "view", Database: node.DatabaseOrPayload(), Schema: node.Schema})
	}
	return children, rows.Err()
}

func mssqlFunctionsSource(node *SchemaNode) schemaSource {
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	src := schemaSource{
		from:     fmt.Sprintf(`FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('FN','IF','TF','FS','FT')`, quoted, quoted),
		hasWhere: true,
	}
	if node.Schema != "" {
		src.from += ` AND s.name = @p1`
		src.args = append(src.args, node.Schema)
	}
	return src
}

func loadMSSQLFunctionsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := mssqlFunctionsSource(node).named(config.ProfileMSSQL, "o.name", page.NamePattern)
	query = `SELECT s.name + '.' + o.name ` + query
	query += ` ORDER BY o.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaFunction, Connection: node.Connection, Database: node.DatabaseOrPayload(), Schema: node.Schema, Payload: node.Payload, NodeType: "function"})
	}
	return children, rows.Err()
}

func mssqlProceduresSource(node *SchemaNode) schemaSource {
	quoted := "[" + strings.ReplaceAll(node.Payload, "]", "]]") + "]"
	src := schemaSource{
		from:     fmt.Sprintf(`FROM %s.sys.objects o INNER JOIN %s.sys.schemas s ON s.schema_id = o.schema_id WHERE o.type IN ('P','PC')`, quoted, quoted),
		hasWhere: true,
	}
	if node.Schema != "" {
		src.from += ` AND s.name = @p1`
		src.args = append(src.args, node.Schema)
	}
	return src
}

func loadMSSQLProceduresPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := mssqlProceduresSource(node).named(config.ProfileMSSQL, "o.name", page.NamePattern)
	query = `SELECT s.name + '.' + o.name ` + query
	query += ` ORDER BY o.name`
	clause, pageArgs := pageClause(config.ProfileMSSQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaProcedure, Connection: node.Connection, Database: node.DatabaseOrPayload(), Schema: node.Schema, Payload: node.Payload, NodeType: "procedure"})
	}
	return children, rows.Err()
}

func oracleFunctionsSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_TYPE = 'FUNCTION'`,
		args: []interface{}{node.Payload}, hasWhere: true}
}

func loadOracleFunctionsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := oracleFunctionsSource(node).named(config.ProfileOracle, "OBJECT_NAME", page.NamePattern)
	query = `SELECT OBJECT_NAME ` + query
	query += ` ORDER BY OBJECT_NAME`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaFunction, Connection: node.Connection, Database: node.DatabaseOrPayload(), Schema: node.Schema, Payload: node.Payload, NodeType: "function"})
	}
	return children, rows.Err()
}

func oracleProceduresSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM ALL_OBJECTS WHERE OWNER = :1 AND OBJECT_TYPE = 'PROCEDURE'`,
		args: []interface{}{node.Payload}, hasWhere: true}
}

func loadOracleProceduresPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	children := make([]*SchemaNode, 0, 64)
	query, args := oracleProceduresSource(node).named(config.ProfileOracle, "OBJECT_NAME", page.NamePattern)
	query = `SELECT OBJECT_NAME ` + query
	query += ` ORDER BY OBJECT_NAME`
	clause, pageArgs := pageClause(config.ProfileOracle, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaProcedure, Connection: node.Connection, Database: node.DatabaseOrPayload(), Schema: node.Schema, Payload: node.Payload, NodeType: "procedure"})
	}
	return children, rows.Err()
}

func mysqlObjectDatabase(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	return firstNonEmptyString(node.Database, node.Payload)
}

func mysqlTablesSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE'`, args: []interface{}{mysqlObjectDatabase(node)}, hasWhere: true}
}

func loadMySQLTablesPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	query, args := mysqlTablesSource(node).named(config.ProfileMySQL, "TABLE_NAME", page.NamePattern)
	query = "SELECT TABLE_NAME\n" + query
	query += "\nORDER BY TABLE_NAME"
	clause, pageArgs := pageClause(config.ProfileMySQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 64)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaTable, Database: database, Payload: database, NodeType: "table"})
	}
	return children, rows.Err()
}

func mysqlViewsSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'VIEW'`, args: []interface{}{mysqlObjectDatabase(node)}, hasWhere: true}
}

func loadMySQLViewsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	query, args := mysqlViewsSource(node).named(config.ProfileMySQL, "TABLE_NAME", page.NamePattern)
	query = "SELECT TABLE_NAME\n" + query
	query += "\nORDER BY TABLE_NAME"
	clause, pageArgs := pageClause(config.ProfileMySQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 64)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaView, Database: database, Payload: database, NodeType: "view"})
	}
	return children, rows.Err()
}

func mysqlFunctionsSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM information_schema.ROUTINES
WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = 'FUNCTION'`, args: []interface{}{mysqlObjectDatabase(node)}, hasWhere: true}
}

func loadMySQLFunctionsPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	query, args := mysqlFunctionsSource(node).named(config.ProfileMySQL, "ROUTINE_NAME", page.NamePattern)
	query = "SELECT ROUTINE_NAME\n" + query
	query += "\nORDER BY ROUTINE_NAME"
	clause, pageArgs := pageClause(config.ProfileMySQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 64)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaFunction, Database: database, Payload: database, NodeType: "function"})
	}
	return children, rows.Err()
}

func mysqlProceduresSource(node *SchemaNode) schemaSource {
	return schemaSource{from: `FROM information_schema.ROUTINES
WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = 'PROCEDURE'`, args: []interface{}{mysqlObjectDatabase(node)}, hasWhere: true}
}

func loadMySQLProceduresPage(ctx context.Context, db *sql.DB, node *SchemaNode, page schemaPage) ([]*SchemaNode, error) {
	database := mysqlObjectDatabase(node)
	query, args := mysqlProceduresSource(node).named(config.ProfileMySQL, "ROUTINE_NAME", page.NamePattern)
	query = "SELECT ROUTINE_NAME\n" + query
	query += "\nORDER BY ROUTINE_NAME"
	clause, pageArgs := pageClause(config.ProfileMySQL, page.probe(), len(args)+1)
	query += clause
	args = append(args, pageArgs...)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make([]*SchemaNode, 0, 64)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		children = append(children, &SchemaNode{Name: name, Kind: SchemaProcedure, Database: database, Payload: database, NodeType: "procedure"})
	}
	return children, rows.Err()
}

// currentPage 返回当前页签，**一个页签都没有时返回 nil**：这里曾经会在空列表上
// 就地建一个 Query1.sql，于是「关掉最后一个页签」立刻被自己补回来，界面上看着像
// 关闭按钮坏了。空态是合法状态（主区只剩背景），所以调用方要么自己判空，要么就
// 只在有页签的路径里被调到。
func (v *View) currentPage() *QueryPage {
	if v.activePage < 0 || v.activePage >= len(v.pages) {
		if len(v.pages) == 0 {
			return nil
		}
		v.activePage = 0
	}
	return v.pages[v.activePage]
}

// pageIDSeq 给页签 ID 兜一个单调剂数：只用时间戳的话，同一 tick 里连点两次「+」
// 会造出两个同 ID 的页签，而 switchPage/closePage/pageChips 全都按 ID 找——
// 第一个匹配者赢，于是第二页既关不掉、也切不到，页签胶囊还会互相顶掉。
var pageIDSeq atomic.Uint64

func (v *View) newPage(title, sqlText string) *QueryPage {
	page := &QueryPage{
		ID:         fmt.Sprintf("page_%d_%d", time.Now().UnixNano(), pageIDSeq.Add(1)),
		Title:      title,
		Connection: v.currentProfileName(),
		Database:   v.Schema.Current(),
		Grid:       components.NewDataGrid(nil, nil),
	}
	page.Grid.OnCellCopy = func(string) {
		v.setStatus("已复制字段结果")
		page.Status = v.status
	}
	page.Editor = gvEditor.Editor{
		Alignment:        text.Start,
		LineHeight:       theme.CurrentEditorLineHeight(),
		LineHeightScale:  1,
		WrapLine:         theme.CurrentEditorWordWrap(),
		SoftTab:          false,
		TabWidth:         4,
		LineNumberGutter: unit.Dp(12),
	}
	page.Editor.SetText(sqlText)
	// 新页签插入队首并立即激活：标签再多也始终在第一位可见。
	v.pages = append([]*QueryPage{page}, v.pages...)
	v.activePage = 0

	chip := components.NewChip(page.Title, icons.IconNavQuery)
	chip.Closeable = true
	chip.Selected = true
	chip.OnClick = func() { v.switchPage(page.ID) }
	chip.OnClose = func() { v.askClosePage(page.ID) }
	v.pageChips[page.ID] = chip

	return page
}

// nextQueryTitle 生成不与现有页签冲突的 QueryN.sql 标题。
func nextQueryTitle(pages []*QueryPage) string {
	maxN := 0
	for _, p := range pages {
		var n int
		if _, err := fmt.Sscanf(p.Title, "Query%d.sql", &n); err == nil && n > maxN {
			maxN = n
		}
	}
	return fmt.Sprintf("Query%d.sql", maxN+1)
}

func (v *View) addPage() {
	title := nextQueryTitle(v.pages)
	if v.activeScope.Table != "" {
		// 只继承「选中了哪个对象」——页签按对象命名、并绑好连接与库，但**不替用户生成语句**：
		// 表/视图/函数/存储过程共用一条 SELECT 模板，对后两种必然错（存储过程不是可 FROM 的
		// 关系），而错出来的样子很像对的，用户得先把整行删干净再写。
		title = v.activeScope.Table
	}
	page := v.newPage(title, "")
	scopeApplied := false
	if v.activeScope.Connection != "" {
		page.Connection = v.activeScope.Connection
	}
	if v.activeScope.Database != "" {
		page.Database = v.activeScope.Database
		// 单击 Schema 节点留下的那一格只有 PG 会读（§6.14.1 ③），其余方言这里
		// 本来就是空串。
		page.Schema = v.activeScope.Schema
		scopeApplied = true
	}
	v.syncDatabaseOptions()
	v.syncPageSelection()
	v.syncEnvironmentSelection()
	diagnostics.Schemaf("add_page title=%q conn=%q db=%q scope_applied=%t scope=%+v schema_options=%v selected=%d current=%q",
		page.Title, page.Connection, page.Database, scopeApplied, v.activeScope,
		v.Schema.Options, v.Schema.Selected, v.Schema.Current())
	// 作用域一次性消费：避免残留选中影响后续无选择的「新建」。
	if scopeApplied {
		v.activeScope = activeScope{}
		v.selectedTreePath = ""
	}
	v.pendingEditorFocus = true
}

func (v *View) switchPage(id string) {
	for i, p := range v.pages {
		if p.ID == id {
			v.activePage = i
			v.syncPageSelection()
			v.syncDatabaseOptions()
			v.syncEnvironmentSelection()
			v.pendingEditorFocus = true
			return
		}
	}
}

// OpenBlankQuery 供工作台调用：切到查询模块并新建空白页签。
func (v *View) OpenBlankQuery() {
	v.activeScope = activeScope{}
	v.addPage()
	if v.invalidate != nil {
		v.invalidate()
	}
}

// StatusText 底部状态栏实时状态：执行态 + 绑定数据源 + 页签数。
// 执行态按**当前页签**给（搬家前是全窗口一份），多个页签同时在跑时把数量也报出来——
// 否则「这一页在跑吗」这个问题只有切过去才知道答案。
func (v *View) StatusText() string {
	state := "就绪"
	switch running := v.runningPageCount(); {
	case running > 1:
		state = fmt.Sprintf("执行中…（%d 个页签）", running)
	case running == 1:
		if page := v.currentPage(); page != nil && page.Running {
			state = "执行中…"
		} else {
			// 在跑的不是眼前这一页：切过去才看得见，所以这里先说清楚。
			state = "另一页签执行中…"
		}
	}
	conn := v.currentProfileName()
	ds := "未绑定数据源"
	if conn != "" {
		ds = conn
		if page := v.currentPage(); page != nil && page.Database != "" {
			ds += " · " + page.Database
		}
	}
	return fmt.Sprintf("%s | 数据源: %s | 页签 %d", state, ds, len(v.pages))
}

// OpenWithProfile 供工作台调用：新建页签并绑定指定资产（按真实资产名）。
func (v *View) OpenWithProfile(profileName string) {
	v.syncProfiles()
	found := false
	for _, real := range v.instanceReal {
		if real == profileName {
			found = true
			break
		}
	}
	if !found {
		return
	}
	v.activeScope = activeScope{Connection: profileName}
	v.addPage()
	if v.invalidate != nil {
		v.invalidate()
	}
}

func (v *View) syncEnvironmentSelection() {
	page := v.currentPage()
	if page == nil {
		return
	}
	if page.Connection != "" {
		for i, real := range v.instanceReal {
			if real == page.Connection {
				v.Instance.Selected = i
				break
			}
		}
	}
	if page.Database != "" {
		for i, option := range v.Schema.Options {
			if option == page.Database {
				v.Schema.Selected = i
				break
			}
		}
	}
}

func (v *View) syncPageSelection() {
	for i, p := range v.pages {
		if chip, ok := v.pageChips[p.ID]; ok {
			chip.Selected = i == v.activePage
		}
	}
}

func (v *View) askClosePage(id string) {
	for _, p := range v.pages {
		if p.ID == id && strings.TrimSpace(p.Editor.Text()) != "" {
			v.pendingCloseID = id
			v.confirmClose = true
			return
		}
	}
	// 页签内没有文本时直接关闭，不弹确认。
	delete(v.pageChips, id)
	v.closePage(id)
	v.syncPageSelection()
}

func (v *View) confirmClosePage() {
	if v.pendingCloseID == "" {
		return
	}
	id := v.pendingCloseID
	v.pendingCloseID = ""
	v.confirmClose = false
	delete(v.pageChips, id)
	v.closePage(id)
	v.syncPageSelection()
}

func (v *View) closePage(id string) {
	for i, p := range v.pages {
		if p.ID == id {
			if p.Running {
				// Closing the editor must terminate the database request. The
				// epoch invalidates the eventual callback before the page is
				// removed, so it cannot write into a detached page or clear a
				// later query's cancellation function.
				p.Epoch++
				if p.Cancel != nil {
					p.Cancel()
				}
				p.Cancel = nil
				p.Running = false
			}
			// 页签的独占连接跟着页签走：断开它，服务端就回滚那条会话里没提交的东西
			// （与「不保持」那一档同一条语义）。用户已经把这页关了，这里没法再问
			// "要不要保留"，而留着一条没人认领的会话到空闲档到点才是更坏的选择。
			// 那一次执行还在收尾路上时 dropSession 不硬抢这条连接（见它的 busy 分支）：
			// 它只落一个「该关了」的标记，等 giveBack 自己把连接放掉。
			v.dropPageSession(p)
			v.pages = append(v.pages[:i], v.pages[i+1:]...)
			if v.activePage >= len(v.pages) {
				v.activePage = len(v.pages) - 1
			}
			return
		}
	}
}

// exportProgressFunc 是逐行进度回调：rowsDone 是**已写出的数据行数**（不含表头）。
// nil 表示不报进度（离线闸门直接调这三个写出函数时就是这样）。
//
// 类型搬到 `internal/exportio` 之后这里留别名而不是新名（§6.27 口径 ④）：
// 两个跟踪页的六颗写出函数拿的是同一个形状，而别名让本包那十个调用点一字不动。
type exportProgressFunc = exportio.ProgressFunc

// exportDefaultName 交回保存框里预填的文件名：`query_<unix>[set 后缀].<ext>`。
// 与 exportTargetPath 的区别是**不追加避让编号**——覆盖与否交给保存框自己确认（OFN_OVERWRITEPROMPT），
// 用户选了已有文件就是要覆盖，替他改名反而是另一种意外。
func exportDefaultName(format, suffix string, now time.Time) string {
	return fmt.Sprintf("query_%d%s.%s", now.Unix(), suffix, strings.ToLower(format))
}

func (v *View) exportResult() {
	page := v.currentPage()
	if v.exportRunning {
		// 走到这一句的只可能是「保存框还开着」那一档：写出阶段这一格已经换成「取消导出」（口径 ①）。
		// 但这一格照样能点（保存框是无主窗口的模态框，`local_folder_windows.go:219` hwndOwner:0），
		// 而本仓口径是「点了要说出为什么没动」（§6.20 第 2 项）——静默 return 就是
		// 「点导出没反应」的另一种写法。
		if v.exportPicking.Load() {
			v.setStatus("上一次导出还在等保存框")
			if page != nil {
				page.Status = v.status
			}
		}
		return
	}
	if page == nil {
		return
	}
	if len(page.Grid.Rows) == 0 {
		v.setStatus("没有可导出的结果")
		page.Status = v.status
		return
	}
	format := v.ExportFormat.Current()
	if format == "" {
		format = "CSV"
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	dir := filepath.Join(home, "Downloads")
	_ = os.MkdirAll(dir, 0o700)
	// 导出口径不变：**导出＝屏幕上这一份**（待拍 ③「不让位」）。这里补的只是命名，
	// 让一次执行产出多份结果时说得出落盘的是当前这一份，而不是碰巧的第一份。
	total, ordinal := len(page.ResultSets), page.ActiveResultSet+1
	suffix := exportSetSuffix(total, ordinal)
	defaultName := exportDefaultName(format, suffix, time.Now())
	exportPage := snapshotExportPage(page)
	targetPage := page
	label := exportSetLabel(total, ordinal)
	v.exportRunning = true
	// 写出阶段的取消挂在这一颗 ctx 上（口径 ①）。它派生自 lifecycleContext，所以退出时
	// `v.cancel()` 顺带就把在飞的那一轮掐了——改动前它会一路写完。
	// 释放归创建它的那条协程（下面的 defer cancel）：WithCancel 的子 ctx 挂在父 ctx 的
	// children 表上，只有 cancel() 能解绑，与 schemaSearchCancel、runQuery 同一条纪律。
	ctx, cancel := context.WithCancel(v.lifecycleContext())
	v.exportCancel = cancel
	v.exportWritten.Store(0)
	v.exportTotal.Store(int64(len(exportPage.Grid.Rows)))
	v.exportPicking.Store(v.ChooseSaveFile != nil)
	v.exportTarget = targetPage
	if v.exportPicking.Load() {
		v.setStatus("请选择保存位置…")
	} else {
		v.setStatus("正在导出…")
	}
	page.Status = v.status
	lastDir := v.lastExportDir()
	go func(page, target *QueryPage, format, defaultName, fallbackDir, lastDir, label string) {
		defer cancel()
		// 保存框在协程里弹：它是模态框（另起一个辅助进程跑），在 UI 线程上等它会把整个窗口冻住。
		path := ""
		if v.ChooseSaveFile != nil {
			picked, pickErr := v.ChooseSaveFile(lastDir, defaultName)
			switch {
			case pickErr != nil:
				// 选择器起不来（非 Windows 桩、辅助进程启动失败）⇒ 退回老行为写到 ~/Downloads，
				// 而不是把一次导出变成一句报错。
				path = ""
			case strings.TrimSpace(picked) == "":
				// 用户取消：**什么都不写**（偷偷换地方写等于骗人），由完成回执去说"已取消"。
				v.exportPicking.Store(false)
				select {
				case v.exportResults <- exportCompletion{page: target, cancelled: true}:
					if v.invalidate != nil {
						v.invalidate()
					}
				case <-v.lifecycleContext().Done():
				}
				return
			default:
				path = picked
			}
		}
		v.exportPicking.Store(false)
		if strings.TrimSpace(path) == "" {
			path = exportTargetPath(fallbackDir, format, suffixOfName(defaultName), time.Now())
		} else {
			v.setLastExportDir(filepath.Dir(path))
		}
		progress := func(rowsDone int) { v.exportWritten.Store(int64(rowsDone)) }
		err := v.writeExport(ctx, format, path, page, progress)
		// 分类只看这一颗 ctx 与这一次交回的错（口径 ③）：取消点晚了而文件已经落盘时，
		// 回执仍是"已导出"——不许把屏幕上存在的那一份说成已取消。
		select {
		case v.exportResults <- exportCompletion{
			page:      target,
			path:      path,
			label:     label,
			err:       err,
			cancelled: exportWasInterrupted(ctx, err),
		}:
			if v.invalidate != nil {
				v.invalidate()
			}
		case <-v.lifecycleContext().Done():
		}
	}(exportPage, targetPage, format, defaultName, dir, lastDir, label)
}

// cancelExport 掐掉在飞的那一轮写出（那颗 IconStop 的 OnClick）。
//
// 这里不改状态栏：页脚每帧按原子读数刷那一行（见 Layout 里 exportRunning 那段），
// 在这里 setStatus 下一帧就被覆盖掉，只会闪一下"正在取消…"然后回到百分比。
// 真要说的一句话是完成回执那句"已取消导出"，它来自 drainExportResults。
func (v *View) cancelExport() {
	if v.exportCancel != nil {
		v.exportCancel()
	}
}

// exportWriteFunc 是「真去写文件」那一步的形状：三条写出函数与闸门的注入件共用它。
type exportWriteFunc func(ctx context.Context, format, path string, page *QueryPage, progress exportProgressFunc) error

// writeExport 是分派那一格。注入件只替掉"写文件"这一段，
// 而格式分派这张 switch 由 G3/G4 用真写出函数覆盖（两条闸门配成一对，见 §6.20.20）。
func (v *View) writeExport(ctx context.Context, format, path string, page *QueryPage, progress exportProgressFunc) error {
	if v.exportWriteOverride != nil {
		return v.exportWriteOverride(ctx, format, path, page, progress)
	}
	switch format {
	case "XLS":
		return exportResultXLS(ctx, path, page, progress)
	case "XLSX":
		return exportResultXLSX(ctx, path, page, progress)
	default:
		return exportResultCSV(ctx, path, page, progress)
	}
}

// exportWasInterrupted 把一次写出交回的错分成「被中止」与「真失败」两档（口径 ③）。
//
// 两个条件缺一不可，且必须读**同一颗 ctx**：只看 err 会把磁盘满、路径不合法这些真失败
// 报成"已取消导出"（操作员以为是自己手滑），只看 ctx 会把取消之后仍然发生的真失败藏起来。
func exportWasInterrupted(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() != nil
}

// suffixOfName 从预填文件名里取回 set 后缀（`query_1_set2.csv` → `_set2`），
// 好让「保存框起不来」时的兜底路径与预填名保持一致（同一秒里连导两次仍会各自避让）。
func suffixOfName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	marker := strings.Index(base, "_set")
	if marker < 0 {
		return ""
	}
	return base[marker:]
}

// lastExportDir / setLastExportDir：记住上一次真正落盘的目录，作为下次保存框的初始位置。
// 只活在进程内存里（不落设置文件）：这是"上次选哪儿"的手感，不是一条要同步的偏好。
func (v *View) lastExportDir() string {
	v.exportDirMu.Lock()
	defer v.exportDirMu.Unlock()
	return v.exportDir
}

func (v *View) setLastExportDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	v.exportDirMu.Lock()
	v.exportDir = dir
	v.exportDirMu.Unlock()
}

func (v *View) drainExportResults() {
	for {
		select {
		case result := <-v.exportResults:
			v.exportRunning = false
			v.exportPicking.Store(false)
			// ctx 本身由那条协程 `defer cancel()` 释放，这里清的是 UI 侧那半只引用：
			// 一轮已经结束，留着它就是一只可以随时掐向空气的把手。
			v.exportCancel = nil
			v.exportTarget = nil
			switch {
			case result.cancelled:
				v.setStatus("已取消导出")
			case result.err != nil:
				v.setStatus("导出失败: " + result.err.Error())
			default:
				v.setStatus(exportDoneText(result.label, result.path))
			}
			if result.page != nil {
				result.page.Status = v.status
			}
		default:
			return
		}
	}
}

func snapshotExportPage(page *QueryPage) *QueryPage {
	snapshot := &QueryPage{Grid: components.NewDataGrid(nil, nil)}
	if page == nil || page.Grid == nil {
		return snapshot
	}
	snapshot.Grid.Columns = append([]components.Column(nil), page.Grid.Columns...)
	// 导出只读单元格文本，而换结果是整体替换 Grid.Rows、不原地改写某一格，
	// 所以行结构按值浅拷贝就够：单元格切片共用，不再逐行 append 复制。
	snapshot.Grid.Rows = append([]components.Row(nil), page.Grid.Rows...)
	return snapshot
}

// exportResultXLSX 流式写出：行一条条进 excelize 的 StreamWriter，不再先在内存里
// 攒出整张表。
//
// 旧实现是 `SetCellValue` 逐格写，两条代价都发生在内存里：工作表模型整份驻留，
// 且每个字符串都进**共享字符串表**（`SetCellStr` ⇒ `t="s"`）。StreamWriter 写的是
// 内联字符串（`setInlineStr` ⇒ `t="inlineStr"`），并在缓冲超过 `StreamChunkSize`
// 时把它落到 os.TempDir 下的临时文件（excelize v2.8.1 `stream.go:703-760` 的
// bufferedWriter）⇒ 用磁盘换内存。**单元格内容与类型不变**：两条路都经
// `xlsxC.setCellValue`/`setCellStr` 的同一档截断（32767 rune）且都不把数字样文本
// 强转成数字，差别只在存储形式。
//
// Flush 必须显式调用：worksheet 的收尾标签是它写的，漏掉就是一份读不开的 xlsx。
//
// ctx 的两个检查点：逐行那一道与 §6.20.16 的进度同格（行一条条进 StreamWriter），
// 以及 `Flush` 之前那一道——收尾标签一写下去，剩下的就是 zip＋改名那一段（§6.20.20 的未闭合 ①）。
// 那一段现在也停得住：落盘经过 `exportio.Sink`，zip 的每一笔写都要先看 ctx（§6.20.21）。
func exportResultXLSX(ctx context.Context, path string, page *QueryPage, progress exportProgressFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f := excelize.NewFile()
	// Close 清的是 StreamWriter 越过 StreamChunkSize 之后落在 os.TempDir 的 `excelize-*`
	// 临时件。取消那一路全靠它收尾（G5 把 TMP 挪进可数的目录来数这件事）。
	defer f.Close()
	sheet := "Sheet1"
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	if len(page.Grid.Columns) > 0 {
		header := make([]interface{}, len(page.Grid.Columns))
		for i, c := range page.Grid.Columns {
			header[i] = c.Title
		}
		if err := sw.SetRow("A1", header); err != nil {
			return err
		}
	}
	for r, row := range page.Grid.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(row.Cells) == 0 {
			// 空行不占位：旧实现这一行什么都不写，行号由下一个非空行自己的
			// 引用决定，所以这里跳过也不会让后面的行整体上移。
			continue
		}
		cells := make([]interface{}, len(row.Cells))
		for i, val := range row.Cells {
			cells[i] = val
		}
		cell, err := excelize.CoordinatesToCellName(1, r+2)
		if err != nil {
			return err
		}
		if err := sw.SetRow(cell, cells); err != nil {
			return err
		}
		if progress != nil {
			progress(r + 1)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	// 落盘走那颗共用的临时件＋改名（口径 ②），不再用 `SaveAs(path)`：后者按 0666 **就地**
	// 开目标文件，取消／磁盘满时留在原地的就是半份 xlsx。
	//
	// 可见行为变化一条，如实记账：`SaveAs` 会校验目标名后缀在 supportedContentTypes 里，
	// 而 `File.Write` 走的是 `WriteTo`，那一段校验挂在 `if len(f.Path) != 0` 上——我们只用
	// NewFile、从不设 f.Path ⇒ **整段跳过**。于是用户在保存框里把名字改成不带 `.xlsx`，
	// 改动前是一句 `unsupported workbook file format`，改动后是"选什么名字就写什么名字"，
	// 与 CSV／XLS 同一口径（那两家本来就不看后缀）。这一条由 G3 的 XLSX 子档钉住。
	return exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error { return writeWorkbookTo(f, w) })
}

// writeWorkbookTo 是 XLSX 落盘的那一步：把整本工作簿（zip）写进给定目标。
//
// 它存在的唯一理由是"两边同调"：闸门要在这一步的写入次数上掐取消，就得能在同一个
// writer 上插计数器；如果测试自己抄一遍 `f.Write(...)`，那它测的是自己的接线而不是生产的
// （§6.20.21 取证那条）。生产的闭包把 helper 给的 sink 原样交进来，闸门把 sink 套在计数器
// 里面，走的仍是这颗函数与那颗 sink。
func writeWorkbookTo(f *excelize.File, w io.Writer) error {
	return f.Write(w)
}

func exportResultCSV(ctx context.Context, path string, page *QueryPage, progress exportProgressFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {
		wr := csv.NewWriter(w)
		if len(page.Grid.Columns) > 0 {
			header := make([]string, len(page.Grid.Columns))
			for i, c := range page.Grid.Columns {
				header[i] = c.Title
			}
			if err := wr.Write(header); err != nil {
				return err
			}
		}
		for index, row := range page.Grid.Rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := wr.Write(row.Cells); err != nil {
				return err
			}
			if progress != nil {
				progress(index + 1)
			}
		}
		// 落盘前最后一道：这一格之后就是 Sync/改名，取消再晚一步就只有一句"已导出"了。
		if err := ctx.Err(); err != nil {
			return err
		}
		// Flush 不能 defer：defer 在 return w.Error() 把值取走之后才跑，最后一整块
		// 缓冲（磁盘满、共享盘掉线）的写错误永远进不了返回值，界面照样报「已导出」，
		// 操作员拿到的是缺尾甚至空的文件。
		wr.Flush()
		return wr.Error()
	})
}

// exportResultXLS 写的是 Excel 能直接打开的 HTML 表格（老 .xls 的常见替代做法）。
//
// 单元格与列名必须转义：结果集里的文本是**数据库里的不可信输入**，一个含
// `</td>` 或 `<script>` 的值在不转义时会破表、甚至往文件里注入标签。旧实现
// 直接拼 `"<td>" + cell + "</td>"`，一行 `a</td><td>b` 就能把表格结构拆掉。
//
// 本函数只负责"往哪写"：内容由 writeResultXLSHTML 逐行写进缓冲区。旧实现先把整张
// 表拼进一个 strings.Builder 再 os.WriteFile，导出期的峰值等于文件大小；现在
// 64KB 一块地落盘。
//
// 落盘那颗 exportio.WriteAtomic 用的是 os.CreateTemp，名义权限 0600——与改动前
// `os.OpenFile(..., 0o600)` 同一档（这里刻意不松成 os.Create 的 0666&umask：文件里是数据库内容）。
func exportResultXLS(ctx context.Context, path string, page *QueryPage, progress exportProgressFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {
		buf := bufio.NewWriterSize(w, xlsWriteBufferSize)
		if err := writeResultXLSHTML(ctx, buf, page, progress); err != nil {
			return err
		}
		// 行写完之后的最后一道，与 CSV 那道同形：取消哪怕只晚一步，也要停在 Flush 之前——
		// 一旦 Flush 落笔，改名就把这一份顶到目标位。G9 把取消排在**最后一次**回调上，
		// 循环里那道检查此后再生效的机会是零，只有这一道拦得住。
		if err := ctx.Err(); err != nil {
			return err
		}
		// Flush 不能 defer：defer 在 return 把值取走之后才跑，最后一整块缓冲
		// （磁盘满、共享盘掉线）的写错误永远进不了返回值，界面照样报「已导出」，
		// 操作员拿到的是缺尾甚至空的文件。与 CSV 那条同一条纪律。
		return buf.Flush()
	})
}

// xlsWriteBufferSize 是 .xls 落盘的缓冲块大小：够大（64KB 一写，机械盘也不吃亏）
// 又够小（峰值不随结果集大小走）。
const xlsWriteBufferSize = 64 * 1024

// writeResultXLSHTML 把结果集写成 HTML 表格，逐行写进 w，不在内存里攒整份。
//
// 交付内容与旧实现逐字节相同（同一段头尾、同一套 html.EscapeString），差别只在
// 写出的时机；这一条由 TestExportXLSHTMLStreamsRowsAndEscapes 用字面量钉住。
//
// ctx 的检查排在每行**落笔之前**：取消之后一行都不该再写出去（G3 数的是回调次数停在哪）。
func writeResultXLSHTML(ctx context.Context, w io.Writer, page *QueryPage, progress exportProgressFunc) error {
	if _, err := io.WriteString(w, "<html><head><meta http-equiv=\"Content-Type\" content=\"text/html; charset=utf-8\"></head><body><table border=\"1\">"); err != nil {
		return err
	}
	if len(page.Grid.Columns) > 0 {
		if _, err := io.WriteString(w, "<tr>"); err != nil {
			return err
		}
		for _, c := range page.Grid.Columns {
			if _, err := io.WriteString(w, "<th>"+html.EscapeString(c.Title)+"</th>"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "</tr>"); err != nil {
			return err
		}
	}
	for index, row := range page.Grid.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "<tr>"); err != nil {
			return err
		}
		for _, cell := range row.Cells {
			if _, err := io.WriteString(w, "<td>"+html.EscapeString(cell)+"</td>"); err != nil {
				return err
			}
		}
		if _, err := io.WriteString(w, "</tr>"); err != nil {
			return err
		}
		if progress != nil {
			progress(index + 1)
		}
	}
	_, err := io.WriteString(w, "</table></body></html>")
	return err
}

// exportTargetPath 在 dir 下按 `query_<unix>[后缀].<ext>` 起名，**重名时追加编号**。
// 与 SFTP 下载同一条规矩：不覆盖已有文件。文件名只到秒，同一秒里连续导出两次
// 会撞名，而「再导一次」的语义偏偏就是「拿新数据」，静默盖掉前一份最不该发生。
//
// suffix 由 exportSetSuffix 给出（`_set2`）：一次执行产出多份结果时，两份文件不能
// 都叫同一个名字。为空时文件名与改动前逐字节相同。
func exportTargetPath(dir, format, suffix string, now time.Time) string {
	ext := strings.ToLower(format)
	base := fmt.Sprintf("query_%d%s", now.Unix(), suffix)
	candidate := filepath.Join(dir, base+"."+ext)
	for i := 1; i < 1000; i++ {
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			break
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s_%d.%s", base, i, ext))
	}
	return candidate
}

func (v *View) syncDatabaseOptions() {
	page := v.currentPage()
	connectionName := v.currentProfileName()
	if page != nil && page.Connection != "" {
		connectionName = page.Connection
	}
	opts := make([]string, 0, 8)
	seen := make(map[string]struct{}, 8)
	if v.schemaRoot != nil {
		for _, connection := range v.schemaRoot.Children {
			if connection == nil || connection.NodeType != "connection" {
				continue
			}
			if connectionName != "" && connection.Name != connectionName && connection.Connection != connectionName {
				continue
			}
			for _, child := range connection.Children {
				if child != nil && (child.NodeType == "database" || child.NodeType == "schema") {
					if child.Name == "" {
						continue
					}
					if _, ok := seen[child.Name]; ok {
						continue
					}
					seen[child.Name] = struct{}{}
					opts = append(opts, child.Name)
				}
			}
		}
	}
	// PG 的新页签不能拿下面 opts[0] 当默认目标：补上 database 层之后那一格是
	// 「树里第一个展开出来的库」，而定库只发生在连接时——挑错库不报错，只是之后
	// 查到的全是另一个库的对象。资产里填的那个才是这条连接的默认库（§6.14.1 ③）。
	if page != nil && page.Database == "" {
		if p := v.profileForPage(page); p != nil && p.Type == config.ProfilePostgres &&
			strings.TrimSpace(p.Database) != "" {
			page.Database = strings.TrimSpace(p.Database)
		}
	}
	// Keep a page's saved target visible while its connection branch is still
	// loading. Once metadata arrives, the real list replaces this placeholder.
	if page != nil && page.Database != "" && !containsString(opts, page.Database) {
		opts = append(opts, page.Database)
	}
	if len(opts) == 0 && page != nil {
		// MSSQL/MySQL 可用 profile.Database 兜底；Oracle 的该字段存的是
		// 服务名而非 Schema，注入会让 ALTER SESSION / 对象过滤全部失效。
		if profile := v.profileForPage(page); profile != nil && profile.Database != "" &&
			(profile.Type == config.ProfileMSSQL || profile.Type == config.ProfileMySQL) {
			opts = append(opts, profile.Database)
			page.Database = profile.Database
		}
	}
	// Oracle：把登录用户的同名 Schema 排到首位，作为默认查询目标。
	if page != nil {
		if profile := v.profileForPage(page); profile != nil &&
			profile.Type == config.ProfileOracle && strings.TrimSpace(profile.User) != "" {
			want := strings.ToUpper(strings.TrimSpace(profile.User))
			for i, opt := range opts {
				if strings.ToUpper(opt) == want && i > 0 {
					opts[0], opts[i] = opts[i], opts[0]
					break
				}
			}
		}
	}
	v.Schema.Options = opts
	if page == nil {
		return
	}
	if len(opts) > 0 {
		if page.Database == "" {
			page.Database = opts[0]
		}
	} else {
		page.Database = ""
	}
	if v.Schema.Selected >= len(v.Schema.Options) {
		v.Schema.Selected = 0
	}
	v.syncEnvironmentSelection()
	// 注意：这里绝不能把 page.Database 回写进 activeScope——
	// activeScope 现在承载「用户单击库节点后的待新建作用域」，
	// 本函数每帧执行，回写会立刻冲掉用户刚选中的库
	// （症状：选中后点「新建」绑定的是工具栏旧值）。
	if p := v.profileForPage(page); p != nil && page.Database != "" {
		catalog := v.completionCatalog(p, page.Database, page.Schema)
		v.startCompletionColumnLoad(p, page.Database, page.Schema, catalog)
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (v *View) syncProfiles() {
	profiles := config.ProfilesByTypes(config.DatabaseProfileTypes...)
	reals := make([]string, len(profiles))
	displays := make([]string, len(profiles))
	for i, p := range profiles {
		reals[i] = p.Name
		displays[i] = profileDisplayLabel(p)
	}
	// 指纹含显示串：只比名字会漏掉「同名改引擎类型」这类编辑。
	sig := strings.Join(reals, "|") + "\n" + strings.Join(displays, "|")
	listChanged := sig != v.profileSig
	if listChanged {
		v.profileSig = sig
		cur := v.currentProfileName()
		v.instanceReal = reals
		v.Instance.Options = displays
		// 尽量保持原选择。
		idx := 0
		for i, r := range reals {
			if r == cur {
				idx = i
				break
			}
		}
		v.Instance.Selected = idx
	} else {
		// 名称未变但类型后缀可能变化（资产编辑），刷新显示串。
		v.Instance.Options = displays
	}
	if v.Instance.Selected >= len(v.Instance.Options) {
		v.Instance.Selected = 0
	}
	// 只有资产列表本身变化才重建对象浏览器：它列的是全部资产，与「当前选中哪个」无关。
	// 为某个库新建页签、切换页签同样会改变当前资产，那时重建会把用户的展开状态连同
	// 已打开的连接一起丢掉（症状：展开 A、展开 B，选 B 的库点「新建」，A/B 全部收起）。
	// 工具栏切换资产由 Instance.OnChange 自己刷新，不依赖这里。
	if listChanged {
		v.activeScope.Connection = v.currentProfileName()
		v.loadSchema()
	}
}

// profileDisplayLabel 数据源菜单显示串：真实名 + 引擎类型，
// 让 Oracle / MSSQL 资产在菜单中一目了然。
func profileDisplayLabel(p config.ConnectionProfile) string {
	switch p.Type {
	case config.ProfileOracle:
		return p.Name + " · Oracle"
	case config.ProfileMySQL:
		return p.Name + " · MySQL"
	case config.ProfilePostgres:
		return p.Name + " · PostgreSQL"
	case config.ProfileMSSQL:
		return p.Name + " · MSSQL"
	}
	// 认不出的类型不能再挂 MSSQL 的名：菜单写着 MSSQL、连上却是别的方言，
	// 是这一类缺陷里最难被发现的一种。原样把类型报出来，让它在界面上露馅。
	return p.Name + " · " + string(p.Type)
}

// currentProfileName 返回工具栏当前选中的真实资产名。
func (v *View) currentProfileName() string {
	if v.Instance.Selected >= 0 && v.Instance.Selected < len(v.instanceReal) {
		return v.instanceReal[v.Instance.Selected]
	}
	return ""
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	editorTextSize = theme.CurrentEditorTextSize()
	editorLinePitch = theme.CurrentEditorLineHeight()
	tabOverflowWasOpen := v.tabOverflowOpen
	// 这里**不再**铺页级收起区：SelectBox 已经各自带整窗透传收起区（layoutDismissArea），
	// 而页级那一块没有「按下落在主框内不算点外面」那道豁免（组件自己的有，见
	// select_box.go processDismiss），于是点已展开的下拉时它先把弹层关掉、主框在抬起那一帧
	// 又判成「未开→开」——点一下关不掉。删掉后本包全量闸门仍绿，收起改由组件那条路径负责。
	v.processButtons(gtx)
	if v.snippetOpen {
		v.processSnippetKeys(gtx)
	} else if v.historyOpen {
		v.processHistoryKeys(gtx)
	} else if v.favoritesOpen {
		v.processFavoriteKeys(gtx)
	} else if v.queryParamsOpen {
		v.processQueryParamKeys(gtx)
	} else if v.execProcOpen {
		v.processExecProcKeys(gtx)
	} else if v.schemaRenameOpen {
		v.processSchemaRenameKeys(gtx)
	} else if v.schemaDetailOpen {
		v.processSchemaDetailKeys(gtx)
	} else if !v.confirmClose {
		v.processEditorShortcuts(gtx, v.currentPage())
	}
	v.drainLoadResults()
	v.drainExportResults()
	v.drainHistoryLoads()
	v.drainAliasResults()
	v.syncProfiles()
	// Keep the environment indicator bound to the active tab even when the
	// object browser finishes loading metadata asynchronously.
	v.syncDatabaseOptions()
	modalVisible := v.confirmClose || v.schemaRenameOpen || v.schemaDetailOpen || v.execProcOpen || v.snippetOpen || v.queryParamsOpen || v.historyOpen || v.favoritesOpen
	// 有异步加载任务时持续刷新，以便加载完成后立即显示结果并隐藏 loading。
	// schemaSearchPending 那一格是防抖窗口：窗口里协程一条都没跑，只看这一句就永远醒不到
	// 该发查询的那一刻（排版在上面的 Flex 里，比这一行晚，所以本帧设上的 pending 不会
	// 让本帧排到点——必须自己排下一次唤醒）。
	// 导出进行中的状态栏读数：协程只写原子量，这里（UI 线程）读出来刷那一行。
	// 保存框开着的时候说"请选择保存位置…"，开始写之后逐行进百分比。
	if v.exportRunning && v.exportTarget != nil {
		text := exportio.ProgressText(int(v.exportWritten.Load()), int(v.exportTotal.Load()))
		if v.exportPicking.Load() {
			text = "请选择保存位置…"
		}
		if v.status != text {
			v.setStatus(text)
			v.exportTarget.Status = text
		}
	}
	if v.anyQueryRunning() || v.exportRunning || v.schemaDDLRunning || v.schemaSourceRunning || v.schemaRenameBusy || v.execProcReading || v.execProcBusy || len(v.loading) > 0 || v.schemaSearchLoading || v.schemaSearchPending || v.completionWorkPending() {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(100 * time.Millisecond)})
	}
	// 补全目录的闲置淘汰（§6.21.28）：一分钟扫一次，扫描本身只是走一遍小 map。
	// 刻意不靠"有活才扫"之外的手段排唤醒——程序空闲时不排版也不分配，留着那几份
	// 目录不构成压力；下次有交互时自然会清。
	if now := time.Now(); v.completionSweepAt.IsZero() || !now.Before(v.completionSweepAt) {
		v.sweepCompletionCatalogs(now)
		v.completionSweepAt = now.Add(completionCatalogSweepInterval)
	}
	dims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			if modalVisible {
				// Keep the page visible under the scrim, but prevent its controls
				// from registering focus and pointer handlers while the modal is open.
				gtx = gtx.Disabled()
			}
			return v.layoutBody(gtx, th)
		}),
	)
	if !modalVisible {
		v.processTabOverflowDismiss(gtx, tabOverflowWasOpen)
	}
	// 新建/切换页签后把键盘焦点交给该页编辑器：本帧编辑器已注册焦点过滤器，命令在其
	// 之后入队才不会被判定为「目标不可见」。
	if v.pendingEditorFocus && !modalVisible {
		v.pendingEditorFocus = false
		if page := v.currentPage(); page != nil {
			gtx.Execute(key.FocusCmd{Tag: &page.Editor})
		}
	}
	if v.confirmClose {
		v.closeConfirmModal.Visible = true
		return v.closeConfirmModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutCloseConfirm(gtx, th)
		})
	}
	v.closeConfirmModal.Visible = false
	if v.schemaRenameOpen {
		v.schemaRenameModal.Visible = true
		return v.schemaRenameModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaRenameModal(gtx, th)
		})
	}
	v.schemaRenameModal.Visible = false
	if v.schemaDetailOpen {
		v.schemaDetailModal.Visible = true
		return v.schemaDetailModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaDetailsModal(gtx, th)
		})
	}
	v.schemaDetailModal.Visible = false
	if v.execProcOpen {
		v.execProcModal.Visible = true
		return v.execProcModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutExecProcModal(gtx, th)
		})
	}
	v.execProcModal.Visible = false
	if v.snippetOpen {
		v.snippetModal.Visible = true
		return v.snippetModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutSnippetModal(gtx, th)
		})
	}
	v.snippetModal.Visible = false
	if v.queryParamsOpen {
		v.queryParamsModal.Visible = true
		return v.queryParamsModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutQueryParamModal(gtx, th)
		})
	}
	v.queryParamsModal.Visible = false
	if v.historyOpen {
		v.historyModal.Visible = true
		return v.historyModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutHistoryModal(gtx, th)
		})
	}
	v.historyModal.Visible = false
	if v.favoritesOpen {
		v.favoritesModal.Visible = true
		return v.favoritesModal.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.layoutFavoriteModal(gtx, th)
		})
	}
	v.favoritesModal.Visible = false
	return dims
}

// processTabOverflowDismiss registers the full-page dismiss target after the
// page content has been laid out. It is pass-through, but because it is the
// last pointer target in the frame it receives the press together with the
// foremost control instead of blocking popup menu items or the editor.
func (v *View) processTabOverflowDismiss(gtx gio.Context, wasOpen bool) {
	if !wasOpen && !v.tabOverflowOpen {
		return
	}
	// 浮层自己在那一列里是延迟绘制的，本监听排在它之后，于是成了本帧最前的命中区：
	// 落在条目上的按下也会走到这里。若按下的那一帧就把浮层撤掉，条目的命中区随之
	// 从命中树里消失，松开落空，一次点击永远完不成（症状：点条目只关菜单不切页签）。
	// 所以浮层矩形内的按下要放行，交给条目的 Clickable 在松开那一帧收尾。
	inside := func(p f32.Point) bool {
		w, h := v.tabOverflowPopup.X, v.tabOverflowPopup.Y
		if w <= 0 || h <= 0 {
			return false
		}
		rect := image.Rect(gtx.Constraints.Max.X-w, v.tabOverflowTop, gtx.Constraints.Max.X, v.tabOverflowTop+h)
		x, y := int(p.X), int(p.Y)
		return x >= rect.Min.X && x < rect.Max.X && y >= rect.Min.Y && y < rect.Max.Y
	}
	// The popup itself is deferred by layoutTabOverflow so it is painted above
	// the toolbar. Defer this listener as well, after that popup, making it the
	// last hit target while keeping it pass-through.
	var call op.CallOp
	func() {
		macro := op.Record(gtx.Ops)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		pageClip := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
		event.Op(gtx.Ops, &v.tabOverflowDismissTag)
		pageClip.Pop()
		pass.Pop()
		call = macro.Stop()
	}()
	op.Defer(gtx.Ops, call)
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.tabOverflowDismissTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		if !inside(pe.Position) {
			v.tabOverflowOpen = false
		}
	}
}

func (v *View) processEditorShortcuts(gtx gio.Context, page *QueryPage) {
	if page == nil {
		return
	}
	for {
		e, ok := gtx.Event(key.Filter{Focus: &page.Editor, Name: key.NameF5})
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if ok && ke.State == key.Press {
			v.runQuery()
		}
	}
	// 多结果集直接导航（§6.20 第 13 项）：Alt+← / Alt+→ 在最后一个与第一个之间环绕。
	//
	// 为什么不与 F5 一样挂 Focus: &page.Editor：切换的是**结果**，用户点完表格里的某一格
	// 之后焦点就在网格上，这时按快捷键最自然；限定成「只有 SQL 编辑器持焦时有效」会让
	// 这条键位一大半时间没反应，而且不响的时候没有任何提示。
	//
	// 为什么是 Alt 而不是 Ctrl：gvcode 编辑器用
	// `key.Filter{Name: NameLeftArrow, Optional: ModShortcutAlt|ModShift}` 认领了左右键
	// （third_party/gvcode/editor/event.go:211、213），而 Windows 上 ModShortcut 与
	// ModShortcutAlt 都等于 ModCtrl（io/key/mod.go）⇒ Ctrl+← 与 Ctrl+Shift+← 已被
	// 按词移动／按词选择吃掉。按键匹配是「先取走者赢」（io/input/router.go:285 的
	// gtx.Event 会把命中的事件从队列里删掉），在这里改挂 Ctrl 组合就等于悄悄废掉编辑器
	// 的按词导航。Ctrl+Alt+← 也不用：那是 Windows 显卡驱动的旋转屏幕热键。
	for _, step := range []struct {
		name  key.Name
		delta int
	}{
		{key.NameLeftArrow, -1},
		{key.NameRightArrow, 1},
	} {
		for {
			e, ok := gtx.Event(key.Filter{Name: step.name, Required: key.ModAlt})
			if !ok {
				break
			}
			ke, ok := e.(key.Event)
			if ok && ke.State == key.Press {
				v.stepResultSet(step.delta)
			}
		}
	}
	// Shift 切换输入法可能残留半提交的 IME 组合状态，表现为
	// 「文字卡在界面上且无法删除」。组合态的收尾现在由平台层统一处理
	// （third_party/gioui/app/os_windows.go：组合期不派发按键、会话结束
	// 后回滚组合区），这里不再兜底——旧兜底会把光标强推到文档末尾。
	if theme.CurrentEditorAutoIndent() && !page.Completion.visible {
		for _, name := range []key.Name{key.NameEnter, key.NameReturn} {
			for {
				e, ok := gtx.Event(key.Filter{Focus: &page.Editor, Name: name})
				if !ok {
					break
				}
				ke, ok := e.(key.Event)
				if ok && ke.State == key.Press {
					v.insertAutoIndent(page)
				}
			}
		}
	}
}

func (v *View) insertAutoIndent(page *QueryPage) {
	if page == nil {
		return
	}
	text := page.Editor.Text()
	start, _ := page.Editor.Selection()
	if start < 0 {
		start = 0
	}
	runes := []rune(text)
	if start > len(runes) {
		start = len(runes)
	}
	lineStart := start
	for lineStart > 0 {
		r := runes[lineStart-1]
		if r == '\n' || r == '\r' {
			break
		}
		lineStart--
	}
	indentEnd := lineStart
	for indentEnd < len(runes) {
		r := runes[indentEnd]
		if r != ' ' && r != '\t' {
			break
		}
		indentEnd++
	}
	indent := string(runes[lineStart:indentEnd])
	page.Editor.Insert("\n" + indent)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (v *View) layoutCloseConfirm(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return components.Card(gtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(unit.Dp(24)).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "确认关闭查询页")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(14)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "关闭后当前查询页将删除，确定关闭？")
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					gio.Rigid(gio.Spacer{Height: unit.Dp(16)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.closeCancel.Layout(gtx, th) }),
							gio.Rigid(gio.Spacer{Width: unit.Dp(12)}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.closeOK.Layout(gtx, th) }),
						)
					}),
				)
			})
		})
	})
}

func (v *View) layoutPageTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := make([]gio.FlexChild, 0, len(v.pages))
	for _, p := range v.pages {
		p := p
		chip := v.pageChips[p.ID]
		if chip == nil {
			continue
		}
		// 每帧从页签状态现取：执行开始/结束都不重建 chip，把 Busy 写在建 chip 的那一刻
		// 就成了第二个真值，而它一定会和 page.Running 不同步。
		chip.Busy = p.Running
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }))
		children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout))
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
				children := []gio.FlexChild{
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NewTab.Layout(gtx, th) }),
					gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutTabList(gtx, th) }),
				}
				if len(v.pages) > 0 {
					// 没有页签时收起「显示所有标签」：点了只会开一张空卡片。
					children = append(children,
						gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TabOverflow.Layout(gtx, th) }),
					)
				}
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
			})
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutTabOverflow(gtx, th) }),
	)
}

func (v *View) layoutTabList(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	max := gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	dims := v.layoutPageTabs(gtx, th)
	call := macro.Stop()
	if max <= 0 {
		return dims
	}
	defer clip.Rect{Max: image.Pt(max, dims.Size.Y)}.Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return gio.Dimensions{Size: image.Pt(max, dims.Size.Y), Baseline: dims.Baseline}
}

func (v *View) layoutTabOverflow(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if !v.tabOverflowOpen || len(v.pages) == 0 {
		v.tabOverflowPopup = image.Point{}
		v.tabOverflowTop = 0
		return gio.Dimensions{}
	}
	if len(v.tabOverflowClicks) < len(v.pages) {
		v.tabOverflowClicks = append(v.tabOverflowClicks, make([]widget.Clickable, len(v.pages)-len(v.tabOverflowClicks))...)
	}
	if len(v.tabOverflowCloseClicks) < len(v.pages) {
		v.tabOverflowCloseClicks = append(v.tabOverflowCloseClicks, make([]widget.Clickable, len(v.pages)-len(v.tabOverflowCloseClicks))...)
	}
	width := gtx.Dp(230)
	if width > gtx.Constraints.Max.X {
		width = gtx.Constraints.Max.X
	}
	popup := gtx
	popup.Constraints.Min.X = width
	popup.Constraints.Max.X = width
	top := gtx.Dp(theme.TabBarHeight)
	macro := op.Record(gtx.Ops)
	card := components.Card(popup, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		children := make([]gio.FlexChild, 0, len(v.pages))
		for i, page := range v.pages {
			idx := i
			page := page
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// 行的命中区是「×」的父区，同一次按下会同时送给父子两个 handler
				// （Gio 的 hitTest 沿命中树向上收，不像兄弟命中区那样互相屏蔽），
				// 所以必须先判「×」：点了关闭就不能顺带把页签切过去。components.Chip
				// 的 closeClick 走的是同一条互斥。
				if v.tabOverflowCloseClicks[idx].Clicked(gtx) {
					v.closeTabOverflowRow(page.ID)
				} else if v.tabOverflowClicks[idx].Clicked(gtx) {
					v.switchPage(page.ID)
					v.tabOverflowOpen = false
				}
				return v.tabOverflowClicks[idx].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					// Clickable.Layout 先排空本帧事件再调绘制回调，所以这里读到的
					// 就是本帧的悬停电平。
					hovered := v.tabOverflowClicks[idx].Hovered()
					selected := idx == v.activePage
					bg, ink := components.OptionVisual(selected, hovered)
					dims := components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(6), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
									// 必须回报拿到的整宽：gio.Flex 按子项回报的尺寸累加摆放，
									// 标题的自然宽度会把右侧的「×」拽回到文字后面。
									gtx.Constraints.Min.X = gtx.Constraints.Max.X
									return components.IconText(gtx, th, icons.IconNavQuery, unit.Dp(13), theme.ColorOnSurfaceVariant, page.Title, unit.Sp(11), ink, unit.Dp(6))
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									if !page.Running {
										return gio.Dimensions{}
									}
									return components.BusyDot(gtx, theme.ColorPrimary)
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									return v.layoutTabOverflowClose(gtx, idx)
								}),
							)
						})
					})
					if selected {
						// 当前页签再补一条与 DataGrid / SelectBox 同 token 的左侧品牌条：
						// 底色之外给一个形状信号，色觉障碍或外接屏偏色时也认得出。
						components.OptionBar(gtx, dims.Size.Y)
					}
					return dims
				})
			}))
		}
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
	})
	v.tabOverflowPopup = image.Pt(width, card.Size.Y)
	v.tabOverflowTop = top
	call := macro.Stop()
	// The toolbar is followed by the SQL action row in the parent Flex. Defer
	// the popup so it is composited above that row, matching the SelectBox
	// overlay behavior and keeping the menu fully visible.
	var deferred op.CallOp
	func() {
		m := op.Record(gtx.Ops)
		trans := op.Offset(image.Pt(gtx.Constraints.Max.X-width, top)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
		deferred = m.Stop()
	}()
	op.Defer(gtx.Ops, deferred)
	return gio.Dimensions{}
}

// closeTabOverflowRow 是浮层行末「×」的动作，与页签上的「×」共用 askClosePage。
func (v *View) closeTabOverflowRow(id string) {
	v.askClosePage(id)
	// 关掉一个就留着浮层，便于连续清理；但弹出确认框时必须撤掉——浮层是延迟绘制
	// 的真命中区，压在弹窗上就会跟「确认关闭」抢按下。列表清空后同样要撤，
	// 否则 flag 悬在 true，下次新建页签时它会自己冒出来。
	if v.confirmClose || len(v.pages) == 0 {
		v.tabOverflowOpen = false
	}
}

// layoutTabOverflowClose 画浮层每行右侧的「×」。命中区登记在整行 Clickable 之内、
// 时间上更晚；它与整行的互斥判定在 layoutTabOverflow 的行里做，这里只画不判。
func (v *View) layoutTabOverflowClose(gtx gio.Context, idx int) gio.Dimensions {
	click := &v.tabOverflowCloseClicks[idx]
	return click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		size := gtx.Dp(18)
		gtx.Constraints.Min = image.Pt(size, size)
		gtx.Constraints.Max = gtx.Constraints.Min
		ink := theme.ColorOnSurfaceVariant
		draw := func(gtx gio.Context) gio.Dimensions {
			return gio.Center.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return icons.Draw(gtx, icons.IconX, ink, unit.Dp(11))
			})
		}
		// 悬停电平只能在绘制回调里读：Clickable.Layout 先排空本帧事件才调它。
		if !click.Hovered() {
			return draw(gtx)
		}
		pointer.CursorPointer.Add(gtx.Ops)
		ink = theme.ColorPrimary
		return components.RoundedBackground(gtx, theme.ColorPrimaryHighlight, gtx.Dp(4), draw)
	})
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	children := []gio.FlexChild{
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			// The schema tree is the first child of the body flex, so its local
			// origin is also the body origin. Keep the measured width for the
			// top-level context menu clamp.
			v.schemaTreeOriginX = 0
			dims := v.layoutSchemaTree(gtx, th)
			v.schemaTreeWidth = dims.Size.X
			return dims
		}),
	}
	if !v.schemaCollapsed {
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaSplitterSpacer(gtx)
		}))
	}
	children = append(children, gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
		// 每一行各自判空，判定时机必须落在自己排版的那一刻：页签的「×」就长在
		// layoutToolbar 里，关掉最后一个页签发生在本帧的中途，后面几行若在排版前
		// 就统一决定分支，会拿着已经不存在的页签去排版（currentPage() 返回 nil → 崩）。
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if len(v.pages) == 0 {
					return gio.Dimensions{}
				}
				return v.layoutSQLToolbar(gtx, th)
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				if len(v.pages) == 0 {
					return v.layoutEmptyEditorArea(gtx, th)
				}
				return v.layoutEditorAndResult(gtx, th)
			}),
		)
	}))
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal}.Layout(gtx, children...)
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			if v.schemaCollapsed {
				return gio.Dimensions{Size: gtx.Constraints.Max}
			}
			return v.layoutSchemaSplitterOverlay(gtx)
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			if v.schemaCollapsed || !v.schemaMenuOpen {
				return gio.Dimensions{}
			}
			// The menu is deliberately outside the scrolling tree. Its position
			// is resolved only after the tree/list child has finished layout, so
			// List.Position contains the final scroll state for this frame.
			v.updateSchemaMenuPosition(gtx)
			return v.layoutSchemaMenu(gtx, th)
		}),
	)
}

func (v *View) layoutSchemaSplitterSpacer(gtx gio.Context) gio.Dimensions {
	width := gtx.Dp(8)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	return gio.Dimensions{Size: image.Pt(width, gtx.Constraints.Max.Y)}
}

func (v *View) layoutSchemaSplitterOverlay(gtx gio.Context) gio.Dimensions {
	width := gtx.Constraints.Max.X
	height := gtx.Constraints.Max.Y
	metric := gtx.Metric
	boundary := gtx.Dp(unit.Dp(v.schemaWidth)) + gtx.Dp(4)
	hitHalf := gtx.Dp(4)
	if hitHalf < 1 {
		hitHalf = 1
	}
	if boundary < hitHalf {
		boundary = hitHalf
	}
	if boundary+hitHalf > width {
		boundary = width - hitHalf
	}

	// The event target lives in the body coordinate system, which does not
	// move when schemaWidth changes. This prevents the local pointer position
	// from jumping as the splitter is dragged.
	defer clip.Rect{Min: image.Pt(boundary-hitHalf, 0), Max: image.Pt(boundary+hitHalf, height)}.Push(gtx.Ops).Pop()
	v.schemaSplitterDrag.Add(gtx.Ops)
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.schemaSplitterDrag, Kinds: pointer.Enter | pointer.Move | pointer.Leave})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok {
			v.schemaSplitterHover = pe.Kind != pointer.Leave
		}
	}
	for {
		e, ok := v.schemaSplitterDrag.Update(metric, gtx.Source, gesture.Horizontal)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			v.schemaSplitterActive = true
			v.schemaSplitterStartX = e.Position.X
			v.schemaSplitterStartW = v.schemaWidth
		case pointer.Drag:
			if v.schemaSplitterActive {
				v.schemaWidth = v.schemaSplitterStartW + (e.Position.X-v.schemaSplitterStartX)/metric.PxPerDp
				if v.schemaWidth < 160 {
					v.schemaWidth = 160
				}
				if v.schemaWidth > 480 {
					v.schemaWidth = 480
				}
			}
		case pointer.Release, pointer.Cancel:
			v.schemaSplitterActive = false
		}
	}

	if v.schemaSplitterActive {
		pointer.CursorColResize.Add(gtx.Ops)
	} else if v.schemaSplitterHover {
		defer clip.Rect{Min: image.Pt(boundary-hitHalf, 0), Max: image.Pt(boundary+hitHalf, height)}.Push(gtx.Ops).Pop()
		pointer.CursorColResize.Add(gtx.Ops)
	}
	line := theme.ColorOutlineVariant
	if v.schemaSplitterActive {
		line = theme.ColorPrimary
	}
	lineHeight := gtx.Dp(28)
	if lineHeight > height {
		lineHeight = height
	}
	if lineHeight > 0 {
		x := boundary - gtx.Dp(1)
		y := (height - lineHeight) / 2
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(gtx.Dp(2), lineHeight)}.Push(gtx.Ops).Pop()
		paint.Fill(gtx.Ops, line)
	}
	return gio.Dimensions{Size: image.Pt(width, height)}
}

func (v *View) drawAnimatedRefresh(gtx gio.Context, col color.NRGBA) gio.Dimensions {
	size := gtx.Dp(13)
	// 仅在手动刷新或异步加载时旋转；平时保持静态。
	angle := float32(0)
	if v.refreshing || len(v.loading) > 0 {
		angle = float32(gtx.Now.UnixMilli()%2000) / 2000 * 2 * math.Pi
	}
	center := f32.Pt(float32(size)/2, float32(size)/2)
	defer op.Affine(f32.Affine2D{}.Rotate(center, angle)).Push(gtx.Ops).Pop()
	return icons.Draw(gtx, icons.IconRefresh, col, unit.Dp(13))
}

func (v *View) layoutSchemaTree(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		if v.schemaCollapsed {
			width := gtx.Dp(26)
			height := gtx.Constraints.Max.Y
			gtx.Constraints.Min.X = width
			gtx.Constraints.Max.X = width
			gtx.Constraints.Min.Y = 0
			gtx.Constraints.Max.Y = height
			// Keep the panel's full height while the only visible control stays
			// at the top and retains its normal compact hit target.
			v.schemaCollapse.Layout(gtx, th)
			return gio.Dimensions{Size: image.Pt(width, height)}
		}
		width := v.schemaWidth
		if width < 160 {
			width = 160
		}
		if width > 480 {
			width = 480
		}
		gtx.Constraints.Min.X = gtx.Dp(unit.Dp(width))
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		// 范围选择器与输入框同处一行（§6.21.24）：两个宽度都从面板宽里分，
		// 剩下那一截给输入框（下限 80dp，再窄就只是"看不全"而不是"排不开"）。
		compact := unit.Dp(width) < theme.ScopeSelectorMinPanel
		scopeWidth := theme.ScopeSelectorWidth
		if compact {
			scopeWidth = theme.ScopeSelectorWidthCompact
		}
		searchWidth := width - 20 - float32(scopeWidth) - float32(theme.Pad8)
		if searchWidth < 80 {
			searchWidth = 80
		}
		v.schemaSearch.Width = unit.Dp(searchWidth)
		listOriginY := 0
		main := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				dims := components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return components.IconText(gtx, th,
								icons.IconDatabase, unit.Dp(14), theme.ColorPrimary,
								"数据库对象", theme.FontSmall, theme.ColorOnSurfaceVariant,
								unit.Dp(6),
							)
						}),
						// 占位必须回报它拿到的宽度：Flex 按子项「回报的尺寸」累加摆放位置，
						// 返回空 Dimensions 的占位会把分配到的空间吞掉，右侧按钮于是贴回标题后面。
						gio.Flexed(1, gio.Spacer{}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaRefresh.Layout(gtx, th) }),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.schemaCollapse.Layout(gtx, th) }),
							)
						}),
					)
				})
				listOriginY += dims.Size.Y
				return dims
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// 筛选框一行：p-2 border-b，输入框本身是 bg-darkops-card 圆角小盒。
				// 范围选择器放在输入框左边（§6.21.24）：两者同一行，行高不变 ⇒
				// listOriginY 与右击菜单的纵向定位一个字都不用动。
				dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Inset{Left: theme.Pad8, Right: theme.Pad8, Top: theme.Pad8, Bottom: theme.Pad8}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return v.layoutSchemaScopeSelector(gtx, th, compact)
							}),
							gio.Rigid(gio.Spacer{Width: theme.Pad8}.Layout),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								return v.schemaSearch.Layout(gtx, th)
							}),
						)
					})
				})
				components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, dims.Size.Y-1, dims.Size.X, dims.Size.Y))
				listOriginY += dims.Size.Y
				return dims
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				v.maybeStartGlobalSchemaSearch()
				v.ensureSchemaRows()
				v.schemaListOriginY = listOriginY
				v.schemaListViewportW = gtx.Constraints.Max.X
				v.schemaListViewportH = gtx.Constraints.Max.Y
				if len(v.schemaRows) == 0 {
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.schemaNode(gtx, th, "", icons.IconFolder, "暂无连接或对象", false, false, 0, "", "", false)
						}),
					)
				}
				viewportW := gtx.Constraints.Max.X
				if viewportW <= 0 {
					viewportW = 1
				}
				maxWidth := gtx.Dp(unit.Dp(v.schemaRowsMaxWidthDP))
				if maxWidth < viewportW {
					maxWidth = viewportW
				}
				v.schemaMaxWidth = maxWidth

				vList := material.List(th.Theme, &v.schemaList)
				vList.AnchorStrategy = material.Overlay
				vList.Track.Color = theme.ColorSurfaceContainerHigh
				vList.Indicator.Color = theme.ColorPrimary
				vList.Indicator.HoverColor = theme.ColorOnPrimaryContainer

				hScroll := material.Scrollbar(th.Theme, &v.schemaHScroll)
				hScroll.Track.Color = theme.ColorSurfaceContainerHigh
				hScroll.Indicator.Color = theme.ColorPrimary
				hScroll.Indicator.HoverColor = theme.ColorOnPrimaryContainer

				if maxWidth <= viewportW {
					v.schemaHOffset = 0
				}
				start := float32(0)
				end := float32(1)
				if maxWidth > viewportW {
					start = v.schemaHOffset / float32(maxWidth)
					end = (v.schemaHOffset + float32(viewportW)) / float32(maxWidth)
					if end > 1 {
						end = 1
					}
				}

				// Snapshot the selection before List starts invoking row callbacks.
				// Pointer events are consumed while the list is traversed; using the
				// mutable field directly would paint rows before and after the event
				// with different selections in one frame.
				v.schemaPaintSelectedPath = v.selectedTreePath
				// Pointer events may change the visible-row slice while List is
				// invoking callbacks. Keep this frame's traversal immutable; the
				// patched slice is consumed by the next frame.
				rows := v.schemaRows
				layoutStarted := time.Now()
				listDims := gio.Flex{Axis: gio.Vertical}.Layout(gtx,
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						gtx.Constraints.Min.X = viewportW
						gtx.Constraints.Max.X = viewportW
						listDims := vList.Layout(gtx, len(rows), func(gtx gio.Context, index int) gio.Dimensions {
							row := rows[index]
							return v.layoutSchemaNode(gtx, th, row.node, row.depth, row.path)
						})
						v.schemaListViewportH = listDims.Size.Y
						return listDims
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						return hScroll.Layout(gtx, gio.Horizontal, start, end)
					}),
				)
				dims := listDims
				layoutElapsed := time.Since(layoutStarted)
				schemaDiag := fmt.Sprintf("rows=%d first=%d offset=%d count=%d", len(rows), v.schemaList.Position.First, v.schemaList.Position.Offset, v.schemaList.Position.Count)
				if layoutElapsed >= 5*time.Millisecond || schemaDiag != v.schemaLayoutDiagSig {
					v.schemaLayoutDiagSig = schemaDiag
					diagnostics.Schemaf("tree.layout %s layout_us=%d", schemaDiag, layoutElapsed.Microseconds())
				}
				if d := v.schemaHScroll.ScrollDistance(); d != 0 {
					v.schemaHOffset += d * float32(maxWidth)
					maxOffset := float32(maxWidth - viewportW)
					if maxOffset < 0 {
						maxOffset = 0
					}
					if v.schemaHOffset < 0 {
						v.schemaHOffset = 0
					}
					if v.schemaHOffset > maxOffset {
						v.schemaHOffset = maxOffset
					}
				}
				return dims

			}),
		)
		components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(main.Size.X-1, 0, main.Size.X, main.Size.Y))
		return main
	})
}

func (v *View) treeMaxWidth() int {
	maxWidth, _ := v.treeMaxWidthInfo()
	return maxWidth
}

func (v *View) treeMaxWidthInfo() (int, string) {
	maxWidth := 0
	maxPath := ""
	for _, row := range v.schemaRows {
		w := schemaRowWidth(row)
		if w > maxWidth {
			maxWidth = w
			maxPath = row.path
		}
	}
	return maxWidth, maxPath
}

func schemaRowWidth(row schemaRow) int {
	if row.node == nil {
		return 0
	}
	return row.depth*12 + len([]rune(schemaNodeDisplayName(row.node)))*7 + 30
}

func (v *View) flattenSchema(root *SchemaNode) []schemaRow {
	return filterSchemaRows(root, v.schemaSearch.Editor.Text())
}

// invalidateSchemaRows keeps the previous slice available for the frame that
// is currently processing an input event, but forces the next frame to rebuild
// the visible rows. Rebuilding on every frame is expensive for databases with
// thousands of tables/views and made collapse feel slower than the query.
func (v *View) invalidateSchemaRows() {
	v.schemaRowsCacheValid = false
	v.schemaRowsCacheRoot = nil
	v.schemaRowsMaxWidthDP = 0
	v.schemaRowsMaxWidthPath = ""
}

// ensureSchemaRows rebuilds the flattened tree only when the tree root,
// search text or an explicit structural invalidation changed.
func (v *View) ensureSchemaRows() {
	query := v.schemaSearch.Editor.Text()
	if v.schemaRowsCacheValid && v.schemaRowsCacheRoot == v.schemaRoot && v.schemaRowsCacheQuery == query {
		return
	}
	started := time.Now()
	v.schemaRows = v.flattenSchema(v.schemaRoot)
	v.schemaRowsCacheRoot = v.schemaRoot
	v.schemaRowsCacheQuery = query
	v.schemaRowsCacheValid = true
	v.schemaRowsMaxWidthDP, v.schemaRowsMaxWidthPath = v.treeMaxWidthInfo()
	diagnostics.Schemaf("rows.rebuild query=%t rows=%d elapsed_ms=%d", strings.TrimSpace(query) != "", len(v.schemaRows), time.Since(started).Milliseconds())
}

// replaceSchemaNodeRows updates only the visible descendants of one folder.
// Search results intentionally keep their recursive matching semantics and
// therefore fall back to the normal invalidation path.
func (v *View) replaceSchemaNodeRows(node *SchemaNode, path string) bool {
	if node == nil || !v.schemaRowsCacheValid || v.schemaRowsCacheRoot != v.schemaRoot ||
		strings.TrimSpace(v.schemaRowsCacheQuery) != "" {
		return false
	}
	index := -1
	for i, row := range v.schemaRows {
		if row.path == path {
			index = i
			break
		}
	}
	if index < 0 {
		return false
	}

	start := index + 1
	end := start
	prefix := path + "/"
	for end < len(v.schemaRows) && strings.HasPrefix(v.schemaRows[end].path, prefix) {
		end++
	}
	branch := []schemaRow(nil)
	if node.Expanded {
		branch = flattenSchemaChildren(node, v.schemaRows[index].depth+1, path)
	}
	removed := end - start
	added := len(branch)
	if removed == 0 && added == 0 {
		return true
	}
	removedMax := false
	if removed > 0 && v.schemaRowsMaxWidthPath != "" {
		for i := start; i < end; i++ {
			if v.schemaRows[i].path == v.schemaRowsMaxWidthPath {
				removedMax = true
				break
			}
		}
	}

	rows := make([]schemaRow, 0, len(v.schemaRows)-removed+added)
	rows = append(rows, v.schemaRows[:start]...)
	rows = append(rows, branch...)
	rows = append(rows, v.schemaRows[end:]...)
	v.schemaRows = rows
	v.adjustSchemaListPosition(start, removed, added)

	if removedMax {
		v.schemaRowsMaxWidthDP, v.schemaRowsMaxWidthPath = v.treeMaxWidthInfo()
	}
	if added > 0 {
		for _, row := range branch {
			if width := schemaRowWidth(row); width > v.schemaRowsMaxWidthDP {
				v.schemaRowsMaxWidthDP = width
				v.schemaRowsMaxWidthPath = row.path
			}
		}
	}
	v.schemaRowsCacheRoot = v.schemaRoot
	v.schemaRowsCacheQuery = v.schemaSearch.Editor.Text()
	v.schemaRowsCacheValid = true
	diagnostics.Schemaf("rows.patch path=%q removed=%d added=%d rows=%d", path, removed, added, len(v.schemaRows))
	return true
}

// adjustSchemaListPosition keeps the first visible row stable when a branch
// is inserted or removed above it. layout.List recalculates Count and offsets
// on the next layout, but it must not retain an index into deleted rows.
func (v *View) adjustSchemaListPosition(start, removed, added int) {
	position := &v.schemaList.Position
	oldFirst := position.First
	if removed > 0 {
		end := start + removed
		switch {
		case oldFirst >= end:
			position.First = oldFirst - removed + added
		case oldFirst >= start:
			// The old first row was inside the replaced branch. Keep the
			// viewport at the first newly inserted row, or its following row
			// when the branch is collapsed.
			position.First = start
			position.Offset = 0
		}
	} else if added > 0 && oldFirst >= start {
		position.First = oldFirst + added
	}
	if position.First < 0 {
		position.First = 0
	}
	if position.First > len(v.schemaRows) {
		position.First = len(v.schemaRows)
		position.Offset = 0
	}
}

func (v *View) schemaChildren(gtx gio.Context, th *theme.Theme, node *SchemaNode, depth int, path string) []gio.FlexChild {
	var children []gio.FlexChild
	for _, child := range node.Children {
		child := child
		childPath := path + "/" + schemaPathSegment(child)
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutSchemaNode(gtx, th, child, depth, childPath)
		}))
		if schemaNodeHasChildren(child) && child.Expanded {
			children = append(children, v.schemaChildren(gtx, th, child, depth+1, childPath)...)
		}
	}
	return children
}

// schemaNodeHasChildren 报告这类节点在树上有没有「展开」这一说：分类文件夹，以及
// 表节点（表下是列／索引／约束）。**这里只按种类判**——能不能真加载出来由引擎决定
// （现在只有 MSSQL，见 schemaTableChildrenSupported），而 Expanded 只有加载成功才会
// 被置上，所以纯函数那一侧按种类放行是安全的。
func schemaNodeHasChildren(node *SchemaNode) bool {
	if node == nil {
		return false
	}
	return node.Kind == SchemaFolder || node.Kind == SchemaTable
}

// schemaPathSegment 交回该节点在行路径里的那一段。列与索引可以同名（同一张表下
// 一个叫 `idx_a` 的列和一个叫 `idx_a` 的索引是常态），而 v.loading／treeClicks／
// schemaRowH 全按路径做键 ⇒ 表下的三类叶子必须把节点种类算进路径段，否则两行会共用
// 同一份点击与加载状态（§6.21.10 障碍 ④）。
func schemaPathSegment(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	switch node.Kind {
	case SchemaColumn, SchemaIndex, SchemaConstraint, SchemaPartition:
		return node.NodeType + ":" + node.Name
	}
	return node.Name
}

func (v *View) layoutSchemaNode(gtx gio.Context, th *theme.Theme, node *SchemaNode, depth int, path string) gio.Dimensions {
	if node == nil {
		return gio.Dimensions{}
	}
	click := v.treeClick(path)
	if node.Kind == SchemaFolder {
		if cl, ok := click.Update(gtx); ok {
			v.closeSchemaMenu()
			v.selectedTreePath = path
			arrowClick := schemaExpanderClickPosition(cl.Position, depth)
			doubleClick := v.schemaClickIsDouble(path, cl)
			if arrowClick && !doubleClick {
				diagnostics.Schemaf("schema.click path=%q area=expander clicks=%d double=%t x=%d y=%d action=toggle", path, cl.NumClicks, doubleClick, cl.Position.X, cl.Position.Y)
				v.toggleSchemaNode(node, path)
			} else if !arrowClick && doubleClick {
				diagnostics.Schemaf("schema.click path=%q area=row clicks=%d double=%t x=%d y=%d action=toggle", path, cl.NumClicks, doubleClick, cl.Position.X, cl.Position.Y)
				v.toggleSchemaNode(node, path)
			} else if !arrowClick {
				diagnostics.Schemaf("schema.click path=%q area=row clicks=%d double=%t x=%d y=%d action=select", path, cl.NumClicks, doubleClick, cl.Position.X, cl.Position.Y)
				switch node.NodeType {
				case "database", "schema":
					v.selectDatabaseNode(node, path)
				default:
					v.setActiveScope(node)
				}
			}
			click.ResetClickCount()
		}
		active := v.schemaPaintSelectedPath == path
		expander := "▸"
		if node.Expanded {
			expander = "▾"
		}
		if v.loading[path] {
			expander = "↻"
		}
		icon := icons.IconFolder
		switch node.NodeType {
		case "connection":
			icon = icons.IconServer
		case "database":
			icon = icons.IconDatabase
		case "tables", "views":
			icon = icons.IconTable
		case "functions":
			icon = icons.IconZap
		case "procedures":
			icon = icons.IconServer
		}
		dims := click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return v.schemaNode(gtx, th, expander, icon, schemaNodeDisplayName(node), active, click.Hovered(), depth, schemaNodeCountText(node), schemaRowDesc(node), node.Online)
		})
		v.recordSchemaRowHeight(path, dims.Size.Y)
		// 文件夹也要登记右键命中区（§6.21.28 起它有「刷新这一层」）。
		v.handleSchemaSecondaryClick(gtx, node, path, dims.Size)
		return dims
	}

	icon := icons.IconTable
	switch node.Kind {
	case SchemaView:
		icon = icons.IconTable
	case SchemaFunction:
		icon = icons.IconZap
	case SchemaProcedure:
		icon = icons.IconServer
	case SchemaColumn:
		icon = icons.IconTable
	case SchemaIndex:
		icon = icons.IconZap
	case SchemaConstraint:
		icon = icons.IconServer
	case SchemaPartition:
		icon = icons.IconTable
	case SchemaTrigger:
		icon = icons.IconZap
	case SchemaSequence:
		icon = icons.IconHistory
	}
	active := v.schemaPaintSelectedPath == path
	// 表节点在一期只有 MSSQL 能展开（表下是列／索引／约束）。别的方言不画箭头：
	// 画了却点不开、点开又报「不支持展开」，比没有箭头更糟。
	expandable := node.Kind == SchemaTable && v.schemaNodeTableExpandable(node)
	if cl, ok := click.Update(gtx); ok {
		v.closeSchemaMenu()
		v.selectedTreePath = path
		v.setActiveScope(node)
		arrowClick := expandable && schemaExpanderClickPosition(cl.Position, depth)
		doubleClick := v.schemaClickIsDouble(path, cl)
		switch {
		case arrowClick && !doubleClick:
			diagnostics.Schemaf("schema.click path=%q area=expander clicks=%d double=%t x=%d y=%d action=toggle", path, cl.NumClicks, doubleClick, cl.Position.X, cl.Position.Y)
			v.toggleSchemaNode(node, path)
		case !arrowClick && doubleClick && (node.Kind == SchemaTable || node.Kind == SchemaView):
			v.openSchemaTable(node)
		}
		click.ResetClickCount()
	}
	expander := ""
	if expandable {
		expander = "▸"
		if node.Expanded {
			expander = "▾"
		}
		if v.loading[path] {
			expander = "↻"
		}
	}
	dims := click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return v.schemaNode(gtx, th, expander, icon, schemaNodeDisplayName(node), active, click.Hovered(), depth, schemaNodeCountText(node), schemaRowDesc(node), node.Online)
	})
	v.recordSchemaRowHeight(path, dims.Size.Y)
	v.handleSchemaSecondaryClick(gtx, node, path, dims.Size)
	return dims
}

// recordSchemaRowHeight 记录某节点的实际渲染行高（像素），
// 供右键菜单纵向定位按真实行距累加，避免硬编码行距造成的漂移。
func (v *View) recordSchemaRowHeight(path string, h int) {
	if h <= 0 {
		return
	}
	if v.schemaRowH == nil {
		v.schemaRowH = make(map[string]int)
	}
	v.schemaRowH[path] = h
}

type schemaMenuItem struct{ label, action string }

// handleSchemaSecondaryClick 给一行登记右键命中区。
//
// 早先这里有一句 `node.Kind == SchemaFolder` 的提前返回（那时文件夹一个菜单项都没有，
// 登记了也只会弹出一个空菜单）。§6.21.28 给文件夹加了「刷新这一层」⇒ 那句判据连同它
// 的前提一起作废，按"有没有菜单项"这件事现在只由 schemaMenuItems 说了算。
func (v *View) handleSchemaSecondaryClick(gtx gio.Context, node *SchemaNode, path string, rowSize image.Point) {
	if node == nil {
		return
	}
	target := v.schemaRightClick(path)
	if rowSize.X <= 0 {
		rowSize.X = gtx.Constraints.Max.X
	}
	if rowSize.Y <= 0 {
		rowSize.Y = gtx.Dp(28)
	}
	// Register the secondary-button target after the row has been laid out,
	// using exactly the row's dimensions. PassOp lets the normal Clickable
	// continue receiving primary-button events for the same row.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	rowClip := clip.Rect{Max: rowSize}.Push(gtx.Ops)
	event.Op(gtx.Ops, target)
	rowClip.Pop()
	pass.Pop()
	for {
		e, ok := gtx.Event(pointer.Filter{Target: target, Kinds: pointer.Press})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok || !pe.Buttons.Contain(pointer.ButtonSecondary) {
			continue
		}
		// A malformed/duplicated hit area must not replace the first target
		// selected by this pointer press in the same frame.
		if v.schemaMenuJustOpened {
			continue
		}
		v.selectedTreePath = path
		v.schemaMenuNode = node
		v.schemaMenuPath = path
		v.schemaMenuClickX = int(pe.Position.X)
		v.schemaMenuOpen = true
		v.schemaMenuClicks = nil
		v.schemaMenuJustOpened = true
		// 弹出后把键盘焦点交给菜单标签，菜单打开期间 Esc 可关闭；
		// 关闭后焦点自动回到编辑器。
		gtx.Execute(key.FocusCmd{Tag: &v.schemaMenuTag})
	}
}

// schemaRightClickTarget must have non-zero size. A pointer to an empty
// struct is allowed to share an address with other zero-size allocations,
// which would make every row use the same Gio event tag.
type schemaRightClickTarget struct {
	path string
}

func (v *View) schemaRightClick(path string) *schemaRightClickTarget {
	if v.schemaRightClicks == nil {
		v.schemaRightClicks = make(map[string]*schemaRightClickTarget)
	}
	if target := v.schemaRightClicks[path]; target != nil {
		return target
	}
	target := &schemaRightClickTarget{path: path}
	v.schemaRightClicks[path] = target
	return target
}

// schemaRowMenuY 返回目标行顶部在「列表视口坐标系」中的 Y。
// 依据 vendored layout.List 的 Position 语义：item First 顶部位于
// 视口 -Offset 处，其后的行按各自实测高度顺序累加。硬编码行距曾导致
// 滚动后菜单偏离点击行（漂移量 = Σ(行距-实测高)）。
func (v *View) schemaRowMenuY(path string, gtx gio.Context) int {
	index := -1
	for i, row := range v.schemaRows {
		if row.path == path {
			index = i
			break
		}
	}
	if index < 0 {
		return 0
	}
	y := -v.schemaList.Position.Offset
	for i := v.schemaList.Position.First; i < index; i++ {
		y += v.schemaRowHeightAt(i)
	}
	return y
}

// schemaRowHeightAt 返回第 i 个扁平行最近的实测渲染高度；未记录时给保守估计。
func (v *View) schemaRowHeightAt(i int) int {
	if i >= 0 && i < len(v.schemaRows) {
		if h, ok := v.schemaRowH[v.schemaRows[i].path]; ok && h > 0 {
			return h
		}
	}
	return 28
}

func (v *View) schemaRowHeightAtPath(path string, fallback int) int {
	for i, row := range v.schemaRows {
		if row.path == path {
			if h := v.schemaRowHeightAt(i); h > 0 {
				return h
			}
		}
	}
	return fallback
}

func (v *View) schemaMenuItems() []schemaMenuItem {
	if v.schemaMenuNode == nil {
		return nil
	}
	var items []schemaMenuItem
	switch v.schemaMenuNode.Kind {
	case SchemaFolder:
		// 文件夹（连接／库／Schema／六个分类）只给这一项：它们没有"源码"、
		// 也没有重命名，而在现场真正常做的是「我刚改了表，把这一层拉新的」。
		items = []schemaMenuItem{{"刷新这一层", "refresh_layer"}}
	case SchemaTable:
		// 「查看详情」排在复制之后：菜单第一项是既有闸门（view_test 的那条右键点击）
		// 用来验证「首项命中区」的位置，换项会顺带削掉那条覆盖。
		items = []schemaMenuItem{{"复制名称", "copy"}, {"查看详情", "details"}, {"刷新这一层", "refresh_layer"}, {"重命名", "rename"}, {"导出表结构", "export_schema"}}
	case SchemaColumn, SchemaIndex, SchemaConstraint, SchemaPartition:
		items = []schemaMenuItem{{"复制名称", "copy"}, {"查看详情", "details"}}
	case SchemaTrigger, SchemaSequence:
		// 列／索引／约束／分区是**表的组成部分**，没有独立源码；触发器有（§6.21.30），
		// 序列有它自己的定义（§6.21.31：Oracle 读目录里的原文，另两家从参数拼 CREATE SEQUENCE）。
		// 「查看源码」排在最后：首项位置是那条右键点击闸门量命中区的地方，不能动。
		items = []schemaMenuItem{{"复制名称", "copy"}, {"查看详情", "details"}, {"查看源码", "source"}}
	case SchemaView:
		items = []schemaMenuItem{{"复制名称", "copy"}, {"重命名", "rename"}, {"查看源码", "source"}}
	case SchemaProcedure:
		items = []schemaMenuItem{{"执行存储过程", "execute_procedure"}, {"查看源码", "source"}, {"复制名称", "copy"}, {"重命名", "rename"}}
	case SchemaFunction:
		items = []schemaMenuItem{{"查看源码", "source"}, {"复制名称", "copy"}, {"重命名", "rename"}}
	}
	// 认不出资产（p == nil）时保留入口：动作层会直接说「请先在设置中维护数据库
	// 资产」，那句原话比悄悄藏掉一项更有用。要藏的只有明确没接入的方言。
	p := v.schemaNodeProfile(v.schemaMenuNode)
	if p == nil {
		return items
	}
	kept := make([]schemaMenuItem, 0, len(items))
	for _, item := range items {
		if schemaMenuActionSupported(item.action, p.Type) {
			kept = append(kept, item)
		}
	}
	return kept
}

// schemaMenuActionSupported 把「菜单给不给这一项」钉在各动作真正发出的那条 SQL 上：
// source 看 loadSchemaSource、rename/export_schema 看 schemaRenameSQL 与
// generateTableDDL、execute_procedure 看 execProcedureCall.script。留着入口却让动作
// 层报「不支持的数据库类型」，等于把判断闸门的责任推给用户。
func schemaMenuActionSupported(action string, typ config.ProfileType) bool {
	switch action {
	case "copy":
		return true
	case "details":
		// 只读弹窗，印的是节点自己身上的字段，不发出任何 SQL ⇒ 不分方言。
		return true
	case "refresh_layer":
		// 重跑该节点自己那条加载通路（四家都有），也不分方言。
		return true
	case "source":
		return schemaSourceSupportedDialect(typ)
	case "rename":
		return schemaRenameSupportedDialect(typ)
	case "export_schema":
		return schemaDDLSupportedDialect(typ)
	case "execute_procedure":
		return execProcedureSupportedDialect(typ)
	}
	return false
}

func (v *View) closeSchemaMenu() {
	v.schemaMenuOpen = false
	v.schemaMenuNode = nil
	v.schemaMenuPath = ""
	v.schemaMenuJustOpened = false
}

// updateSchemaMenuPosition converts the row-local right-click anchor into
// body coordinates. It runs after the tree child has laid out the List, so
// Position.First/Offset and the measured row heights are final for this frame.
func (v *View) updateSchemaMenuPosition(gtx gio.Context) {
	if !v.schemaMenuOpen || v.schemaMenuNode == nil {
		return
	}
	path := v.schemaMenuPath
	if path == "" {
		return
	}
	width := gtx.Dp(unit.Dp(210))
	if width <= 0 {
		width = 210
	}
	margin := gtx.Dp(unit.Dp(4))
	if margin <= 0 {
		margin = 4
	}

	// The event position is local to the row target. Add the tree origin and
	// keep the popup inside the object-browser panel whenever it fits.
	x := v.schemaTreeOriginX + v.schemaMenuClickX + gtx.Dp(unit.Dp(10))
	if v.schemaTreeWidth >= width+margin*2 {
		minX := v.schemaTreeOriginX + margin
		maxX := v.schemaTreeOriginX + v.schemaTreeWidth - width - margin
		if x < minX {
			x = minX
		}
		if x > maxX {
			x = maxX
		}
	}

	rowH := v.schemaRowHeightAtPath(path, gtx.Dp(unit.Dp(28)))
	if rowH <= 0 {
		rowH = 28
	}
	y := v.schemaListOriginY + v.schemaRowMenuY(path, gtx) + rowH
	v.schemaMenuX = x
	v.schemaMenuY = y
}

func (v *View) layoutSchemaMenu(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	items := v.schemaMenuItems()
	if len(items) == 0 {
		v.closeSchemaMenu()
		return gio.Dimensions{}
	}
	if !v.schemaMenuOpen {
		return gio.Dimensions{}
	}
	// 树被刷新/切换后节点可能已失效：此时自动关闭菜单。
	if !v.schemaMenuNodeStillVisible() {
		v.closeSchemaMenu()
		return gio.Dimensions{}
	}
	if len(v.schemaMenuClicks) != len(items) {
		v.schemaMenuClicks = make([]widget.Clickable, len(items))
	}
	width := gtx.Dp(unit.Dp(210))
	if width <= 0 {
		width = 210
	}
	itemH := gtx.Dp(unit.Dp(30))
	if itemH <= 0 {
		itemH = 30
	}
	padding := gtx.Dp(unit.Dp(2))
	if padding <= 0 {
		padding = 2
	}
	menuH := padding*2 + itemH*len(items)
	viewW, viewH := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	if viewW <= 0 {
		viewW = width
	}
	if viewH <= 0 {
		viewH = menuH
	}

	x, y := v.schemaMenuX, v.schemaMenuY
	if x+width > viewW {
		x = viewW - width
	}
	if y+menuH > viewH {
		y = viewH - menuH
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	v.schemaMenuX, v.schemaMenuY = x, y
	menuRect := image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+width, y+menuH)}

	// The secondary press that opened the menu is delivered to this newly
	// registered full-body target as well. Ignore dismissal for that frame;
	// subsequent frames use the normal outside-click behavior.
	ignoreDismiss := v.schemaMenuJustOpened
	v.schemaMenuJustOpened = false
	pass := pointer.PassOp{}.Push(gtx.Ops)
	bodyClip := clip.Rect{Max: image.Pt(viewW, viewH)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.schemaMenuDismiss)
	bodyClip.Pop()
	pass.Pop()
	for {
		if ignoreDismiss {
			break
		}
		e, ok := gtx.Event(pointer.Filter{Target: &v.schemaMenuDismiss, Kinds: pointer.Press | pointer.Scroll})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		if pe.Kind == pointer.Press && image.Pt(int(pe.Position.X), int(pe.Position.Y)).In(menuRect) {
			continue // 菜单项上的按下交给菜单项自身处理
		}
		v.closeSchemaMenu()
	}
	if !v.schemaMenuOpen {
		return gio.Dimensions{Size: image.Pt(viewW, viewH)}
	}

	// Esc 关闭：菜单弹出时焦点已交给 schemaMenuTag（见 handleSchemaSecondaryClick）。
	for {
		e, ok := gtx.Event(
			key.FocusFilter{Target: &v.schemaMenuTag},
			key.Filter{Focus: &v.schemaMenuTag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			v.closeSchemaMenu()
		}
	}
	if !v.schemaMenuOpen {
		return gio.Dimensions{Size: image.Pt(viewW, viewH)}
	}

	trans := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	p := gtx
	p.Constraints.Min = image.Pt(width, menuH)
	p.Constraints.Max = image.Pt(width, menuH)
	components.Card(p, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			children := make([]gio.FlexChild, 0, len(items))
			for i, item := range items {
				i, item := i, item
				children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					gtx.Constraints.Min.Y = itemH
					gtx.Constraints.Max.Y = itemH
					clicked := v.schemaMenuClicks[i].Clicked(gtx)
					hovered := v.schemaMenuClicks[i].Hovered()
					// 静止档也要铺底（原先与卡片同色，悬停档又是中性 SecondaryContainer，
					// 浅色主题下两档差 6 个色阶单位，等于没有反馈）。
					bg, ink := components.OptionVisual(false, hovered)
					dims := v.schemaMenuClicks[i].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								lbl := material.Body1(th.Theme, item.label)
								lbl.Color = ink
								lbl.TextSize = unit.Sp(11)
								// Stack.W keeps the label left aligned while centering its
								// natural line box vertically inside the fixed menu row.
								return gio.Stack{Alignment: gio.W}.Layout(gtx,
									gio.Stacked(lbl.Layout),
								)
							})
						})
					})
					if clicked {
						node := v.schemaMenuNode
						path := v.schemaMenuPath
						v.closeSchemaMenu()
						v.handleSchemaMenuAction(gtx, item.action, node, path)
					}
					return dims
				}))
			}
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children...)
		})
	})
	trans.Pop()
	// Occupy the body so the overlay remains part of the top-level Stack while
	// the card itself is placed at the resolved menu coordinates.
	return gio.Dimensions{Size: image.Pt(viewW, viewH)}
}

// schemaMenuNodeStillVisible 报告菜单目标节点当前是否仍在展开树中。
func (v *View) schemaMenuNodeStillVisible() bool {
	if v.schemaMenuNode == nil {
		return false
	}
	for _, row := range v.schemaRows {
		if row.node == v.schemaMenuNode {
			return true
		}
	}
	return false
}

// handleSchemaMenuAction 的 action 取值域就是 schemaMenuItems 吐出的那五项，各自都有
// 专门的执行路径；这里不再有「拼一条裸 SQL 开新页签」的兜底分支。
func (v *View) handleSchemaMenuAction(gtx gio.Context, action string, node *SchemaNode, path string) {
	if node == nil {
		return
	}
	if action == "refresh_layer" {
		v.startNodeRefresh(node, path)
		return
	}
	if action == "rename" {
		v.openSchemaRename(gtx, node, path)
		return
	}
	if action == "execute_procedure" {
		v.openExecProcedure(node)
		return
	}
	if action == "export_schema" {
		v.startSchemaDDLExport(node)
		return
	}
	if action == "source" {
		v.startSchemaSourceView(node)
		return
	}
	if action == "copy" {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(node.Name))})
		v.setStatus("已复制对象名称")
		return
	}
	if action == "details" {
		v.openSchemaDetails(gtx, node)
		return
	}
}

func schemaObjectKeyword(kind SchemaKind) string {
	switch kind {
	case SchemaView:
		return "VIEW"
	case SchemaFunction:
		return "FUNCTION"
	case SchemaProcedure:
		return "PROCEDURE"
	case SchemaTrigger:
		// Oracle 的 `DBMS_METADATA.GET_DDL` 第一个参数就是这个名字（§6.21.30）；
		// 落进 default 会被当成 TABLE，读到一张同名表的结构。
		return "TRIGGER"
	case SchemaSequence:
		// 序列四家里只有 Oracle 把原文存在目录里，而它走的就是那张通用通路（§6.21.31）：
		// `GET_DDL('SEQUENCE', …)` 直接交回可重跑的 `CREATE SEQUENCE`。缺这一档同样是
		// 落进 default 当 TABLE——名字撞上某张表时页签里有内容、状态栏说"已加载完整源码"，
		// 用户读到的却是别人的结构。
		return "SEQUENCE"
	default:
		return "TABLE"
	}
}

// openSchemaDatabase 已由手动模式取代：单击库节点仅选中
// （selectDatabaseNode），点击「新建」时按选中作用域建页（见 addPage）。

// selectDatabaseNode 单击库/Schema 节点：高亮并记录待新建作用域。
// 刻意不修改任何页签的 Connection/Database，也不切换工具栏选择。
func (v *View) selectDatabaseNode(node *SchemaNode, path string) {
	if node == nil {
		return
	}
	conn := node.Connection
	if conn == "" {
		conn = v.currentProfileName()
	}
	db := firstNonEmptyString(node.Database, node.Payload, node.Name)
	v.selectedTreePath = path
	v.activeScope.Connection = conn
	v.activeScope.Database = db
	if node.NodeType == "schema" {
		v.activeScope.Schema = node.Name
	} else {
		v.activeScope.Schema = ""
	}
	v.activeScope.Table = ""
	v.activeScope.ObjType = ""
	diagnostics.Schemaf("db_node_selected path=%q conn=%q db=%q schema=%q", path, v.activeScope.Connection, v.activeScope.Database, v.activeScope.Schema)
	v.setStatus("已选择数据库 " + db + "（不影响当前页签），点击「新建」为其创建查询页")
}

func firstNonEmptyString(values ...string) string {
	for _, s := range values {
		if s != "" {
			return s
		}
	}
	return ""
}

// openSchemaTable links the object browser to the active SQL page. Keeping the
// action on the existing page preserves editor focus and makes the generated
// statement immediately editable before or after execution.
func (v *View) openSchemaTable(node *SchemaNode) {
	if node == nil || (node.Kind != SchemaTable && node.Kind != SchemaView) {
		return
	}
	v.setActiveScope(node)
	connectionName := node.Connection
	if connectionName == "" {
		connectionName = v.currentProfileName()
	}
	name := v.quoteObjectNameForProfile(node.Name, v.profileByName(connectionName))
	if node.Schema != "" && !strings.Contains(node.Name, ".") {
		name = v.quoteObjectNameForProfile(node.Schema+"."+node.Name, v.profileByName(connectionName))
	}
	if strings.TrimSpace(name) == "" {
		v.setStatus("对象名称为空，无法生成查询")
		return
	}
	title := node.Name
	if title == "" {
		title = "查询"
	}
	page := v.newPage(title, "")
	page.Connection = node.Connection
	if page.Connection == "" {
		page.Connection = v.currentProfileName()
	}
	v.applyNodeScopeToPage(page, node)
	v.syncDatabaseOptions()
	v.syncEnvironmentSelection()
	page.Editor.SetText(v.defaultTableSQLForPage(page, name))
	v.syncPageSelection()
	v.setStatus("已为 " + node.Name + " 新建查询页")
	v.runQuery()
}

// applyNodeScopeToPage 把树节点的 (库, Schema) 写进页签。page.Connection 必须已经
// 定好——方言是按资产读的。PG 两格各填各的（§6.14.1 ③）：库进连接串、Schema 进
// search_path，填错的那一格不会报错，只会连到别的库或解析到别的对象。
// 其余方言的 Schema 恒空，库那一格的读法与改动前逐字相同。
func (v *View) applyNodeScopeToPage(page *QueryPage, node *SchemaNode) {
	if page == nil || node == nil {
		return
	}
	page.Schema = ""
	if p := v.profileByName(page.Connection); p != nil && p.Type == config.ProfilePostgres {
		page.Database = postgresNodeDatabase(node)
		page.Schema = postgresNodeSchema(node)
		return
	}
	page.Database = node.Database
	if page.Database == "" {
		page.Database = node.Payload
	}
}

func (v *View) defaultTableSQL(name string) string {
	if p := v.selectedProfile(); p != nil && p.Type == config.ProfileOracle {
		return "SELECT * FROM " + name
	}
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return "SELECT * FROM " + name
}

func (v *View) defaultTableSQLForPage(page *QueryPage, name string) string {
	if p := v.profileForPage(page); p != nil && p.Type == config.ProfileOracle {
		return "SELECT * FROM " + name
	}
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return "SELECT * FROM " + name
}

func (v *View) setActiveScope(node *SchemaNode) {
	if node == nil {
		return
	}
	v.activeScope.Connection = v.currentProfileName()
	if node.Connection != "" {
		v.activeScope.Connection = node.Connection
	}
	v.activeScope.Database = node.Database
	v.activeScope.Schema = node.Schema
	v.activeScope.Table = ""
	v.activeScope.ObjType = ""
	switch node.NodeType {
	case "database":
		v.activeScope.Database = node.Name
	case "schema":
		v.activeScope.Database = node.Database
		v.activeScope.Schema = node.Name
	case "table", "view", "function", "procedure":
		v.activeScope.Table = node.Name
		v.activeScope.ObjType = node.NodeType
	}
	// 注意：这里刻意不改写当前页签的 Database——单击库节点会新建
	// 绑定该库的独立标签页（见 openSchemaDatabase），避免劫持既有页签。
}

func (v *View) quoteObjectName(name string) string {
	return v.quoteObjectNameForProfile(name, v.profileForPage(v.currentPage()))
}

func (v *View) quoteObjectNameForProfile(name string, p *config.ConnectionProfile) string {
	parts := strings.Split(name, ".")
	if len(parts) == 0 {
		return name
	}
	// 没选资产时仍按 T-SQL 加引号（历史行为，见 view_test 里那条断言）；
	// 但「有类型却不认识」不能再借 MSSQL 的方括号兜底——那会拼出一个看起来
	// 合法的限定名，错到数据库里才报，不如在编辑器里就直接看见。
	dialect := config.ProfileMSSQL
	if p != nil {
		dialect = p.Type
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		switch dialect {
		case config.ProfileOracle:
			parts[i] = quoteOracleIdentifier(parts[i])
		case config.ProfileMySQL:
			parts[i] = quoteMySQLIdentifier(parts[i])
		case config.ProfilePostgres:
			parts[i] = quotePostgresIdentifier(parts[i])
		case config.ProfileMSSQL:
			parts[i] = "[" + strings.ReplaceAll(parts[i], "]", "]]") + "]"
		}
	}
	return strings.Join(parts, ".")
}

func (v *View) treeClick(path string) *widget.Clickable {
	if v.treeClicks == nil {
		v.treeClicks = make(map[string]*widget.Clickable)
	}
	if c, ok := v.treeClicks[path]; ok {
		return c
	}
	c := new(widget.Clickable)
	v.treeClicks[path] = c
	return c
}

func schemaExpanderClickPosition(position image.Point, depth int) bool {
	left := 10 + depth*12
	return position.X >= left && position.X < left+18
}

func (v *View) resetSchemaClick() {
	v.schemaLastClickPath = ""
	v.schemaLastClickPosition = image.Point{}
	v.schemaLastClickTime = 0
}

func (v *View) toggleSchemaNode(node *SchemaNode, path string) {
	if node == nil || v.loading[path] {
		return
	}
	// 「加载更多…」那一行不是可展开的节点：它是一次**追加取数**（§6.21.17），
	// 目标节点是它的父文件夹（节点上不存父指针，按**行路径**回查——这里拿到的是
	// 渲染器那套 `root/…` 口径，不能用刷新那套 schemaNodeAtPath）。
	if node.NodeType == schemaNodeMore {
		folderPath := schemaPathParent(path)
		if parent := schemaNodeByRowPath(v.schemaRoot, folderPath); parent != nil {
			v.startSchemaLoadMore(parent, folderPath)
		}
		return
	}
	// 用户手动碰过这一层了 ⇒ 它不再算"搜索顺手物化的"：清空搜索时不退它
	// （§6.21.24 拍板 ⑥ 的另一半）。
	node.SearchOnly = false
	if !node.Loaded {
		v.startLoadNode(node, path)
		return
	}
	started := time.Now()
	wasExpanded := node.Expanded
	node.Expanded = !node.Expanded
	patched := v.replaceSchemaNodeRows(node, path)
	if !patched {
		v.invalidateSchemaRows()
	}
	diagnostics.Schemaf("toggle.done path=%q expanded=%t previous=%t patched=%t rows=%d first=%d offset=%d elapsed_ms=%d", path, node.Expanded, wasExpanded, patched, len(v.schemaRows), v.schemaList.Position.First, v.schemaList.Position.Offset, time.Since(started).Milliseconds())
	// The click is handled while layout.List is traversing the current frame.
	// That traversal keeps a snapshot of the old rows, so changing the tree
	// state alone does not guarantee a follow-up FrameEvent. Without an
	// explicit invalidation, a loaded branch could remain visually expanded for
	// seconds until an unrelated input event arrived.
	if v.invalidate != nil {
		v.invalidate()
	}
}

const schemaDoubleClickWindow = 500 * time.Millisecond

func (v *View) schemaClickIsDouble(path string, click widget.Click) bool {
	if click.Time <= 0 {
		return false
	}
	double := v.schemaLastClickPath == path &&
		click.Time >= v.schemaLastClickTime &&
		click.Time-v.schemaLastClickTime <= schemaDoubleClickWindow
	v.schemaLastClickPath = path
	v.schemaLastClickPosition = click.Position
	v.schemaLastClickTime = click.Time
	if double {
		v.schemaLastClickPath = ""
		v.schemaLastClickTime = 0
	}
	return double
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// schemaDescOnline 是"这个节点已经加载出来了"那句话（展开成功时写回 Desc）。
const schemaDescOnline = "在线"

// schemaRowDesc 是对象树一行右端那一格的内容（§6.21.15 A 档）。优先级：
// **失败/未打开** > **类型徽标** > **在线**。三者不合并成一句（比如"打开失败 · 物化视图"）：
// 那一格是 9.5sp 的弱化灰，两段并排在窄窗上先被裁掉的是后面那段，而"打不开"永远是
// 当下最该看见的那一条。徽标与状态分两个字段存，是因为展开成功会把"在线"写回 Desc
// ——混在一个字段里，物化视图的徽标在用户点开它的那一刻就没了。
func schemaRowDesc(node *SchemaNode) string {
	if node == nil {
		return ""
	}
	desc := strings.TrimSpace(node.Desc)
	if desc != "" && desc != schemaDescOnline {
		return node.Desc
	}
	if badge := strings.TrimSpace(node.Badge); badge != "" {
		return badge
	}
	return node.Desc
}

func (v *View) schemaNode(gtx gio.Context, th *theme.Theme, expander, icon, name string, active, hovered bool, depth int, countText, desc string, online bool) gio.Dimensions {
	// 背景铺满整行，悬停/选中时不会只覆盖文本。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	return components.Background(gtx, schemaNodeColor(active, hovered), func(gtx gio.Context) gio.Dimensions {
		if v.schemaHOffset > 0 {
			defer op.Offset(image.Pt(-int(v.schemaHOffset), 0)).Push(gtx.Ops).Pop()
		}
		return gio.Inset{Left: unit.Dp(float32(10 + depth*12)), Right: unit.Dp(10), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if expander != "" {
						lbl := material.Body1(th.Theme, expander)
						lbl.Color = theme.ColorOnSurfaceVariant
						return lbl.Layout(gtx)
					}
					return gio.Spacer{Width: unit.Dp(10)}.Layout(gtx)
				}),
				gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					iconCol := theme.ColorOnSurfaceVariant
					textCol := theme.ColorOnSurfaceVariant
					if active {
						// 图标继续用 Primary（只需 3:1），文字改走主色墨档：
						// Primary 当文字在卡片底上只有 5.0/4.72，比弱化灰还淡。
						iconCol = theme.ColorPrimary
						textCol = theme.ColorOnPrimaryContainer
					}
					return components.IconText(gtx, th, icon, unit.Dp(13), iconCol, name, unit.Sp(11), textCol, unit.Dp(6))
				}),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					if name == "" || desc == "" || !strings.Contains(strings.ToLower(desc), "在线") {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, "●")
					if online {
						lbl.Color = theme.ColorSuccess
					} else {
						lbl.Color = theme.ColorOutline
					}
					lbl.TextSize = unit.Sp(8)
					return gio.Inset{Left: unit.Dp(4)}.Layout(gtx, lbl.Layout)
				}),
				gio.Flexed(1, gio.Spacer{Width: unit.Dp(2)}.Layout),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions {
					// countText 由 `schemaNodeCountText` 决定（"200" 还是 "200/5000"）：
					// 这一层只管画，不再自己 `strconv`——两格口径都在那颗纯函数里。
					label := desc
					if countText != "" {
						if label != "" {
							label += "  "
						}
						label += countText
					}
					if label == "" {
						return gio.Dimensions{}
					}
					lbl := material.Body1(th.Theme, label)
					lbl.Color = theme.ColorOutline
					lbl.TextSize = unit.Sp(9.5)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
			)
		})
	})
}

// schemaNodeColor 返回对象树一行在静止/悬停/活动三档下的底色。活动档用 PrimarySubtle
// 而不是候选列表那套 PrimaryContainer：设计语言把它指定给「对象树活动节点」，节点文字
// 还会同步换成主色，比悬停档多一层信号。悬停档与全程序列表行同一个 token。
func schemaNodeColor(active, hovered bool) color.NRGBA {
	switch {
	case active:
		return theme.ColorPrimarySubtle
	case hovered:
		return theme.ColorHoverControl
	}
	return theme.ColorSurfaceContainerLow
}

// layoutEmptyEditorArea 是一个页签都没有时主区的样子：只有窗口底色，没有编辑器、
// 没有执行条、也没有结果框。刻意不放提示文字——「+」就在正上方，多一句说明只是
// 把这块背景占掉。
func (v *View) layoutEmptyEditorArea(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Dimensions{Size: gtx.Constraints.Max}
	})
}

func (v *View) layoutEditorAndResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.splitterTotalH = float32(gtx.Constraints.Max.Y)
	if v.splitterTotalH <= 0 {
		v.splitterTotalH = 1
	}
	fullEditor := gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) })
	if !v.currentPage().resultActivated() {
		// 新建页还没有可看的东西：整块高度都给编辑器。分隔条也不留——
		// 留一条既拖不出结果框、又会在编辑器中间占位的带子，只会看着像界面坏了。
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, fullEditor)
	}
	if v.resultCollapsed {
		// 收起态只留结果框的头部条带（页签 + 导出 + 展开按钮）。splitterValue
		// 原样不动，再展开就回到用户上次拖出来的比例。
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			fullEditor,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitter(gtx, th) }),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutResultBand(gtx, th) }),
		)
	}
	ratio := v.splitterValue
	minEditor := float32(gtx.Dp(120))
	maxEditor := float32(gtx.Dp(520))
	if maxEditor > v.splitterTotalH-float32(gtx.Dp(80)) {
		maxEditor = v.splitterTotalH - float32(gtx.Dp(80))
	}
	if maxEditor < minEditor {
		maxEditor = minEditor
	}
	editorHeight := v.splitterTotalH * ratio
	if editorHeight < minEditor {
		editorHeight = minEditor
	}
	if editorHeight > maxEditor {
		editorHeight = maxEditor
	}
	ratio = editorHeight / v.splitterTotalH
	v.splitterValue = ratio
	return gio.Stack{}.Layout(gtx,
		gio.Stacked(func(gtx gio.Context) gio.Dimensions {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Flexed(ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutEditor(gtx, th) }),
				gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitter(gtx, th) }),
				gio.Flexed(1-ratio, func(gtx gio.Context) gio.Dimensions { return v.layoutResult(gtx, th) }),
			)
		}),
		gio.Stacked(func(gtx gio.Context) gio.Dimensions { return v.layoutSplitterOverlay(gtx, th) }),
	)
}

func (v *View) layoutSplitter(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(5)
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	return components.Background(gtx, theme.ColorSurfaceContainerHigh, func(gtx gio.Context) gio.Dimensions {
		return gio.Dimensions{Size: gtx.Constraints.Min}
	})
}

func (v *View) layoutSplitterOverlay(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	lineY := v.splitterValue * v.splitterTotalH
	// The overlay is only a hit target for the splitter itself. Keeping it
	// full-size would sit above the editor and steal its text cursor/clicks.
	half := gtx.Dp(15)
	minY := int(lineY) - half
	maxY := int(lineY) + half
	if minY < 0 {
		minY = 0
	}
	if maxY > gtx.Constraints.Max.Y {
		maxY = gtx.Constraints.Max.Y
	}
	if maxY <= minY {
		return gio.Dimensions{Size: gtx.Constraints.Max}
	}

	defer clip.Rect{Min: image.Pt(0, minY), Max: image.Pt(gtx.Constraints.Max.X, maxY)}.Push(gtx.Ops).Pop()
	pointer.CursorRowResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &v.splitterTag)
	v.splitterDrag.Add(gtx.Ops)

	// 鼠标悬停跟踪。
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &v.splitterTag, Kinds: pointer.Move})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok {
			v.splitterHover = pe.Position.Y >= lineY-10 && pe.Position.Y <= lineY+10
		}
	}

	for {
		e, ok := v.splitterDrag.Update(gtx.Metric, gtx.Source, gesture.Vertical)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			if e.Position.Y >= lineY-15 && e.Position.Y <= lineY+15 {
				v.splitterActive = true
				v.splitterStartValue = v.splitterValue
				v.splitterStartY = e.Position.Y
			}
		case pointer.Drag:
			if v.splitterActive {
				delta := e.Position.Y - v.splitterStartY
				v.splitterValue = v.splitterStartValue + delta/v.splitterTotalH
				minRatio := float32(gtx.Dp(120)) / v.splitterTotalH
				maxRatio := float32(gtx.Dp(520)) / v.splitterTotalH
				if maxRatio > 1-float32(gtx.Dp(80))/v.splitterTotalH {
					maxRatio = 1 - float32(gtx.Dp(80))/v.splitterTotalH
				}
				if v.splitterValue < minRatio {
					v.splitterValue = minRatio
				}
				if v.splitterValue > maxRatio {
					v.splitterValue = maxRatio
				}
			}
		case pointer.Release, pointer.Cancel:
			v.splitterActive = false
		}
	}

	return gio.Dimensions{Size: gtx.Constraints.Max}
}

// visLine 是一行可见文本的几何信息（由 Editor.Regions 提取）。
type visLine struct {
	baselineY int // 该行基线的 Y 坐标（视口坐标系）
	top       int // 行盒上沿
	bottom    int // 行盒下沿
}

// collectVisibleLines 在着色层遍历 regions 时顺带收集可见行几何：
// 相邻 region 基线相同视为同一行；基线变化即为新行开始。
func collectVisibleLines(lines []visLine, rg gvEditor.Region) []visLine {
	bl := rg.Bounds.Max.Y - rg.Baseline
	if n := len(lines); n > 0 && lines[n-1].baselineY == bl {
		if rg.Bounds.Min.Y < lines[n-1].top {
			lines[n-1].top = rg.Bounds.Min.Y
		}
		if rg.Bounds.Max.Y > lines[n-1].bottom {
			lines[n-1].bottom = rg.Bounds.Max.Y
		}
		return lines
	}
	return append(lines, visLine{
		baselineY: bl,
		top:       rg.Bounds.Min.Y,
		bottom:    rg.Bounds.Max.Y,
	})
}

// caretLineNumber 依据光标像素位置与其所在文档行号，
// 线性换算任意视口基线对应的文档行号（无换行模式下 1:1）。
func caretLineNumber(text string, caretRune int, caretY float32, baselineY int, pitch int) int {
	doc := 1 + strings.Count(string([]rune(text)[:minInt(caretRune, len([]rune(text)))]), "\n")
	if pitch <= 0 {
		return doc
	}
	return doc + int(math.Round((float64(baselineY)-float64(caretY))/float64(pitch)))
}

// editorLineCell returns the shared row cell for a baseline. The same geometry
// is used by the vendored editor for line-height selections and caret painting.
func editorLineCell(baseline, ascent, descent, pitch int) (top, bottom int) {
	if ascent < 0 {
		ascent = 0
	}
	if descent < 0 {
		descent = 0
	}
	contentHeight := ascent + descent
	if pitch < contentHeight {
		pitch = contentHeight
	}
	leadingTop := (pitch - contentHeight) / 2
	top = baseline - ascent - leadingTop
	return top, top + pitch
}

// paintCaretLineBand 绘制光标所在行的整行背景带（当前行高亮）。
// 行带以字体真实 ascent/descent 为锚点，并与选区、光标、行号共用行单元。
func (v *View) paintCaretLineBand(gtx gio.Context, th *theme.Theme, page *QueryPage) {
	if page == nil {
		return
	}
	caretPos, ascent, descent := page.Editor.CaretInfo()
	pitch := gtx.Sp(editorLinePitch)
	if pitch <= 0 {
		pitch = 1
	}
	// 首帧尚未完成编辑器排版时，使用接近 Consolas 的度量作为临时值；
	// 下一帧 CaretInfo 会提供真实字体度量。
	if ascent <= 0 {
		ascent = pitch * 3 / 4
	}
	if descent <= 0 {
		descent = pitch - ascent
	}
	bandTop, bandBot := editorLineCell(caretPos.Y, ascent, descent, pitch)
	// 行高亮带与选区背景共用 gvcode 的墨水居中修正量：选区围绕字形
	// 墨水带居中，行带若仍围绕字体盒居中会与选区形成双层错位。
	if s := page.Editor.InkShift(); s != 0 {
		bandTop -= s
		bandBot -= s
	}
	// 行带作为底层背景包裹光标与选区：外扩 1px 抵消取整噪声，
	// 保证选区/光标不会高出行带。
	bandTop--
	bandBot++

	band := color.NRGBA{
		R: theme.ColorSurfaceContainerHighest.R,
		G: theme.ColorSurfaceContainerHighest.G,
		B: theme.ColorSurfaceContainerHighest.B,
		A: 0x4D,
	}
	macro := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, band, clip.Rect{
		Min: image.Pt(0, bandTop),
		Max: image.Pt(gtx.Constraints.Max.X, bandBot),
	}.Op())
	macro.Stop().Add(gtx.Ops)
}

// layoutLineNumbers 渲染行号栏：
// 行号以编辑器首行字体基线为起点，按固定行距推进并扣除滚动偏移，
// 覆盖视口内所有行（含空行），与文本保持同一坐标系。
func (v *View) layoutLineNumbers(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	content := ""
	if page != nil {
		content = page.Editor.Text()
	}
	total := strings.Count(content, "\n") + 1
	digits := len(strconv.Itoa(total))
	width := gtx.Dp(12) + digits*gtx.Dp(8)
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	bg := func(gtx gio.Context) gio.Dimensions {
		if page == nil {
			return gio.Dimensions{}
		}
		// Repaint the active row after the gutter surface so its vertical cell
		// stays identical to the editor column.
		v.paintCaretLineBand(gtx, th, page)
		// 行距与编辑器 LineHeight 一致（见 paintCaretLineBand 内注释）。
		pitch := gtx.Sp(editorLinePitch)
		if pitch <= 0 {
			pitch = 1
		}

		// 行号栏先于右侧编辑器列布局，不能依赖本帧尚未更新的 CaretCoords。
		// 直接使用编辑器的内容滚动偏移和稳定的首行字体基线，首帧也能显示行号 1。
		scrollY := page.Editor.ScrollOff().Y
		viewportH := gtx.Constraints.Max.Y

		// 诊断：仅当关键几何量变化时打一行，覆盖行数/光标/偏移全貌。
		v.logGutterSnapshot(gtx, content, total, width, pitch, scrollY, viewportH)

		return v.drawGutterRows(gtx, th, content, total, width, pitch, scrollY)
	}
	return components.Background(gtx, theme.ColorSurface, bg)
}

// logGutterSnapshot 打印行号栏测算所需的关键量，用于诊断「序号与行数对不上」。
// 仅在任一关键量变化时记录一次，避免每帧刷屏。
func (v *View) logGutterSnapshot(gtx gio.Context, content string, total, width, pitch, scrollY, viewportH int) {
	// 提取可视区文本基线（真实文字几何），供与行号槽位逐一对比。
	bl := make([]int, 0, len(v.visLines))
	for _, l := range v.visLines {
		bl = append(bl, l.baselineY)
	}
	sig := fmt.Sprintf("%d|%d|%d|%d|%d|%d", total, width, pitch, scrollY, viewportH, len(bl))
	if sig == v.gutterSig {
		return
	}
	v.gutterSig = sig
	diag := fmt.Sprintf("[gutter] total=%d width=%d pitch=%d scrollY=%d viewportH=%d visLines=%v",
		total, width, pitch, scrollY, viewportH, bl)
	diagnostics.Editorf("%s", diag)
}

// gutterUnset 表示该行尚未推导出基线（位于可视区外或空白行待内插）。
const gutterUnset = -1 << 30

// medianInt 返回 xs 的中位数（空切片返回 0）。
func medianInt(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	return s[len(s)/2]
}

// lineNumberBaseline 返回行号在行号栏坐标系中的文字基线。
// labelBaseline 是单行标签从其顶部到基线的距离；Gio 的
// Dimensions.Baseline 则是从底部到基线的距离，调用方需先完成换算。
func lineNumberBaseline(insetTop, labelBaseline, line, pitch, scrollY int) int {
	return insetTop + labelBaseline + (line-1)*pitch - scrollY
}

// gutterBaselines 计算每个文档行在「编辑器列」坐标系里的视口基线 Y。
// 用「光标锚定的均匀网格」做骨架（caretY 为当前帧、无滞后，天然覆盖空行），
// 再用 visLines 与网格的偏差中位数做一次常量校正：把「光标所在行被上抬的
// 压缩量」吸收掉，使序号对齐到大多数文字的均匀网格上。
// 返回基线在编辑器列坐标系（画入行号栏时需再加 insetTop 换算到行号栏坐标系）。
func (v *View) gutterBaselines(content string, pitch, caretDoc, caretY int) []int {
	total := strings.Count(content, "\n") + 1
	grid := func(n int) int { return caretY + (n-caretDoc)*pitch }

	// 校正 = visLines 与网格的偏差中位数（吸收光标行压缩；空/少样本时退化为 0）。
	var corr []int
	for _, l := range v.visLines {
		d := caretDoc + int(math.Round(float64(l.baselineY-caretY)/float64(pitch)))
		if d < 1 || d > total {
			continue
		}
		corr = append(corr, l.baselineY-grid(d))
	}
	offset := medianInt(corr)

	bl := make([]int, total)
	for n := 1; n <= total; n++ {
		bl[n-1] = grid(n) + offset
	}
	return bl
}

// drawGutterRows 为视口内每个文档行绘制行号。
// 编辑器列的首行基线来自同字号标签的字体度量；每行按固定 pitch 推进，
// 再减去编辑器内容滚动偏移，从而与编辑器文字共享同一坐标系。
func (v *View) drawGutterRows(gtx gio.Context, th *theme.Theme, content string, total, width, pitch, scrollY int) gio.Dimensions {
	viewportH := gtx.Constraints.Max.Y

	for n := 1; n <= total; n++ {
		numStr := strconv.Itoa(n)
		lbl := material.Body1(th.Theme, numStr)
		lbl.Font = theme.CurrentEditorFont()
		lbl.TextSize = editorTextSize
		lbl.LineHeight = editorLinePitch
		lbl.LineHeightScale = 1
		lbl.Color = theme.ColorOnSurfaceVariant
		labelGtx := gtx
		labelGtx.Constraints.Min.X = 0
		labelGtx.Constraints.Max.X = width
		// 行号标签不能继承整块编辑器的高度约束，否则 Gio 会把标签
		// 拉伸到视口高度并把基线放到底部，字形随后被行号栏裁掉。
		labelGtx.Constraints.Min.Y = pitch
		labelGtx.Constraints.Max.Y = pitch
		// 度量一次取基线偏移。
		measure := op.Record(labelGtx.Ops)
		dims := lbl.Layout(labelGtx)
		measure.Stop()
		labelBaseline := dims.Size.Y - dims.Baseline
		// The gutter is laid out inside the same top inset as the editor, so
		// both columns now share one local row coordinate system.
		baseline := lineNumberBaseline(0, labelBaseline, n, pitch, scrollY)
		if baseline+dims.Baseline <= 0 || baseline-labelBaseline >= viewportH {
			continue
		}
		x := width - gtx.Dp(6) - dims.Size.X
		if x < 0 {
			x = 0
		}
		// 与覆盖层完全一致的绘制方式：用 op.Record 包住 offset+layout 再 Add，
		// 确保渲染到帧上（裸 Push/Pop 在 Background 宏内可能被吞掉导致不可见）。
		macro := op.Record(gtx.Ops)
		off := op.Offset(image.Pt(x, baseline-labelBaseline)).Push(gtx.Ops)
		lbl.Layout(labelGtx)
		off.Pop()
		macro.Stop().Add(gtx.Ops)
	}

	// 实绘诊断：确认行号确实被绘制、落在何处（仅几何变化时打一次）。
	drawnSig := fmt.Sprintf("%d|%d|%d|%d|%d|%d", total, width, viewportH, pitch, scrollY, len(v.visLines))
	if drawnSig != v.gutterDrawSig {
		v.gutterDrawSig = drawnSig
		cnt := 0
		var firstDesc string
		for n := 1; n <= total; n++ {
			baseline := gtx.Sp(editorLinePitch) + (n-1)*pitch - scrollY
			if baseline < 0 || baseline > viewportH {
				continue
			}
			cnt++
			if firstDesc == "" {
				firstDesc = fmt.Sprintf("n=%d baseline=%d x≈%d", n, baseline, width-gtx.Dp(6)-8)
			}
		}
		diagnostics.Editorf("[gutter-draw] drawn=%d first=%s size=(%d,%d) color=OnSurfaceVariant", cnt, firstDesc, width, viewportH)
	}
	return gio.Dimensions{Size: image.Pt(width, viewportH)}
}

func (v *View) processCompletionKeys(gtx gio.Context, page *QueryPage) {
	if page == nil {
		return
	}
	state := &page.Completion
	filters := []event.Filter{
		key.Filter{Focus: &page.Editor, Name: key.NameSpace, Required: key.ModShortcut},
	}
	if state.visible {
		filters = append(filters,
			key.Filter{Focus: &page.Editor, Name: key.NameUpArrow},
			key.Filter{Focus: &page.Editor, Name: key.NameDownArrow},
			key.Filter{Focus: &page.Editor, Name: key.NameTab},
			key.Filter{Focus: &page.Editor, Name: key.NameEnter},
			key.Filter{Focus: &page.Editor, Name: key.NameReturn},
			key.Filter{Focus: &page.Editor, Name: key.NameEscape},
		)
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameUpArrow:
			state.moveActive(-1)
		case key.NameDownArrow:
			state.moveActive(1)
		case key.NameTab, key.NameEnter, key.NameReturn:
			v.acceptCompletion(page, state.active)
		case key.NameEscape:
			state.visible = false
			state.count = 0
			state.suppressed = true
			state.lastText = page.Editor.Text()
			state.lastCaret, _ = page.Editor.Selection()
		case key.NameSpace:
			if ke.Modifiers.Contain(key.ModShortcut) {
				state.manual = true
				state.suppressed = false
				state.visible = true
			}
		}
	}
}

func (v *View) acceptCompletion(page *QueryPage, index int) {
	if page == nil || index < 0 || index >= page.Completion.count {
		return
	}
	state := &page.Completion
	item := state.items[index]
	caret, _ := page.Editor.Selection()
	start := state.context.StartRune
	if start < 0 || start > caret {
		start = caret
	}
	page.Editor.SetCaret(start, caret)
	// insertText 而不是 item.Text：模板候选在弹层里读的是缩写，落进文档的必须是整段
	// 正文（Text 保持缩写是因为高亮行、去重与「替换光标前那个词」全都按它算）。
	page.Editor.Insert(item.insertText())
	if item.Kind == completionFunction && strings.HasSuffix(item.Text, "()") {
		page.Editor.MoveCaret(-1, -1)
	}
	state.visible = false
	state.count = 0
	state.suppressed = true
	state.lastText = page.Editor.Text()
	state.lastCaret, _ = page.Editor.Selection()
	v.scheduleAliasParse(page, state.lastText)
	// 插入后立即请求重绘，让着色覆盖层同步显示新文本。
	if v.invalidate != nil {
		v.invalidate()
	}
}

func completionKindText(kind completionKind) string {
	switch kind {
	case completionKeyword:
		return "关键字"
	case completionFunction:
		return "函数"
	case completionTableKind:
		return "表"
	case completionColumnKind:
		return "字段"
	case completionSnippet:
		return snippetDetailPrefix
	default:
		return ""
	}
}

func (v *View) refreshCompletion(page *QueryPage) {
	if page == nil {
		return
	}
	text := page.Editor.Text()
	caret, _ := page.Editor.Selection()
	textChanged := text != page.Completion.lastText
	// 模板候选每帧从用户级副本取：副本本身只在读/写时换，这里只是抄一个切片头。
	// 方言按**本页签**的连接算，所以同一个模板在 MSSQL 页签出现、在 Oracle 页签不出现。
	page.Completion.snippets = v.snippetItems()
	page.Completion.snippetDialect = snippetDialectOf(v.profileForPage(page))
	if page.Completion.refresh(text, caret, v.currentCompletionCatalog(page)) && textChanged {
		v.scheduleAliasParse(page, text)
	}
}

func (v *View) layoutCompletionPopup(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil || !page.Completion.visible || page.Completion.count == 0 {
		return gio.Dimensions{}
	}
	state := &page.Completion
	visibleRows := state.count - state.first
	if visibleRows > completionPopupRows {
		visibleRows = completionPopupRows
	}
	if visibleRows <= 0 {
		return gio.Dimensions{}
	}
	// 指针是否停在某个候选行上：按下候选行时行的 Clickable 会抢走键盘焦点，
	// 需要据此把焦点按回编辑器（见函数末尾的 FocusCmd）。
	hoveredRow := false
	for i := 0; i < visibleRows; i++ {
		index := state.first + i
		if state.clicks[index].Clicked(gtx) {
			v.acceptCompletion(page, index)
			return gio.Dimensions{}
		}
		hoveredRow = hoveredRow || state.clicks[index].Hovered()
	}

	caret := page.Editor.CaretCoords()
	// Anchor the popup at the beginning of the identifier being completed,
	// matching SSMS where the candidate list starts beneath the typed token.
	x := int(caret.X) - completionPrefixWidth(gtx, state.context.Prefix)
	if x < 0 {
		x = 0
	}
	// CaretCoords is on the text baseline. Place the popup just below that
	// baseline so it never covers the current SQL line.
	y := int(caret.Y) + gtx.Dp(6)
	if y < 0 {
		y = 0
	}
	width := gtx.Dp(320)
	if maxWidth := gtx.Constraints.Max.X - x - gtx.Dp(4); maxWidth < width {
		width = maxWidth
	}
	if width < gtx.Dp(160) {
		x = gtx.Constraints.Max.X - gtx.Dp(160) - gtx.Dp(4)
		if x < 0 {
			x = 0
		}
		width = gtx.Dp(320)
		if available := gtx.Constraints.Max.X - x - gtx.Dp(4); available < width {
			width = available
		}
	}
	popupRowsHeight := gtx.Dp(unit.Dp(22 * visibleRows))
	if y+popupRowsHeight > gtx.Constraints.Max.Y {
		y = int(caret.Y) - popupRowsHeight - gtx.Dp(4)
		if y < 0 {
			y = 0
		}
	}
	if width <= 0 {
		return gio.Dimensions{}
	}

	popupGtx := gtx
	popupGtx.Constraints.Min = image.Pt(width, 0)
	height := gtx.Dp(unit.Dp(22*visibleRows + 4))
	if available := gtx.Constraints.Max.Y - y; available < height {
		height = available
	}
	popupGtx.Constraints.Max = image.Pt(width, height)
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	// 候选词按编辑器字体的大写高度（capHeight）做墨迹居中，8 行共用同一个修正量；
	// 换字体/字号/DPI 都无需重新调参。
	capH := components.CapHeightPx(gtx, th, theme.CurrentEditorFont(), editorTextSize)
	components.Card(popupGtx, theme.ColorSurfaceContainerHigh, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		var children [completionPopupRows]gio.FlexChild
		for i := 0; i < visibleRows; i++ {
			index := state.first + i
			children[i] = gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				// 三档走 components.OptionVisual，和下拉框/右键菜单同一份判定：
				// 静止档要有自己的底色（原先用卡片色铺底，行与浮层同色，鼠标划过
				// 什么反馈都没有），键盘当前项用主题色而不是中性 SecondaryContainer。
				selected := index == state.active
				bg, ink := components.OptionVisual(selected, state.clicks[index].Hovered())
				return state.clicks[index].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						// 行高自适应文字天然高度，避免固定 24dp 裁剪字形导致文字偏上。
						return gio.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(10), Right: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							item := state.items[index]
							// 基线对齐：左右不同字号的文字落在同一基线上，
							// 既消除左列偏上，也令候选词与右侧解释对齐。
							return components.InkCentered(gtx, capH, func(gtx gio.Context) gio.Dimensions {
								return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Baseline}.Layout(gtx,
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										label := material.Body1(th.Theme, item.Text)
										label.Font = theme.CurrentEditorFont()
										label.TextSize = editorTextSize
										label.Color = ink
										label.MaxLines = 1
										return label.Layout(gtx)
									}),
									// 占满 Flex 分配的剩余宽度，把右侧解释文本推到行最右
									//（Flex 以子项「返回尺寸」推进主轴，返回不足会贴在文本后）。
									gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
										return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
									}),
									gio.Rigid(func(gtx gio.Context) gio.Dimensions {
										detail := item.Detail
										if detail == "" {
											detail = completionKindText(item.Kind)
										}
										label := material.Body1(th.Theme, detail)
										label.Color = theme.ColorOutline
										label.TextSize = unit.Sp(10.5)
										label.MaxLines = 1
										return label.Layout(gtx)
									}),
								)
							})
						})
					})
				})
			})
		}
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx, children[:visibleRows]...)
	})
	if hoveredRow {
		// 行的 Clickable 在**按下**时就把键盘焦点抢到自己身上（vendored widget 的
		// KindPress 分支），而本模块「编辑器失去焦点即收起浮层」的规则会在 Release
		// 到来前把浮层连同行的命中区一起撤掉——鼠标点击候选词因此永远完不成。
		// 指针落在候选行上时把焦点按回编辑器：命令按入队顺序在 Router.Frame 生效，
		// 本条排在行的抢占之后，于是整次按下-松开浮层都存活，点完也能直接接着打字。
		gtx.Execute(key.FocusCmd{Tag: &page.Editor})
	}
	return gio.Dimensions{}
}

// vCenterLabel 把 widget 在 rowH 像素高度内按实测尺寸垂直居中绘制，
// 返回高度为 rowH（供 Flex 交叉轴对齐），保证文字真正上下居中且不裁剪。
// 注意偏移变换必须先 Push 再回放宏、随后立即 Pop；若用 defer 会在内容
// 回放之后才压栈，导致居中偏移完全失效。
func vCenterLabel(gtx gio.Context, rowH int, w gio.Widget) gio.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	offY := (rowH - dims.Size.Y) / 2
	if offY < 0 {
		offY = 0
	}
	if offY != 0 {
		trans := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		trans.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return gio.Dimensions{Size: image.Pt(dims.Size.X, rowH)}
}

func completionPrefixWidth(gtx gio.Context, prefix string) int {
	if prefix == "" {
		return 0
	}
	latin := gtx.Sp(unit.Sp(7.2))
	wide := gtx.Sp(unit.Sp(12.5))
	width := 0
	for _, r := range prefix {
		if r < 0x80 {
			width += latin
		} else {
			width += wide
		}
	}
	return width
}

func (v *View) layoutEditor(gtx gio.Context, th *theme.Theme) (dims gio.Dimensions) {
	page := v.currentPage()
	if page == nil {
		return v.layoutEmptyEditorArea(gtx, th)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnostics.Editorf("[gvcode] layout panic value=%v text_len=%d constraints=%v stack=%s",
				recovered, len([]rune(page.Editor.Text())), gtx.Constraints, debug.Stack())
			dims = gio.Dimensions{Size: gtx.Constraints.Max}
		}
	}()
	page.Editor.LineHeight = theme.CurrentEditorLineHeight()
	page.Editor.WrapLine = theme.CurrentEditorWordWrap()
	page.Editor.UpdateTextStyles(v.gvcodeStyles(gtx, th, page))
	v.processCompletionKeys(gtx, page)
	if !gtx.Focused(&page.Editor) {
		page.Completion.visible = false
		page.Completion.count = 0
	}
	// 登记为「最近的输入框」：点过执行/停止/导出这类动作控件后焦点回到这里，
	// F5 与 Ctrl+Space 不必先点一次编辑器才生效。
	components.KeepFocusHome(gtx, &page.Editor)
	return components.Background(gtx, theme.ColorEditorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				// Put the gutter and editor inside the same vertical insets. Their
				// local origins then refer to the same row cell.
				return gio.Inset{Top: editorInsetTop, Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
						gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
							return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
								return gio.Stack{}.Layout(gtx,
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										// 当前行高亮带：最底层绘制，跟随光标所在行。
										v.paintCaretLineBand(gtx, th, page)
										return gio.Dimensions{}
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										gtx.Constraints.Min = gtx.Constraints.Max
										ed := gvcode.NewEditor(th.Theme, &page.Editor)
										ed.Font = theme.CurrentEditorFont()
										ed.TextSize = editorTextSize
										ed.LineHeight = editorLinePitch
										ed.LineHeightScale = 1
										ed.LineNumberGutter = unit.Dp(12)
										ed.Color = theme.ColorOnSurface
										ed.SelectionColor = theme.ColorTextSelection
										ed.LineHighlightColor = color.NRGBA{A: 0}
										dims := ed.Layout(gtx)
										info := page.Editor.DebugInfo()
										sig := fmt.Sprintf("%q|%+v|%v", page.Title, info, dims.Size)
										if sig != v.editorDiagSig {
											v.editorDiagSig = sig
											diagnostics.Editorf("[gvcode] frame page=%q text_len=%d lines=%d glyphs=%d styles=%d view=%v full=%v scroll=%v painted_lines=%d painted_glyphs=%d spans=%d zero_material_spans=%d paint_call=%t text_material_zero=%t shaper=%t paint_viewport=%v padding=%v dims=%v",
												page.Title, info.TextLen, info.LineCount, info.GlyphCount, info.StyleCount,
												info.ViewSize, info.FullSize, info.ScrollOff, info.PaintedLines, info.PaintedGlyphs,
												info.PaintedSpans, info.ZeroMaterialSpans, info.PaintCallRecorded, info.TextMaterialZero,
												info.ShaperPresent, info.PaintViewport, info.PaintPadding, dims.Size)
										}
										return dims
									}),
									// 点击空白处关闭补全：此层必须先于候选行注册（Stack 中
									// 靠后者为命中最前层），让行内点击确定地命中小节点的
									// Clickable；PassOp 保证编辑器区域的按下事件继续向后
									// 传递以正常移动光标。
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										if !page.Completion.visible {
											return gio.Dimensions{}
										}
										defer pointer.PassOp{}.Push(gtx.Ops).Pop()
										defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
										event.Op(gtx.Ops, &v.completionDismissTag)
										for {
											e, ok := gtx.Event(pointer.Filter{Target: &v.completionDismissTag, Kinds: pointer.Press})
											if !ok {
												break
											}
											if _, ok := e.(pointer.Event); ok {
												page.Completion.visible = false
												page.Completion.count = 0
											}
										}
										return gio.Dimensions{Size: gtx.Constraints.Max}
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										v.refreshCompletion(page)
										return v.layoutCompletionPopup(gtx, th, page)
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										return v.layoutEditorVerticalScrollbar(gtx, th, page)
									}),
									gio.Stacked(func(gtx gio.Context) gio.Dimensions {
										return v.layoutEditorHorizontalScrollbar(gtx, th, page)
									}),
								)
							})
						}),
					)
				})
			}),
		)
	})
}

func scrollbarRange(offset, minOffset, maxOffset, viewport int) (float32, float32, float32, bool) {
	if viewport <= 0 || maxOffset <= minOffset {
		return 0, 1, 0, false
	}
	total := float32(maxOffset - minOffset + viewport)
	start := float32(offset-minOffset) / total
	end := float32(offset-minOffset+viewport) / total
	if start < 0 {
		start = 0
	}
	if end > 1 {
		end = 1
	}
	return start, end, float32(maxOffset - minOffset), true
}

func (v *View) layoutEditorVerticalScrollbar(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil {
		return gio.Dimensions{}
	}
	bounds := page.Editor.ScrollBounds()
	off := page.Editor.ScrollOff()
	start, end, travel, ok := scrollbarRange(off.Y, bounds.Min.Y, bounds.Max.Y, gtx.Constraints.Max.Y)
	if !ok {
		return gio.Dimensions{}
	}
	style := material.Scrollbar(th.Theme, &page.EditorVScroll)
	style.Track.Color = theme.ColorSurfaceContainerHigh
	style.Indicator.Color = theme.ColorOutline
	style.Indicator.HoverColor = theme.ColorPrimary
	width := gtx.Dp(style.Width())
	if width <= 0 {
		return gio.Dimensions{}
	}
	bar := gtx
	bar.Constraints.Min = image.Pt(width, gtx.Constraints.Max.Y)
	bar.Constraints.Max = bar.Constraints.Min
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-width, 0)).Push(gtx.Ops).Pop()
	dims := style.Layout(bar, gio.Vertical, start, end)
	if delta := page.EditorVScroll.ScrollDistance(); delta != 0 {
		page.Editor.ScrollRel(0, int(math.Round(float64(delta*travel))))
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (v *View) layoutEditorHorizontalScrollbar(gtx gio.Context, th *theme.Theme, page *QueryPage) gio.Dimensions {
	if page == nil {
		return gio.Dimensions{}
	}
	if theme.CurrentEditorWordWrap() {
		return gio.Dimensions{}
	}
	bounds := page.Editor.ScrollBounds()
	off := page.Editor.ScrollOff()
	start, end, travel, ok := scrollbarRange(off.X, bounds.Min.X, bounds.Max.X, gtx.Constraints.Max.X)
	if !ok {
		return gio.Dimensions{}
	}
	style := material.Scrollbar(th.Theme, &page.EditorHScroll)
	style.Track.Color = theme.ColorSurfaceContainerHigh
	style.Indicator.Color = theme.ColorOutline
	style.Indicator.HoverColor = theme.ColorPrimary
	height := gtx.Dp(style.Width())
	if height <= 0 {
		return gio.Dimensions{}
	}
	bar := gtx
	bar.Constraints.Min = image.Pt(gtx.Constraints.Max.X, height)
	bar.Constraints.Max = bar.Constraints.Min
	defer op.Offset(image.Pt(0, gtx.Constraints.Max.Y-height)).Push(gtx.Ops).Pop()
	dims := style.Layout(bar, gio.Horizontal, start, end)
	if delta := page.EditorHScroll.ScrollDistance(); delta != 0 {
		page.Editor.ScrollRel(int(math.Round(float64(delta*travel))), 0)
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

// resultFooterText 是结果框底部状态带的左、右两段文案。
//
// 左端是「最近一次动作」的反馈（查询完成 / 已导出 / 已复制 / 截断提示），右端是常驻的
// 行数耗时统计。旧实现让两者互斥——**有结果行时整条状态带只画统计**，于是「已导出:
// 路径」这类反馈在这个没有 toast 的模块里根本看不见；抽成纯函数是为了让闸门能断
// 「两段同时给出来」这件事，而不是靠肉眼看屏幕。
func resultFooterText(page *QueryPage) (left, right string) {
	if page == nil {
		return "", ""
	}
	summary := fmt.Sprintf("共 %d 行 | 耗时: %dms", page.ResultRows, page.Duration.Milliseconds())
	if page.Grid != nil && page.Grid.FilterActive() {
		// 列筛选只影响视图，所以总数照旧报 M、另报命中 N：只报 N 会让人
		// 以为结果集变小了，而导出拿到的仍然是 M 行。
		summary = fmt.Sprintf("共 %d 行 · 命中 %d | 耗时: %dms", page.ResultRows, page.Grid.VisibleRows(), page.Duration.Milliseconds())
	}
	status := strings.TrimSpace(page.Status)
	if status == "" {
		return summary, ""
	}
	if page.ResultRows == 0 {
		// 没有结果行时右端重复一句「共 0 行」只是噪音。
		return status, ""
	}
	return status, summary
}

func (v *View) layoutResult(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	// 结果工具栏内容较窄时，结果卡片会被压缩到左侧，剩余区域无法显示结果表格。
	// 强制使用父容器的可用宽度，让结果窗口与编辑器保持同宽。
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	page := v.currentPage()
	if page == nil || page.Grid == nil {
		return gio.Dimensions{Size: gtx.Constraints.Max}
	}
	return components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutResultBand(gtx, th) }),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				if v.currentPage().ShowMessage {
					return gio.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, v.currentPage().Status)
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					})
				}
				return v.currentPage().Grid.Layout(gtx, th)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				left, right := resultFooterText(page)
				dims := components.Background(gtx, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(theme.StatusBarHeight)
					if gtx.Constraints.Max.X > 0 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return gio.Inset{Left: theme.Pad8, Right: theme.Pad8}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
							gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
								// 状态文案可能很长（截断提示带一整句怎么改设置），
								// 让它独占弹性宽度并按单行省略，右端的统计不被顶掉。
								lbl := material.Body1(th.Theme, left)
								lbl.Color = theme.ColorOnSurfaceVariant
								lbl.TextSize = theme.FontCaption
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
							gio.Rigid(func(gtx gio.Context) gio.Dimensions {
								if right == "" {
									return gio.Dimensions{}
								}
								lbl := material.Body1(th.Theme, right)
								lbl.Color = theme.ColorOnSurfaceVariant
								lbl.TextSize = theme.FontCaption
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
						)
					})
				})
				components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, 1))
				return dims
			}),
		)
	})
}

// layoutResultBand 是结果框的头部条带：页签、结果集导航、导出与收起/展开按钮。
// 展开态由 layoutResult 排在表格上方，收起态由 layoutEditorAndResult 单独取用，
// 所以收起时这条带子仍然在窗口底部，展开按钮始终点得到。
// 行数标签也在这里刷新——收起态不走 layoutResult，放那边就会停在旧行数。
func (v *View) layoutResultBand(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentPage()
	// 导航控件的可交互状态每帧从当前页派生：结果集是执行完才冒出来的，
	// 记账在点击处就会在「执行 → 换页签 → 换回来」之后留下一份过期副本。
	showSetSel := page != nil && len(page.ResultSets) >= 2
	// 文案走唯一来源：这里每帧重写，绝不能自己拼一个不带截断标记的版本。
	if v.ResultTab != nil {
		v.ResultTab.Label = resultTabLabel(page)
	}
	// 两个页签的选中态由 page.ShowMessage **派生**，不靠点击处各自记账：
	// 原先 applyResult 只写一次（ResultTab=true / MessageTab=false），点「执行消息」
	// 只翻 ShowMessage 不动这两个标志位，于是那个页签的选中态从来没亮过。
	if page != nil {
		if v.ResultTab != nil {
			v.ResultTab.Selected = !page.ShowMessage
		}
		if v.MessageTab != nil {
			v.MessageTab.Selected = page.ShowMessage
		}
		if v.ResultPrev != nil {
			v.ResultPrev.Disabled = len(page.ResultSets) < 2
		}
		if v.ResultNext != nil {
			v.ResultNext.Disabled = len(page.ResultSets) < 2
		}
		if v.ResultSetSel != nil {
			// 候选每帧重灌：下拉里那一行要报行数、「已截断」和来源语句，这些只有
			// 执行完才知道。ActiveResultSet 由 applyResults 与 setActiveResultSet
			// 保证在范围内，越界时 SelectBox 自己回落到第一行。
			v.ResultSetSel.Options = resultSetOptions(page.ResultSets)
			v.ResultSetSel.Selected = page.ActiveResultSet
			v.ResultSetSel.Width = unit.Dp(200)
		}
	}
	return components.Band(gtx, theme.PaneTabHeight, theme.ColorSurfaceContainer, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.ResultTab == nil {
							return gio.Dimensions{}
						}
						return v.ResultTab.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.ResultPrev == nil {
							return gio.Dimensions{}
						}
						return v.ResultPrev.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						// 少于两个结果集时不画下拉：只有一行候选、且那一行说的就是
						// 正在看的结果——这是一颗结构上动不了的死控件（§6.6.4 同形）。
						if v.ResultSetSel == nil || !showSetSel {
							return gio.Dimensions{}
						}
						return v.ResultSetSel.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(2)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.ResultNext == nil {
							return gio.Dimensions{}
						}
						return v.ResultNext.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.MessageTab == nil {
							return gio.Dimensions{}
						}
						return v.MessageTab.Layout(gtx, th)
					}),
				)
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.ExportFormat == nil {
							return gio.Dimensions{}
						}
						v.ExportFormat.Width = unit.Dp(64)
						return v.ExportFormat.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						// 口径 ①：导出在飞（已经离开保存框）时这一格**换成**「取消导出」，
						// 不是并排长出第二颗——与事务那两颗、结果条上的收起/展开同一条规矩。
						// 保存框阶段不换：那颗 Cancel 是操作系统窗口自己的（未闭合 ②）。
						if v.exportRunning && !v.exportPicking.Load() {
							if v.CancelExport == nil {
								return gio.Dimensions{}
							}
							return v.CancelExport.Layout(gtx, th)
						}
						if v.ExportResult == nil {
							return gio.Dimensions{}
						}
						return v.ExportResult.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						if v.resultCollapse == nil {
							return gio.Dimensions{}
						}
						return v.resultCollapse.Layout(gtx, th)
					}),
				)
			}),
		)
	})
}
