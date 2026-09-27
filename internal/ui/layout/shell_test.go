package layout

import (
	"image"
	"os"
	"strings"
	"testing"
	"time"

	gio "gioui.org/layout"
	"gioui.org/op"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
	"db_ops_studio/internal/version"
)

// TestShellLayoutSmoke 使用离屏 layout.Context 渲染 7 个模块视图，
// 用于捕获布局阶段 panic 与空尺寸回归。工作台是程序启动时的默认页，
// 它排在第一位：这一屏炸了就没有「界面起不来」以外的后果了。
func TestShellLayoutSmoke(t *testing.T) {
	th := theme.New()
	shell := NewShell()
	var ops op.Ops

	gtx := gio.Context{
		Ops:         &ops,
		Constraints: gio.Exact(image.Pt(1180, 760)),
	}

	for _, id := range []ModuleID{
		ModuleHome, ModuleMSSQL, ModuleOracle, ModuleQuery, ModuleAPI, ModuleSSH, ModuleSettings,
	} {
		shell.Active = id
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("module %d layout panic: %v", id, r)
				}
			}()
			dims := shell.Layout(gtx, th)
			if dims.Size.X <= 0 || dims.Size.Y <= 0 {
				t.Fatalf("module %d returned empty dimensions: %v", id, dims.Size)
			}
		}()
	}
}

// TestLayoutBarRowKeepsRightInfoAtEdge 回归：状态栏左侧状态与右侧运行信息
// 曾因 gio.Center 清空 Min.X + Flex SpaceBetween（间距依赖 mainMin，恒为 0）
// 粘连在状态栏中部。现结构要求左侧子项拿到「精确的剩余宽度」，从而把右侧
// 信息推到最右；若结构回退为两个 Rigid（或 SpaceBetween），左侧拿到的将是
// 松弛约束（Min.X == 0），本测试立即失败。
func TestLayoutBarRowKeepsRightInfoAtEdge(t *testing.T) {
	var ops op.Ops
	const rowW, rowH = 1000, 26
	gtx := gio.Context{
		Ops:         &ops,
		Now:         time.Now(),
		Constraints: gio.Constraints{Min: image.Pt(0, rowH), Max: image.Pt(rowW, rowH)},
	}

	var leftMin, leftMax image.Point
	dims := layoutBarRow(gtx,
		func(gtx gio.Context) gio.Dimensions {
			leftMin, leftMax = gtx.Constraints.Min, gtx.Constraints.Max
			return gio.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, rowH)}
		},
		func(gtx gio.Context) gio.Dimensions {
			// 右侧自然宽度 220：Rigid 先于 Flexed 测量，应拿到松弛约束。
			if gtx.Constraints.Min.X != 0 {
				t.Fatalf("right widget should get relaxed main constraints, got Min.X=%d", gtx.Constraints.Min.X)
			}
			return gio.Dimensions{Size: image.Pt(220, rowH)}
		},
	)

	if leftMin.X != rowW-220 || leftMax.X != rowW-220 {
		t.Fatalf("left widget should receive exact remaining width %d, got Min.X=%d Max.X=%d", rowW-220, leftMin.X, leftMax.X)
	}
	if dims.Size.X < rowW {
		t.Fatalf("row should report full width %d, got %d", rowW, dims.Size.X)
	}
}

func TestRuntimeInfoShowsApplicationVersion(t *testing.T) {
	s := &Shell{}
	got := s.runtimeInfoText(time.Now())
	if !strings.Contains(got, "版本 "+version.Current) {
		t.Fatalf("运行信息=%q，未显示应用版本 %q", got, version.Current)
	}
	if strings.Contains(got, "Go ") {
		t.Fatalf("运行信息仍显示 Go 版本：%q", got)
	}
}

// TestSampleRuntimeMemoryWritesLine 确认取证真的落盘：这行日志的全部价值在于
// 事后能按时间轴和任务管理器对齐，格式没跑通就等于什么都没记下来。
func TestSampleRuntimeMemoryWritesLine(t *testing.T) {
	s := NewShell()
	s.snapshotMemoryAttribution(time.Now())
	s.sampleRuntimeMemory()
	text, err := os.ReadFile(diagnostics.RuntimeLogPath())
	if err != nil {
		t.Fatalf("读取证日志 %s: %v", diagnostics.RuntimeLogPath(), err)
	}
	line := string(text)
	for _, want := range []string{"heap=", "sys=", "nextGC=", "gogc=", "goroutines=", "[SQL查询]"} {
		if !strings.Contains(line, want) {
			t.Fatalf("取证日志缺 %q：%s", want, line)
		}
	}
}

