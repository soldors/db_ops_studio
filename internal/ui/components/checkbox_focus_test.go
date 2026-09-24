package components

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	gio "gioui.org/layout"
	"gioui.org/widget"

	"db_ops_studio/internal/ui/theme"
)

// checkableFixture 铺一行输入框 + 一行待测控件：输入框是 §3.13 那条归还语义的
// 落点（KeepFocusHome 由 SingleLineEditor 每帧登记），控件排在它下面，命中扫描的
// 范围也因此被压进前两行。
type checkableFixture struct {
	h      *routerHarness
	editor widget.Editor
	grant  event.Tag
	body   func(gtx gio.Context, th *theme.Theme) gio.Dimensions
	layout func(gtx gio.Context)
}

func newCheckableFixture(t *testing.T, body func(gtx gio.Context, th *theme.Theme) gio.Dimensions) *checkableFixture {
	h := newRouterHarness(t)
	f := &checkableFixture{h: h, body: body}
	f.layout = func(gtx gio.Context) {
		gio.Flex{Axis: gio.Vertical}.Layout(gtx,
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
				gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
				return SingleLineEditor(gtx, h.th, &f.editor, "")
			}),
			gio.Rigid(func(gtx gio.Context) gio.Dimensions {
				if f.grant != nil {
					gtx.Execute(key.FocusCmd{Tag: f.grant})
				}
				gtx.Constraints.Min.Y = gtx.Dp(theme.InputHeight)
				gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
				return f.body(gtx, h.th)
			}),
		)
	}
	return f
}

// reveal 扫出那颗控件真正点得着的坐标。写死坐标在别的度量档下会扫到空白，那时
// 用例只是「没点到东西」而不是「焦点没归还」，断言就恒绿了。纵向只扫前两行；
// harness 的度量是 PxPerDp=1（见 newRouterHarness），所以 dp 数值即像素——万一
// 那档被改动，扫不到会直接 Fatal，不会退化成空断言。
func (f *checkableFixture) reveal(hovered func() bool) f32.Point {
	rows := int(theme.InputHeight) * 2
	for y := 2; y <= rows+2; y += 4 {
		for x := 2; x < 240; x += 4 {
			p := f32.Pt(float32(x), float32(y))
			f.h.queue(pointer.Move, p, 0)
			f.h.frame(f.layout)
			if hovered() {
				return p
			}
		}
	}
	f.h.t.Fatal("扫不到那颗控件的命中区：它根本没进布局，或不在前两行里")
	return f32.Point{}
}

func TestCheckBoxPointerClickReleasesFocus(t *testing.T) {
	var b widget.Bool
	f := newCheckableFixture(t, func(gtx gio.Context, th *theme.Theme) gio.Dimensions {
		return CheckBox(gtx, th, &b, "滚屏", CheckBoxStyle{})
	})
	f.grant = &f.editor
	f.h.frame(f.layout)
	f.grant = nil
	f.h.frame(f.layout)
	if !f.h.router.Source().Focused(&f.editor) {
		t.Fatal("用例失效：输入框没拿到焦点，后面无从判断归还没还")
	}

	at := f.reveal(b.Hovered)
	f.h.click(at, f.layout)

	if !b.Value {
		t.Fatal("点完之后勾选框没被勾上：这一笔根本没点到它，后面的焦点断言是空的")
	}
	if f.h.router.Source().Focused(&b) {
		t.Fatal("焦点留在勾选框上——material 把持焦当悬停画，那圈淡色椭圆会一直留在屏上")
	}
	if !f.h.router.Source().Focused(&f.editor) {
		t.Fatal("焦点没归还给最近持焦的输入框，而是被清空了")
	}
}

// TestCheckBoxKeyboardActivationKeepsFocus 反向锁住修法不过头：焦点经 FocusCmd
// 落到控件时（Tab 一类的键盘路径，不走指针），空格仍要能翻转它，且焦点必须留着——
// 那圈椭圆在键盘用户眼里就是唯一的焦点指示。键盘那条路只置 widget.Clickable 的
// pressedKey，不碰 gesture.Click.pressed，所以 Pressed() 区分得出两种激活方式。
func TestCheckBoxKeyboardActivationKeepsFocus(t *testing.T) {
	var b widget.Bool
	f := newCheckableFixture(t, func(gtx gio.Context, th *theme.Theme) gio.Dimensions {
		return CheckBox(gtx, th, &b, "滚屏", CheckBoxStyle{})
	})
	f.grant = &b
	f.h.frame(f.layout)
	f.h.frame(f.layout)
	if !f.h.router.Source().Focused(&b) {
		t.Fatal("用例失效：焦点命令没落到勾选框上")
	}
	f.grant = nil

	f.h.pressKey(key.NameSpace, f.layout)

	if !b.Value {
		t.Fatal("焦点在勾选框上时按空格没翻转它：键盘激活被顺手废掉了")
	}
	if !f.h.router.Source().Focused(&b) {
		t.Fatal("键盘激活之后焦点被交还了，键盘用户失去唯一的焦点指示")
	}
}

func TestSwitchPointerClickReleasesFocus(t *testing.T) {
	var b widget.Bool
	f := newCheckableFixture(t, func(gtx gio.Context, th *theme.Theme) gio.Dimensions {
		return Switch(gtx, th, &b, "退出确认")
	})
	f.grant = &f.editor
	f.h.frame(f.layout)
	f.grant = nil
	f.h.frame(f.layout)

	at := f.reveal(b.Hovered)
	f.h.click(at, f.layout)

	if !b.Value {
		t.Fatal("点完之后开关没翻：这一笔根本没点到它")
	}
	if f.h.router.Source().Focused(&b) {
		t.Fatal("焦点留在开关上（switch.go 与勾选框同一条「持焦即悬停」）")
	}
	if !f.h.router.Source().Focused(&f.editor) {
		t.Fatal("焦点没归还给最近持焦的输入框")
	}
}

// TestNoRawCheckableCallSites 钉住「程序里所有的」这一句的范围。绕过 components
// 直接用 material.CheckBox／material.Switch 的新调用点会原样带回那圈常驻椭圆，
// 而它不会让任何一条现有闸门变红——所以只能这样数一遍。
//
// 注意扫描认的是 material 那两条调用式：本包的 checkbox.go 现在自己落笔、已经不含
// 它们，所以豁免 `checkbox.go` 那一句只是防御性的（万一将来又挂回 material）。
func TestNoRawCheckableCallSites(t *testing.T) {
	root := repoRoot(t)
	var offenders []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// 依赖目录与产物目录里没有本项目的代码。
			switch d.Name() {
			case "third_party", "bin", "vendor", ".git":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		// 本包的 checkbox.go 是唯一的合法封装点。
		if filepath.Base(path) == "checkbox.go" {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "material.CheckBox(") || strings.Contains(sc.Text(), "material.Switch(") {
				offenders = append(offenders, filepath.ToSlash(path))
				break
			}
		}
		return sc.Err()
	})
	if err != nil {
		t.Fatalf("扫描源码失败: %v", err)
	}
	if len(offenders) > 0 {
		t.Errorf("这些调用点绕过了 components.CheckBox/Switch，那圈点完去不掉的椭圆会照原样回来: %s",
			strings.Join(offenders, ", "))
	}
}

// repoRoot 从测试工作目录往上找到 go.mod 所在处。
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("取不到工作目录: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("找不到仓库根（没有 go.mod）")
		}
		dir = parent
	}
}
