package config

import (
	"net/url"
	"strings"
	"testing"

	"github.com/lib/pq"
)

// parseDSN 用驱动自己的解析函数读回连接串。
// 断言写在解析结果上而不是字符串拼装上：只有 lib/pq 认得的东西才算真的能连。
func parseDSN(t *testing.T, p ConnectionProfile) map[string]string {
	t.Helper()
	raw, err := pq.ParseURL(PostgresDSN(p))
	if err != nil {
		t.Fatalf("lib/pq 拒绝了这个 DSN %q: %v", PostgresDSN(p), err)
	}
	return parseConnStrings(t, raw)
}

// parseConnStrings 拆 `k='v' k2='v2'`，反解 lib/pq 的 `\'`/`\\` 转义。
// 它是手写的最小解码器，故意与 escaper 用不同实现，这样两处同时错也能露出来。
// 值里可以有空格（库名带空格是合法的），所以不能按空格切。
func parseConnStrings(t *testing.T, raw string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for i := 0; i < len(raw); {
		for i < len(raw) && raw[i] == ' ' {
			i++
		}
		if i >= len(raw) {
			break
		}
		eq := strings.IndexByte(raw[i:], '=')
		if eq < 0 {
			t.Fatalf("连接串片段 %q 不是 key=value", raw[i:])
		}
		key := raw[i : i+eq]
		i += eq + 1
		if i >= len(raw) || raw[i] != '\'' {
			t.Fatalf("键 %s 的值没按 lib/pq 的形式加引号：%q", key, raw[i:])
		}
		i++
		var value strings.Builder
		closed := false
		for i < len(raw) && !closed {
			switch raw[i] {
			case '\\':
				if i+1 < len(raw) && (raw[i+1] == '\'' || raw[i+1] == '\\') {
					value.WriteByte(raw[i+1])
					i += 2
					continue
				}
				value.WriteByte(raw[i])
				i++
			case '\'':
				closed = true
				i++
			default:
				value.WriteByte(raw[i])
				i++
			}
		}
		if !closed {
			t.Fatalf("键 %s 的值引号没闭合：%q", key, raw)
		}
		out[key] = value.String()
	}
	return out
}

func TestPostgresDSNUsesDefaultPortAndAppName(t *testing.T) {
	v := ConnectionProfile{
		Type: ProfilePostgres, Host: "pg.example", Port: 5432, User: "app",
		Password: "secret", Database: "sales",
	}
	if got, want := PostgresDSN(v), "postgres://app:secret@pg.example:5432/sales?application_name=DBOpsStudio2026&sslmode=disable"; got != want {
		t.Fatalf("dsn = %q, want %q", got, want)
	}
	params := parseDSN(t, v)
	for key, want := range map[string]string{
		"user": "app", "password": "secret", "host": "pg.example", "port": "5432",
		"dbname": "sales", "application_name": InternalPostgresAppName,
	} {
		if params[key] != want {
			t.Fatalf("%s = %q, want %q", key, params[key], want)
		}
	}
}

// 密码和库名里带 URL 保留字符是常态。这里钉的是「转义恰好一次」：
// 自己再 PathEscape 一遍会让 50% 变成 50%25，用户看到的是连不上或连错库。
func TestPostgresDSNEscapesSpecialCharactersOnce(t *testing.T) {
	v := ConnectionProfile{
		Type: ProfilePostgres, Host: "pg.example", Port: 5433, User: "admin(x)",
		Password: "p@ss:w/rd#1 'q\\z", Database: "50% sales",
	}
	params := parseDSN(t, v)
	for key, want := range map[string]string{
		"user": "admin(x)", "password": "p@ss:w/rd#1 'q\\z", "dbname": "50% sales", "port": "5433",
	} {
		if params[key] != want {
			t.Fatalf("%s = %q, want %q（dsn = %s）", key, params[key], want, PostgresDSN(v))
		}
	}
}

// 端口为 0（用户没填）时不能留个空 port：PG 的默认端口要交给驱动判定，
// 写死 0 会连到 localhost:0。
// 这里比的是**原始串**而不是反解结果：`pq.ParseURL` 会丢掉空值参数（见上面那段），
// 只断反解出来的键，就分不出「没写」和「写了个空」。
func TestPostgresDSNOmitsEmptyParts(t *testing.T) {
	v := ConnectionProfile{Type: ProfilePostgres, Host: "pg.example"}
	raw := PostgresDSN(v)
	if want := "postgres://pg.example?application_name=" + InternalPostgresAppName + "&sslmode=disable"; raw != want {
		t.Fatalf("dsn = %q, want %q", raw, want)
	}
	params := parseDSN(t, v)
	if params["host"] != "pg.example" || params["application_name"] != InternalPostgresAppName {
		t.Fatalf("params = %v", params)
	}
}

