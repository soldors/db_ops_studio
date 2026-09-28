package api_client

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	gio "gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/components"
	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

type kvEditorRow struct {
	enabled widget.Bool
	key     widget.Editor
	value   widget.Editor
	remove  *components.IconButton
}

// favoriteRow 是抽屉里一行请求收藏的交互状态。
type favoriteRow struct {
	click  widget.Clickable
	remove *components.IconButton
}

type requestTab struct {
	ID      string
	Title   string
	EnvName string
	Method  string
	URL     widget.Editor
	Params  []*kvEditorRow
	Headers []*kvEditorRow

	BodyMode  *components.SelectBox
	Body      widget.Editor
	AuthMode  *components.SelectBox
	Auth      AuthConfig
	AuthToken widget.Editor
	AuthUser  widget.Editor
	AuthPass  widget.Editor
	AuthKey   widget.Editor
	AuthValue widget.Editor

	requestSection  int
	responseSection int
	response        ResponseData
	responseEditor  widget.Editor
	responseKey     string
	running         bool
	cancel          context.CancelFunc
}

type apiResult struct {
	tabID string
	data  ResponseData
	err   error
}

type sessionHistory struct {
	At         time.Time
	Method     string
	URL        string
	EnvName    string
	StatusCode int
	Duration   time.Duration
}

// View is the API debugger page. Request state is kept per tab; only the
// active tab is projected into the compact toolbar.
type View struct {
	Env    *components.SelectBox
	Method *components.SelectBox
	Send   *components.IconButton
	Stop   *components.IconButton
	Star   *components.IconButton
	NewTab *components.Chip

	requestTabs   []*requestTab
	tabChips      map[string]*components.Chip
	active        int
	profiles      []config.ConnectionProfile
	client        *Client
	results       chan apiResult
	invalidate    func()
	status        string
	history       []sessionHistory
	copyPending   string
	copyButton    *components.IconButton
	historyBtn    *components.IconButton
	clearHistory  *components.IconButton
	historyOpen   bool
	historyClicks []widget.Clickable

	favorites       []SavedRequest
	favoritesLoaded bool
	favoritesErr    string
	favRows         []*favoriteRow

	BodyTab      *components.Chip
	HeadersTab   *components.Chip
	ParamsTab    *components.Chip
	AuthTab      *components.Chip
	PrettyTab    *components.Chip
	RawTab       *components.Chip
	ResponseHead *components.Chip
	CookiesTab   *components.Chip
	TimingTab    *components.Chip
	RequestTab   *components.Chip
	AddParam     *components.IconButton
	AddHeader    *components.IconButton

	requestSplitter float32
	ctx             context.Context
	cancel          context.CancelFunc
	closeOnce       sync.Once
}

// StatusText 底部状态栏实时状态。
func (v *View) StatusText() string {
	if strings.TrimSpace(v.status) != "" {
		return "API调试 | " + v.status
	}
	env := ""
	// v.active 是页签下标，v.profiles 是资产列表下标，两者条数与顺序毫无关系：
	// 拿前者索引后者，状态栏会报出一个和当前页无关的环境名。按页签自己记的
	// EnvName 找，才是这一页真正发往的环境。
	if page := v.currentTab(); page != nil {
		if p := v.profileByName(page.EnvName); p != nil && p.Name != "" {
			env = " | 环境: " + p.Name
		}
	}
	return "API调试 | 就绪" + env
}

