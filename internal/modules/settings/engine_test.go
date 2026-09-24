package settings

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// 下拉框写的是「第几行」，不是「哪个引擎」。这张表一旦和
// config.DatabaseProfileTypes 错位，保存下来的连接类型就不是用户看到的那个，
// 所以四档都要钉住。
func TestEngineDropdownMapsToEveryDatabaseType(t *testing.T) {
	labels := engineLabels(config.DatabaseProfileTypes)
	if len(labels) != len(config.DatabaseProfileTypes) {
		t.Fatalf("标签 %d 条，类型 %d 条，下拉行数与值表不一致", len(labels), len(config.DatabaseProfileTypes))
	}
	for i, typ := range config.DatabaseProfileTypes {
		got, err := engineTypeAt(i)
		if err != nil {
			t.Fatal(err)
		}
		if got != typ {
			t.Fatalf("第 %d 行 = %q, want %q", i, got, typ)
		}
		if idx := engineIndex(typ); idx != i {
			t.Fatalf("%s 的下标 = %d, want %d", typ, idx, i)
		}
		if strings.TrimSpace(labels[i]) == "" {
			t.Fatalf("第 %d 行标签为空", i)
		}
	}
	// PostgreSQL 是这一轮新加的一档：既要排最后（前面的下标不能漂），也要在标签里
	// 写清用的是哪个驱动，用户才知道内网要不要装 libpq。
	if last := config.DatabaseProfileTypes[len(config.DatabaseProfileTypes)-1]; last != config.ProfilePostgres {
		t.Fatalf("最后一档 = %q, want postgresql", last)
	}
	if !strings.Contains(engineLabel(config.ProfilePostgres), "lib/pq") {
		t.Fatalf("PostgreSQL 标签未写明驱动: %q", engineLabel(config.ProfilePostgres))
	}
}

// 越界必须是错误，不能退回 MSSQL。退回旧默认等于把「没选」解释成「选了第一项」。
func TestEngineTypeAtRejectsOutOfRange(t *testing.T) {
	for _, index := range []int{-1, len(config.DatabaseProfileTypes), 99} {
		if typ, err := engineTypeAt(index); err == nil {
			t.Fatalf("下标 %d 竟然合法（类型 %q）", index, typ)
		}
	}
	for _, typ := range []config.ProfileType{config.ProfileAPI, config.ProfileSSH, config.ProfileType("db2"), ""} {
		if idx := engineIndex(typ); idx >= 0 {
			t.Fatalf("非数据库类型 %q 拿到了下拉下标 %d", typ, idx)
		}
	}
}

func TestEngineDefaultPorts(t *testing.T) {
	cases := map[config.ProfileType]int{
		config.ProfileMySQL:    3306,
		config.ProfilePostgres: 5432,
		// MSSQL/Oracle 的驱动自己兜底端口，旧版留空就是这个行为，不跟着 PG 一起改。
		config.ProfileMSSQL:  0,
		config.ProfileOracle: 0,
	}
	for typ, want := range cases {
		if got := engineDefaultPort(typ); got != want {
			t.Fatalf("%s 默认端口 = %d, want %d", typ, got, want)
		}
	}
}

// 保存路径上的两头：填表按类型选中，收表按选中共出类型。
// 这一对不再互为镜像时，界面上写着 PostgreSQL、落到配置里是 mssql。
func TestFillAndCollectFormRoundTripEngineType(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	for i, typ := range config.DatabaseProfileTypes {
		v.fillForm(config.ConnectionProfile{Name: "a", Type: typ, Host: "h", Port: 1234, Database: "target"})
		if v.Engine.Selected != i {
			t.Fatalf("%s 回填下标 = %d, want %d", typ, v.Engine.Selected, i)
		}
		collected, err := v.collectForm()
		if err != nil {
			t.Fatal(err)
		}
		if collected.Type != typ {
			t.Fatalf("收表得到类型 %q, want %q", collected.Type, typ)
		}
		if collected.Port != 1234 {
			t.Fatalf("%s 端口 = %d, want 1234", typ, collected.Port)
		}
		// 未勾选加密时 Options 只有两档引擎会写：Oracle 存连接目标，PG 存 sslmode=disable。
		// MSSQL 未启用要整段缺席（省略 encrypt 与写 disable 在驱动里不等价），MySQL 从来
		// 不带 Options——多塞一个键就是给驱动喂一个它不认的参数。
		if got := len(collected.Options); (typ == config.ProfileOracle || typ == config.ProfilePostgres) != (got > 0) {
			t.Fatalf("%s 的 Options = %v", typ, collected.Options)
		}
	}

	// 认不出的类型：宁可拒绝保存，也不能悄悄改写成 MSSQL。
	v.fillForm(config.ConnectionProfile{Name: "a", Type: config.ProfileType("db2"), Host: "h"})
	if v.Engine.Selected >= 0 {
		t.Fatalf("未知类型仍占住了下拉下标: %d", v.Engine.Selected)
	}
	if _, err := v.collectForm(); err == nil {
		t.Fatal("未知引擎类型竟然保存成功")
	}
}

