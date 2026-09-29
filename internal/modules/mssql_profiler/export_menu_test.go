package mssql_profiler

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"db_ops_studio/internal/config"
	"db_ops_studio/internal/ui/theme"
)

// 2026-09-24 实机报回：SQL 跟踪的「导出」下拉展开后，把鼠标移出弹层、点界面别处它不
// 收起；划过条目只有一片中性灰。组件层（components/action_menu_test.go）已经分别钉住
// 了「逃出工具栏裁剪」与「档位取自主题色系」，这里要钉的是**这一页真的按那个形状接了**：
// 点得开、垂到工具栏以下的行真的落定导出、点别处真的收起。
//
// 走真实 input.Router 而不是直接调 OnClick：上一轮「主题卡片点不动」的教训是接线缺陷
// （按值传 Clickable、tag 逐帧漂移）只在真事件路由下暴露（先例见 settings/ssl_click_test.go）。

const menuWindow = 1180

type toolbarHarness struct {
	t   *testing.T
	v   *View
	th  *theme.Theme
	r   input.Router
	gtx gio.Context
	// seq 是合成事件的时间戳：同一次点击的 Press/Release 共用零值时间时，
	// gesture.Click 的按下配对在跨帧注入下不可靠。
	seq time.Duration
	// before 是本用例开始前导出目录里已有的文件名，用来把「这一趟写出来的」和
	// 「上一趟留下的」分开。
	before map[string]bool
}

// redirectAppData 把 %APPDATA% 指向一个可复用的临时目录。
//
// 刻意不用 t.TempDir()：diagnostics 那份日志的句柄是进程级 sync.Once 打开、且从不关闭
// （internal/diagnostics/mssql_log.go），落在 t.TempDir() 里就会让用例以自己的名字
// 失败在「TempDir RemoveAll cleanup: 文件被占用」上，而它所有断言都是绿的。固定目录
// 只留那一份日志，导出文件由 cleanup 收走。
func redirectAppData(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "dbops-mssql-export-menu-appdata")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("建临时 APPDATA %s: %v", dir, err)
	}
	t.Setenv("APPDATA", dir)
	have, err := listExports()
	if err != nil {
		t.Fatal(err)
	}
	haveSet := map[string]bool{}
	for _, name := range have {
		haveSet[name] = true
	}
	t.Cleanup(func() {
		now, err := listExports()
		if err != nil {
			t.Error(err)
			return
		}
		app, err := config.EnsureAppDataDir()
		if err != nil {
			t.Error(err)
			return
		}
		for _, name := range now {
			if !haveSet[name] {
				_ = os.Remove(filepath.Join(app, name))
			}
		}
	})
	return haveSet
}

// listExports 列出导出目录里那些 trace-* 落盘文件（app 自己的取值函数说了算，
// 测试不另抄一份目录拼法）。
func listExports() ([]string, error) {
	dir, err := config.EnsureAppDataDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "trace-") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func newToolbarHarness(t *testing.T) *toolbarHarness {
	t.Helper()
	// 导出真的落盘，目录取自 %APPDATA%；重定向到临时目录，测试不碰用户的数据目录。
	before := redirectAppData(t)
	h := &toolbarHarness{t: t, v: NewView(), th: theme.New(), before: before, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}}
	// 命中树与焦点队列都长在 Router 身上，Source 与 Frame 必须是同一个实例。
	h.gtx.Source = h.r.Source()
	h.frame()
	h.frame()
	return h
}

func (h *toolbarHarness) frame() {
	h.t.Helper()
	h.gtx.Reset()
	h.gtx.Constraints = gio.Exact(image.Pt(menuWindow, 760))
	h.v.Layout(h.gtx, h.th)
	h.r.Frame(h.gtx.Ops)
}

// move 走两帧：命中区由本帧布局登记，Router 要到下一次 Frame 才产 Enter。
func (h *toolbarHarness) move(p f32.Point) {
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse, Time: h.seq})
	h.frame()
	h.frame()
}

// click 把一次完整的左键点击跨帧注入。按下与松开同帧会让 gesture.Click 少一次状态推进。
func (h *toolbarHarness) click(p f32.Point) {
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{
		Kind: pointer.Press, Position: p, Source: pointer.Mouse,
		Buttons: pointer.ButtonPrimary, Time: h.seq,
	})
	h.frame()
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{Kind: pointer.Release, Position: p, Source: pointer.Mouse, Time: h.seq})
	h.frame()
	h.frame()
}

