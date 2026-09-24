package config

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// 连接串构造函数放在 config 包，是因为同一条 DSN 有多个消费方：设置中心的「测试连接」、
// SQL 查询的 buildDSN、MSSQL 跟踪引擎，以及 DBOPS_LIVE 实机闸门。这些消费方必须共用一份
// 实现，否则「测试连接用的参数」与「真正跑查询用的参数」会静默分叉——不报错，只是行为不同。
// 这里放 PostgreSQL 与 MSSQL；MySQL/Oracle 的 DSN 仍在各自模块里，动它们不属于本笔改动。

// SSL 相关参数在 Options 里的键名，一律**直接用驱动的连接串参数名**，不做二次抽象：
// 配置文件里看到什么，发出去的就是什么，排查时不必再查一层映射表。
const (
	OptionSSLMode         = "sslmode"
	OptionSSLRootCert     = "sslrootcert"
	OptionSSLCert         = "sslcert"
	OptionSSLKey          = "sslkey"
	OptionEncrypt         = "encrypt"
	OptionTLSCertificate  = "certificate"
	OptionTrustServerCert = "trustservercertificate"
)

// PG 的传输加密档位取值。lib/pq 只认 require（它自己的缺省：加密但不校验证书）、
// verify-ca、verify-full 与 disable，**没有 psql 那个 prefer**，所以「服务端支持才
// 加密、不支持就退回明文」在一条连接串里做不到；要那种行为必须自己先发一次连接。
// 可核对于 `lib/pq@v1.10.9/ssl.go:19-51` 的 switch。
const (
	PostgresSSLModeDisable    = "disable"
	PostgresSSLModeRequire    = "require"
	PostgresSSLModeVerifyCA   = "verify-ca"
	PostgresSSLModeVerifyFull = "verify-full"
)

// MSSQL 的加密档位。go-mssqldb 认 mandatory/yes/1/t/true、disable、strict、
// optional/no/0/f/false（`msdsn/conn_str.go:208-215`），本工具只用其中两档：
// 不启用时**整键省略**（保持这一版之前的行为，见 MSSQLDSN 的注释），启用时写 mandatory。
//
// 为什么不是界面上那句「需要加密」对应的 required：驱动的取值表里**没有** required，
// 写进去会在解析连接串时就以 `invalid encrypt 'required'` 失败，连都连不上、更到不了服务端。
// 1.12.0+ui 第一版正是写了 required，闸门见 settings 的 TestMSSQLDSNIsAcceptedByDriver。
const (
	MSSQLEncryptRequired = "mandatory"
)

// PostgresSSLMode 返回这条连接实际生效的档位。认不出的值（含空、含 lib/pq 不支持的
// prefer）一律落回 disable。
//
// 缺省取 disable 而不是沿用 lib/pq 的 require，是因为 require 在没开 TLS 的实例上
// 不是「降级成明文」而是**直接连不上**（`pq: SSL is not enabled on the server`），
// 而内网/单机/较老版本的 PG 实例默认就是 `ssl = off`。本工具其余驱动的缺省都是
// 「服务端不配合也照连」，PG 是唯一的例外。2026-09-24 拍板维持这一缺省（口径见 §6.12.9）。
func (p ConnectionProfile) PostgresSSLMode() string {
	mode := strings.ToLower(strings.TrimSpace(p.Option(OptionSSLMode)))
	switch mode {
	case PostgresSSLModeRequire, PostgresSSLModeVerifyCA, PostgresSSLModeVerifyFull:
		return mode
	default:
		return PostgresSSLModeDisable
	}
}

// PostgresSSLEnabled 是「这条 PG 连接要不要加密」的唯一判据：界面上的勾选框、
// 连接串里要不要下发证书路径，三处都读它，不各自再推一遍。
func (p ConnectionProfile) PostgresSSLEnabled() bool {
	return p.PostgresSSLMode() != PostgresSSLModeDisable
}

// MSSQLSSLEnabled 同上。判据是显式写了「要加密」那一档：go-mssqldb 在 DSN 里
// **没有** encrypt 时的行为是「提议 TLS、对方不应就继续」且顺带把证书校验关掉
// （`conn_str.go:202-223`），那是本工具一直以来的默认，不该被一次界面改动悄悄翻掉，
// 所以未勾选时我们一个 SSL 键都不写，而不是写 `encrypt=disable`
// ——后者是 EncryptionDisabled（完全不谈 TLS），与「省略」不等价。
func (p ConnectionProfile) MSSQLSSLEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(p.Option(OptionEncrypt)))
	for _, on := range mssqlEncryptOnValues {
		if v == on {
			return true
		}
	}
	return false
}

// mssqlEncryptOnValues 是「这条连接要加密」在配置里可能被写成的样子：驱动自己认的那几个
// 同义词（`conn_str.go:209`），外加 required —— 那是 `1.12.0+ui` 第一版误写进配置的值。
// 认下它，那条资产才仍然显示为已勾选、并在下次保存时被改写成驱动认得的 mandatory；
// 不认的话用户看到的会是「勾选框自己弹回去」，而保存顺手把加密关掉了。
var mssqlEncryptOnValues = []string{MSSQLEncryptRequired, "yes", "1", "t", "true", "required"}