// sslmode **总是显式出现在连接串里**，缺省档是 disable 而不是 lib/pq 的 require。
// 理由不是风格：lib/pq 的 require 在没开 TLS 的实例上不会退回明文，而是直接
// `pq: SSL is not enabled on the server` 连不上，而现场（内网/单机/较老版本）的
// PG 默认就是 `ssl = off`——吃驱动缺省等于整档 PG 功能一个都连不通。
// 认不出的值（包括 psql 用户习惯的 prefer，lib/pq 没有这一档）落回 disable，
// 而不是原样写进连接串让驱动报错。
func TestPostgresDSNAlwaysStatesSSLMode(t *testing.T) {
	cases := []struct {
		name    string
		options map[string]string
		want    string
	}{
		{"没写过", nil, PostgresSSLModeDisable},
		{"空串", map[string]string{"sslmode": ""}, PostgresSSLModeDisable},
		{"前后空格", map[string]string{"sslmode": " require "}, PostgresSSLModeRequire},
		{"大小写", map[string]string{"sslmode": "REQUIRE"}, PostgresSSLModeRequire},
		{"prefer（lib/pq 没有这一档）", map[string]string{"sslmode": "prefer"}, PostgresSSLModeDisable},
		{"驱动认的第三档", map[string]string{"sslmode": "verify-full"}, PostgresSSLModeVerifyFull},
		{"驱动认的第二档", map[string]string{"sslmode": "verify-ca"}, PostgresSSLModeVerifyCA},
	}
	for _, c := range cases {
		profile := ConnectionProfile{Type: ProfilePostgres, Host: "h", Options: c.options}
		if got := profile.PostgresSSLMode(); got != c.want {
			t.Errorf("%s: PostgresSSLMode() = %q, want %q", c.name, got, c.want)
		}
		if got := parseDSN(t, profile)["sslmode"]; got != c.want {
			t.Errorf("%s: 连接串里的 sslmode = %q, want %q（dsn = %s）", c.name, got, c.want, PostgresDSN(profile))
		}
	}
}

// 证书路径的两条规矩钉在这里，因为它们都不报错：
//   - 空值整键省略，而且**必须拿原始连接串来查**：`pq.ParseURL` 会把空值参数整个丢掉
//     （url.go:43-47 的 accrue 判 `if v != ""`），于是「我们写了 `sslcert=`」与「我们没写」
//     在反解结果里是同一个形状，只断反解出来的键等于恒绿。省略的理由是配置里不留一个
//     看着像设置过的空字段；它**挡不住**驱动去读 `%USERPROFILE%\.postgresql\postgresql.crt`
//     ——那一段判的是值为空（ssl.go:115-117），与键在不在无关，且只在默认文件真的存在时
//     才发证书、不存在静默跳过（ssl.go:123-125）。这条兜底在连接串层面关不掉，与 psql 同规。
//   - 未勾选时整段省略，但配置里的值留着（界面上来回切不丢已填的路径）。
func TestPostgresDSNCarriesCertPathsOnlyWhenMeaningful(t *testing.T) {
	enabled := ConnectionProfile{Type: ProfilePostgres, Host: "h", Options: map[string]string{
		"sslmode":     PostgresSSLModeVerifyFull,
		"sslrootcert": `C:\certs\root.crt`,
		"sslcert":     "",
		"sslkey":      "   ",
	}}
	params := parseDSN(t, enabled)
	if params["sslrootcert"] != `C:\certs\root.crt` {
		t.Fatalf("根证书没进连接串：%v", params)
	}
	enabledDSN := PostgresDSN(enabled)
	for _, key := range []string{"sslcert", "sslkey"} {
		if strings.Contains(enabledDSN, key+"=") {
			t.Fatalf("空白值连键名都不该出现在原始串里，%s：%s", key, enabledDSN)
		}
	}

	// 同一份 Options 把档位换成 disable：证书段整体不发，其余参数照发。
	// 同样查原始串——反解结果里「不发」与「发了个空值」长得一样。
	disabled := ConnectionProfile{Type: ProfilePostgres, Host: "h", Options: map[string]string{
		"sslmode": PostgresSSLModeDisable, "sslrootcert": `C:\certs\root.crt`,
	}}
	disabledDSN := PostgresDSN(disabled)
	for _, key := range sslFileOptions {
		if strings.Contains(disabledDSN, key+"=") {
			t.Fatalf("未启用加密却下发了证书，%s：%s", key, disabledDSN)
		}
	}
	params = parseDSN(t, disabled)
	if params["sslmode"] != PostgresSSLModeDisable {
		t.Fatalf("sslmode = %q", params["sslmode"])
	}
	if params["host"] != "h" || params["application_name"] != InternalPostgresAppName {
		t.Fatalf("省略证书段时其余参数也变了：%v", params)
	}
}

