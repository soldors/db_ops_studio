package sql_query

import (
	"fmt"
	"strings"
)

// SchemaKind 是对象浏览器节点类型。
type SchemaKind uint8

const (
	SchemaFolder SchemaKind = iota
	SchemaTable
	SchemaView
	SchemaFunction
	SchemaProcedure
	// 表下子层的三类叶子（§6.21 第一期，只做 MSSQL；列/索引/约束的 NodeType 见
	// schema_table_children.go）。
	SchemaColumn
	SchemaIndex
	SchemaConstraint
	// 二期 B 档第一批的两个新分类下的叶子（§6.21.15 ①）：触发器与序列。
	SchemaTrigger
	SchemaSequence
	// 表下子层的第四个叶子：分区（二期 B 档第二批）。只给 MSSQL/Oracle/MySQL ——
	// PG 的分区是真表，按 SchemaTable 交出去。
	SchemaPartition
)

// SchemaNode 是 Navicat 风格的折叠式对象树节点。
type SchemaNode struct {
	ID       string
	Name     string
	Kind     SchemaKind
	Count    int
	Loaded   bool
	Expanded bool
	Online   bool
	Desc     string
	// Connection identifies the profile that owns this branch. It lets the
	// object browser open metadata for any saved connection, independent of
	// the SQL toolbar's currently selected connection.
	Connection string
	Database   string
	Schema     string
	// Payload 保存节点对应的数据库名 / Schema 名 / 对象类型。
	Payload string
	// NodeType: database / schema / tables / views。
	NodeType string
	// Badge 是对象行右端的**类型徽标**（PG 的物化视图／分区表／外部表，§6.21.15 A 档）。
	// 它必须与 Desc 分开：Desc 是"在线／未打开／打开失败"这类**状态**，而展开一个节点
	// 成功时那句 `Desc = "在线"` 会把状态写回同一个字段——徽标混进去就会被覆盖掉。
	Badge string
	// HasMore 只长在四个分类文件夹上（§6.21.17）：这一层还有没取回来的对象，
	// 行表末尾会多一行「加载更多…」。它**不进 Count**（那个数字是"已加载多少条"）。
	HasMore bool
	// Total 是这一类对象**在服务器上**一共有多少个（0＝未知），只长在分页过的分类文件夹上
	// （§6.28）。它与 Count 是两格：Count 是"已经取回来多少条"，Total 是"一共多少条"，
	// 两者都在时才说得清"还有 4800 条没加载"。
	//
	// 刻意**不**并进 Count，也不写进 Name：Name 是路径键的一段（`schemaPathSegment`），
	// 把计数拼进名字会让展开状态/行表定位在每次加载后漂移。
	Total int
	// NameMatch 说"这一行是**服务端**判定命中搜索的"（§6.21.17 第二件）。大小写口径
	// 由语句钉住（PG ILIKE／其余三家 LOWER()），客户端那层 Contains 因此不许再判它
	// ——否则会出现"服务端找到了、客户端又滤掉"。
	NameMatch bool
	// SearchFilled 说"这个分类文件夹里的孩子是某一轮搜索只把**命中行**填进去的"，
	// 不是一次正常加载。清掉搜索框时按它把文件夹退回来（见 dropSearchBranches），
	// 否则界面会拿一份只有命中行的列表冒充"加载完了"。
	SearchFilled bool
	// SearchOnly 说"这一层（库／schema 这类容器）是**搜索顺手物化**出来的，用户没手动展开过"。
	// 它装的孩子是真的（那一层的真名单），但清空搜索时也要退：不退的话，搜一次就把
	// 整条层级摊在树上，像是树自己炸开了（§6.21.24 拍板 ⑥）。用户在树上手动点过就撤掉这一格。
	SearchOnly bool
	// Table 是「表下子层」节点所属的表（叶子名，不含 Schema）。只有 NodeType 为
	// columns／indexes／constraints／column／index／constraint 的节点会填——目录查询
	// 要按 (库, Schema, 表) 三元组定位，而 Database/Schema 两格不够用（§6.21 第一期）。
	Table string
	// ObjectID and RoutineSignature identify overloaded PostgreSQL routines.
	// Name remains the display label and RoutineName keeps the server-side
	// identifier when a label includes a signature.
	ObjectID         uint64
	RoutineName      string
	RoutineSignature string
	RoutineKind      string
	Children         []*SchemaNode
}

// NewSchemaTree 创建空的对象浏览器根节点。
func NewSchemaTree() *SchemaNode {
	return &SchemaNode{
		ID: "root", Name: "连接", Kind: SchemaFolder, Loaded: true, Expanded: true,
	}
}

// AddFolder 在当前节点下新增一个文件夹。
func (n *SchemaNode) AddFolder(name string, expanded bool) *SchemaNode {
	folder := &SchemaNode{Name: name, Kind: SchemaFolder, Loaded: true, Expanded: expanded}
	n.Children = append(n.Children, folder)
	return folder
}

// AddTable 在当前节点下追加表，并自动维护“表 (Tables - N)”文件夹。
func (n *SchemaNode) AddTable(name string) {
	folder := n.ensureFolder("表 (Tables", "表 (Tables)")
	folder.Children = append(folder.Children, &SchemaNode{Name: name, Kind: SchemaTable})
	folder.Count++
	folder.Name = fmt.Sprintf("表 (Tables - %d)", folder.Count)
}

// AddView 在当前节点下追加视图，并自动维护“视图 (Views - N)”文件夹。
func (n *SchemaNode) AddView(name string) {
	folder := n.ensureFolder("视图 (Views", "视图 (Views)")
	folder.Children = append(folder.Children, &SchemaNode{Name: name, Kind: SchemaView})
	folder.Count++
	folder.Name = fmt.Sprintf("视图 (Views - %d)", folder.Count)
}

func (n *SchemaNode) ensureFolder(prefix, baseName string) *SchemaNode {
	for _, child := range n.Children {
		if strings.HasPrefix(child.Name, prefix) {
			return child
		}
	}
	return n.AddFolder(baseName, false)
}

func (n *SchemaNode) DatabaseOrPayload() string {
	if n == nil {
		return ""
	}
	if n.Database != "" {
		return n.Database
	}
	return n.Payload
}