// MSSQLTrustServerCert 仅在启用加密时有意义：显式写了 encrypt 之后，go-mssqldb 的
// trustServerCert 缺省是 false（与省略 encrypt 时的 true 相反），所以这一档必须由界面
// 明确给值、连接串里明确写出来，不吃驱动的隐式缺省。
func (p ConnectionProfile) MSSQLTrustServerCert() bool {
	v, err := strconv.ParseBool(strings.TrimSpace(p.Option(OptionTrustServerCert)))
	return err == nil && v
}

// sslFileOptions 是「勾选加密之后才下发」的证书路径键，空值整键省略。
//
// 省略是为了**配置里不留一个看着像设置过的空字段**，而不是为了挡住驱动的兜底 ——
// 这一条得写准，因为读源码的结论与直觉相反：lib/pq 判的是「值为空」而不是「键在不在」
// （ssl.go:115-117 拿 o["sslcert"]，长度为 0 就去拼 %USERPROFILE%\.postgresql\postgresql.crt），
// 而它自己的 ParseURL 又会把空值参数整条丢掉（url.go:43-47 的 accrue：`if v != ""`），
// 所以 `sslcert=` 与「根本没写 sslcert」到了驱动手里是同一个东西 —— 家目录兜底在连接串
// 层面关不掉。兜底只在默认文件真的存在时才发那份证书，不存在时静默跳过（ssl.go:123-125），
// 与 psql 同规，是驱动行为而非本工具的缺陷，界面上也没有关它的开关。
//
// 未勾选时整段省略是另一件事：界面上留着已填路径（来回切不丢工作），只是不发出去。
var sslFileOptions = []string{OptionSSLRootCert, OptionSSLCert, OptionSSLKey}

// PostgresDSN 生成 lib/pq 支持的 URL 形式连接串：用户名/密码交给 net/url 转义，
// 不在关键字串里手写引号规则。sslmode **总是显式写出来**，不吃 lib/pq 的缺省档，
// 这样连接串本身就说明这条连接要不要加密，不必再去查驱动的默认值。
func PostgresDSN(p ConnectionProfile) string {
	u := &url.URL{Scheme: "postgres"}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Password)
	}
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	u.Host = host
	if db := strings.TrimSpace(p.Database); db != "" {
		// 只赋未转义的原文：URL.String() 会转义一次，lib/pq 的 ParseURL 解一次，
		// 自己再 PathEscape 一遍会让库名里的 % 变成 %2525。
		u.Path = "/" + db
	}
	q := url.Values{}
	q.Set(OptionSSLMode, p.PostgresSSLMode())
	if p.PostgresSSLEnabled() {
		for _, key := range sslFileOptions {
			if v := strings.TrimSpace(p.Option(key)); v != "" {
				q.Set(key, v)
			}
		}
	}
	q.Set("application_name", InternalPostgresAppName)
	u.RawQuery = q.Encode()
	return u.String()
}

// MSSQLDSN 生成 go-mssqldb 的 URL 形式连接串。设置中心的「测试连接」与 SQL 查询都调它。
//
// 与 PG 相反，这里 SSL 相关的键**未启用时整段省略**：省略 encrypt 在 go-mssqldb 里
// 是「提议 TLS、服务端不配合就照连 + 不校验证书」，写 `encrypt=disable` 才是「完全不谈 TLS」，
// 两者不等价；把既有资产从「省略」改成「disable」会让强制加密的实例忽然连不上。
func MSSQLDSN(p ConnectionProfile) string {
	return buildMSSQLDSN(p, "")
}

// MSSQLDSNWithInstance 是 MSSQLDSN 加一个命名实例参数，只给 SQL 跟踪引擎用：
// 实例名来自那条路径上的 Service 字段，而设置中心与 SQL 查询两个消费方从来不填它
// （collectForm 只在 Oracle 分支写 Service）。把这条差异留在函数名上，不去改那两个
// 消费方的既有行为——它们对 legacy 配置里带着 Service 的资产会忽然按命名实例连，那是另一回事。
func MSSQLDSNWithInstance(p ConnectionProfile, instance string) string {
	return buildMSSQLDSN(p, instance)
}

func buildMSSQLDSN(p ConnectionProfile, instance string) string {
	u := &url.URL{Scheme: "sqlserver"}
	host := p.Host
	if p.Port != 0 {
		host = net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	}
	if p.User != "" {
		u.User = url.UserPassword(p.User, p.Password)
	}
	u.Host = host
	q := url.Values{}
	if db := strings.TrimSpace(p.Database); db != "" {
		q.Set("database", db)
	}
	if inst := strings.TrimSpace(instance); inst != "" {
		q.Set("instance", inst)
	}
	q.Set("app name", InternalMSSQLAppName)
	if p.MSSQLSSLEnabled() {
		q.Set(OptionEncrypt, MSSQLEncryptRequired)
		if v := strings.TrimSpace(p.Option(OptionTLSCertificate)); v != "" {
			q.Set(OptionTLSCertificate, v)
		}
		q.Set(OptionTrustServerCert, strconv.FormatBool(p.MSSQLTrustServerCert()))
	}
	u.RawQuery = q.Encode()
	return u.String()
}
