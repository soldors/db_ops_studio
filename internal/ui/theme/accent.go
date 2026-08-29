package theme

import (
	"image/color"
	"strings"
)

type accentTone struct {
	dark  color.NRGBA
	light color.NRGBA
}

var accentTones = map[string]accentTone{
	"purple": {
		dark:  color.NRGBA{R: 0xD0, G: 0xBC, B: 0xFF, A: 0xFF},
		light: color.NRGBA{R: 0x67, G: 0x50, B: 0xA4, A: 0xFF},
	},
	"blue": {
		dark:  color.NRGBA{R: 0xA8, G: 0xC7, B: 0xFF, A: 0xFF},
		light: color.NRGBA{R: 0x00, G: 0x61, B: 0xA4, A: 0xFF},
	},
	"teal": {
		dark:  color.NRGBA{R: 0x82, G: 0xD7, B: 0xD2, A: 0xFF},
		light: color.NRGBA{R: 0x00, G: 0x6A, B: 0x6A, A: 0xFF},
	},
	"green": {
		dark:  color.NRGBA{R: 0xA6, G: 0xE3, B: 0xA1, A: 0xFF},
		light: color.NRGBA{R: 0x14, G: 0x6C, B: 0x2E, A: 0xFF},
	},
	"orange": {
		dark:  color.NRGBA{R: 0xFF, G: 0xD8, B: 0xA8, A: 0xFF},
		light: color.NRGBA{R: 0xB8, G: 0x4E, B: 0x00, A: 0xFF},
	},
	"rose": {
		dark:  color.NRGBA{R: 0xFF, G: 0xB3, B: 0xC1, A: 0xFF},
		light: color.NRGBA{R: 0xB3, G: 0x26, B: 0x4E, A: 0xFF},
	},
}

func normalizeAccent(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "blue":
		return "blue"
	case "teal":
		return "teal"
	case "green":
		return "green"
	case "orange":
		return "orange"
	case "rose":
		return "rose"
	default:
		return "purple"
	}
}

func AccentColor(mode Mode, accent string) color.NRGBA {
	tone, ok := accentTones[normalizeAccent(accent)]
	if !ok {
		tone = accentTones["purple"]
	}
	if mode == ModeLight {
		return tone.light
	}
	return tone.dark
}

func paletteOf(m Mode, accent string) Palette {
	p := basePaletteOf(m)
	primary := AccentColor(m, accent)
	container := blendColor(primary, p.Surface, containerMix(m))
	onPrimary := contrastColor(primary)
	onContainer := contrastColor(container)

	p.Primary = primary
	p.OnPrimary = onPrimary
	p.PrimaryContainer = container
	p.OnPrimaryContainer = onContainer
	p.SecondaryContainer = container
	p.OnSecondaryContainer = onContainer
	p.PrimaryHighlight = withAlpha(primary, 0x24)
	p.PrimarySubtle = withAlpha(primary, 0x1F)
	p.PrimarySelected = withAlpha(primary, 0x38)
	return p
}

func blendColor(a, b color.NRGBA, t float32) color.NRGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.NRGBA{
		R: uint8(float32(a.R)*(1-t) + float32(b.R)*t + 0.5),
		G: uint8(float32(a.G)*(1-t) + float32(b.G)*t + 0.5),
		B: uint8(float32(a.B)*(1-t) + float32(b.B)*t + 0.5),
		A: 0xFF,
	}
}

func containerMix(mode Mode) float32 {
	if mode == ModeLight {
		return 0.14
	}
	return 0.30
}

func contrastColor(c color.NRGBA) color.NRGBA {
	luma := 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
	if luma >= 186 {
		return color.NRGBA{R: 0x1D, G: 0x1B, B: 0x20, A: 0xFF}
	}
	return color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
}

func withAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}
