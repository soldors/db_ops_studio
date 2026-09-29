package oracle_profiler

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

// 2026-09-24 实机报回的第三条：Ora 跟踪的「导出」点了没有下拉框。旧实现把整块弹层录进
// 工具栏 Band 的宏再重放，于是被 `clip.Rect{Max: 带子尺寸}` 裁成 44dp 里的一条。
// 现在两页共用 components.ActionMenu，这里钉的是 Oracle 这一页确实按那个形状接上了：
// 点得开、垂到工具栏以下的行真的落定导出、点别处真的收起（SQL 跟踪一侧同形，
// 见 mssql_profiler/export_menu_test.go）。
//
// 走真实 input.Router 而不是直接调 OnClick：接线缺陷（按值传 Clickable、tag 逐帧漂移）
// 只在真事件路由下暴露（先例见 settings/ssl_click_test.go）。

const menuWindow = 1180

type exportMenuHarness struct {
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
// 刻意不用 t.TempDir()：diagnostics 那份日志的句柄是进程级 sync.Once 打开、且从不关闭，
// 落在 t.TempDir() 里就会让用例以自己的名字失败在「TempDir RemoveAll cleanup: 文件被占用」
// 上，而它所有断言都是绿的。固定目录只留那一份日志，导出文件由 cleanup 收走。
func redirectAppData(t *testing.T) map[string]bool {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "dbops-oracle-export-menu-appdata")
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

// listExports 列出导出目录里那些 oracle-trace-* 落盘文件（app 自己的取值函数说了算，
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
		if !e.IsDir() && strings.HasPrefix(e.Name(), "oracle-trace-") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func newExportMenuHarness(t *testing.T) *exportMenuHarness {
	t.Helper()
	// 导出真的落盘，目录取自 %APPDATA%；重定向到临时目录，测试不碰用户的数据目录。
	before := redirectAppData(t)
	h := &exportMenuHarness{t: t, v: NewView(), th: theme.New(), before: before, gtx: gio.Context{
		Ops:    new(op.Ops),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}}
	// 命中树与焦点队列都长在 Router 身上，Source 与 Frame 必须是同一个实例。
	h.gtx.Source = h.r.Source()
	h.frame()
	h.frame()
	return h
}

func (h *exportMenuHarness) frame() {
	h.t.Helper()
	h.gtx.Reset()
	h.gtx.Constraints = gio.Exact(image.Pt(menuWindow, 760))
	h.v.Layout(h.gtx, h.th)
	h.r.Frame(h.gtx.Ops)
}

// move 走两帧：命中区由本帧布局登记，Router 要到下一次 Frame 才产 Enter。
func (h *exportMenuHarness) move(p f32.Point) {
	h.seq += time.Millisecond
	h.r.Queue(pointer.Event{Kind: pointer.Move, Position: p, Source: pointer.Mouse, Time: h.seq})
	h.frame()
	h.frame()
}

// click 把一次完整的左键点击跨帧注入。按下与松开同帧会让 gesture.Click 少一次状态推进。
func (h *exportMenuHarness) click(p f32.Point) {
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

// revealExport 沿工具栏上沿从右往左扫出「导出」按钮的命中区。硬编码坐标不可取：
// 按钮宽度随字号与 UIScale 移动（同一口径见 settings/ssl_click_test.go 的 revealCheckbox）。
func (h *exportMenuHarness) revealExport() f32.Point {
	h.t.Helper()
	for y := 10; y <= 34; y += 4 {
		for x := menuWindow - int(theme.Pad12) - 2; x >= menuWindow-360; x -= 6 {
			p := f32.Pt(float32(x), float32(y))
			h.move(p)
			if h.v.Export.Clicked().Hovered() {
				return p
			}
		}
	}
	h.t.Fatalf("工具栏右半区（x∈[%d,%d]）扫不到「导出」按钮的命中区", menuWindow-360, menuWindow-int(theme.Pad12))
	return f32.Point{}
}

// openMenu 从当前状态把导出菜单点开，并把指针挪回弹层以外。
func (h *exportMenuHarness) openMenu(at f32.Point) {
	h.t.Helper()
	if !h.v.exportMenu.Open() {
		h.click(at)
	}
	if !h.v.exportMenu.Open() {
		h.t.Fatalf("点「导出」(%v) 没展开菜单", at)
	}
	// 指针得从按钮上挪开：留在原地会让下一次点击的 Press 先落在「导出」那一格，
	// 菜单被 OnClick 又 Toggle 一次，测出来的就是「点了不收」。
	h.move(f32.Pt(200, 400))
	if !h.v.exportMenu.Open() {
		h.t.Fatal("指针一离开按钮菜单就收起了，弹层根本没机会画出来")
	}
}

// exportedFile 返回本用例新写出来的那份导出文件（没有就返回空串）。
func (h *exportMenuHarness) exportedFile() string {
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

// 与 SQL 跟踪同一口径（报回的第一句）：菜单展开后点界面别处必须收起。两个落点都要覆盖
// ——带子里的空白旧实现也收得到，带子以下的正文区才是漏掉的那一半。
func TestOracleExportMenuDismissesOutsidePopup(t *testing.T) {
	h := newExportMenuHarness(t)
	v := h.v
	export := h.revealExport()

	for _, tc := range []struct {
		name string
		at   f32.Point
	}{
		{"工具栏带子里的空白", f32.Pt(float32(menuWindow/2), 22)},
		{"表格区", f32.Pt(float32(menuWindow/2), 400)},
	} {
		h.openMenu(export)
		h.click(tc.at)
		if v.exportMenu.Open() {
			t.Fatalf("菜单展开后点%s (%.0f,%.0f) 没有收起", tc.name, tc.at.X, tc.at.Y)
		}
		if got := h.exportedFile(); got != "" {
			t.Fatalf("点空白处却把导出跑了: %s", got)
		}
	}
}

// 报回的第三条正面：点开之后必须真的有一列动作，而且垂到工具栏以下的那些行点得动、
// 走的是真导出。旧实现在这里连画都画不出来。
func TestOracleExportMenuRowBelowToolbarExports(t *testing.T) {
	h := newExportMenuHarness(t)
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
	var hit f32.Point
	for y := float32(int(theme.ToolbarHeight) + 6); y <= float32(int(theme.ToolbarHeight)+110); y += 10 {
		hit = f32.Pt(export.X, y)
		h.openMenu(export)
		h.click(hit)
		if recorded >= 0 {
			break
		}
	}
	if recorded < 0 {
		t.Fatalf("在 x=%.0f、y∈[%d,%d] 内点不到导出菜单的任何一行——弹层又被裁回工具栏里了",
			export.X, int(theme.ToolbarHeight)+6, int(theme.ToolbarHeight)+110)
	}
	// §6.27 之后这一页的写手在协程里，所以「落定了」不等于「点着了那一行」：等排版把回执排空。
	// 这一条顺带就是「Layout 每帧排空」的接线判据（settleByFrames 一次都不碰 drainExportResults）。
	settleByFrames(t, h)
	want := exportFormats[recorded].ext
	name := h.exportedFile()
	if !strings.HasPrefix(name, "oracle-trace-") || !strings.HasSuffix(name, "."+want) {
		t.Fatalf("第 %d 行落定了，导出文件却不是 .%s: %q", recorded, want, name)
	}
	if !strings.Contains(v.status, "已导出:") {
		t.Fatalf("导出跑完状态栏没回报: %q", v.status)
	}
	if v.exportMenu.Open() {
		t.Fatal("落定之后菜单没收起来")
	}
}
