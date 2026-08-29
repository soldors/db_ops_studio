package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

var sizes = []int{16, 24, 32, 48, 64, 128, 256}

func main() {
	inPath := flag.String("in", "assets/app.png", "source PNG")
	outPath := flag.String("out", "assets/app.ico", "output ICO")
	flag.Parse()

	in, err := os.Open(*inPath)
	if err != nil {
		panic(err)
	}
	src, _, err := image.Decode(in)
	_ = in.Close()
	if err != nil {
		panic(err)
	}

	images := make([][]byte, 0, len(sizes))
	for _, size := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var png bytes.Buffer
		if err := pngEncode(&png, dst); err != nil {
			panic(err)
		}
		images = append(images, png.Bytes())
	}

	var ico bytes.Buffer
	write(&ico, uint16(0))
	write(&ico, uint16(1))
	write(&ico, uint16(len(sizes)))
	offset := 6 + 16*len(sizes)
	for i, size := range sizes {
		width := byte(size)
		if size == 256 {
			width = 0
		}
		ico.WriteByte(width)
		ico.WriteByte(width)
		ico.WriteByte(0)
		ico.WriteByte(0)
		write(&ico, uint16(1))
		write(&ico, uint16(32))
		write(&ico, uint32(len(images[i])))
		write(&ico, uint32(offset))
		offset += len(images[i])
	}
	for _, data := range images {
		_, _ = ico.Write(data)
	}
	if err := os.WriteFile(*outPath, ico.Bytes(), 0o644); err != nil {
		panic(err)
	}
}

func pngEncode(buf *bytes.Buffer, img image.Image) error {
	return png.Encode(buf, img)
}

func write(buf *bytes.Buffer, value any) {
	if err := binary.Write(buf, binary.LittleEndian, value); err != nil {
		panic(err)
	}
}
