package components

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/semantic"
	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/theme"
)

// 勾选框与开关的画法在这里，**不走** vendored material 的 `CheckBoxStyle.Layout`／
// `SwitchStyle.Layout`，而是照抄它们的几何与配色、只撤掉一圈背景。抄来的东西会随 material
// 改版漂移，所以每处抄的落点都标了原文件行号；`checkbox_focus_test.go` 与 `cmd/themecheck`
// 那两处像素闸门一起把「抄没抄歪」钉住。
//
// 为什么非得自己画：material 把「持焦」与「悬停」当同一件事——`checkbox.go:38` 传进绘制层的
// `hovered` 是 `c.CheckBox.Hovered() || gtx.Focused(c.CheckBox)`（开关同形，`switch.go:101`），
// 那颗椭圆只在 `hovered` 为真时落笔（`checkable.go:43-57`）。判据与落笔都关在非导出的
// `checkable.layout` 里，外面既改不了判据也关不掉那一笔。而 `widget.Clickable` 在鼠标按下时
// 又把焦点抢到自己身上（`button.go:157-160`，且只在来源是指针时）。于是点完一颗勾选框，
// 那圈 27% 蒙色既可能来自一笔没人收回的焦点、也可能来自指针还压着——2026-09-25 用户第二次
// 报回「还是没去掉」，就是因为第一版只收回了焦点，手没抬离那一格时圈照样画。
const (
	// checkIconSizeDP 是勾选框图标的边长，抄 material `checkbox.go:29` 的 `Size: 26`。
	checkIconSizeDP = 26
	// checkHaloMul/checkHaloDiv 是命中盒相对图标的边长比（`checkable.go:44` 的
	// `gtx.Dp(c.Size)*4/3`）。**椭圆撤了，这一档留着**：撤掉它会让 9 处调用点的标签各
	// 左移 8px、跟踪页工具栏的折行判定跟着变——那是另一件事，不在这一轮顺手改。
	checkHaloMul = 4
	checkHaloDiv = 3
)

// CheckBoxStyle 交出勾选框两处可覆盖的外观。**零值＝material 的默认档**
// （墨色 `Palette.Fg`、字号 `TextSize*14/16`），这样「什么都不设」的调用点画出来
// 与换封装之前逐像素相同。
type CheckBoxStyle struct {
	Text     color.NRGBA
	TextSize unit.Sp
}

// CheckBox 画一颗勾选框（图标＋标签，任何指针状态下都不画那一圈背景），
// 并在**指针按住它的那一帧**把键盘焦点交还给上一个输入控件。
//
// 归还焦点是 §3.13 动作控件的同一条口径：不归还的话，`Clickable` 的键盘分支会把落在
// 焦点上的 Return/Space 再折算成一次点击，就成了「点过一颗勾选框之后回车反复切它」；
// 直接清空焦点又会让 F5、Ctrl+Space 一起失去接收者，所以归还给 `KeepFocusHome` 登记的输入框。
//
// 归还的时机选在按住那一帧，而不是值翻转那一帧：`Pressed()` 只在指针按住期间为真，键盘
// 那条路根本不走指针（只置 `pressedKey`），于是键盘激活与它的焦点状态完整保留。命令必须
// 在被包控件排完版之后再发：同一帧里后发的 `FocusCmd` 赢，而那次抢焦点的命令正是被包控件
// 在排版里发出去的。
func CheckBox(gtx gio.Context, th *theme.Theme, b *widget.Bool, label string, st CheckBoxStyle) gio.Dimensions {
	ink := th.Theme.Palette.Fg
	if st.Text != (color.NRGBA{}) {
		ink = st.Text
	}
	textSize := th.Theme.TextSize * 14.0 / 16.0
	if st.TextSize > 0 {
		textSize = st.TextSize
	}
	return layoutCheckable(gtx, b, func(gtx gio.Context) gio.Dimensions {
		return b.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
			semantic.CheckBox.Add(gtx.Ops)
			return layoutCheckIcon(gtx, th.Theme, b.Value, label, ink, textSize)
		})
	})
}