// MSSQL 的 SSL 键在「未启用」时**一个都不写**。这不是省事：go-mssqldb 在 DSN 里没有
// encrypt 时是「提议 TLS、服务端不配合就照连」且 trustServerCert=true（conn_str.go:208-224），
// 写 encrypt=disable 才是完全不谈 TLS。把既有资产从「省略」改成「disable」，
// 强制加密的实例会忽然连不上。
func TestMSSQLDSNKeepsLegacyShapeWithoutSSL(t *testing.T) {
	p := ConnectionProfile{Type: ProfileMSSQL, Host: "sql.example", Port: 1433, User: "sa", Password: "pw", Database: "msdb"}
	want := "sqlserver://sa:pw@sql.example:1433?app+name=DBOpsStudio2026&database=msdb"
	if got := MSSQLDSN(p); got != want {
		t.Fatalf("dsn = %q, want %q", got, want)
	}
	// 带着界面上残留的证书路径但没勾选，也不许漏进连接串。
	stray := p
	stray.Options = map[string]string{"certificate": `C:\certs\srv.pem`, "trustservercertificate": "true"}
	if got := MSSQLDSN(stray); got != want {
		t.Fatalf("未启用加密时连接串变了：%q != %q", got, want)
	}
}

func TestMSSQLDSNSEndsExplicitEncryptionKeys(t *testing.T) {
	cases := []struct {
		name    string
		options map[string]string
		want    map[string]string
		absent  []string
	}{
		{
			name:    "启用并跳过校验",
			options: map[string]string{"encrypt": MSSQLEncryptRequired, "trustservercertificate": "true"},
			want:    map[string]string{"encrypt": MSSQLEncryptRequired, "trustservercertificate": "true"},
			absent:  []string{"certificate"},
		},
		{
			name: "启用并校验指定证书",
			options: map[string]string{
				"encrypt": MSSQLEncryptRequired, "trustservercertificate": "false",
				"certificate": `C:\certs\srv.pem`,
			},
			want: map[string]string{
				"encrypt": MSSQLEncryptRequired, "trustservercertificate": "false",
				"certificate": `C:\certs\srv.pem`,
			},
		},
		{
			// 旧值改写：`1.12.0+ui` 第一版把 encrypt 写成了 required，而 go-mssqldb 的取值表
			// 里没有这一档（连串会解析失败）。配置里带着它的资产必须仍然读成「已勾选」，
			// 并在下发时改写成驱动认得的值——判据见 config.mssqlEncryptOnValues。
			name:    "配置里是早期误写的 required",
			options: map[string]string{"encrypt": "required", "trustservercertificate": "true"},
			want:    map[string]string{"encrypt": MSSQLEncryptRequired, "trustservercertificate": "true"},
			absent:  []string{"certificate"},
		},
	}
	for _, c := range cases {
		p := ConnectionProfile{Type: ProfileMSSQL, Host: "h", User: "sa", Password: "pw", Options: c.options}
		dsn := MSSQLDSN(p)
		values, err := url.ParseQuery(strings.TrimPrefix(dsn, "sqlserver://sa:pw@h?"))
		if err != nil {
			t.Fatalf("%s: 解析连接串失败: %v", c.name, err)
		}
		for key, want := range c.want {
			if got := values.Get(key); got != want {
				t.Errorf("%s: %s = %q, want %q（dsn = %s）", c.name, key, got, want, dsn)
			}
		}
		for _, key := range c.absent {
			if values.Has(key) {
				t.Errorf("%s: 该缺席的键 %s 竟然下发了：%s", c.name, key, dsn)
			}
		}
	}
}

// 命名实例是 SQL 跟踪引擎专用的第三条构造路径。它必须跟设置中心共用同一段 SSL 逻辑，
// 否则「测试连接通了、跟踪却连不上」这种最难归因的分叉又会长回来。
func TestMSSQLDSNWithInstanceKeepsSSLOptions(t *testing.T) {
	p := ConnectionProfile{
		Type: ProfileMSSQL, Host: "h", User: "sa", Password: "pw", Database: "msdb",
		Options: map[string]string{"encrypt": MSSQLEncryptRequired, "trustservercertificate": "false"},
	}
	dsn := MSSQLDSNWithInstance(p, "SQLEXPRESS")
	for _, want := range []string{"instance=SQLEXPRESS", "encrypt=" + MSSQLEncryptRequired, "trustservercertificate=false", "database=msdb"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("连接串缺 %q：%s", want, dsn)
		}
	}
	if got := MSSQLDSNWithInstance(p, "   "); strings.Contains(got, "instance=") || !strings.Contains(got, "encrypt="+MSSQLEncryptRequired) {
		t.Fatalf("空白实例名不该留下空键：%s", got)
	}
}