func NewView() *View {
	v := &View{
		Env:             components.NewSelectBox(nil, icons.IconNetwork),
		Method:          components.NewSelectBox([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"}, ""),
		Send:            components.NewIconButton(icons.IconSend, "发送请求 (Ctrl+Enter)"),
		Stop:            components.NewIconButton(icons.IconStop, "停止请求"),
		Star:            components.NewIconButton(icons.IconStar, "收藏当前请求"),
		NewTab:          components.NewChip("", icons.IconPlus),
		BodyTab:         components.NewChip("Body", ""),
		HeadersTab:      components.NewChip("Headers", ""),
		ParamsTab:       components.NewChip("Params", ""),
		AuthTab:         components.NewChip("Auth", ""),
		PrettyTab:       components.NewChip("Pretty", ""),
		RawTab:          components.NewChip("Raw", ""),
		ResponseHead:    components.NewChip("Headers", ""),
		CookiesTab:      components.NewChip("Cookies", ""),
		TimingTab:       components.NewChip("Timing", ""),
		RequestTab:      components.NewChip("Request", ""),
		AddParam:        components.NewIconButton(icons.IconPlus, "添加参数"),
		AddHeader:       components.NewIconButton(icons.IconPlus, "添加请求头"),
		copyButton:      components.NewIconButton(icons.IconFile, "复制响应"),
		historyBtn:      components.NewIconButton(icons.IconFile, "会话历史"),
		clearHistory:    components.NewIconButton(icons.IconTrash, "清空历史"),
		client:          NewClient(),
		results:         make(chan apiResult, 8),
		tabChips:        make(map[string]*components.Chip),
		requestSplitter: 0.48,
	}
	v.ctx, v.cancel = context.WithCancel(context.Background())
	v.Env.Highlight = true
	v.Method.Selected = 0
	v.Env.OnOpen = func() {
		v.Method.Close()
		if page := v.currentTab(); page != nil {
			page.BodyMode.Close()
			page.AuthMode.Close()
		}
	}
	v.Method.OnOpen = func() {
		v.Env.Close()
		if page := v.currentTab(); page != nil {
			page.BodyMode.Close()
			page.AuthMode.Close()
		}
	}
	v.NewTab.OnClick = v.addTab
	v.Env.OnChange = func(index int) {
		if page := v.currentTab(); page != nil && index >= 0 && index < len(v.Env.Options) {
			page.EnvName = v.Env.Options[index]
			v.status = "环境已切换: " + page.EnvName
		}
	}
	v.Method.OnChange = func(index int) {
		if page := v.currentTab(); page != nil && index >= 0 && index < len(v.Method.Options) {
			page.Method = v.Method.Options[index]
		}
	}
	v.Send.OnClick = v.sendCurrent
	v.Stop.OnClick = v.stopCurrent
	v.copyButton.OnClick = func() {
		if page := v.currentTab(); page != nil {
			v.copyPending = v.responseText(page)
		}
	}
	v.historyBtn.OnClick = func() { v.historyOpen = !v.historyOpen }
	v.clearHistory.OnClick = func() { v.history = nil; v.historyClicks = nil; v.status = "会话历史已清空" }
	v.Star.OnClick = v.toggleFavorite
	v.AddParam.OnClick = func() {
		if page := v.currentTab(); page != nil {
			page.Params = append(page.Params, newKVRow(v.removeParam))
		}
	}
	v.AddHeader.OnClick = func() {
		if page := v.currentTab(); page != nil {
			page.Headers = append(page.Headers, newKVRow(v.removeHeader))
		}
	}
	v.BodyTab.OnClick = func() { v.setRequestSection(0) }
	v.HeadersTab.OnClick = func() { v.setRequestSection(1) }
	v.ParamsTab.OnClick = func() { v.setRequestSection(2) }
	v.AuthTab.OnClick = func() { v.setRequestSection(3) }
	v.PrettyTab.OnClick = func() { v.setResponseSection(0) }
	v.RawTab.OnClick = func() { v.setResponseSection(1) }
	v.ResponseHead.OnClick = func() { v.setResponseSection(2) }
	v.CookiesTab.OnClick = func() { v.setResponseSection(3) }
	v.TimingTab.OnClick = func() { v.setResponseSection(4) }
	v.RequestTab.OnClick = func() { v.setResponseSection(5) }
	v.addTab()
	return v
}

func newKVRow(remove func(*kvEditorRow)) *kvEditorRow {
	row := &kvEditorRow{remove: components.NewIconButton(icons.IconTrash, "删除这一行")}
	row.enabled.Value = true
	row.key.SingleLine = true
	row.value.SingleLine = true
	row.remove.OnClick = func() { remove(row) }
	return row
}

// newKVRowWith 用已保存的键值对建一行编辑器。
func newKVRowWith(kv KV, remove func(*kvEditorRow)) *kvEditorRow {
	row := newKVRow(remove)
	row.enabled.Value = kv.Enabled
	row.key.SetText(kv.Key)
	row.value.SetText(kv.Value)
	return row
}

func (v *View) removeParam(target *kvEditorRow) {
	if page := v.currentTab(); page != nil {
		page.Params = removeKV(page.Params, target)
	}
}

func (v *View) removeHeader(target *kvEditorRow) {
	if page := v.currentTab(); page != nil {
		page.Headers = removeKV(page.Headers, target)
	}
}

func removeKV(rows []*kvEditorRow, target *kvEditorRow) []*kvEditorRow {
	for i, row := range rows {
		if row == target {
			return append(rows[:i], rows[i+1:]...)
		}
	}
	return rows
}

// apiTabIDSeq 给请求页签兜一个单调剂数：本机实测连续两次 time.Now().UnixNano() 返回
// 同一个数（Windows 时钟粒度粗于一次建页的耗时），只靠时间戳会造出两页同 ID，
// 而 closeTab/switchTab 都按 ID 取第一个匹配——关掉的是另一页，切过去的也是另一页。
// 同一手法先例见 sql_query/view.go:2591 的 pageIDSeq。
var apiTabIDSeq atomic.Uint64

func (v *View) addTab() {
	index := len(v.requestTabs) + 1
	page := &requestTab{
		ID:       fmt.Sprintf("api_%d_%d", time.Now().UnixNano(), apiTabIDSeq.Add(1)),
		Title:    "Request" + strconv.Itoa(index),
		Method:   http.MethodGet,
		BodyMode: components.NewSelectBox(bodyModeOptions, ""),
		AuthMode: components.NewSelectBox(authModeOptions, ""),
		Auth:     AuthConfig{Mode: AuthInherit},
	}
	page.URL.SingleLine = true
	page.Body.SingleLine = false
	page.Body.HorizontalScroll = !theme.CurrentEditorWordWrap()
	page.Body.WrapPolicy = theme.CurrentEditorWrapPolicy()
	page.BodyMode.Selected = 0
	page.AuthMode.Selected = 0
	page.BodyMode.OnOpen = func() { v.Env.Close(); v.Method.Close(); page.AuthMode.Close() }
	page.AuthMode.OnOpen = func() { v.Env.Close(); v.Method.Close(); page.BodyMode.Close() }
	v.requestTabs = append(v.requestTabs, page)
	v.active = len(v.requestTabs) - 1
	chip := components.NewChip(page.Title, icons.IconNavApi)
	chip.Closeable = true
	chip.Selected = true
	chip.OnClick = func() { v.switchTab(page.ID) }
	chip.OnClose = func() { v.closeTab(page.ID) }
	v.tabChips[page.ID] = chip
	v.syncToolbar()
}

func (v *View) closeTab(id string) {
	if len(v.requestTabs) <= 1 {
		return
	}
	for i, page := range v.requestTabs {
		if page.ID != id {
			continue
		}
		if page.cancel != nil {
			page.cancel()
		}
		v.requestTabs = append(v.requestTabs[:i], v.requestTabs[i+1:]...)
		delete(v.tabChips, id)
		// 删掉左边的页签会把后面所有页签整体左移一格，活动页下标不跟着退就会指到
		// 右边邻页：编辑器正文、URL、响应面板全按错的 currentTab() 换掉，用户写到
		// 一半的那个请求从屏上消失。下面那条夹取只在删的正是尾格时才碰巧对。
		if i < v.active {
			v.active--
		}
		if v.active >= len(v.requestTabs) {
			v.active = len(v.requestTabs) - 1
		}
		v.syncToolbar()
		return
	}
}

func (v *View) switchTab(id string) {
	for i, page := range v.requestTabs {
		if page.ID == id {
			v.active = i
			v.syncToolbar()
			return
		}
	}
}

func (v *View) currentTab() *requestTab {
	if v.active < 0 || v.active >= len(v.requestTabs) {
		return nil
	}
	return v.requestTabs[v.active]
}

func (v *View) syncProfiles() {
	v.profiles = config.ProfilesByType(config.ProfileAPI)
	options := config.ProfileNames(v.profiles)
	if len(options) == 0 {
		options = []string{"(未配置 API 环境)"}
	}
	v.Env.Options = options
	page := v.currentTab()
	if page == nil {
		return
	}
	for i, option := range options {
		if option == page.EnvName {
			v.Env.Selected = i
			return
		}
	}
	if page.EnvName == "" && len(options) > 0 {
		page.EnvName = options[0]
	}
	if v.Env.Selected >= len(options) {
		v.Env.Selected = 0
	}
}

func (v *View) syncToolbar() {
	page := v.currentTab()
	for i := range v.requestTabs {
		if chip := v.tabChips[v.requestTabs[i].ID]; chip != nil {
			chip.Selected = i == v.active
		}
	}
	if page == nil {
		return
	}
	for i, method := range v.Method.Options {
		if method == page.Method {
			v.Method.Selected = i
			break
		}
	}
	v.BodyTab.Selected = page.requestSection == 0
	v.HeadersTab.Selected = page.requestSection == 1
	v.ParamsTab.Selected = page.requestSection == 2
	v.AuthTab.Selected = page.requestSection == 3
	v.PrettyTab.Selected = page.responseSection == 0
	v.RawTab.Selected = page.responseSection == 1
	v.ResponseHead.Selected = page.responseSection == 2
	v.CookiesTab.Selected = page.responseSection == 3
	v.TimingTab.Selected = page.responseSection == 4
	v.RequestTab.Selected = page.responseSection == 5
	v.Send.Disabled = page.running
	v.Stop.Disabled = !page.running
	v.Star.Active = indexOfName(v.favorites, favoriteNameFor(page.Method, page.URL.Text())) >= 0
	v.Star.Hint = "收藏当前请求"
	if v.Star.Active {
		v.Star.Hint = "取消收藏"
	}
}

func (v *View) setRequestSection(section int) {
	if page := v.currentTab(); page != nil {
		page.requestSection = section
		v.syncToolbar()
	}
}

func (v *View) setResponseSection(section int) {
	if page := v.currentTab(); page != nil {
		page.responseSection = section
		v.syncToolbar()
	}
}

func (v *View) SetInvalidate(fn func()) { v.invalidate = fn }

func (v *View) Shutdown(ctx context.Context) error {
	v.closeOnce.Do(func() {
		if v.cancel != nil {
			v.cancel()
		}
		for _, page := range v.requestTabs {
			if page != nil && page.cancel != nil {
				page.cancel()
			}
		}
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func (v *View) Layout(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	v.syncProfiles()
	v.ensureFavorites()
	v.drainResults()
	if v.copyPending != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(v.copyPending))})
		v.status = "响应已复制"
		v.copyPending = ""
	}
	v.syncToolbar()
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutTabs(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutToolbar(gtx, th) }),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutMain(gtx, th) }),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutStatus(gtx, th) }),
	)
}