// Switch 是同一件事的另一颗控件：轨道＋手柄，同样不画悬停/持焦那一圈，
// 也不画按下时那枚 44dp 的墨圈（`switch.go:70-82`）。
//
// 墨圈值得单说：它按 `b.History()` 里每一次按下绘制，而按下记录要**满一秒之后**才被清
// （`button.go:117-126`）。设置中心没有自绘循环，点完「退出确认」之后再没有新帧，那枚
// 灰盘就一直留在最后一帧上——跟焦点无关，收焦点收不掉它。
func Switch(gtx gio.Context, th *theme.Theme, b *widget.Bool, label string) gio.Dimensions {
	return layoutCheckable(gtx, b, func(gtx gio.Context) gio.Dimensions {
		return layoutSwitch(gtx, th.Theme, b, label)
	})
}

// layoutCheckable 把「按住 ⇒ 交还焦点」这条规则收在一处，勾选框与开关共用。
// 必须在被包控件排完版之后再发命令：`key.FocusCmd` 后发的赢，而那次抢焦点的命令
// 正是被包控件在排版里发出去的。
func layoutCheckable(gtx gio.Context, b *widget.Bool, layout func(gio.Context) gio.Dimensions) gio.Dimensions {
	dims := layout(gtx)
	if b.Pressed() {
		releaseClickFocus(gtx)
	}
	return dims
}

// layoutCheckIcon 抄 `material/checkable.go:32-85`，只撤掉 43-57 那三行落笔（那一圈椭圆）。
// 两层的先后与内缩都原样保留：`layout.Stack` 按子项回报的尺寸定整块大小，图标那层的
// `Constraints.Min` 又决定 `Icon.Layout` 画多大。
func layoutCheckIcon(gtx gio.Context, th *material.Theme, checked bool, label string, ink color.NRGBA, textSize unit.Sp) gio.Dimensions {
	icon := th.Icon.CheckBoxUnchecked
	if checked {
		icon = th.Icon.CheckBoxChecked
	}
	return gio.Flex{Alignment: gio.Middle}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.Stack{Alignment: gio.Center}.Layout(gtx,
				gio.Stacked(func(gtx gio.Context) gio.Dimensions {
					size := gtx.Dp(unit.Dp(checkIconSizeDP)) * checkHaloMul / checkHaloDiv
					return gio.Dimensions{Size: image.Point{X: size, Y: size}}
				}),
				gio.Stacked(func(gtx gio.Context) gio.Dimensions {
					return gio.UniformInset(2).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
						size := gtx.Dp(unit.Dp(checkIconSizeDP))
						col := th.Palette.ContrastBg
						if !gtx.Enabled() {
							col = disabledColor(col)
						}
						gtx.Constraints.Min = image.Point{X: size}
						icon.Layout(gtx, col)
						return gio.Dimensions{Size: image.Point{X: size, Y: size}}
					})
				}),
			)
		}),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			return gio.UniformInset(2).Layout(gtx, func(gtx gio.Context) gio.Dimensions {
				macro := op.Record(gtx.Ops)
				paint.ColorOp{Color: ink}.Add(gtx.Ops)
				text := macro.Stop()
				return widget.Label{}.Layout(gtx, th.Shaper, font.Font{Typeface: th.Face}, textSize, label, text)
			})
		}),
	)
}

