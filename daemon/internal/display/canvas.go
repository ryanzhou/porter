package display

import (
	"image"
	"math"

	"golang.org/x/image/vector"
	"rsc.io/qr"
)

// canvas is a picture in pure black and white. Everything drawn on it is
// drawn smooth first and then cut at half: e-paper shows no grey in a
// fast refresh, and crisp black on white is what it does best.
type canvas struct {
	img   *image.Gray
	texts []placed
}

const (
	black = false
	white = true
	// cut is the coverage from which a pixel is inked: a little under
	// half, so that a stem one pixel wide that falls across two pixels
	// still inks one of them whole rather than neither.
	cut = 0x70
)

func newCanvas(w, h int) *canvas {
	c := &canvas{img: image.NewGray(image.Rect(0, 0, w, h))}
	for i := range c.img.Pix {
		c.img.Pix[i] = 0xFF
	}
	return c
}

func level(ink bool) uint8 {
	if ink == white {
		return 0xFF
	}
	return 0
}

// stamp inks the pixels a mask covers at least half.
func (c *canvas) stamp(mask *image.Alpha, ink bool) {
	b := mask.Bounds().Intersect(c.img.Bounds())
	v := level(ink)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if mask.AlphaAt(x, y).A >= cut {
				c.img.Pix[c.img.PixOffset(x, y)] = v
			}
		}
	}
}

func (c *canvas) fill(r image.Rectangle, ink bool) {
	r = r.Intersect(c.img.Bounds())
	v := level(ink)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.img.Pix[c.img.PixOffset(x, y)] = v
		}
	}
}

// path is a shape for an icon, in pixels from the icon's corner.
type path struct {
	r *vector.Rasterizer
}

// shape draws an icon in the box given.
func (c *canvas) shape(box image.Rectangle, ink bool, draw func(p *path)) {
	p := &path{r: vector.NewRasterizer(box.Dx(), box.Dy())}
	draw(p)
	mask := image.NewAlpha(box)
	p.r.Draw(mask, box, image.Opaque, image.Point{})
	c.stamp(mask, ink)
}

// poly adds a closed polygon. Polygons wound the same way add up; one
// wound the other way inside another cuts a hole.
func (p *path) poly(pts ...[2]float32) {
	p.r.MoveTo(pts[0][0], pts[0][1])
	for _, q := range pts[1:] {
		p.r.LineTo(q[0], q[1])
	}
	p.r.ClosePath()
}

func (p *path) rect(x0, y0, x1, y1 float32) {
	p.poly([2]float32{x0, y0}, [2]float32{x1, y0}, [2]float32{x1, y1}, [2]float32{x0, y1})
}

// rounded returns the corners of a rectangle with rounded corners of
// radius r, clockwise.
func rounded(x0, y0, x1, y1, r float32) [][2]float32 {
	var pts [][2]float32
	corner := func(cx, cy, from float32) {
		for i := 0; i <= 6; i++ {
			a := float64(from+90*float32(i)/6) * math.Pi / 180
			pts = append(pts, [2]float32{cx + r*float32(math.Cos(a)), cy + r*float32(math.Sin(a))})
		}
	}
	corner(x1-r, y0+r, 270)
	corner(x1-r, y1-r, 0)
	corner(x0+r, y1-r, 90)
	corner(x0+r, y0+r, 180)
	return pts
}

// roundFrame is the outline of a rectangle with rounded corners, w thick.
func (p *path) roundFrame(x0, y0, x1, y1, r, w float32) {
	p.poly(rounded(x0, y0, x1, y1, r)...)
	inner := rounded(x0+w, y0+w, x1-w, y1-w, max(r-w, 0.5))
	for i, j := 0, len(inner)-1; i < j; i, j = i+1, j-1 {
		inner[i], inner[j] = inner[j], inner[i]
	}
	p.poly(inner...)
}

// line is a straight stroke w thick.
func (p *path) line(x0, y0, x1, y1, w float32) {
	dx, dy := x1-x0, y1-y0
	l := float32(math.Hypot(float64(dx), float64(dy)))
	nx, ny := -dy/l*w/2, dx/l*w/2
	p.poly([2]float32{x0 + nx, y0 + ny}, [2]float32{x1 + nx, y1 + ny}, [2]float32{x1 - nx, y1 - ny}, [2]float32{x0 - nx, y0 - ny})
}