func (v *View) layoutTabs(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		children := make([]gio.FlexChild, 0, len(v.requestTabs)*2+1)
		for _, page := range v.requestTabs {
			chip := v.tabChips[page.ID]
			if chip == nil {
				continue
			}
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return chip.Layout(gtx, th) }))
			children = append(children, gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout))
		}
		children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.NewTab.Layout(gtx, th) }))
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
	})
}

func (v *View) layoutToolbar(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentTab()
	if page == nil {
		return gio.Dimensions{}
	}
	return components.Band(gtx, theme.ToolbarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
		return v.layoutToolbarContent(gtx, th, page)
	})
}

func (v *View) layoutToolbarContent(gtx gio.Context, th *theme.Theme, page *requestTab) gio.Dimensions {
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { v.Env.Width = unit.Dp(190); return v.Env.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.historyBtn.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { v.Method.Width = unit.Dp(86); return v.Method.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return v.layoutEditorBox(gtx, th, &page.URL, "请求 URL", 30, false)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(6)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Star.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Send.Layout(gtx, th) }),
		gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.Stop.Layout(gtx, th) }),
	)
}

func (v *View) layoutMain(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.historyOpen {
		if gtx.Constraints.Max.X < gtx.Dp(850) {
			return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
				gio.Rigid(v.layoutHistoryAboveEditor(th)),
				gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
				gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutMainContent(gtx, th) }),
			)
		}
		return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutHistory(gtx, th) }),
			gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutMainContent(gtx, th) }),
		)
	}
	return v.layoutMainContent(gtx, th)
}