// layoutSwitch 抄 `material/switch.go:41-131`，撤掉两处落笔：70-82 的按下墨圈、
// 98-104 的悬停/持焦圆盘。轨道、手柄阴影、手柄与命中区的几何、层级与配色原样保留，
// 连回报尺寸（36×20，不是命中区的 40×40）也照抄——设置页那行按它排版。
func layoutSwitch(gtx gio.Context, th *material.Theme, b *widget.Bool, label string) gio.Dimensions {
	enabled := th.Palette.ContrastBg
	disabled := th.Palette.Bg
	track := mulAlpha(th.Palette.Fg, 0x88)

	trackWidth := gtx.Dp(36)
	trackHeight := gtx.Dp(16)
	thumbSize := gtx.Dp(20)
	trackOff := (thumbSize - trackHeight) / 2

	// 轨道。
	trackRect := image.Rectangle{Max: image.Point{X: trackWidth, Y: trackHeight}}
	col := disabled
	if b.Value {
		col = enabled
	}
	if !gtx.Enabled() {
		col = disabledColor(col)
	}
	tr := op.Offset(image.Point{Y: trackOff}).Push(gtx.Ops)
	cl := clip.UniformRRect(trackRect, trackHeight/2).Push(gtx.Ops)
	paint.ColorOp{Color: track}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	cl.Pop()
	tr.Pop()

	// 手柄右移（开启时）——墨圈与悬停盘原本画在这道变换**之前**，两处一起撤掉。
	if b.Value {
		defer op.Offset(image.Point{X: trackWidth - thumbSize}).Push(gtx.Ops).Pop()
	}
	thumbRadius := thumbSize / 2
	circle := func(x, y, r int) clip.Op {
		box := image.Rectangle{
			Min: image.Pt(x-r, y-r),
			Max: image.Pt(x+r, y+r),
		}
		return clip.Ellipse(box).Op(gtx.Ops)
	}
	// 手柄阴影：比手柄略大的一盘半透明黑。
	paint.FillShape(gtx.Ops, argb(0x55000000), circle(thumbRadius, thumbRadius+gtx.Dp(.25), thumbRadius+1))
	paint.FillShape(gtx.Ops, col, circle(thumbRadius, thumbRadius, thumbRadius))

	// 命中区：一颗 40dp 的圆，跟着手柄走。
	clickSize := gtx.Dp(40)
	clickOff := image.Point{
		X: (thumbSize - clickSize) / 2,
		Y: (trackHeight-clickSize)/2 + trackOff,
	}
	defer op.Offset(clickOff).Push(gtx.Ops).Pop()
	sz := image.Pt(clickSize, clickSize)
	defer clip.Ellipse(image.Rectangle{Max: sz}).Push(gtx.Ops).Pop()
	b.Layout(gtx, func(gtx gio.Context) gio.Dimensions {
		if label != "" {
			semantic.DescriptionOp(label).Add(gtx.Ops)
		}
		semantic.Switch.Add(gtx.Ops)
		return gio.Dimensions{Size: sz}
	})

	return gio.Dimensions{Size: image.Pt(trackWidth, thumbSize)}
}

// mulAlpha、disabledColor、mixColor、approxLuminance 与 argb 抄自 vendored
// `internal/f32color`（内部包，import 不进来）与 `material/theme.go:90`。
// 逐式照抄是为了让停用档的墨色与换封装之前完全相同。
func mulAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = uint8(uint32(c.A) * uint32(alpha) / 0xFF)
	return c
}

// disabledColor 抄 `f32color/rgba.go:148-154`：先往灰度混（比例 80），再乘 alpha。
func disabledColor(c color.NRGBA) color.NRGBA {
	lum := approxLuminance(c)
	d := mixColor(c, color.NRGBA{A: c.A, R: lum, G: lum, B: lum}, 80)
	return mulAlpha(d, 128+32)
}

// mixColor 抄 `f32color/rgba.go:172-180`。
func mixColor(c1, c2 color.NRGBA, a uint8) color.NRGBA {
	ai := int(a)
	return color.NRGBA{
		R: byte((int(c1.R)*ai + int(c2.R)*(256-ai)) / 256),
		G: byte((int(c1.G)*ai + int(c2.G)*(256-ai)) / 256),
		B: byte((int(c1.B)*ai + int(c2.B)*(256-ai)) / 256),
		A: byte((int(c1.A)*ai + int(c2.A)*(256-ai)) / 256),
	}
}

// approxLuminance 抄 `f32color/rgba.go:183-191`。
func approxLuminance(c color.NRGBA) byte {
	const (
		r = 13933 // 0.2126 * 256 * 256
		g = 46871 // 0.7152 * 256 * 256
		b = 4732  // 0.0722 * 256 * 256
		t = r + g + b
	)
	return byte((r*int(c.R) + g*int(c.G) + b*int(c.B)) / t)
}

func argb(c uint32) color.NRGBA {
	return color.NRGBA{A: uint8(c >> 24), R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c)}
}