// 切引擎时端口留空才补默认值；填过的端口不能被覆盖。
func TestEngineChangeFillsPortOnlyWhenEmpty(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	v.Port.Editor.SetText("")
	v.Engine.Selected = engineIndex(config.ProfilePostgres)
	v.Engine.OnChange(3)
	if got := v.Port.Editor.Text(); got != "5432" {
		t.Fatalf("端口 = %q, want 5432", got)
	}

	v.Port.Editor.SetText("6000")
	v.Engine.Selected = engineIndex(config.ProfileMySQL)
	v.Engine.OnChange(2)
	if got := v.Port.Editor.Text(); got != "6000" {
		t.Fatalf("已填端口被覆盖成 %q, want 6000", got)
	}
}

// 勾选框 + 下拉的全链路：配置 → 勾选/下标 → 界面 → 收表 → 连接串。
// 这一头一尾必须互为镜像，否则用户看到「已启用加密」、发出去的连接串却写着
// disable，撞上的就是 lib/pq 那句读不懂的 SSL is not enabled on the server。
func TestSSLModeDropdownRoundTripsIntoDSN(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	for _, mode := range []string{config.PostgresSSLModeRequire, config.PostgresSSLModeVerifyCA, config.PostgresSSLModeVerifyFull} {
		v.fillForm(config.ConnectionProfile{
			Name: "pg", Type: config.ProfilePostgres, Host: "h", Port: 5432,
			Database: "db", Options: map[string]string{"sslmode": mode},
		})
		if !v.SSLEnabled.Value {
			t.Fatalf("%s 回填后勾选框没勾上", mode)
		}
		if got := v.SSLMode.Selected; got != sslModeIndex(mode) {
			t.Fatalf("%s 的回填下标 = %d, want %d", mode, got, sslModeIndex(mode))
		}
		collected, err := v.collectForm()
		if err != nil {
			t.Fatal(err)
		}
		if got := collected.Option(config.OptionSSLMode); got != mode {
			t.Fatalf("收表得到 sslmode = %q, want %q", got, mode)
		}
		if dsn := config.PostgresDSN(collected); !strings.Contains(dsn, "sslmode="+mode) {
			t.Fatalf("连接串没带上选中的档位: %s", dsn)
		}
	}

	// 新建（clearForm）与从没填过这一档的旧配置都必须落在不加密上：内网单机 PG 的
	// ssl 默认就是 off，缺省档选 require 等于整档功能连不通（§6.12.9 拍板维持）。
	v.clearForm()
	if v.SSLEnabled.Value {
		t.Fatal("clearForm 后勾选框是勾上的")
	}
	v.Engine.Selected = engineIndex(config.ProfilePostgres)
	v.Alias.Editor.SetText("pg")
	v.Host.Editor.SetText("h")
	fresh, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if got := fresh.PostgresSSLMode(); got != config.PostgresSSLModeDisable {
		t.Fatalf("clearForm 后 = %q, want %q", got, config.PostgresSSLModeDisable)
	}

	v.fillForm(config.ConnectionProfile{Name: "pg", Type: config.ProfilePostgres, Host: "h"})
	if v.SSLEnabled.Value {
		t.Fatal("旧配置（无 Options）回填后勾选框是勾上的")
	}
	legacy, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if got := legacy.PostgresSSLMode(); got != config.PostgresSSLModeDisable {
		t.Fatalf("旧配置落回 %q, want %q", got, config.PostgresSSLModeDisable)
	}
}