// layoutHistoryAboveEditor 是窄窗口下的抽屉：此时它横在编辑器上方，
// 必须限高，否则两条 Flexed 列表会把请求/响应面板挤成 0 高。
func (v *View) layoutHistoryAboveEditor(th *theme.Theme) gio.Widget {
	return func(gtx gio.Context) gio.Dimensions {
		if cap := gtx.Dp(260); gtx.Constraints.Max.Y > cap {
			gtx.Constraints.Max.Y = cap
		}
		return v.layoutHistory(gtx, th)
	}
}

func (v *View) layoutMainContent(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if gtx.Constraints.Max.X < gtx.Dp(850) {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Flexed(v.requestSplitter, func(gtx gio.Context) gio.Dimensions { return v.layoutRequest(gtx, th) }),
			gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
			gio.Flexed(1-v.requestSplitter, func(gtx gio.Context) gio.Dimensions { return v.layoutResponse(gtx, th) }),
		)
	}
	return gio.Flex{Axis: gio.Horizontal}.Layout(gtx,
		gio.Flexed(v.requestSplitter, func(gtx gio.Context) gio.Dimensions { return v.layoutRequest(gtx, th) }),
		gio.Flexed(1-v.requestSplitter, func(gtx gio.Context) gio.Dimensions { return v.layoutResponse(gtx, th) }),
	)
}

func (v *View) layoutHistory(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(210)
	gtx.Constraints.Max.X = gtx.Constraints.Min.X
	return components.Card(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutFavorites(gtx, th) }),
			gio.Rigid(v.layoutDrawerDivider),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions { return v.layoutRecentHistory(gtx, th) }),
		)
	})
}

// layoutDrawerTitle 抽屉分区标题行，action 为可选的右上角图标按钮。
func (v *View) layoutDrawerTitle(gtx gio.Context, th *theme.Theme, title string, action *components.IconButton) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(8), Top: unit.Dp(8), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		children := []gio.FlexChild{
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				lbl := material.Body1(th.Theme, title)
				lbl.Color = theme.ColorOnSurface
				lbl.TextSize = unit.Sp(11.5)
				lbl.Font.Weight = font.SemiBold
				return lbl.Layout(gtx)
			}),
		}
		if action != nil {
			children = append(children, gio.Rigid(func(gtx gio.Context) gio.Dimensions { return action.Layout(gtx, th) }))
		}
		return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx, children...)
	})
}

// layoutDrawerNote 抽屉空态与错误态的一行说明。
func (v *View) layoutDrawerNote(gtx gio.Context, th *theme.Theme, text string) gio.Dimensions {
	lbl := material.Body1(th.Theme, text)
	lbl.Color = theme.ColorOnSurfaceVariant
	lbl.TextSize = unit.Sp(10.5)
	lbl.MaxLines = 2
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8)}.Layout(gtx, lbl.Layout)
}

// layoutDrawerDivider 画一条占满抽屉宽度的 1px 分隔线。
func (v *View) layoutDrawerDivider(gtx gio.Context) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(1)
	if gtx.Constraints.Max.Y > 0 && gtx.Constraints.Max.Y < gtx.Constraints.Min.Y {
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	}
	if gtx.Constraints.Max.X > 0 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	dims := gio.Spacer{}.Layout(gtx)
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(0, 0, dims.Size.X, dims.Size.Y))
	return dims
}

// layoutFavorites 渲染加密持久化的请求收藏。
func (v *View) layoutFavorites(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			title := "请求收藏"
			if len(v.favorites) > 0 {
				title += " (" + strconv.Itoa(len(v.favorites)) + ")"
			}
			return v.layoutDrawerTitle(gtx, th, title, nil)
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			if v.favoritesErr != "" {
				return v.layoutDrawerNote(gtx, th, "收藏读取失败，保存前请先修复："+v.favoritesErr)
			}
			if len(v.favorites) == 0 {
				return v.layoutDrawerNote(gtx, th, "还没有收藏。点击 URL 右侧的星标即可保存当前请求。")
			}
			// 排版期只读快照：gio.List 在 init 里一次抓住条数，而 IconButton.Layout
			// 会在同一次回调里同步跑 OnClick —— 删掉一条收藏会把 v.favorites 当场缩短，
			// 后面的下标就越界。抽屉里 2~5 条时全部落在视口内，List 会把旧条数排满，
			// 于是除最末一行外点哪个垃圾桶都带走进程。真值留给下一帧。
			favorites := append([]SavedRequest(nil), v.favorites...)
			v.ensureFavRows(len(favorites))
			list := gio.List{Axis: gio.Vertical}
			return list.Layout(gtx, len(favorites), func(gtx gio.Context, index int) gio.Dimensions {
				item := favorites[index]
				row := v.favRows[index]
				if row.click.Clicked(gtx) {
					v.applyFavorite(item)
				}
				row.remove.OnClick = func() { v.deleteFavorite(item.Name) }
				return row.click.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					// 静止/悬停两档底色同下拉框：以前整行铺卡片同色，鼠标划过没有任何反馈。
					bg, _ := components.OptionVisual(false, row.click.Hovered())
					return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(4), Top: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
									return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
										gio.Rigid(func(gtx gio.Context) gio.Dimensions {
											lbl := material.Body1(th.Theme, item.Name)
											lbl.Color = theme.ColorOnSurface
											lbl.TextSize = unit.Sp(10.5)
											lbl.Font.Weight = font.SemiBold
											lbl.MaxLines = 1
											return lbl.Layout(gtx)
										}),
										gio.Rigid(func(gtx gio.Context) gio.Dimensions {
											lbl := material.Body1(th.Theme, item.Summary())
											lbl.Color = theme.ColorOnSurfaceVariant
											lbl.TextSize = unit.Sp(9.5)
											lbl.MaxLines = 1
											return lbl.Layout(gtx)
										}),
									)
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return row.remove.Layout(gtx, th) }),
							)
						})
					})
				})
			})
		}),
	)
}

