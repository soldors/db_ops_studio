package sql_query

import (
	"context"
	"errors"
	"io"
	"net"

	"db_ops_studio/internal/config"
)

// §6.21.15 ④：七态里的错误分类（二期最后一件）。
//
// 树的四档状态（加载中／已加载／空结果／未加载）一直是准的；缺的是**失败**那一档——
// 不管什么原因都只写一句「打开失败」，用户看不出下一步该去改什么：是账号没权限、
// 对象被删了，还是这台服务器根本连不上。这一颗纯函数把加载错误翻成四个桶 ＋ 一行文案。
//
// 判据全部来自**驱动带回来的码**（`driverErrorCode`：MSSQL/PG 走访问器，MySQL/Oracle
// 从原文里摘，形状见 exec_error.go 那张对照表），再加一层网络层兜底：拨号期的失败
// 没有数据库码，而 `*net.OpError`／到点的 ctx 同样说得清。
//
// **取不到码就是"未知"**，不许猜一档：猜错的代价是用户拿着「权限不足」去改权限，
// 而真正的问题是防火墙——那比一句诚实的「打开失败」坏得多。

type SchemaLoadState uint8

const (
	// SchemaLoadFailed 是兜底档：取不到码、或码不在表里 ⇒ 保持今天的「打开失败」。
	SchemaLoadFailed SchemaLoadState = iota
	// SchemaLoadDenied：能连上，但这个账号看不见它。
	SchemaLoadDenied
	// SchemaLoadMissing：对象没了（表被删/改名，或库名写错）。
	SchemaLoadMissing
	// SchemaLoadUnreachable：会话根本没建立起来——拨号失败、登录被拒、服务端不答话、
	// 以及我们自己那 5 秒目录超时（`loadNodeChildrenData` 里那个 WithTimeout）都落这一档。
	SchemaLoadUnreachable
)

// Text 是这一档在树行右端要说的话。
func (s SchemaLoadState) Text(dialect config.ProfileType) string {
	switch s {
	case SchemaLoadDenied:
		return "权限不足"
	case SchemaLoadMissing:
		// Oracle 的 ORA-00942 一句话同时覆盖"对象不存在"与"没有权限"（服务端就这么报，
		// 见 §6.21.15 ④ 记的那条）⇒ 这一家在树上如实写成两可；别家能分开就分开。
		if dialect == config.ProfileOracle {
			return "对象不存在或权限不足"
		}
		return "对象不存在"
	case SchemaLoadUnreachable:
		return "连接不可用"
	default:
		return "打开失败"
	}
}

// schemaLoadFailureState 是分类器本体。四家的码表逐条来自 §6.21.15 ④，各自写明为什么：
//
//   - MSSQL：`229`/`230`/`262` 是权限类（对象/列/建对象被拒），`208` 是"对象名无效"，
//     `18456` 登录失败、`4060` 打不开库、`53`/`10061`/`11001` 是网络层、`-2` 是驱动侧的
//     超时（go-mssqldb 自己给的号）。
//   - PG：SQLSTATE `42501` 权限、`42P01` 表不存在、`3F000` schema 不存在；
//     `08006`/`08001`/`08004` 连接类、`28P01`/`28000` 认证类、`57P03` 服务端还没起来、
//     `53300` 连接数满。
//   - MySQL：`1142`/`1044` 权限、`1146`/`1049` 表/库不存在、`1045` 登录被拒、
//     `1040`/`1130` 连接数/来源主机被拒、`2002`/`2003` 连不上服务端。
//   - Oracle：`01031` 权限、`00942` 对象（或权限）、`01017` 口令错、`01034` 实例没起、
//     `03113`/`03135` 连接断了、`12154`/`12170`/`12514`/`12541` 都是"到不了服务端"那一族、
//     `28000`/`28001` 账号被锁/口令过期。
func schemaLoadFailureState(err error, dialect config.ProfileType) SchemaLoadState {
	if err == nil {
		return SchemaLoadFailed
	}
	// 网络与超时先判：与方言无关，而且是真机上最常见的一族（地址写错、监听没开、网络抖）。
	var opErr *net.OpError
	if errors.As(err, &opErr) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return SchemaLoadUnreachable
	}
	code := driverErrorCode(err, dialect)
	if code == "" {
		return SchemaLoadFailed
	}
	switch dialect {
	case config.ProfileMSSQL:
		switch code {
		case "229", "230", "262":
			return SchemaLoadDenied
		case "208":
			return SchemaLoadMissing
		case "18456", "4060", "53", "10061", "11001", "-2":
			return SchemaLoadUnreachable
		}
	case config.ProfilePostgres:
		switch code {
		case "42501":
			return SchemaLoadDenied
		case "42P01", "3F000":
			return SchemaLoadMissing
		case "08006", "08001", "08004", "28P01", "28000", "57P03", "53300":
			return SchemaLoadUnreachable
		}
	case config.ProfileMySQL:
		switch code {
		case "1142", "1044":
			return SchemaLoadDenied
		case "1146", "1049":
			return SchemaLoadMissing
		case "1045", "1040", "1130", "2002", "2003":
			return SchemaLoadUnreachable
		}
	case config.ProfileOracle:
		switch code {
		case "01031":
			return SchemaLoadDenied
		case "00942":
			return SchemaLoadMissing
		case "01017", "01034", "03113", "03135", "12154", "12170", "12514", "12541", "28000", "28001":
			return SchemaLoadUnreachable
		}
	}
	return SchemaLoadFailed
}

// schemaLoadFailureText 是 `startLoadNode` 失败分支写进 `node.Desc` 的那一行。
func schemaLoadFailureText(err error, dialect config.ProfileType) string {
	return schemaLoadFailureState(err, dialect).Text(dialect)
}

// errorText 只给诊断日志用：成功那一档（nil）交回空串，
// 免得 `%q` 在日志里打出一句 `%!q(<nil>)` 把真正的原因挤掉。
func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
