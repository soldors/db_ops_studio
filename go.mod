module db_ops_studio

go 1.20

replace gioui.org => ./third_party/gioui

replace github.com/oligo/gvcode => ./third_party/gvcode

require (
	gioui.org v0.6.0 // GUI 渲染引擎
	github.com/oligo/gvcode v0.0.1 // 代码编辑器组件（本地 vendored，见 replace）
	modernc.org/sqlite v1.31.1 // 纯 Go SQLite (零 CGO)
)

require (
	github.com/go-sql-driver/mysql v1.8.1
	github.com/lib/pq v1.10.9
	github.com/microsoft/go-mssqldb v1.7.2
	github.com/pkg/sftp v1.13.6
	github.com/sijms/go-ora/v2 v2.8.19
	github.com/xuri/excelize/v2 v2.8.1
	golang.org/x/crypto v0.26.0
	golang.org/x/image v0.18.0
	golang.org/x/sys v0.23.0
	golang.org/x/text v0.17.0
)

require (
	filippo.io/edwards25519 v1.1.0 // indirect
	gioui.org/cpu v0.0.0-20210817075930-8d6a761490d2 // indirect
	gioui.org/shader v1.0.8 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/go-text/typesetting v0.1.1 // indirect
	github.com/golang-sql/civil v0.0.0-20220223132316-b832511892a9 // indirect
	github.com/golang-sql/sqlexp v0.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/mohae/deepcopy v0.0.0-20170929034955-c48cc78d4826 // indirect
	github.com/ncruces/go-strftime v0.1.9 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/richardlehane/mscfb v1.0.4 // indirect
	github.com/richardlehane/msoleps v1.0.3 // indirect
	github.com/xuri/efp v0.0.0-20231025114914-d1ff6096ae53 // indirect
	github.com/xuri/nfp v0.0.0-20230919160717-d98342af3f05 // indirect
	golang.org/x/exp v0.0.0-20240707233637-46b078467d37 // indirect
	golang.org/x/exp/shiny v0.0.0-20240707233637-46b078467d37 // indirect
	golang.org/x/net v0.21.0 // indirect
	modernc.org/gc/v3 v3.0.0-20240107210532-573471604cb6 // indirect
	modernc.org/libc v1.55.3 // indirect
	modernc.org/mathutil v1.6.0 // indirect
	modernc.org/memory v1.8.0 // indirect
	modernc.org/strutil v1.2.0 // indirect
	modernc.org/token v1.1.0 // indirect
)
