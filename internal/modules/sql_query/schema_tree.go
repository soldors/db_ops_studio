package sql_query

// SchemaKind 是对象浏览器节点类型。
type SchemaKind uint8

const (
	SchemaFolder SchemaKind = iota
	SchemaTable
	SchemaView
	SchemaProcedure
)

// SchemaNode 是延迟加载对象树节点。
type SchemaNode struct {
	Name     string
	Kind     SchemaKind
	Count    int
	Loaded   bool
	Children []*SchemaNode
}

// LazyLoad 异步延迟加载子节点；当前返回示例树。
func (n *SchemaNode) LazyLoad() {
	if n.Loaded {
		return
	}
	n.Loaded = true
}

// SampleSchemaTree 返回 /doc/index.html 中的对象浏览器示例树。
func SampleSchemaTree() *SchemaNode {
	return &SchemaNode{
		Name: "根", Kind: SchemaFolder, Loaded: true,
		Children: []*SchemaNode{
			{Name: "表 (Tables - 42)", Kind: SchemaFolder, Loaded: true, Count: 42, Children: []*SchemaNode{
				{Name: "app_users", Kind: SchemaTable},
				{Name: "app_orders", Kind: SchemaTable},
				{Name: "sys_config", Kind: SchemaTable},
			}},
			{Name: "视图 (Views - 12)", Kind: SchemaFolder, Count: 12},
		},
	}
}
