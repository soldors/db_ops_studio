package editor

import "image"

func (e *Editor) CaretInfo() (image.Point, int, int) {
	e.initBuffer()
	return e.text.CaretInfo()
}

func (e *Editor) Regions(start, end int, regions []Region) []Region {
	e.initBuffer()
	return e.text.Regions(start, end, regions)
}

func (e *Editor) ScrollBounds() image.Rectangle {
	e.initBuffer()
	return e.text.ScrollBounds()
}

func (e *Editor) ScrollOff() image.Point {
	e.initBuffer()
	return e.text.ScrollOff()
}

func (e *Editor) ScrollRel(dx, dy int) {
	e.initBuffer()
	e.text.ScrollRel(dx, dy)
}