// arc is a stroke along a circle around (cx, cy), from angle a0 to a1 in
// degrees (0 to the right, counting clockwise on the screen).
func (p *path) arc(cx, cy, radius, w, a0, a1 float32) {
	const steps = 24
	var outer, inner [][2]float32
	for i := 0; i <= steps; i++ {
		a := float64(a0+(a1-a0)*float32(i)/steps) * math.Pi / 180
		cos, sin := float32(math.Cos(a)), float32(math.Sin(a))
		outer = append(outer, [2]float32{cx + (radius+w/2)*cos, cy + (radius+w/2)*sin})
		inner = append(inner, [2]float32{cx + (radius-w/2)*cos, cy + (radius-w/2)*sin})
	}
	for i := len(inner) - 1; i >= 0; i-- {
		outer = append(outer, inner[i])
	}
	p.poly(outer...)
}

// disc is a filled circle.
func (p *path) disc(cx, cy, radius float32) { p.arc(cx, cy, radius/2, radius, 0, 360) }

// --- icons ---------------------------------------------------------------------

// Icons are drawn in a square of side s with its top left corner at
// (x, y), with strokes of about an eighth of a twenty-pixel icon.

func (c *canvas) wifiIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		cx, cy := f/2, f*0.86
		w := f * 0.11
		for _, r := range []float32{0.78, 0.52} {
			p.arc(cx, cy, f*r, w, 225, 315)
		}
		p.disc(cx, cy-f*0.04, f*0.11)
	})
}

func (c *canvas) cableIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		w := f * 0.1
		// A network socket seen from the front: its outline with the
		// step for the plug's latch at the bottom, and the contacts.
		x0, x1, y0, y1 := f*0.06, f*0.94, f*0.1, f*0.9
		step := f * 0.72
		outline := [][2]float32{{x0, y0}, {x1, y0}, {x1, step}, {x1 - f*0.16, step}, {x1 - f*0.16, y1}, {x0 + f*0.16, y1}, {x0 + f*0.16, step}, {x0, step}}
		p.poly(outline...)
		inner := [][2]float32{{x0 + w, y0 + w}, {x0 + w, step - w}, {x0 + f*0.16 + w, step - w}, {x0 + f*0.16 + w, y1 - w}, {x1 - f*0.16 - w, y1 - w}, {x1 - f*0.16 - w, step - w}, {x1 - w, step - w}, {x1 - w, y0 + w}}
		p.poly(inner...)
		for _, cx := range []float32{0.3, 0.43, 0.57, 0.7} {
			p.rect(f*cx-w/2, y0+w, f*cx+w/2, f*0.38)
		}
	})
}

// phoneIcon is a phone of today: tall, with rounded corners, a thin
// edge and the pill at the top of its screen.
func (c *canvas) phoneIcon(x, y, w, h int, ink bool) {
	c.shape(image.Rect(x, y, x+w, y+h), ink, func(p *path) {
		fw, fh := float32(w), float32(h)
		t := max(fw*0.075, 2)
		p.roundFrame(0, 0, fw, fh, fw*0.24, t)
		pill := max(fw*0.1, 2)
		p.poly(rounded(fw*0.34, t+pill, fw*0.66, t+pill*2.2, pill*0.6)...)
	})
}

// smallPhoneIcon is the same at the size of a row's icon, where the pill
// would be a smudge: a bar at the foot instead.
func (c *canvas) smallPhoneIcon(x, y, w, h int, ink bool) {
	c.shape(image.Rect(x, y, x+w, y+h), ink, func(p *path) {
		fw, fh := float32(w), float32(h)
		t := max(fw*0.13, 2)
		p.roundFrame(0, 0, fw, fh, fw*0.22, t)
		p.rect(fw*0.36, fh-t*2.2, fw*0.64, fh-t*1.4)
	})
}

// noticeIcon is an exclamation mark in a circle.
func (c *canvas) noticeIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		p.disc(f/2, f/2, f*0.48)
	})
	c.shape(image.Rect(x, y, x+s, y+s), !ink, func(p *path) {
		f := float32(s)
		w := f * 0.13
		p.rect(f/2-w/2, f*0.2, f/2+w/2, f*0.58)
		p.rect(f/2-w/2, f*0.68, f/2+w/2, f*0.8)
	})
}

