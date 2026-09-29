package oracle_profiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"db_ops_studio/internal/config"
)

// 本文件是 §6.22.5 ① 剩下的那一半的 Oracle 档（与 mssql_profiler/export_landing_test.go 同形）：
// SQL 结果导出早在 §6.20.20 就走「同目录临时件＋成功才改名」，而两个跟踪页还在就地 `os.Create`。
// 同一条纪律不许有两份实现（那条待办自己写的理由：单开一笔就会出现"导出改两次"），所以这一刀把
// helper 抽成共用包 `internal/exportio`，五处落盘同调一颗。
//
// 借 ctx 当失败注入的接缝：这一页没有取消入口（导出是同步的、界面不转圈），传一颗已经取消的
// ctx 走的就是"写出交回错"那一路的形状（磁盘满、共享盘掉线在 helper 眼里与它同形）。
// 判据落在**目录**而不是状态栏文案上：把这一页改回就地 `os.Create` 时，状态栏照样会报
// 「导出失败」，但目标位会留下一份名字与成功那一份长得一模一样的残骸——那正是本批要防的事。

// exportArtifacts 列出导出目录里"这一页写出来的"文件：落盘结果与原子写的临时件都算。
// 目录里那份 diagnostics 日志不算（`redirectAppData` 上面记了它为什么不能收走）。
func exportArtifacts(t *testing.T) map[string]string {
	t.Helper()
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读导出目录 %s: %v", dir, err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "oracle-trace-") || strings.HasPrefix(name, ".dbops-export-") {
			raw, rerr := os.ReadFile(filepath.Join(dir, name))
			if rerr != nil {
				t.Fatalf("读 %s: %v", name, rerr)
			}
			out[name] = string(raw)
		}
	}
	return out
}

// sweepExportTemps 扫掉导出目录里那些**上一趟留下的**原子写临时件（进来扫一次、跑完再扫一次）。
//
// `redirectAppData` 用的是跨次运行复用的固定目录（它上面写了为什么不能用 t.TempDir），
// 而它的 cleanup 只按 `oracle-trace-*` 认文件（`listExports` 的过滤条件）——`.dbops-export-*.tmp`
// 一旦留下就永远躺在那儿，把下一趟「取消前有几份」的基线搅浑：本条判据数的是文件份数，
// 基线脏了就会红在别人的残骸上（变异 A7 实跑第一次就是这样：份数从 3 掉到 2）。
func sweepExportTemps(t *testing.T) {
	t.Helper()
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读导出目录 %s: %v", dir, err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), ".dbops-export-") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func oracleExportFixture() *View {
	v := NewView()
	v.Events = []TraceEvent{
		{Seq: 1, Timestamp: time.Now(), EventClass: "sqlplus", Status: "ok", DurationMS: 12.5, SID: 41, Serial: 7, SQLID: "3qa9f3m0v7z2c", Username: "SYSTEM", SQLText: "SELECT 1 FROM DUAL"},
		{Seq: 2, Timestamp: time.Now(), EventClass: "cursor", Status: "ok", DurationMS: 3.25, SID: 42, Serial: 9, SQLID: "8mn2m0v7z2c3q", Username: "SYSTEM", SQLText: "SELECT COUNT(*) FROM V$SESSION", WaitEvent: "SQL*Net message from client"},
	}
	return v
}

// P1：三格式各两档——不掐必须真的落一份（正对照），掐了必须一份都不落、旧的一份一个字都不动。
//
// 正对照不可省：只有"目录空"那半边的话，"这一页压根不写文件"这种改动也算过。
//
// 旧内容那一档是**顺带**验的：文件名带秒级时间戳，两档落在同一秒时才撞得上，撞不上时
// "没有新增"这条判据照样成立。"目标已有内容 ⇒ 一字不动"这一格由 exportio 家的 G1 ② 钉死
// （那颗 helper 拿得到 path 参数，测试能把路径定死），这一页不假装自己能控制文件名。
func TestOracleProfilerExportLeavesNoPartialFile(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })
	for _, ext := range []string{"json", "csv", "trc"} {
		// 正对照：顺利那一路真的落一份。
		before := exportArtifacts(t)
		v := oracleExportFixture()
		v.export(context.Background(), ext)
		if !strings.HasPrefix(v.status, "已导出:") {
			t.Fatalf("%s 顺利导出后状态栏 = %q，期望以「已导出:」开头", ext, v.status)
		}
		after := exportArtifacts(t)
		if len(after) != len(before)+1 {
			t.Fatalf("%s 顺利导出的文件数 = %d（原有 %d），期望多出 1 份", ext, len(after), len(before))
		}
		var landed string
		for name := range after {
			if _, existed := before[name]; !existed {
				landed = name
			}
		}
		if !strings.HasSuffix(landed, "."+ext) {
			t.Fatalf("%s 落的那份叫 %q，期望后缀 .%s", ext, landed, ext)
		}

		// 失败档：写出中途交回错 ⇒ 既没有目标也没有临时件，已有那些份一字不动。
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		v2 := oracleExportFixture()
		v2.export(ctx, ext)
		if !strings.HasPrefix(v2.status, "导出失败:") {
			t.Fatalf("%s 取消档状态栏 = %q，期望以「导出失败:」开头（就地写的那版会报「已导出」并留残骸）", ext, v2.status)
		}
		got := exportArtifacts(t)
		if len(got) != len(after) {
			names := make([]string, 0, len(got))
			for name := range got {
				names = append(names, name)
			}
			t.Fatalf("%s 取消档之后目录里有 %d 份（取消前 %d 份），期望一份都不新增: %v", ext, len(got), len(after), names)
		}
		for name, content := range after {
			if got[name] != content {
				t.Fatalf("%s 取消档改动了已有的那份 %s（前 %d 字节 / 后 %d 字节）", ext, name, len(content), len(got[name]))
			}
		}
	}
}

// P2：接线闸门——这一页的落盘必须交回 helper 给的那只 sink，而不是自己开目标文件。
//
// 与 P1 的分工照 sql_query 家那条 G13：行为那几条都在 helper／sink 层，没有一条会去调
// `v.export` 的真闭包，所以"这一页又改回就地写"在那些判据上是看不见的。
// 查的字面量与被查的文件一起写死（§6.20 记过：字面量被重构搬家、闸门查的是空气）。
func TestOracleProfilerExportLandsThroughExportio(t *testing.T) {
	raw, err := os.ReadFile("view.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)

	if got := strings.Count(source, "exportio.WriteAtomic(ctx, path, func(w *exportio.Sink) error {"); got != 1 {
		t.Fatalf("这一页经由共用 helper 落盘的接线数 = %d，期望 1", got)
	}
	// 就地开目标文件那两种形状都不许回来（os.CreateTemp 不含 "os.Create(" 这一串，不会误伤）。
	for _, gone := range []string{"os.Create(", "os.OpenFile("} {
		if strings.Contains(source, gone) {
			t.Fatalf("view.go 里仍能找到 %q——导出目标必须由 exportio 开，不许自己开", gone)
		}
	}
}
