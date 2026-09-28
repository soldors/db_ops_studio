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