func (c *canvas) lockIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		w := f * 0.11
		p.arc(f/2, f*0.4, f*0.22, w, 180, 360)
		p.line(f*0.28, f*0.4, f*0.28, f*0.5, w)
		p.line(f*0.72, f*0.4, f*0.72, f*0.5, w)
		p.rect(f*0.14, f*0.48, f*0.86, f*0.94)
	})
	// The keyhole, cut out of the body.
	c.shape(image.Rect(x, y, x+s, y+s), !ink, func(p *path) {
		f := float32(s)
		p.disc(f/2, f*0.66, f*0.09)
		p.rect(f*0.47, f*0.66, f*0.53, f*0.82)
	})
}

func (c *canvas) devicesIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		w := f * 0.1
		// A laptop, and a phone beside it.
		p.roundFrame(f*0.06, f*0.16, f*0.62, f*0.6, f*0.06, w)
		p.rect(0, f*0.68, f*0.68, f*0.78)
		p.roundFrame(f*0.72, f*0.3, f, f*0.86, f*0.08, w)
	})
}

// arrowIcon is an arrow pointing down, or up.
func (c *canvas) arrowIcon(x, y, s int, up bool, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		w := f * 0.14
		if up {
			p.poly([2]float32{f / 2, f * 0.08}, [2]float32{f * 0.86, f * 0.48}, [2]float32{f * 0.14, f * 0.48})
			p.rect(f/2-w/2, f*0.45, f/2+w/2, f*0.92)
		} else {
			p.poly([2]float32{f / 2, f * 0.92}, [2]float32{f * 0.14, f * 0.52}, [2]float32{f * 0.86, f * 0.52})
			p.rect(f/2-w/2, f*0.08, f/2+w/2, f*0.55)
		}
	})
}

// noSourceIcon is a circle crossed through: nothing to go online with.
func (c *canvas) noSourceIcon(x, y, s int, ink bool) {
	c.shape(image.Rect(x, y, x+s, y+s), ink, func(p *path) {
		f := float32(s)
		w := f * 0.11
		p.arc(f/2, f/2, f*0.38, w, 0, 360)
		p.line(f*0.24, f*0.76, f*0.76, f*0.24, w)
	})
}

// bars draws a signal strength as four bars rising to the right, the
// ones above the level as outlines, with their feet on y. It returns the
// width taken.
func (c *canvas) bars(x, y, level int, ink bool) int {
	const bw, gap = 4, 2
	for i := 0; i < 4; i++ {
		h := 5 + 3*i
		r := image.Rect(x+i*(bw+gap), y-h, x+i*(bw+gap)+bw, y)
		if i < level {
			c.fill(r, ink)
			continue
		}
		c.fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), ink)
		c.fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), ink)
		c.fill(image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), ink)
		c.fill(image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), ink)
	}
	return 4*bw + 3*gap
}

// --- the join code ---------------------------------------------------------------

// quiet is the margin of light a code needs around it, in modules.
const quiet = 4

// joinCode encodes a code at the largest whole number of pixels per
// module, at most four, for which fits says yes, given the side of the
// code with its quiet zone: at error correction level M, as the app's
// code is, or at L where that allows bigger modules.
func joinCode(text string, fits func(side int) bool) (*qr.Code, int) {
	var codes []*qr.Code
	for _, level := range []qr.Level{qr.M, qr.L} {
		if code, err := qr.Encode(text, level); err == nil {
			codes = append(codes, code)
		}
	}
	for scale := 4; scale >= 1; scale-- {
		for _, code := range codes {
			if fits((code.Size + 2*quiet) * scale) {
				return code, scale
			}
		}
	}
	return nil, 0
}

// code draws a code with its quiet zone's top left corner at (x, y),
// each module scale pixels square.
func (c *canvas) code(code *qr.Code, x, y, scale int) {
	c.fill(image.Rect(x, y, x+(code.Size+2*quiet)*scale, y+(code.Size+2*quiet)*scale), white)
	for my := 0; my < code.Size; my++ {
		for mx := 0; mx < code.Size; mx++ {
			if code.Black(mx, my) {
				px, py := x+(quiet+mx)*scale, y+(quiet+my)*scale
				c.fill(image.Rect(px, py, px+scale, py+scale), black)
			}
		}
	}
}