// 勾选框管「要不要加密」，证书路径管「怎么加密」，两件事各自独立：取消勾选只把整段
// 从连接串里摘掉，界面上已经填好的路径必须留着（§6.13.7-C：来回切不丢工作）。
func TestSSLUncheckKeepsPathsButDropsThemFromDSN(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	v.clearForm()
	v.Engine.Selected = engineIndex(config.ProfilePostgres)
	v.Alias.Editor.SetText("pg")
	v.Host.Editor.SetText("h")
	v.Port.Editor.SetText("5432")
	v.SSLEnabled.Value = true
	v.SSLMode.Selected = sslModeIndex(config.PostgresSSLModeVerifyFull)
	v.SSLRootCert.setText(`C:\certs\root.crt`)
	v.SSLCert.setText(`C:\certs\client.crt`)
	v.SSLKey.setText(`C:\certs\client.key`)

	enabled, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	dsn := config.PostgresDSN(enabled)
	for _, want := range []string{"sslmode=verify-full", "sslrootcert=", "sslcert=", "sslkey="} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("启用加密的连接串缺 %q：%s", want, dsn)
		}
	}

	v.SSLEnabled.Value = false
	disabled, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	// 值还在界面上，也还在配置里——只是不下发。
	if got := v.SSLRootCert.text(); got != `C:\certs\root.crt` {
		t.Fatalf("取消勾选后界面上的根证书 = %q, want 原值", got)
	}
	if got := disabled.Option(config.OptionSSLRootCert); got != `C:\certs\root.crt` {
		t.Fatalf("取消勾选后配置里的根证书 = %q, want 原值", got)
	}
	if got := disabled.PostgresSSLMode(); got != config.PostgresSSLModeDisable {
		t.Fatalf("取消勾选后档位 = %q", got)
	}
	if off := config.PostgresDSN(disabled); strings.Contains(off, "sslcert") || !strings.Contains(off, "sslmode=disable") {
		t.Fatalf("未启用加密的连接串仍带着证书段：%s", off)
	}
}

// MSSQL 的勾选框不是「sslmode 的翻译」：启用时必须把 trustservercertificate 显式写
// 出来，因为驱动在见到 encrypt 之后把它的缺省从 true 翻成了 false。少写这一次，
// 用户勾了「跳过服务器证书校验」却仍被自签证书挡住。
func TestMSSQLSSLCheckboxRoundTripsIntoDSN(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	v.clearForm()
	v.Engine.Selected = engineIndex(config.ProfileMSSQL)
	v.Alias.Editor.SetText("ms")
	v.Host.Editor.SetText("h")
	v.Port.Editor.SetText("1433")
	off, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if len(off.Options) != 0 {
		t.Fatalf("未勾选加密的 MSSQL 资产带上了 Options = %v", off.Options)
	}

	v.SSLEnabled.Value = true
	v.SSLRootCert.setText(`C:\certs\server.pem`)
	on, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if got := on.Option(config.OptionEncrypt); got != config.MSSQLEncryptRequired {
		t.Fatalf("encrypt = %q, want %q", got, config.MSSQLEncryptRequired)
	}
	if got := on.Option(config.OptionTrustServerCert); got != "false" {
		t.Fatalf("trustservercertificate = %q, want false（勾选框没勾）", got)
	}
	if got := on.Option(config.OptionTLSCertificate); got != `C:\certs\server.pem` {
		t.Fatalf("certificate = %q", got)
	}

	v.SSLTrustCert.Value = true
	trust, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if got := trust.Option(config.OptionTrustServerCert); got != "true" {
		t.Fatalf("勾选跳过校验后 trustservercertificate = %q, want true", got)
	}

	// 回填同一条资产：勾选框与两格值都要按存的样子还原，不能靠界面当下的残值蒙对。
	v.clearForm()
	v.fillForm(trust)
	if !v.SSLEnabled.Value || !v.SSLTrustCert.Value {
		t.Fatalf("回填后勾选框 = %t/%t", v.SSLEnabled.Value, v.SSLTrustCert.Value)
	}
	if got := v.SSLRootCert.text(); got != `C:\certs\server.pem` {
		t.Fatalf("回填后服务器证书 = %q", got)
	}
}