// reveal 沿工具栏右半区从右往左扫出一颗控件的命中区。硬编码坐标不可取：
// 控件宽度随字号与 UIScale 移动（同一口径见 settings/ssl_click_test.go 的 revealCheckbox）。
// 左界取到 menuWindow-520：那是右半区最左那一格（「本机」勾选框）可能落到的位置。
func (h *toolbarHarness) reveal(name string, hovered func() bool) f32.Point {
	h.t.Helper()
	for y := 10; y <= 34; y += 4 {
		for x := menuWindow - int(theme.Pad12) - 2; x >= menuWindow-520; x -= 6 {
			p := f32.Pt(float32(x), float32(y))
			h.move(p)
			if hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("工具栏右半区（x∈[%d,%d]）扫不到「%s」的命中区", menuWindow-520, menuWindow-int(theme.Pad12), name)
	return f32.Point{}
}

func (h *toolbarHarness) revealExport() f32.Point {
	h.t.Helper()
	return h.reveal("导出", h.v.Export.Clicked().Hovered)
}

// openMenu 从当前状态把导出菜单点开，并回到「指针停在按钮上」之外的位置。
func (h *toolbarHarness) openMenu(at f32.Point) f32.Point {
	h.t.Helper()
	if !h.v.exportMenu.Open() {
		h.click(at)
	}
	if !h.v.exportMenu.Open() {
		h.t.Fatalf("点「导出」(%v) 没展开菜单", at)
	}
	// 指针得从按钮上挪开：留在原地会让下一次点击的 Press 先落在「导出」那一格，
	// 菜单被 OnClick 又 Toggle 一次，测出来的就是「点了不收」。
	idle := f32.Pt(200, 400)
	h.move(idle)
	if !h.v.exportMenu.Open() {
		h.t.Fatal("指针一离开按钮菜单就收起了，弹层根本没机会画出来")
	}
	return idle
}

// exportedFile 返回本用例新写出来的那份导出文件（没有就返回空串）。
func (h *toolbarHarness) exportedFile() string {
	h.t.Helper()
	names, err := listExports()
	if err != nil {
		h.t.Fatalf("读导出目录: %v", err)
	}
	for _, name := range names {
		if !h.before[name] {
			return name
		}
	}
	return ""
}

// 报回的第一句：菜单展开后点界面别处不收起。两个落点都要覆盖——带子里的空白和
// 带子以下的正文区，后者正是旧实现失败的那一类（收起区被工具栏 Band 裁成了 44dp 一条）。
func TestMSSQLExportMenuDismissesOutsidePopup(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	export := h.revealExport()

	for _, tc := range []struct {
		name string
		at   func() f32.Point
	}{
		{"工具栏带子里的空白", func() f32.Point { return f32.Pt(float32(menuWindow/2), 22) }},
		{"表格区", func() f32.Point { return f32.Pt(float32(menuWindow/2), 400) }},
	} {
		h.openMenu(export)
		p := tc.at()
		h.click(p)
		if v.exportMenu.Open() {
			t.Fatalf("菜单展开后点%s (%.0f,%.0f) 没有收起——报回的那一条又出现了", tc.name, p.X, p.Y)
		}
		if got := h.exportedFile(); got != "" {
			t.Fatalf("点空白处却把导出跑了: %s", got)
		}
	}
}

// 报回的第三句「两个改成一致的效果」里 Oracle 那一半的反面：点开之后必须真的有一列
// 动作，而且垂到工具栏以下的那些行点得动、走的是真导出。
func TestMSSQLExportMenuRowBelowToolbarExports(t *testing.T) {
	h := newToolbarHarness(t)
	v := h.v
	export := h.revealExport()
	if v.exportMenu.OnSelect == nil {
		t.Fatal("导出菜单没接 OnSelect，行点了也不会导出")
	}

	h.openMenu(export)
	recorded := -1
	inner := v.exportMenu.OnSelect
	v.exportMenu.OnSelect = func(i int) { recorded = i; inner(i) }

	// 弹层右端对齐工具栏内容右沿，往下 34dp；整块都在工具栏（0..44）以下。
	// 从上往下逐格点：第一格真的落定动作，就是「弹层逃出了带子裁剪」这件事。
	x := export.X
	var hit f32.Point
	for y := float32(int(theme.ToolbarHeight) + 6); y <= float32(int(theme.ToolbarHeight)+110); y += 10 {
		hit = f32.Pt(x, y)
		h.openMenu(export)
		h.click(hit)
		if recorded >= 0 {
			break
		}
	}
	if recorded < 0 {
		t.Fatalf("在 x=%.0f、y∈[%d,%d] 内点不到导出菜单的任何一行——弹层又被裁回工具栏里了",
			x, int(theme.ToolbarHeight)+6, int(theme.ToolbarHeight)+110)
	}
	// §6.27 之后这一页的写手在协程里，所以「落定了」不等于「点着了那一行」：等排版把回执排空。
	// 这一条顺带就是「Layout 每帧排空」的接线判据（settleByFrames 一次都不碰 drainExportResults）。
	settleByFrames(t, h)
	want := exportFormats[recorded].ext
	if !strings.HasPrefix(h.exportedFile(), "trace-") || !strings.HasSuffix(h.exportedFile(), "."+want) {
		t.Fatalf("第 %d 行落定了，导出文件却不是 .%s: %q", recorded, want, filepath.Base(h.exportedFile()))
	}
	if !strings.Contains(v.status, "已导出:") {
		t.Fatalf("导出跑完状态栏没回报: %q", v.status)
	}
	if v.exportMenu.Open() {
		t.Fatal("落定之后菜单没收起来")
	}
}