// layoutRecentHistory 渲染本次会话的最近请求。
func (v *View) layoutRecentHistory(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return v.layoutDrawerTitle(gtx, th, "最近请求", v.clearHistory)
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			if len(v.history) == 0 {
				return v.layoutDrawerNote(gtx, th, "本次会话还没有请求")
			}
			if len(v.historyClicks) < len(v.history) {
				v.historyClicks = append(v.historyClicks, make([]widget.Clickable, len(v.history)-len(v.historyClicks))...)
			}
			list := gio.List{Axis: gio.Vertical}
			return list.Layout(gtx, len(v.history), func(gtx gio.Context, index int) gio.Dimensions {
				historyIndex := len(v.history) - 1 - index
				entry := v.history[historyIndex]
				if v.historyClicks[index].Clicked(gtx) {
					v.applyHistory(entry)
				}
				return v.historyClicks[index].Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					bg, _ := components.OptionVisual(false, v.historyClicks[index].Hovered())
					return components.Background(gtx, bg, func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(8), Top: unit.Dp(7), Bottom: unit.Dp(7)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									lbl := material.Body1(th.Theme, entry.Method+"  "+strconv.Itoa(entry.StatusCode))
									lbl.Color = theme.ColorOnPrimaryContainer
									lbl.TextSize = unit.Sp(10.5)
									return lbl.Layout(gtx)
								}),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions {
									lbl := material.Body1(th.Theme, entry.URL)
									lbl.Color = theme.ColorOnSurfaceVariant
									lbl.TextSize = unit.Sp(9.5)
									lbl.MaxLines = 2
									return lbl.Layout(gtx)
								}),
							)
						})
					})
				})
			})
		}),
	)
}

func (v *View) applyHistory(entry sessionHistory) {
	page := v.currentTab()
	if page == nil {
		return
	}
	page.Method = entry.Method
	page.URL.SetText(entry.URL)
	page.EnvName = entry.EnvName
	v.historyOpen = false
	v.status = "已回填最近请求"
	v.syncToolbar()
}

func (v *View) layoutRequest(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentTab()
	if page == nil {
		return gio.Dimensions{}
	}
	dims := components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ParamsTab.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.HeadersTab.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.BodyTab.Layout(gtx, th) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.AuthTab.Layout(gtx, th) }),
					)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12), Top: unit.Dp(theme.Pad12), Bottom: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					switch page.requestSection {
					case 1:
						return v.layoutKV(gtx, th, page.Headers, v.AddHeader, "请求头", "Accept", "application/json")
					case 2:
						return v.layoutKV(gtx, th, page.Params, v.AddParam, "查询参数", "page", "1")
					case 3:
						return v.layoutAuth(gtx, th, page)
					default:
						return v.layoutBody(gtx, th, page)
					}
				})
			}),
		)
	})
	// 原型左栏用 border-r 分隔两栏，而不是卡片描边。
	components.FillRect(gtx, theme.ColorOutlineVariant, image.Rect(dims.Size.X-1, 0, dims.Size.X, dims.Size.Y))
	return dims
}

func (v *View) layoutKV(gtx gio.Context, th *theme.Theme, rows []*kvEditorRow, add *components.IconButton, title, keyHint, valueHint string) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, title+" ("+strconv.Itoa(len(rows))+")")
						lbl.Color = theme.ColorOnSurface
						lbl.TextSize = unit.Sp(11.5)
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
					gio.Rigid(func(gtx gio.Context) gio.Dimensions { return add.Layout(gtx, th) }),
				)
			})
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			list := gio.List{Axis: gio.Vertical}
			return list.Layout(gtx, len(rows), func(gtx gio.Context, index int) gio.Dimensions {
				row := rows[index]
				return gio.Inset{Left: unit.Dp(8), Right: unit.Dp(8), Top: unit.Dp(3), Bottom: unit.Dp(3)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return components.CheckBox(gtx, th, &row.enabled, "", components.CheckBoxStyle{})
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
						gio.Flexed(0.42, func(gtx gio.Context) gio.Dimensions { return v.layoutEditorBox(gtx, th, &row.key, keyHint, 28, false) }),
						gio.Rigid(gio.Spacer{Width: unit.Dp(5)}.Layout),
						gio.Flexed(0.58, func(gtx gio.Context) gio.Dimensions {
							return v.layoutEditorBox(gtx, th, &row.value, valueHint, 28, false)
						}),
						gio.Rigid(gio.Spacer{Width: unit.Dp(4)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions { return row.remove.Layout(gtx, th) }),
					)
				})
			})
		}),
	)
}