// TestSnapshotMemoryAttribution 保证内存取证串能归因到几个大 holder，并且只归因给
// 真正实现了 MemoryView 的那几个。采样挂在 2 秒定时器上，任何 panic 都会带走整个
// 应用，所以这里同时是「空引擎、空结果集、未启动会话」三种空状态不许炸的闸门。
func TestSnapshotMemoryAttribution(t *testing.T) {
	s := NewShell()
	if text, _ := s.runtimeReport.Load().(string); text != "" {
		t.Fatalf("还没采过就有内容：%q", text)
	}
	s.snapshotMemoryAttribution(time.Now())
	text, ok := s.runtimeReport.Load().(string)
	if !ok || text == "" {
		t.Fatal("采样后没有归属内容")
	}
	for _, want := range []string{
		"活动=", "[工作台]", "[SQL查询]", "[SQL跟踪]", "[Ora跟踪]",
		"结果行", "网格文本", "去重键", "环形", "事件文本", "补全文本", "快照资产",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("取证串缺 %q：%s", want, text)
		}
	}
	// 工作台自己也在这份账上：它每 2 秒重折一次快照，资产上百个时不便宜，
	// 隐身在这条日志里就没法解释「停在工作台十分钟内存还在涨」。
	// 没实现 MemoryView 的模块仍然一律不许出现——[设置配置] 是这一条的负对照。
	if strings.Contains(text, "[设置配置]") {
		t.Fatalf("没实现 MemoryView 的模块也被写进了取证串：%s", text)
	}
}

// TestWriteHeapProfileIfNeededIsGated 锁住堆画像的两道闸：越线才落、之后每份要再涨一半，
// 一次运行封顶三份（每份都要遍历整堆）。归属日志报不出来的那部分字节只有画像能按调用栈
// 说清，所以「真落盘、而且是可读的非空文件」这件事本身也要验一次。
func TestWriteHeapProfileIfNeededIsGated(t *testing.T) {
	s := NewShell()
	s.runtimeStart = time.Now()
	var made []string
	defer func() {
		for _, path := range made {
			_ = os.Remove(path)
		}
	}()
	steps := []struct {
		heap    uint64
		wantNew bool
		why     string
	}{
		{heapProfileTrigger / 2, false, "没越过阈值"},
		{heapProfileTrigger, true, "首次越线"},
		{heapProfileTrigger + 1, false, "比上一份没再涨一半"},
		{heapProfileTrigger * 2, true, "涨过 1.5 倍"},
		{1 << 40, true, "继续涨，第三份"},
		{1 << 41, false, "已到封顶三份"},
	}
	for i, step := range steps {
		path := s.writeHeapProfileIfNeeded(step.heap)
		if step.wantNew && path == "" {
			t.Fatalf("第%d步（%s）该落画像却没落", i+1, step.why)
		}
		if !step.wantNew && path != "" {
			t.Fatalf("第%d步（%s）不该落却落了：%s", i+1, step.why, path)
		}
		if path == "" {
			continue
		}
		made = append(made, path)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("第%d步的画像读不到：%v", i+1, err)
		}
		if info.Size() == 0 {
			t.Fatalf("第%d步的画像 %s 是空的", i+1, path)
		}
	}
	if n := s.heapProfiles.Load(); n != heapProfileMax {
		t.Fatalf("计数=%d，封顶后应为 %d", n, heapProfileMax)
	}
}

// TestHeapProfilesOffByDefault 保证不开开关就不会往用户目录写东西：测试和 cmd/themecheck
// 都会造出一批 Shell，它们各自的采样器仍在跑，只有 cmd/studio 开了这个闸。
func TestHeapProfilesOffByDefault(t *testing.T) {
	s := NewShell()
	s.maybeWriteHeapProfile(1 << 50)
	if n := s.heapProfiles.Load(); n != 0 {
		t.Fatalf("没调 EnableHeapProfiles 就落了 %d 份画像", n)
	}
}

// TestRuntimeInfoNotesSharedConfigElsewhere 钉状态栏那条「配置由另一实例持有」：
// 它是这个窗口按保存会存不上时唯一的界面证据（另一处证据是保存失败后的那行状态文本）。
// 两条方向都要钉住——漏了提示就是「静默覆盖回来了」，误亮则是凭空吓唬用户。
func TestRuntimeInfoNotesSharedConfigElsewhere(t *testing.T) {
	note := sharedConfigNote(func() bool { return false })
	if note == "" {
		t.Fatal("另一个实例持有配置时没有任何提示")
	}
	if got := sharedConfigNote(func() bool { return true }); got != "" {
		t.Fatalf("有权写时提示=%q，想要空串", got)
	}
	if got := sharedConfigNote(nil); got != "" {
		t.Fatalf("宿主没注入判据时提示=%q，想要空串", got)
	}

	s := &Shell{}
	s.SetSharedConfigWritable(func() bool { return false })
	got := s.runtimeInfoText(time.Now())
	if !strings.Contains(got, note) {
		t.Fatalf("运行信息 %q 没带上那条提示 %q", got, note)
	}
	// 负向对照挂在同一份字符串上：上面那条只证明「拼进去了」，这一条才证明
	// 判据为真时真的什么也不拼。
	baseline := (&Shell{}).runtimeInfoText(time.Now())
	if strings.Contains(baseline, "实例") {
		t.Fatalf("没注入判据的 Shell 也亮出了提示: %q", baseline)
	}
	if !strings.Contains(baseline, "版本 "+version.Current) {
		t.Fatalf("对照用的运行信息连版本都没有，两条断言都成了恒真: %q", baseline)
	}
}
