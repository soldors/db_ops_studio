// Command genicon 生成应用程序图标资源（开发期工具，产物需提交）：
//   - assets/app.ico                     多尺寸 ICO（16..256，DIB/BMP 编码）
//   - cmd/studio/rsrc_windows_amd64.syso COFF .rsrc（RT_GROUP_ICON=1 + RT_ICON）
//   - cmd/studio/rsrc_windows_386.syso   同上（386 构建）
//
// go build 会自动链接主包目录下的 .syso，使 exe/任务栏/窗口使用该图标
// （vendored gio 以 LoadImage(hInst, iconID=1) 加载）。
//
// 用法：go run ./cmd/genicon
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
)

var sizes = []int{256, 128, 64, 48, 32, 24, 16}

func main() {
	root, err := filepath.Abs(".")
	must(err)
	icoDir := filepath.Join(root, "assets")
	studioDir := filepath.Join(root, "cmd", "studio")
	must(os.MkdirAll(icoDir, 0o755))
	must(os.MkdirAll(studioDir, 0o755))

	var frames []image.Image
	for _, s := range sizes {
		frames = append(frames, drawIcon(s))
	}

	must(os.WriteFile(filepath.Join(icoDir, "app.ico"), buildICO(frames), 0o644))
	syso := buildSYSO(frames)
	must(os.WriteFile(filepath.Join(studioDir, "rsrc_windows_amd64.syso"), syso, 0o644))
	must(os.WriteFile(filepath.Join(studioDir, "rsrc_windows_386.syso"), syso, 0o644))

	fmt.Printf("genicon: app.ico=%dB syso=%dB x2\n",
		len(buildICO(frames)), len(syso))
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

	// 圆柱体：侧面 + 顶面椭圆 + 底部收口环。
	fillRect(img, cx-rx, topCY, cx+rx, botCY, paletteShape)
	fillEllipse(img, cx, topCY, rx, ry, paletteShape)
	fillEllipse(img, cx, botCY, rx, ry, paletteShape)
	fillRingBottom(img, cx, botCY, rx-u*8, ry-u*5, u*10, paletteBg)

	// 闪电多边形。
	bolt := [][2]float64{
		{cx + u * 18, topCY + u * 30},
		{cx - u * 22, botCY - u * 66},
		{cx - u * 2, botCY - u * 70},
		{cx - u * 10, topCY + u * 74},
		{cx + u * 16, topCY + u * 60},
		{cx + u * 2, topCY + u * 58},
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

// fillRingBottom 只填充椭圆下半的环带（圆柱底部收口）。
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

// ---------- ICO 编码 ----------

type icoEntry struct {
	width, height int
	data          []byte
	offset        uint32
}

func buildICO(frames []image.Image) []byte {
	entries := make([]icoEntry, 0, len(frames))
	blobs := make([][]byte, 0, len(frames))
	for _, fr := range frames {
		entries = append(entries, icoEntry{width: fr.Bounds().Dx(), height: fr.Bounds().Dy()})
		blobs = append(blobs, frameToDIB(fr))
	}

	total := 6 + 16*len(entries)
	for i := range entries {
		entries[i].offset = uint32(total)
		total += len(blobs[i])
	}

	buf := bytes.NewBuffer(nil)
	write6(buf) // ICONDIR 保留字段
	write16(buf, uint16(len(entries)))
	for i, e := range entries {
		w, h := shortSize(e.width), shortSize(e.height)
		buf.WriteByte(byte(w))
		buf.WriteByte(byte(h))
		buf.WriteByte(0) // 调色板数
		buf.WriteByte(0) // 保留
		write16(buf, 1)  // planes
		write16(buf, 32) // bpp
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

func write6(buf *bytes.Buffer) { buf.Write([]byte{0, 0, 1, 0, 0, 0}) }

func write16(buf *bytes.Buffer, v uint16) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
}

func write32(buf *bytes.Buffer, v uint32) {
	for i := 0; i < 4; i++ {
		buf.WriteByte(byte(v >> (8 * i)))
	}
}

func put16(b []byte, off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
func put32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }

// frameToDIB 编码单帧为 BITMAPINFOHEADER + XOR(BGRA 自底向上) + AND 掩码。
func frameToDIB(fr image.Image) []byte {
	w, h := fr.Bounds().Dx(), fr.Bounds().Dy()
	stride := ((w*32 + 31) / 32) * 4
	maskStride := ((w + 31) / 32) * 4

	buf := bytes.NewBuffer(nil)
	write32(buf, 40)
	write32(buf, uint32(w))
	write32(buf, uint32(h*2)) // XOR+AND 双高
	write16(buf, 1)
	write16(buf, 32)
	// 压缩=0、SizeImage=0 等字段为零值即可。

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

// ---------- SYSO / COFF .rsrc ----------

const (
	rtIcon      = 3
	rtGroupIcon = 14
	iconBaseID  = 100
	groupResID  = 1 // vendored gio 以 LoadImage(hInst, 1) 加载
	rsrcRVA     = 0x1000
	dirHdrSize  = 16
	dirEntSize  = 8
	dataEntSize = 16
)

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

type dirItem struct {
	id  uint32
	rva uint32
}

func buildSYSO(frames []image.Image) []byte {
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

	n := len(icons)
	numTypes := 2 // RT_GROUP_ICON + RT_ICON
	numLang := n + 1

	offTypeDir := 0
	offIconIDs := offTypeDir + dirHdrSize + dirEntSize*numTypes
	offGrpID := offIconIDs + dirHdrSize + dirEntSize*n
	offIconLangs := offGrpID + dirHdrSize + dirEntSize
	offGrpLang := offIconLangs + (dirHdrSize + dirEntSize) * n
	offData := offGrpLang + (dirHdrSize + dirEntSize) * numLang
	dataStart := offData + dataEntSize*numLang

	// 数据项 RVA 与数据体偏移
	items := make([]dirItem, 0, numLang)
	cur := dataStart
	for _, ic := range icons {
		items = append(items, dirItem{id: ic.id, rva: uint32(rsrcRVA + cur)})
		cur += len(ic.data)
	}
	groupItem := dirItem{id: groupResID, rva: uint32(rsrcRVA + cur)}

	buf := bytes.NewBuffer(nil)
	writeDirAt := func(off int, items []dirItem) {
		for int(buf.Len()) < off {
			buf.WriteByte(0)
		}
		write16(buf, uint16(len(items))) // 名称数 0 / ID 数 N
		for _, it := range items {
			write32(buf, 0x80000000|it.id) // 整数 ID 标志位
			write32(buf, it.rva)
		}
	}

	// 类型层
	writeDirAt(offTypeDir, []dirItem{
		{id: rtGroupIcon, rva: uint32(rsrcRVA + offGrpID)},
		{id: rtIcon, rva: uint32(rsrcRVA + offIconIDs)},
	})
	// RT_ICON 的 ID 层
	iconIDItems := make([]dirItem, 0, n)
	for i := range icons {
		iconIDItems = append(iconIDItems, dirItem{
			id:  icons[i].id,
			rva: uint32(rsrcRVA + offIconLangs + i*(dirHdrSize+dirEntSize)),
		})
	}
	writeDirAt(offIconIDs, iconIDItems)
	// GROUP 的 ID 层
	writeDirAt(offGrpID, []dirItem{{id: groupResID, rva: uint32(rsrcRVA + offGrpLang)}})
	// 语言层
	for i := range icons {
		writeDirAt(offIconLangs+i*(dirHdrSize+dirEntSize),
			[]dirItem{{id: 0, rva: items[i].rva}})
	}
	writeDirAt(offGrpLang, []dirItem{{id: 0, rva: groupItem.rva}})

	// GROUP 资源体：目录头(6B) + N×GRPICONDIRENTRY(14B)
	groupData := bytes.NewBuffer(nil)
	write16(groupData, 0)
	write16(groupData, uint16(len(grp)))
	write16(groupData, uint16(len(grp)))
	for _, e := range grp {
		var b [14]byte
		b[0], b[1] = e.width, e.height
		b[2], b[3] = e.colors, 0
		put16(b[:], 4, e.planes)
		put16(b[:], 6, e.bpp)
		put32(b[:], 8, e.size)
		put16(b[:], 12, e.resID)
		groupData.Write(b[:])
	}

	// 数据项表
	for i := range icons {
		write32(buf, items[i].rva)
		write32(buf, uint32(len(icons[i].data)))
		write32(buf, 0) // CodePage
		write32(buf, 0) // Reserved
	}
	write32(buf, groupItem.rva)
	write32(buf, uint32(groupData.Len()))
	write32(buf, 0)
	write32(buf, 0)

	// 资源数据体
	for _, ic := range icons {
		buf.Write(ic.data)
	}
	buf.Write(groupData.Bytes())

	return wrapCOFF(buf.Bytes())
}

// wrapCOFF 将 .rsrc 节封装为 COFF 对象（资源专用对象，无符号表）。
func wrapCOFF(section []byte) []byte {
	out := bytes.NewBuffer(nil)
	var hdr [20]byte
	put16(hdr[:], 0, 0x014c)  // IMAGE_FILE_MACHINE_I386（资源对象与架构无关）
	put16(hdr[:], 2, 1)       // NumberOfSections
	put32(hdr[:], 4, 0)       // TimeDateStamp
	put32(hdr[:], 8, 0)       // PointerToSymbolTable
	put32(hdr[:], 12, 0)      // NumberOfSymbols
	put16(hdr[:], 16, 0)      // SizeOfOptionalHeader
	put16(hdr[:], 18, 0x0104) // EXECUTABLE_IMAGE | 32BIT_MACHINE
	out.Write(hdr[:])

	var sh [40]byte
	copy(sh[:], ".rsrc")
	rawSize := len(section)
	put32(sh[:], 8, 0)                       // VirtualSize
	put32(sh[:], 12, rsrcRVA)                // VirtualAddress
	put32(sh[:], 16, uint32((rawSize+15)&^15))
	put32(sh[:], 20, 20)                     // PointerToRawData（紧跟 COFF 头）
	sh[36] = 0x40                            // IMAGE_SCN_CNT_INITIALIZED_DATA
	sh[39] = 0x40                            // IMAGE_SCN_MEM_READ
	out.Write(sh[:])

	out.Write(section)
	if pad := (4 - rawSize%4) % 4; pad != 0 {
		out.Write(bytes.Repeat([]byte{0}, pad))
	}
	return out.Bytes()
}