func (v *View) layoutBody(gtx gio.Context, th *theme.Theme, page *requestTab) gio.Dimensions {
	return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
					gio.Rigid(func(gtx gio.Context) gio.Dimensions {
						page.BodyMode.Width = unit.Dp(150)
						return page.BodyMode.Layout(gtx, th)
					}),
					gio.Rigid(gio.Spacer{Width: unit.Dp(8)}.Layout),
					gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
						lbl := material.Body1(th.Theme, "Body 内容")
						lbl.Color = theme.ColorOnSurfaceVariant
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					}),
				)
			})
		}),
		gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
			return components.RoundedBordered(gtx, theme.ColorEditorSurface, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(theme.Pad10), Right: unit.Dp(theme.Pad10), Top: unit.Dp(theme.Pad8), Bottom: unit.Dp(theme.Pad8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					// Keep the editor's event surface equal to the whole body pane.
					// Without this, Gio sizes an empty/narrow editor to its natural
					// text width, so clicks and Ctrl+V can miss the input target.
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.Y > 0 {
						gtx.Constraints.Min = gtx.Constraints.Max
					}
					page.Body.ReadOnly = false
					page.Body.SingleLine = false
					page.Body.LineHeight = theme.CurrentEditorLineHeight()
					page.Body.WrapPolicy = theme.CurrentEditorWrapPolicy()
					page.Body.HorizontalScroll = !theme.CurrentEditorWordWrap()
					ed := apiEditorStyle(th, &page.Body, "请求体")
					return ed.Layout(gtx)
				})
			})
		}),
	)
}

func (v *View) layoutAuth(gtx gio.Context, th *theme.Theme, page *requestTab) gio.Dimensions {
	return gio.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				page.AuthMode.Width = unit.Dp(150)
				return page.AuthMode.Layout(gtx, th)
			}),
			gio.Rigid(gio.Spacer{Height: unit.Dp(8)}.Layout),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				switch page.AuthMode.Selected {
				case 2:
					return v.layoutEditorBox(gtx, th, &page.AuthToken, "Bearer Token 或 {{token}}", 30, false)
				case 3:
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutEditorBox(gtx, th, &page.AuthUser, "用户名", 30, false)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutEditorBox(gtx, th, &page.AuthPass, "密码", 30, false)
						}),
					)
				case 4:
					return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutEditorBox(gtx, th, &page.AuthKey, "Header 名称，例如 X-API-Key", 30, false)
						}),
						gio.Rigid(gio.Spacer{Height: unit.Dp(6)}.Layout),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return v.layoutEditorBox(gtx, th, &page.AuthValue, "Key 值或 {{token}}", 30, false)
						}),
					)
				default:
					lbl := material.Body1(th.Theme, "当前请求不附加额外认证")
					lbl.Color = theme.ColorOnSurfaceVariant
					lbl.TextSize = unit.Sp(11)
					return lbl.Layout(gtx)
				}
			}),
		)
	})
}

func (v *View) layoutResponse(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	page := v.currentTab()
	if page == nil {
		return gio.Dimensions{}
	}
	return components.Background(gtx, theme.ColorSurface, func(gtx gio.Context) gio.Dimensions {
		return gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				return components.Band(gtx, theme.TabBarHeight, theme.ColorSurfaceContainerLow, func(gtx gio.Context) gio.Dimensions {
					return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle, Spacing: gio.SpaceBetween}.Layout(gtx,
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.PrettyTab.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.RawTab.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.ResponseHead.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.CookiesTab.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.TimingTab.Layout(gtx, th) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad4)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.RequestTab.Layout(gtx, th) }),
							)
						}),
						gio.Rigid(func(gtx gio.Context) gio.Dimensions {
							return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.layoutResponseStatus(gtx, th, page) }),
								gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad8)}.Layout),
								gio.Rigid(func(gtx gio.Context) gio.Dimensions { return v.copyButton.Layout(gtx, th) }),
							)
						}),
					)
				})
			}),
			gio.Flexed(1, func(gtx gio.Context) gio.Dimensions {
				return gio.Inset{Left: unit.Dp(theme.Pad12), Right: unit.Dp(theme.Pad12), Top: unit.Dp(theme.Pad12), Bottom: unit.Dp(theme.Pad12)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
					return components.RoundedBordered(gtx, theme.ColorSurfaceContainerLow, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
						return gio.Inset{Left: unit.Dp(theme.Pad10), Right: unit.Dp(theme.Pad10), Top: unit.Dp(theme.Pad8), Bottom: unit.Dp(theme.Pad8)}.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
							if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.Y > 0 {
								gtx.Constraints.Min = gtx.Constraints.Max
							}
							return v.layoutResponseContent(gtx, th, page)
						})
					})
				})
			}),
		)
	})
}

