// Command genicon 生成并应用应用程序图标资源（开发期工具）。
//
// 默认：绘制多尺寸图标并写出 assets/app.ico。
// -patch <exe>：将 RT_ICON + RT_GROUP_ICON 资源直接更新进指定 exe
// （Begin/Update/EndUpdateResource），使任务栏 / 资源管理器 / 窗口使用新图标。
//
// 用法：
//
//	go run ./cmd/genicon                 # 仅生成 assets/app.ico
//	go run ./cmd/genicon -patch bin\studio.exe
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var sizes = []int{256, 128, 64, 48, 32, 24, 16}

const (
	rtIcon      = 3
	rtGroupIcon = 14
	iconBaseID  = 100
	groupResID  = 1
	langUS      = 0x0409
)

func main() {
	patch := flag.String("patch", "", "将图标资源更新进指定 exe（构建后执行）")
	flag.Parse()

	var frames []image.Image
	for _, s := range sizes {
		frames = append(frames, drawIcon(s))
	}

	if *patch != "" {
		icons, group := buildResources(frames)
		if err := patchEXE(*patch, icons, group); err != nil {
			fmt.Fprintln(os.Stderr, "patch failed:", err)
			os.Exit(1)
		}
		fmt.Printf("patched %s with %d icon sizes\n", *patch, len(icons))
		return
	}

	root, err := filepath.Abs(".")
	must(err)
	must(os.MkdirAll(filepath.Join(root, "assets"), 0o755))
	must(os.WriteFile(filepath.Join(root, "assets", "app.ico"), buildICO(frames), 0o644))
	fmt.Println("genicon: wrote assets/app.ico")
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "genicon:", err)
		os.Exit(1)
	}
}

// ---------- 图标绘制 ----------

var (
	paletteBg    = color.RGBA{0x2A, 0x23, 0x3F, 0xFF} // 深紫底
	paletteShape = color.RGBA{0xEA, 0xDD, 0xFF, 0xFF} // 亮紫圆柱
	paletteBolt  = color.RGBA{0xFF, 0xB5, 0x9B, 0xFF} // 暖橙闪电
)

// drawIcon 绘制 s×s 应用图标：圆角方底 + 数据库圆柱 + 闪电（设计基准 256）。
func drawIcon(s int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, s, s))
	u := float64(s) / 256.0
	fillRoundedRect(img, s, paletteBg, 36*u)

	cx, rx := u*128, u*62
	topCY, botCY, ry := u*78, u*178, u*26

	fillRect(img, cx-rx, topCY, cx+rx, botCY, paletteShape)
	fillEllipse(img, cx, topCY, rx, ry, paletteShape)
	fillEllipse(img, cx, botCY, rx, ry, paletteShape)
	fillRingBottom(img, cx, botCY, rx-u*8, ry-u*5, u*10, paletteBg)

	bolt := [][2]float64{
		{cx + u*18, topCY + u*30},
		{cx - u*22, botCY - u*66},
		{cx - u*2, botCY - u*70},
		{cx - u*10, topCY + u*74},
		{cx + u*16, topCY + u*60},
		{cx + u*2, topCY + u*58},
	}
	fillPolygon(img, bolt, paletteBolt)
	return img
}

