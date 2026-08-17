package icons

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"sync"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type pathCmd struct {
	op                   byte
	x, y, x1, y1, x2, y2 float32
}

var pathCache sync.Map // name -> []pathCmd

func parsePath(d string) []pathCmd {
	fields := strings.Fields(d)
	cmds := make([]pathCmd, 0, len(fields)/2)
	var op byte
	var nums [6]float32
	numIdx := 0
	flush := func() {
		if numIdx == 0 {
			return
		}
		c := pathCmd{op: op}
		switch op {
		case 'M', 'L':
			c.x, c.y = nums[0], nums[1]
		case 'C':
			c.x1, c.y1, c.x2, c.y2, c.x, c.y = nums[0], nums[1], nums[2], nums[3], nums[4], nums[5]
		}
		cmds = append(cmds, c)
		numIdx = 0
	}
	for _, f := range fields {
		switch f {
		case "M", "L", "C", "Z":
			flush()
			op = f[0]
			if f == "Z" {
				cmds = append(cmds, pathCmd{op: 'Z'})
				op = 0
			}
		default:
			v, _ := strconv.ParseFloat(f, 32)
			if numIdx < 6 {
				nums[numIdx] = float32(v)
				numIdx++
			}
		}
	}
	flush()
	return cmds
}

// Draw 在 gtx 中以 24dp 视口等比例绘制一个 Lucide 线性图标。
// 返回图标占用的尺寸，未命中的图标返回同样大小的空尺寸。
func Draw(gtx layout.Context, name string, col color.NRGBA, sizeDp unit.Dp) layout.Dimensions {
	size := gtx.Dp(sizeDp)
	if size <= 0 {
		return layout.Dimensions{}
	}
	dims := layout.Dimensions{Size: image.Pt(size, size)}

	paths, ok := lucidePaths[name]
	if !ok || len(paths) == 0 {
		return dims
	}

	scale := float32(size) / 24.0
	strokeWidth := 1.75 * scale

	var p clip.Path
	p.Begin(gtx.Ops)

	for _, d := range paths {
		cmds, cached := pathCache.Load(d)
		if !cached {
			cmds = parsePath(d)
			pathCache.Store(d, cmds)
		}
		for _, c := range cmds.([]pathCmd) {
			switch c.op {
			case 'M':
				p.MoveTo(f32.Pt(c.x*scale, c.y*scale))
			case 'L':
				p.LineTo(f32.Pt(c.x*scale, c.y*scale))
			case 'C':
				p.CubeTo(
					f32.Pt(c.x1*scale, c.y1*scale),
					f32.Pt(c.x2*scale, c.y2*scale),
					f32.Pt(c.x*scale, c.y*scale),
				)
			case 'Z':
				p.Close()
			}
		}
	}

	defer clip.Stroke{Path: p.End(), Width: strokeWidth}.Op().Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, col)

	return dims
}