// layoutResponseStatus 绘制原型响应头右侧的状态码 Pill 与时延指标。
func (v *View) layoutResponseStatus(gtx gio.Context, th *theme.Theme, page *requestTab) gio.Dimensions {
	status := "未发送"
	kind := components.BadgeNone
	if page.running {
		status, kind = "请求中", components.BadgeWarning
	} else if page.response.Error != "" {
		status, kind = "错误", components.BadgeError
	} else if page.response.StatusCode != 0 {
		status = fmt.Sprintf("%d %s", page.response.StatusCode, http.StatusText(page.response.StatusCode))
		if page.response.OK() {
			kind = components.BadgeSuccess
		} else {
			kind = components.BadgeError
		}
	}
	metric := func(text string) gio.FlexChild {
		return gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			lbl := material.Body1(th.Theme, text)
			lbl.Color = theme.ColorOnSurfaceVariant
			lbl.TextSize = theme.FontSmall
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	}
	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return (components.Badge{Text: status, Kind: kind}).Layout(gtx, th)
		}),
		gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad10)}.Layout),
		metric(fmt.Sprintf("%d bytes", page.response.Size)),
		gio.Rigid(gio.Spacer{Width: unit.Dp(theme.Pad10)}.Layout),
		metric(fmt.Sprintf("%d ms", page.response.Timing.Total.Milliseconds())),
	)
}

func (v *View) layoutResponseContent(gtx gio.Context, th *theme.Theme, page *requestTab) gio.Dimensions {
	text := v.responseText(page)
	switch page.responseSection {
	case 2:
		text = HeaderText(page.response.Headers)
	case 3:
		text = CookieText(page.response.Cookies)
	case 4:
		text = timingText(page.response.Timing)
	case 5:
		text = requestText(page.response)
	}
	if page.response.Error != "" && text == "" {
		text = page.response.Error
	}
	key := fmt.Sprintf("%d:%d:%s", page.response.StatusCode, page.responseSection, text)
	if page.responseKey != key {
		page.responseEditor.SetText(text)
		page.responseKey = key
	}
	page.responseEditor.ReadOnly = true
	page.responseEditor.SingleLine = false
	page.responseEditor.LineHeight = theme.CurrentEditorLineHeight()
	page.responseEditor.WrapPolicy = theme.CurrentEditorWrapPolicy()
	page.responseEditor.HorizontalScroll = !theme.CurrentEditorWordWrap()
	ed := apiEditorStyle(th, &page.responseEditor, "发送请求后显示响应")
	return ed.Layout(gtx)
}

func (v *View) responseText(page *requestTab) string {
	if page.responseSection == 1 {
		return page.response.Body
	}
	return PrettyBody(page.response.Body, page.response.ContentType)
}

func timingText(t Timing) string {
	return fmt.Sprintf("DNS       %d ms\nTCP       %d ms\nTLS       %d ms\nTTFB      %d ms\nDownload  %d ms\nTotal     %d ms", t.DNS.Milliseconds(), t.TCP.Milliseconds(), t.TLS.Milliseconds(), t.TTFB.Milliseconds(), t.Download.Milliseconds(), t.Total.Milliseconds())
}

func requestText(response ResponseData) string {
	return fmt.Sprintf("%s %s\n\n%s\n\n%s", response.RequestMethod, response.RequestURL, HeaderText(redactHeader(response.RequestHeader)), response.RequestBody)
}

func redactHeader(headers http.Header) http.Header {
	out := cloneHeader(headers)
	for key, values := range out {
		for i := range values {
			values[i] = redactValue(key, values[i])
		}
	}
	return out
}

func (v *View) layoutEditorBox(gtx gio.Context, th *theme.Theme, editor *widget.Editor, hint string, height int, readonly bool) gio.Dimensions {
	gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(height))
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	editor.SingleLine = height <= 30
	editor.ReadOnly = readonly
	components.KeepFocusHome(gtx, editor)
	inset := gio.Inset{Top: theme.Pad6, Right: theme.Pad6, Bottom: theme.Pad6, Left: theme.Pad6}
	if editor.SingleLine {
		// 单行格纵向不内缩：编辑器的裁剪区等于传给它的高（见 SingleLineEditor），
		// 30dp 格抠掉上下各 6dp 后装不下 12.5sp 的拉丁降部。
		inset = gio.Inset{Right: theme.Pad6, Left: theme.Pad6}
	}
	return components.RoundedBordered(gtx, theme.ColorSurfaceContainer, theme.ColorOutlineVariant, gtx.Dp(theme.RadiusSm), func(gtx gio.Context) gio.Dimensions {
		return inset.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			if editor.SingleLine {
				// 文字/占位符的垂直居中由 SingleLineEditor 内部按字形盒
				// 度量完成（编辑器在固定高度内会被钳制，几何居中无效）。
				return components.SingleLineEditor(gtx, th, editor, hint)
			}
			editor.HorizontalScroll = !theme.CurrentEditorWordWrap()
			editor.WrapPolicy = theme.CurrentEditorWrapPolicy()
			editor.LineHeight = theme.CurrentEditorLineHeight()
			ed := apiEditorStyle(th, editor, hint)
			return ed.Layout(gtx)
		})
	})
}

