package components

import (
	"image"
	"math"
	"sync"

	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	gio "gioui.org/layout"

	"db_ops_studio/internal/ui/theme"
)

const singleLineEditorTextSize = unit.Sp(12.5)

// glyphProbe 是垂直居中用的度量探针：大写拉丁、不含降部字符，代表输入框中
// 最常见的墨水形态（SQL/API 关键词与常规标识符）。
const glyphProbe = "H"

type lineMetricKey struct {
	typeface string
	sizeSp   float32
	pxPerSp  float32
	sample   string
}

type lineMetric struct {
	// ascPx/descPx 是该样本行的行 ascent/descent（基线距行盒顶/底的默认距离）。
	ascPx  float32
	descPx float32
	// inkTopPx/inkBottomPx 是样本墨水相对基线的上/下沿（均为正值）。
	inkTopPx    float32
	inkBottomPx float32
}

var lineMetricCache sync.Map

// probeLineMetric 通过 shaper 实测样本字符串的行度量与墨水范围（像素），
// 结果按（字体, 字号, 像素比, 样本）缓存。
func probeLineMetric(gtx gio.Context, th *theme.Theme, f font.Font, size unit.Sp, sample string) lineMetric {
	key := lineMetricKey{typeface: string(f.Typeface), sizeSp: float32(size), pxPerSp: gtx.Metric.PxPerSp, sample: sample}
	if v, ok := lineMetricCache.Load(key); ok {
		return v.(lineMetric)
	}

	m := lineMetric{}
	shaper := th.Theme.Shaper
	shaper.LayoutString(text.Parameters{
		Font:    f,
		PxPerEm: fixed.I(gtx.Sp(size)),
		Locale:  gtx.Locale,
	}, sample)
	for {
		g, ok := shaper.NextGlyph()
		if !ok {
			break
		}
		if a := float32(g.Ascent) / 64; a > m.ascPx {
			m.ascPx = a
		}
		if d := float32(g.Descent) / 64; d > m.descPx {
			m.descPx = d
		}
		if t := float32(-g.Bounds.Min.Y) / 64; t > m.inkTopPx {
			m.inkTopPx = t
		}
		if b := float32(g.Bounds.Max.Y) / 64; b > m.inkBottomPx {
			m.inkBottomPx = b
		}
	}
	lineMetricCache.Store(key, m)
	return m
}

// SingleLineEditor lays out a compact, reusable single-line text editor.
// Callers provide the surrounding card and the desired content insets.
//
// 垂直居中策略：Gio 文本栈把首行基线固定在行 ascent 处（顶对齐），且该规则
// 对正文与占位 label 一视同仁，字体自然行盒又高于字形墨水，固定高度输入框
// 内文字因此必然偏上。这里按字体实测度量做两处静态修正：
//
//  1. VerticalOffset V = avail/2 + (inkTop-inkBottom)/2 - asc：把正文/光标/
//     选区整体下移，使墨水带中心对齐盒中心（fork 的该字段同步修正点击命中）；
//  2. LineHeight L = avail + (inkTop-inkBottom) - asc + desc：选区行格按 L
//     居中展开后恰好从盒顶铺满到盒底（cellTop+V=0），文字在可见选区背景内
//     居中，光标占满整格。
//
// avail（= 传进来的约束高）是**能画出来的高度上限**：fork 的 editor.go 先按
// `clip.Rect{Max: visibleDims.Size}` 裁剪、再套 VerticalOffset，而 visibleDims
// 是 `Constraints.Constrain(内容高)` 的结果，即裁剪高等于带宽本身。因此调用方
// 必须把整格高都给编辑器（只留横向内缩），上下再各抠掉几 dp 就会把拉丁降部
// 裁掉——CJK 字体的 12.5sp 墨水总高约 1.5em，28dp 格抠成 16dp 时必然装不下。
//
// 占位文本不使用 material 内置 hint（它不经过 VerticalOffset 变换，且基线
// 固定在 ascent 处），改为空态时按提示串实测度量自绘，与正文同一居中公式。
func SingleLineEditor(gtx gio.Context, th *theme.Theme, editor *widget.Editor, hint string) gio.Dimensions {
	KeepFocusHome(gtx, editor)
	editor.SingleLine = true
	editor.HorizontalScroll = true
	editor.Alignment = text.Start
	editor.LineHeightScale = 1
	editor.SelectionLineHeight = true
	editor.CaretLineHeight = true

	ed := material.Editor(th.Theme, editor, "")
	// Single-line fields are normal UI controls, not code editors. Reusing the
	// configurable monospace font made CJK placeholder glyphs fall back
	// differently from button text on Windows.
	ed.Font = theme.CurrentUIFont()
	ed.TextSize = singleLineEditorTextSize
	ed.LineHeightScale = 1
	ed.Color = theme.ColorOnSurface
	ed.SelectionColor = theme.ColorTextSelection
	ed.CaretColor = theme.ColorPrimary

	avail := gtx.Constraints.Max.Y
	if avail > 0 {
		m := probeLineMetric(gtx, th, ed.Font, singleLineEditorTextSize, glyphProbe)
		if m.ascPx > 0 {
			vOffset := float64(avail)/2 + float64(m.inkTopPx-m.inkBottomPx)/2 - float64(m.ascPx)
			if vOffset < 0 {
				vOffset = 0
			}
			editor.VerticalOffset = unit.Dp(float32(vOffset) / gtx.Metric.PxPerDp)
		} else {
			editor.VerticalOffset = 0
		}
		linePx := float64(avail) + float64(m.inkTopPx-m.inkBottomPx) - float64(m.ascPx) + float64(m.descPx)
		if linePx < float64(avail) {
			linePx = float64(avail)
		}
		lineHeight := unit.Sp(float32(linePx) / gtx.Metric.PxPerSp)
		editor.LineHeight = lineHeight
		ed.LineHeight = lineHeight
	}

	dims := ed.Layout(gtx)

	// 空态自绘占位文本：按提示串自身度量套用同一居中公式。
	if hint != "" && editor.Len() == 0 && avail > 0 {
		hintMetric := probeLineMetric(gtx, th, ed.Font, singleLineEditorTextSize, hint)
		if hintMetric.ascPx > 0 {
			offset := float64(avail)/2 + float64(hintMetric.inkTopPx-hintMetric.inkBottomPx)/2 - float64(hintMetric.ascPx)
			if offset < 0 {
				offset = 0
			}
			macro := op.Record(gtx.Ops)
			lbl := material.Label(th.Theme, singleLineEditorTextSize, hint)
			lbl.Font = theme.CurrentUIFont()
			lbl.Color = theme.ColorOutline
			lbl.Layout(gtx)
			call := macro.Stop()
			trans := op.Offset(image.Pt(0, int(math.Round(offset)))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			trans.Pop()
		}
	}

	return dims
}
