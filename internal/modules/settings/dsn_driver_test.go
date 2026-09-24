package settings

// 连接串的「驱动那一侧收不收得下」闸门。
//
// 为什么要有这一份：config/dsn_test.go 比的是键名与值，而值**在不在驱动的取值表里**它比不了。
// 这一类比键名更要命，因为失败发生在上网之前、错误又不指向凭据——
// `1.12.0+ui` 第一版按界面上的「需要加密」给 MSSQL 写了 `encrypt=required`，而 go-mssqldb
// 的取值表（`msdsn/conn_str.go:208-215`）里根本没有 required：勾上那一格之后每条 MSSQL 连接
// 都以 `invalid encrypt 'required'` 失败。当时的 40 多条连接串断言一条没拦住，因为它们
// 各自抄了一份取值表跟自己对——自己抄的就是那个错的值。只有把串交给驱动才算问过真答案。
//
// 跑法上不需要任何数据库：go-mssqldb 先解析连接串、后拨号，所以对一个必然拒绝连接的本地端口
// （127.0.0.1:1）去 Ping，错误落在哪一步就把连接串的哪一段证到了。

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// probeHost/probePort 是刻意挑的「一定拨不通、但拨得到协议栈」的地址：连接串解析在拨号之前，
// 所以错误里出现 dial 就说明驱动已经把串收下了。
const (
	probeHost = "127.0.0.1"
	probePort = 1
)

func mssqlProbeProfile(options map[string]string) config.ConnectionProfile {
	return config.ConnectionProfile{
		Type: config.ProfileMSSQL, Name: "probe", Host: probeHost, Port: probePort,
		User: "probe-user", Password: "probe-password", Database: "tempdb", Options: options,
	}
}

// mssqlProbeStage 把连接串交给驱动走一遍，返回错误落在哪一步：
// net=拨号（说明串收下了）、tls=TLS/证书准备、other=别处。
func mssqlProbeStage(t *testing.T, dsn string) (stage string, message string) {
	t.Helper()
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		return "open", err.Error()
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = db.PingContext(ctx)
	if err == nil {
		t.Fatalf("连到 %s:%d 竟然成功了，这台机器上不该有这个监听", probeHost, probePort)
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "dial tcp"):
		return "net", text
	case strings.Contains(text, "failed to setup TLS"), strings.Contains(text, "invalid encrypt"),
		strings.Contains(text, "invalid trust server certificate"):
		return "tls", text
	}
	return "other", text
}

func TestMSSQLDSNsAreAcceptedByDriver(t *testing.T) {
	dir := t.TempDir()
	// 内容无所谓：驱动在解析阶段只 os.ReadFile（`.pem`），PEM 解码要到真正握手时才做。
	// 这里要证的只是「certificate 这个键真的被驱动读了」，不是证书本身对不对。
	existing := filepath.Join(dir, "server.pem")
	if err := os.WriteFile(existing, []byte("placeholder, never parsed this far\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		options map[string]string
	}{
		{"未勾选：一个 SSL 键都不写", nil},
		{"勾选 + 跳过证书校验", map[string]string{
			config.OptionEncrypt: config.MSSQLEncryptRequired, config.OptionTrustServerCert: "true"}},
		{"勾选 + 校验 + 真实存在的服务器证书", map[string]string{
			config.OptionEncrypt: config.MSSQLEncryptRequired, config.OptionTrustServerCert: "false",
			config.OptionTLSCertificate: existing}},
		// 配置里带着早期误写的 required：要读成「已勾选」并改写成驱动认得的值，
		// 而不是弹回未勾选、下一次保存顺手把加密关掉（判据见 config.mssqlEncryptOnValues）。
		{"配置里是误写的 required", map[string]string{
			config.OptionEncrypt: "required", config.OptionTrustServerCert: "true"}},
	}
	for _, c := range cases {
		dsn := config.MSSQLDSN(mssqlProbeProfile(c.options))
		stage, message := mssqlProbeStage(t, dsn)
		if stage != "net" {
			t.Fatalf("%s：驱动没收下连接串（阶段=%s）：%s", c.name, stage, message)
		}
	}
}

// 证书路径那一段单独问驱动：填了路径就必须真的去读它。
//
// 「文件不存在」与「扩展名不支持」两种失败都必须带着路径/扩展名原样回到错误里——这也是
// 推荐 D（保存放行、错误由驱动给并透传到状态行）在 MSSQL 这一侧的形状。上一版这条只能记未验，
// 因为按 §6.13.2 的判断「驱动拿到路径之后读不读得动」得真连上才算；实际是驱动的读取发生在拨号之前。
func TestMSSQLCertificatePathIsReadByDriver(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.pem")

	stage, message := mssqlProbeStage(t, config.MSSQLDSN(mssqlProbeProfile(map[string]string{
		config.OptionEncrypt: config.MSSQLEncryptRequired, config.OptionTrustServerCert: "false",
		config.OptionTLSCertificate: missing,
	})))
	if stage != "tls" || !strings.Contains(message, "cannot read certificate") || !strings.Contains(message, missing) {
		t.Fatalf("证书文件不存在时没有以驱动那句读文件失败收场（阶段=%s）：%s", stage, message)
	}

	// SQL Server 导出的证书默认后缀是 .cer，而驱动只认 .pem / .der（msdsn/conn_str.go:154-164）。
	// 界面上的浏览按钮不筛后缀，所以这一档必然由用户点出来——错误得说清是哪一种。
	cer := filepath.Join(dir, "server.cer")
	if err := os.WriteFile(cer, []byte("irrelevant\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stage, message = mssqlProbeStage(t, config.MSSQLDSN(mssqlProbeProfile(map[string]string{
		config.OptionEncrypt: config.MSSQLEncryptRequired, config.OptionTrustServerCert: "false",
		config.OptionTLSCertificate: cer,
	})))
	if stage != "tls" || !strings.Contains(message, "is not supported") {
		t.Fatalf(".cer 应以「扩展名不支持」失败（阶段=%s）：%s", stage, message)
	}
}

// 反例：证明上面那两条不是恒绿断言。这条写的是**裸串**而不是走 MSSQLDSN——修好之后
// 连接串已经不可能再带 required，只有直接递给驱动才能证到「required 这一档真的会被拒」。
// 哪天驱动改成认 required 了，这里会红，届时再回头看上面那两档的取值。
func TestMSSQLEncryptRequiredIsNotADriverValue(t *testing.T) {
	stage, message := mssqlProbeStage(t,
		"sqlserver://probe-user:probe-password@"+probeHost+":1?database=tempdb&encrypt=required")
	if stage != "tls" || !strings.Contains(message, "invalid encrypt") {
		t.Fatalf("encrypt=required 本该被驱动拒绝，实得（阶段=%s）：%s", stage, message)
	}
}