// apiEditorStyle keeps all API editors readable on the editor surface in both
// themes. Gio's material editor defaults to black text and a saturated blue
// selection, which is unsuitable when the style is created directly.
//
// 字号也在这里一次定掉（调用方再覆写 TextSize 就会把占位档盖回去）：编辑器字号是用户
// 设置、只管真正的内容，而空着的时候屏上只有占位文案这一行，所以降到 FontSmall。
func apiEditorStyle(th *theme.Theme, editor *widget.Editor, hint string) material.EditorStyle {
	ed := material.Editor(th.Theme, editor, hint)
	ed.Color = theme.ColorOnSurface
	ed.HintColor = theme.ColorOutline
	ed.SelectionColor = theme.ColorTextSelection
	ed.Font = theme.CurrentEditorFont()
	ed.TextSize = theme.CurrentEditorTextSize()
	ed.LineHeight = theme.CurrentEditorLineHeight()
	if editor.Text() == "" {
		ed.TextSize = theme.FontSmall
	}
	return ed
}

func (v *View) layoutStatus(gtx gio.Context, th *theme.Theme) gio.Dimensions {
	if v.status == "" {
		return gio.Dimensions{}
	}
	lbl := material.Body1(th.Theme, v.status)
	lbl.Color = theme.ColorInfo
	lbl.TextSize = theme.FontCaption
	lbl.MaxLines = 1
	return gio.Inset{Left: unit.Dp(theme.Pad12), Top: unit.Dp(theme.Pad4), Bottom: unit.Dp(theme.Pad4)}.Layout(gtx, lbl.Layout)
}

func (v *View) buildSpec(page *requestTab) RequestSpec {
	spec := RequestSpec{Method: page.Method, URL: page.URL.Text(), Body: page.Body.Text(), BodyMode: bodyModeFor(page.BodyMode.Current()), Auth: page.Auth, Timeout: 30 * time.Second, FollowRedirects: true}
	for _, row := range page.Params {
		spec.Params = append(spec.Params, KV{Enabled: row.enabled.Value, Key: row.key.Text(), Value: row.value.Text()})
	}
	for _, row := range page.Headers {
		spec.Headers = append(spec.Headers, KV{Enabled: row.enabled.Value, Key: row.key.Text(), Value: row.value.Text()})
	}
	switch page.AuthMode.Selected {
	case 0:
		spec.Auth = AuthConfig{Mode: AuthInherit, Token: "{{token}}"}
	case 1:
		spec.Auth = AuthConfig{Mode: AuthNone}
	case 2:
		spec.Auth = AuthConfig{Mode: AuthBearer, Token: page.AuthToken.Text()}
	case 3:
		spec.Auth = AuthConfig{Mode: AuthBasic, Username: page.AuthUser.Text(), Password: page.AuthPass.Text()}
	case 4:
		spec.Auth = AuthConfig{Mode: AuthAPIKey, Key: page.AuthKey.Text(), Value: page.AuthValue.Text(), InHeader: true}
	}
	return spec
}

func bodyModeFor(label string) BodyMode {
	switch label {
	case "JSON":
		return BodyJSON
	case "XML":
		return BodyXML
	case "Text":
		return BodyText
	case "Form URL Encoded":
		return BodyForm
	case "Multipart":
		return BodyMulti
	default:
		return BodyNone
	}
}

func (v *View) sendCurrent() {
	page := v.currentTab()
	if page == nil || page.running {
		return
	}
	profile := v.profileByName(page.EnvName)
	baseURL, token := "", ""
	if profile != nil {
		baseURL, token = profile.BaseURL, profile.Token
	}
	spec := v.buildSpec(page)
	ctx, cancel := context.WithCancel(v.ctx)
	page.cancel = cancel
	page.running = true
	v.status = "正在发送 " + spec.Method + " " + spec.URL
	tabID := page.ID
	go func() {
		// 谁创建谁释放：正常跑完的请求也要 cancel。子 ctx 挂在 v.ctx 的 children 表里，
		// drainResults 又把 page.cancel 置成 nil，于是这一节点既解不掉也调不动，
		// 每发一次请求净漏一个，直到 Shutdown 才整体回收。
		defer cancel()
		data, err := v.client.DoRequest(ctx, spec, profileVariables(baseURL, token))
		logAPIDebug(data)
		select {
		case v.results <- apiResult{tabID: tabID, data: data, err: err}:
			if v.invalidate != nil {
				v.invalidate()
			}
		case <-v.ctx.Done():
		}
	}()
}

func (v *View) stopCurrent() {
	if page := v.currentTab(); page != nil && page.cancel != nil {
		page.cancel()
		v.status = "正在停止请求..."
	}
}

func (v *View) drainResults() {
	for {
		select {
		case result := <-v.results:
			for _, page := range v.requestTabs {
				if page.ID != result.tabID {
					continue
				}
				page.running = false
				page.cancel = nil
				page.response = result.data
				if result.err != nil && page.response.Error == "" {
					page.response.Error = result.err.Error()
				}
				if result.err != nil {
					v.status = "请求失败: " + result.err.Error()
				} else {
					v.status = fmt.Sprintf("请求完成: %d，耗时 %d ms", result.data.StatusCode, result.data.Timing.Total.Milliseconds())
				}
				v.history = append(v.history, sessionHistory{At: time.Now(), Method: result.data.RequestMethod, URL: result.data.RequestURL, EnvName: page.EnvName, StatusCode: result.data.StatusCode, Duration: result.data.Timing.Total})
				if len(v.history) > 50 {
					v.history = v.history[len(v.history)-50:]
				}
				break
			}
		default:
			return
		}
	}
}

func (v *View) profileByName(name string) *config.ConnectionProfile {
	for i := range v.profiles {
		if v.profiles[i].Name == name {
			return &v.profiles[i]
		}
	}
	return nil
}
