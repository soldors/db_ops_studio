package sql_query

// MSSQL 侧「勾上加密到底加密了没有」的实机闸门。默认跳过（DBOPS_LIVE 的口径见
// exec_procedure_live_test.go 那段），跑法：
//
//	DBOPS_LIVE=mssql go test ./internal/modules/sql_query -run TestLiveMSSQLEncryption -count=1 -v
//
// 全程只读：查的是当前会话自己的连接属性，不建对象、不改数据。
//
// 为什么读 sys.dm_exec_connections 而不是 CONNECTIONPROPERTY('encrypt_option')：本机
// SQL Server 2019 上后者对未加密的会话**返回 NULL**（2026-09-24 实测），拿 NULL 去比
// TRUE/FALSE 会让闸门要么误判要么恒绿。DMV 要 VIEW SERVER STATE，读不到就明确失败，
// 不静默降级成「没查到也算过」。

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

// mssqlSessionEncryptOption 按生产路径（buildDSN → sql.Open → 服务端 DMV）开一条连接，
// 返回服务端对**这条会话**的加密判定（"TRUE"/"FALSE"）。
//
// 日志里不打连接串：go-mssqldb 的 URL 形式把密码明文写在 userinfo 里。
func mssqlSessionEncryptOption(t *testing.T, p *config.ConnectionProfile) (string, error) {
	t.Helper()
	driver, dsn, err := NewView().buildDSN(p)
	if err != nil {
		return "", err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()
	var option sql.NullString
	err = db.QueryRowContext(ctx,
		"SELECT encrypt_option FROM sys.dm_exec_connections WHERE session_id = @@SPID").Scan(&option)
	if err != nil {
		return "", err
	}
	if !option.Valid {
		return "", nil
	}
	return strings.ToUpper(strings.TrimSpace(option.String)), nil
}

func TestLiveMSSQLEncryptionReachesServer(t *testing.T) {
	profile := liveProfile(t, config.ProfileMSSQL)

	baseline, err := mssqlSessionEncryptOption(t, profile)
	if err != nil {
		t.Fatalf("按配置里现有的档位连 %s 失败: %v", profile.Name, err)
	}
	if baseline != "TRUE" && baseline != "FALSE" {
		t.Fatalf("%s：服务端没给出 encrypt_option（DMV 读到了空值），这一档验不了", profile.Name)
	}
	t.Logf("现有档位（界面勾选态 = %v）下服务端报 encrypt_option = %s", profile.MSSQLSSLEnabled(), baseline)

	// A/B：把「需要加密」显式写进连接串再连一次。要证的是这一档真的到了线上——
	// 只断连接串里有没有那个键是恒绿的（config 那一侧的 dsn_test 管得了键名，管不了
	// 「驱动认不认这个值」和「服务端受不受这一档」，两件事它都够不着，见 §6.13.2）。
	on := *profile
	on.Options = map[string]string{
		config.OptionEncrypt:         config.MSSQLEncryptRequired,
		config.OptionTrustServerCert: "true",
	}
	encrypted, err := mssqlSessionEncryptOption(t, &on)
	switch {
	case err != nil:
		// 先排除「客户端自己把串写错了」这一类：驱动在解析连接串/读证书时就报的错，
		// 拿它当「服务端不肯做 TLS」是假通过——1.12.0+ui 第一版的 encrypt=required
		// 正是这样被一句宽松的字符串匹配放过去的（负对照实测）。
		message := strings.ToLower(err.Error())
		for _, marker := range []string{"invalid encrypt", "invalid trust server certificate",
			"cannot read certificate", "certificate type", "failed to setup tls"} {
			if strings.Contains(message, marker) {
				t.Fatalf("勾上加密后连 %s 失败，且失败在客户端这一侧（%q）：连接串或证书文件没写对，不是服务端的答复：%v",
					profile.Name, marker, err)
			}
		}
		// 剩下才是服务端/驱动的 TLS 拒绝：实例不做 TLS 时这是它给的答案。除此之外（凭据错、
		// 库不存在）说明闸门没跑到点上，不能蒙过去。
		if !strings.Contains(message, "ssl") && !strings.Contains(message, "tls") &&
			!strings.Contains(message, "encrypt") && !strings.Contains(message, "certificate") {
			t.Fatalf("勾上加密后连 %s 失败，但错误不像「TLS 被拒」，闸门没跑到点上: %v", profile.Name, err)
		}
		t.Logf("这台实例拒绝了客户端提议的 TLS（%v）：encrypt 那一档的实机成功路径仍未闭合，§10.3 记未验", err)
	case encrypted != "TRUE":
		t.Fatalf("连接串写了 %s 却拿到 encrypt_option=%q：这一档没生效", config.MSSQLEncryptRequired, encrypted)
	default:
		t.Logf("勾上加密后服务端报 encrypt_option = %s", encrypted)
		if baseline == "TRUE" && !profile.MSSQLSSLEnabled() {
			// 服务端强制加密：不勾也是 TRUE。这种实例上 A/B 拉不开，但「勾上必须加密」
			// 仍然成立，所以不判失败，只把话说明白。
			t.Logf("注意：这台实例强制加密（未勾选也 TRUE），本闸门在这一档上给不出 A/B 差")
		}
	}
}