// 从「开了 SSL、填了证书」的资产切到没开的：分区必须整体复位。不清的话界面会留着
// 上一条的路径，看着像这条也开了加密，再保存一次就把它们写进了不该写的资产。
func TestFillFormResetsSSLSectionBetweenProfiles(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	v.fillForm(config.ConnectionProfile{
		Name: "on", Type: config.ProfilePostgres, Host: "h",
		Options: map[string]string{"sslmode": config.PostgresSSLModeVerifyFull, "sslrootcert": `C:\certs\root.crt`},
	})
	if !v.SSLEnabled.Value {
		t.Fatal("启用加密的资产回填后勾选框没勾上")
	}
	v.fillForm(config.ConnectionProfile{Name: "off", Type: config.ProfilePostgres, Host: "h"})
	if v.SSLEnabled.Value || v.SSLMode.Selected != 0 || v.SSLRootCert.text() != "" {
		t.Fatalf("切到未加密资产后分区没复位: %t/%d/%q", v.SSLEnabled.Value, v.SSLMode.Selected, v.SSLRootCert.text())
	}
}

// SSL 分区只属于 PG/MSSQL：在 MySQL 资产上不该留下任何 SSL 键，切引擎时界面上
// 残留的勾选也不能漂到别的引擎（collectForm 按当前引擎重建 Options）。
func TestSSLModeSelectionStaysOutOfOtherEngines(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	v := NewView()
	v.category = CategoryDB

	v.clearForm()
	v.SSLEnabled.Value = true
	v.SSLMode.Selected = len(pgSSLModes) - 1
	v.SSLRootCert.setText(`C:\certs\root.crt`)
	v.Engine.Selected = engineIndex(config.ProfileMySQL)
	v.Alias.Editor.SetText("my")
	v.Host.Editor.SetText("h")
	v.Port.Editor.SetText("3306")
	v.Database.Editor.SetText("db")
	collected, err := v.collectForm()
	if err != nil {
		t.Fatal(err)
	}
	if len(collected.Options) != 0 {
		t.Fatalf("MySQL 资产带上了 Options = %v", collected.Options)
	}
	if got := v.sslSectionVisible(); got {
		t.Fatal("MySQL 竟然显示了 SSL 分区")
	}
	// Oracle 也没有：它的 TLS 只有 WALLET（一个目录，不是文件），V1 不碰。
	v.Engine.Selected = engineIndex(config.ProfileOracle)
	if v.sslSectionVisible() {
		t.Fatal("Oracle 竟然显示了 SSL 分区")
	}
	for _, typ := range []config.ProfileType{config.ProfilePostgres, config.ProfileMSSQL} {
		v.Engine.Selected = engineIndex(typ)
		if !v.sslSectionVisible() {
			t.Fatalf("%s 应该显示 SSL 分区", typ)
		}
	}
}

// 下标越界（-1 是「没选」的既有表示）不能生成空 sslmode 的连接串。
func TestSSLModeIndexHelpersAreInversesAndTolerant(t *testing.T) {
	if len(pgSSLModes) != 3 {
		t.Fatalf("档位只有追加不能插队，现有 %d 档：%v", len(pgSSLModes), sslModeLabels())
	}
	for i := range pgSSLModes {
		if got := sslModeIndex(sslModeAt(i)); got != i {
			t.Fatalf("第 %d 档去了又回成了 %d", i, got)
		}
		// 勾选框就是 disable 的开关，所以下拉里不该有任何一档写着不加密。
		if pgSSLModes[i].value == config.PostgresSSLModeDisable {
			t.Fatalf("第 %d 档是 disable，与勾选框重复", i)
		}
	}
	for _, index := range []int{-1, len(pgSSLModes), 99} {
		if got := sslModeAt(index); got != pgSSLModes[0].value {
			t.Fatalf("下标 %d 没落回第一档: %q", index, got)
		}
	}
	if got := sslModeIndex("prefer"); got != 0 {
		t.Fatalf("驱动支持但界面没有的档位没落回第一档: %d", got)
	}
}