func fillRoundedRect(img *image.RGBA, size int, c color.RGBA, radius float64) {
	w, h := float64(size), float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			clipped :=
				(px < radius && py < radius && math.Hypot(px-radius, py-radius) > radius) ||
					(px > w-radius && py < radius && math.Hypot(px-(w-radius), py-radius) > radius) ||
					(px < radius && py > h-radius && math.Hypot(px-radius, py-(h-radius)) > radius) ||
					(px > w-radius && py > h-radius && math.Hypot(px-(w-radius), py-(h-radius)) > radius)
			if !clipped {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 float64, c color.RGBA) {
	for y := int(y0); y < int(y1); y++ {
		for x := int(x0); x < int(x1); x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func fillEllipse(img *image.RGBA, cx, cy, rx, ry float64, c color.RGBA) {
	x0, y0 := int(cx-rx)-1, int(cy-ry)-1
	x1, y1 := int(cx+rx)+2, int(cy+ry)+2
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx, dy := (px-cx)/rx, (py-cy)/ry
			if dx*dx+dy*dy <= 1 {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func fillRingBottom(img *image.RGBA, cx, cy, rxIn, ryIn, thick float64, c color.RGBA) {
	rxOut, ryOut := rxIn+thick, ryIn+thick
	y0, y1 := int(cy), int(cy+ryOut)+2
	for y := y0; y <= y1; y++ {
		for x := int(cx - rxOut); x <= int(cx+rxOut); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			if py < cy {
				continue
			}
			in := (px-cx)*(px-cx)/(rxIn*rxIn) + (py-cy)*(py-cy)/(ryIn*ryIn)
			out := (px-cx)*(px-cx)/(rxOut*rxOut) + (py-cy)*(py-cy)/(ryOut*ryOut)
			if in >= 1 && out <= 1 {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func fillPolygon(img *image.RGBA, pts [][2]float64, c color.RGBA) {
	minX, minY := pts[0][0], pts[0][1]
	maxX, maxY := minX, minY
	for _, p := range pts[1:] {
		minX = math.Min(minX, p[0])
		minY = math.Min(minY, p[1])
		maxX = math.Max(maxX, p[0])
		maxY = math.Max(maxY, p[1])
	}
	for y := int(minY); y <= int(maxY); y++ {
		for x := int(minX); x <= int(maxX); x++ {
			if pointInPoly(float64(x)+0.5, float64(y)+0.5, pts) {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

func pointInPoly(px, py float64, poly [][2]float64) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > py) != (yj > py) && px < (xj-xi)*(py-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

// ---------- 资源构建 ----------

type resBlob struct {
	id   uint32
	data []byte
}

type grpEntry struct {
	width, height byte
	colors        byte
	planes, bpp   uint16
	size          uint32
	resID         uint16
}

// buildResources 产出各尺寸 RT_ICON 的 DIB 数据与 RT_GROUP_ICON 目录体。
func buildResources(frames []image.Image) ([]resBlob, []byte) {
	var icons []resBlob
	var grp []grpEntry
	for i, fr := range frames {
		data := frameToDIB(fr)
		id := uint32(iconBaseID + i)
		icons = append(icons, resBlob{id: id, data: data})
		w, h := fr.Bounds().Dx(), fr.Bounds().Dy()
		if w == 256 {
			w = 0
		}
		if h == 256 {
			h = 0
		}
		grp = append(grp, grpEntry{
			width: byte(w), height: byte(h), colors: 0,
			planes: 1, bpp: 32, size: uint32(len(data)), resID: uint16(id),
		})
	}
	group := bytes.NewBuffer(nil)
	write16(group, 0)                  // reserved
	write16(group, 1)                  // wType = 1 (ICON) —— 之前误写 len(grp)
	write16(group, uint16(len(grp)))   // wCount
	for _, e := range grp {
		var b [14]byte
		b[0], b[1] = e.width, e.height
		b[2], b[3] = e.colors, 0
		put16(b[:], 4, e.planes)
		put16(b[:], 6, e.bpp)
		put32(b[:], 8, e.size)
		put16(b[:], 12, e.resID)
		group.Write(b[:])
	}
	return icons, group.Bytes()
}

// ---------- EXE 资源补丁 ----------

var (
	modkernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procBeginUpdateResource  = modkernel32.NewProc("BeginUpdateResourceW")
	procUpdateResource       = modkernel32.NewProc("UpdateResourceW")
	procEndUpdateResource   = modkernel32.NewProc("EndUpdateResourceW")
)

// patchEXE 将图标资源更新进 exe（要求文件未被占用）。
func patchEXE(path string, icons []resBlob, group []byte) error {
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, _, callErr := procBeginUpdateResource.Call(uintptr(unsafe.Pointer(p16)), 0)
	if h == 0 {
		return callErr
	}
	fail := func(where string, callErr error) error {
		procEndUpdateResource.Call(h, 1) // 丢弃
		return fmt.Errorf("%s: %v", where, callErr)
	}
	upd := func(typ, id uint16, data []byte) error {
		r1, _, e := procUpdateResource.Call(h,
			uintptr(typ), uintptr(id), uintptr(langUS),
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
		if r1 == 0 {
			return e
		}
		return nil
	}
	for i, ic := range icons {
		if err := upd(rtIcon, uint16(iconBaseID+i), ic.data); err != nil {
			return fail(fmt.Sprintf("RT_ICON %d", iconBaseID+i), err)
		}
	}
	if err := upd(rtGroupIcon, uint16(groupResID), group); err != nil {
		return fail("RT_GROUP_ICON", err)
	}
	r1, _, e := procEndUpdateResource.Call(h, 0)
	if r1 == 0 {
		return fmt.Errorf("EndUpdateResource: %v", e)
	}
	return nil
}

// ---------- ICO 编码 ----------

func buildICO(frames []image.Image) []byte {
	type entry struct {
		w, h   int
		data   []byte
		offset uint32
	}
	entries := make([]entry, 0, len(frames))
	blobs := make([][]byte, 0, len(frames))
	for _, fr := range frames {
		entries = append(entries, entry{w: fr.Bounds().Dx(), h: fr.Bounds().Dy()})
		blobs = append(blobs, frameToDIB(fr))
	}

	total := 6 + 16*len(entries)
	for i := range entries {
		entries[i].offset = uint32(total)
		total += len(blobs[i])
	}

	buf := bytes.NewBuffer(nil)
	buf.Write([]byte{0, 0, 1, 0, 0, 0}) // ICONDIR
	for i, e := range entries {
		w, h := shortSize(e.w), shortSize(e.h)
		buf.WriteByte(byte(w))
		buf.WriteByte(byte(h))
		buf.WriteByte(0)
		buf.WriteByte(0)
		write16(buf, 1)
		write16(buf, 32)
		write32(buf, uint32(len(blobs[i])))
		write32(buf, e.offset)
	}
	for _, b := range blobs {
		buf.Write(b)
	}
	return buf.Bytes()
}

func shortSize(v int) int {
	if v >= 256 {
		return 0
	}
	return v
}

func write16(buf *bytes.Buffer, v uint16) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
}

func put16(b []byte, off int, v uint16) {
	b[off], b[off+1] = byte(v), byte(v>>8)
}

func put32(b []byte, off int, v uint32) {
	b[off], b[off+1], b[off+2], b[off+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func write32(buf *bytes.Buffer, v uint32) {
	for i := 0; i < 4; i++ {
		buf.WriteByte(byte(v >> (8 * i)))
	}
}

// frameToDIB 编码单帧为 BITMAPINFOHEADER(40B 完整头) + XOR(BGRA 自底向上) + AND 掩码。
func frameToDIB(fr image.Image) []byte {
	w, h := fr.Bounds().Dx(), fr.Bounds().Dy()
	stride := ((w*32 + 31) / 32) * 4
	maskStride := ((w + 31) / 32) * 4

	buf := bytes.NewBuffer(nil)
	// BITMAPINFOHEADER：必须写满 40 字节，否则 DIB 非法、图标加载失败。
	write32(buf, 40)            // biSize
	write32(buf, uint32(w))     // biWidth
	write32(buf, uint32(h*2))   // biHeight（XOR+AND 双高）
	write16(buf, 1)             // biPlanes
	write16(buf, 32)            // biBitCount
	write32(buf, 0)             // biCompression = BI_RGB
	write32(buf, 0)             // biSizeImage
	write32(buf, 0)             // biXPPelsPerMeter
	write32(buf, 0)             // biYPelsPerMeter
	write32(buf, 0)             // biClrUsed
	write32(buf, 0)             // biClrImportant

	xor := make([]byte, stride*h)
	and := make([]byte, maskStride*h)
	for y := 0; y < h; y++ {
		srcY := h - 1 - y
		rowOff := y * stride
		maskOff := y * maskStride
		for x := 0; x < w; x++ {
			c := color.RGBAModel.Convert(fr.At(srcY, x)).(color.RGBA)
			o := rowOff + x*4
			xor[o+0], xor[o+1], xor[o+2], xor[o+3] = c.B, c.G, c.R, c.A
			if c.A == 0 {
				and[maskOff+x/8] |= 0x80 >> (uint(x) % 8)
			}
		}
	}
	buf.Write(xor)
	buf.Write(and)
	return buf.Bytes()
}

var _ = strings.TrimSpace  // strings 预留：状态文案扩展
