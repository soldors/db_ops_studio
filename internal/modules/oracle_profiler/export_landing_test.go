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

// 本文件管「落盘不留残骸」那一格，它是 §6.22.5 ① 剩下的那一半：SQL 结果导出早在 §6.20.20 就走
// 「同目录临时件＋成功才改名」，而两个跟踪页还在就地 `os.Create`。同一条纪律不许有两份实现，
// 所以那颗 helper 抽成了共用包 `internal/exportio`，五处落盘同调一颗（§6.22.7）。
//
// §6.27 动的是这一页**怎么把 ctx 递到那颗 helper 手上**：改动前这里没有取消入口，失败注入只能
// 借一颗已经取消的 ctx；现在取消是界面上的一条真路，两件事必须分家——
//   - 本文件调生产函数 `exportWrite`，路径由测试定死。改动前做不到（旧的 `v.export` 自己按秒拼
//     文件名），所以「目标已有内容 ⇒ 一字不动」那一档只能推到 exportio 家去钉；口径 ① 把「定路径」
//     与「写文件」拆成两步之后，本页就能自己钉住它。
//   - 界面那一条路（`startExport` → 协程 → 回执 → 页脚）在 export_cancel_progress_test.go。
//
// 判据落在**文件**而不是状态栏文案上：把这一页改回就地 `os.Create` 时，状态栏照样会报「导出失败」，
// 但目标位会留下一份名字与成功那一份长得一模一样的残骸——那正是这一档要防的事。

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

// tempArtifacts 只挑出目录里那些原子写临时件（认法与 `sweepExportTemps` 同一颗）。
func tempArtifacts(t *testing.T) []string {
	t.Helper()
	var out []string
	for name := range exportArtifacts(t) {
		if strings.HasPrefix(name, ".dbops-export-") {
			out = append(out, name)
		}
	}
	return out
}

// sweepExportTemps 扫掉导出目录里那些**上一趟留下的**原子写临时件（进来扫一次、跑完再扫一次）。
//
// `redirectAppData` 用的是跨次运行复用的固定目录（它上面写了为什么不能用 t.TempDir），
// 而它的 cleanup 只按 `oracle-trace-*` 认文件（`listExports` 的过滤条件）——`.dbops-export-*.tmp`
// 一旦留下就永远躺在那儿，把下一趟「取消前有几份」的基线搅浑：本条判据数的是文件份数，
// 基线脏了就会红在别人的残骸上（§6.22.7 实跑第一次就是这样：份数从 3 掉到 2）。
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

func oracleExportEvents() []TraceEvent {
	return oracleExportFixture().Events
}

// P1：三格式各两档——不掐必须真的落到**那一个路径**（正对照），掐了必须目标一字不动、
// 目录里一份临时件都不留。
//
// 正对照不可省：只有"没有残骸"那半边的话，"这一页压根不写文件"这种改动也算过。
//
// 「一字不动」现在能在本页钉死，靠的是 `exportWrite` 拿得到 path 参数（口径 ① 把定路径拆出来了），
// 两档用同一个文件名。旧的 `v.export` 那版做不到：名字带秒级时间戳，撞不撞得上看时钟脸色。
func TestOracleProfilerExportLeavesNoPartialFile(t *testing.T) {
	redirectAppData(t)
	sweepExportTemps(t)
	t.Cleanup(func() { sweepExportTemps(t) })
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		t.Fatal(err)
	}
	events := oracleExportEvents()
	for _, ext := range []string{"json", "csv", "trc"} {
		path := filepath.Join(dir, "oracle-trace-gate-"+ext+"."+ext)
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatalf("%s 清旧目标: %v", ext, err)
		}

		// 正对照：顺利那一路真的落一份，而且落的是真身而不是空壳。
		if werr := exportWrite(context.Background(), path, ext, events, nil); werr != nil {
			t.Fatalf("%s 顺利那一路 exportWrite 交回错: %v", ext, werr)
		}
		good, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("%s 顺利那一路之后读目标: %v", ext, rerr)
		}
		if !strings.Contains(string(good), "SELECT 1 FROM DUAL") {
			t.Fatalf("%s 落的那份里没有事件正文（%d 字节）：正对照要的是真身", ext, len(good))
		}
		if left := tempArtifacts(t); len(left) != 0 {
			t.Fatalf("%s 成功之后目录里还留着临时件: %v", ext, left)
		}

		// 取消档：同一颗路径、已经取消的 ctx ⇒ 必须交回错，而目标仍是上一份的字，且不落临时件。
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if werr := exportWrite(ctx, path, ext, events, nil); werr == nil {
			t.Fatalf("%s 取消档 exportWrite 竟交回 nil——那颗 ctx 没被写目标这一侧接住", ext)
		}
		after, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("%s 取消档之后读目标: %v", ext, rerr)
		}
		if string(after) != string(good) {
			t.Fatalf("%s 取消档改动了目标（前 %d 字节 / 后 %d 字节）——就地截断的那版就是这样把用户那份吃掉的", ext, len(good), len(after))
		}
		if left := tempArtifacts(t); len(left) != 0 {
			t.Fatalf("%s 取消档留下临时件: %v", ext, left)
		}
	}
}

// P2：接线闸门——这一页的落盘必须交回 helper 给的那只 sink，而不是自己开目标文件。
//
// 与 P1 的分工：行为那几条都在 helper／sink 层，没有一条会去调 `exportWrite` 的真闭包，
// 所以"这一页又改回就地写"在那些判据上是看不见的。
// 查的字面量与被查的文件一起写死（§6.20 记过：字面量被重构搬家、闸门查的是空气）。
// 这颗 helper 调用现在住在 `exportWrite` 里（§6.27 口径 ①）——它在 view.go，这条判据就还有效。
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
