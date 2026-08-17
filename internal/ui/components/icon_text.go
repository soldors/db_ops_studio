package components

import (
	"image"
	"image/color"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"db_ops_studio/internal/ui/icons"
	"db_ops_studio/internal/ui/theme"
)

// IconText 以文本视觉中心为基准，让图标垂直中心与文字视觉中心对齐。
//
// Gio 的 layout.Flex 在 Middle 模式下只对齐“盒子”，文字字形在其行盒内并不
// 一定居中，因此需要先测量 Label 的 baseline，再手工构造 Baseline 对齐。
func IconText(gtx gio.Context, th *theme.Theme, icon string, iconSize unit.Dp, iconColor color.NRGBA, text string, textSize unit.Sp, textColor color.NRGBA, gap unit.Dp) gio.Dimensions {
	iconPx := gtx.Dp(iconSize)
	textPx := gtx.Sp(textSize)

	// 1. 先测量文本，拿到 baseline 与尺寸，同时录制绘制指令。
	measure := op.Record(gtx.Ops)
	lbl := material.Body1(th.Theme, text)
	lbl.Color = textColor
	lbl.TextSize = textSize
	lbl.MaxLines = 1
	textDims := lbl.Layout(gtx)
	textCall := measure.Stop()

	// 2. 计算文本视觉中心：约为 baseline 向上 0.35em。
	topToBaseline := textDims.Size.Y - textDims.Baseline
	textCenter := topToBaseline - int(float32(textPx)*0.35)
	if textCenter < 0 {
		textCenter = 0
	}
	if textCenter > textDims.Size.Y {
		textCenter = textDims.Size.Y
	}

	// 3. 设置双方用于 Flex Baseline 对齐的基准点。
	iconCenter := iconPx / 2
	iconDims := gio.Dimensions{Size: image.Pt(iconPx, iconPx), Baseline: iconPx - iconCenter}
	textDims.Baseline = textDims.Size.Y - textCenter

	return gio.Flex{Axis: gio.Horizontal, Alignment: gio.Baseline}.Layout(gtx,
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			icons.Draw(gtx, icon, iconColor, iconSize)
			return iconDims
		}),
		gio.Rigid(gio.Spacer{Width: gap}.Layout),
		gio.Rigid(func(gtx gio.Context) gio.Dimensions {
			textCall.Add(gtx.Ops)
			return textDims
		}),
	)
}
