package display

import (
	"image"
	"math"
	"strings"
)

// The pictures of the apps on the display (see internal/play). Each is
// drawn whole here and handed to the Manager with the name of its scene.

// The game's picture: the animal in a square on the left, under tiles,
// and the words and stars on the right.
const (
	playEdge = 8
	playSide = H - 2*playEdge
	// HidingGrid tiles each way cover the animal.
	HidingGrid = 4
	playTextX  = playEdge + playSide + 14
)

// Hiding is what the game "Who's hiding?" shows.
type Hiding struct {
	Animal string
	// Open says which tiles are off, row by row. Found shows the whole
	// animal and its name.
	Open  [HidingGrid * HidingGrid]bool
	Found bool
	// Stars of Total animals have been found.
	Stars, Total int
}

// HidingPicture draws the game.
func HidingPicture(h Hiding) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.animal(h.Animal, playEdge, playEdge, playSide)
	words := []string{"Who’s", "hiding?"}
	if h.Found {
		words = []string{title(h.Animal)}
	} else {
		for i, open := range h.Open {
			if !open {
				c.tile(i)
			}
		}
	}
	size := 48.0
	for _, w := range words {
		for size > sizeBody && width(face(bold, size), w) > W-margin-playTextX {
			size--
		}
	}
	f := face(bold, size)
	y := 96
	if len(words) == 1 {
		y = 118
	}
	for _, w := range words {
		c.text(w, f, playTextX, W-margin, y, left, black)
		y += int(size * 1.08)
	}
	c.stars(playTextX, 214, W-margin-playTextX, h.Stars, h.Total)
	return c.img
}

// tile covers one square of the picture. Tiles are apart by a hair, so
// that a small child sees that there are pieces to take away.
func (c *canvas) tile(i int) {
	const side = playSide / HidingGrid
	x, y := playEdge+i%HidingGrid*side, playEdge+i/HidingGrid*side
	c.fill(image.Rect(x, y, x+side, y+side), white)
	c.shape(image.Rect(x, y, x+side, y+side), black, func(p *path) {
		p.poly(rounded(1.5, 1.5, side-1.5, side-1.5, 9)...)
	})
	f := face(bold, 34)
	c.text("?", f, x, x+side, y+side/2+12, center, white)
}

// stars draws a row of total stars, n of them filled, in the width given.
func (c *canvas) stars(x, y, w, n, total int) {
	if total == 0 {
		return
	}
	side := min(w/total, 40)
	for i := 0; i < total; i++ {
		a := artist{img: c.img, x: x + i*side, y: y, s: float64(side)}
		star := func(r float64) []pt {
			var pts []pt
			for k := 0; k < 10; k++ {
				q := r
				if k%2 == 1 {
					q = r * 0.46
				}
				sin, cos := math.Sincos((float64(k)/5 - 0.5) * math.Pi)
				pts = append(pts, pt{50 + q*cos, 53 + q*sin})
			}
			return pts
		}
		a.inside(black, star(48))
		if i >= n {
			a.inside(white, star(33))
		}
	}
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// PartyPicture is shown when all the animals of a round are found: all
// of them together.
func PartyPicture(animals []string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.text("You found them all", face(bold, sizeBig), margin, W-margin, 56, center, black)
	n := len(animals)
	if n > 0 {
		side := min((W-2*margin)/n, 120)
		x := (W - n*side) / 2
		for i, name := range animals {
			// Every other one a little higher: they are dancing.
			c.animal(name, x+i*side+3, 100+14*(i%2), side-6)
		}
		c.stars((W-n*36)/2, 220, n*36, n, n)
	}
	return c.img
}

// Invite is the first picture of an app: what it is, and how to get at
// it from a phone.
type Invite struct {
	Title string
	URL   string
	Icon  *image.Gray // square, drawn small beside the title; nil for none
}

// InvitePicture draws the invitation.
func InvitePicture(v Invite) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	side := 0
	if code, scale := joinCode(v.URL, func(side int) bool { return side <= 200 }); code != nil {
		// As large as there is room for: it is scanned at arm's length by
		// somebody small.
		for (code.Size+2*quiet)*(scale+1) <= 216 {
			scale++
		}
		side = (code.Size + 2*quiet) * scale
		c.code(code, W-margin/2-side, (H-side)/2, scale)
	}
	end := W - margin/2 - side
	if v.Icon != nil {
		c.shrink(v.Icon, image.Rect(margin, 14, margin+116, 14+116))
	}
	y := 166
	for _, l := range wrap(face(bold, sizeLarge), v.Title, end-margin, 2) {
		c.text(l, face(bold, sizeLarge), margin, end, y, left, black)
		y += 32
	}
	y = max(y-4, 196)
	for _, l := range wrap(face(medium, sizeBody), "Scan to play on a phone or tablet that is on your Wi-Fi.", end-margin, 3) {
		c.text(l, face(medium, sizeBody), margin, end, y, left, black)
		y += 23
	}
	return c.img
}

// shrink draws a picture smaller: a pixel is inked when at least half of
// what falls on it is.
func (c *canvas) shrink(src *image.Gray, r image.Rectangle) {
	b := src.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			x0, x1 := (x-r.Min.X)*b.Dx()/r.Dx(), (x+1-r.Min.X)*b.Dx()/r.Dx()
			y0, y1 := (y-r.Min.Y)*b.Dy()/r.Dy(), (y+1-r.Min.Y)*b.Dy()/r.Dy()
			sum, n := 0, 0
			for sy := y0; sy < max(y1, y0+1); sy++ {
				for sx := x0; sx < max(x1, x0+1); sx++ {
					sum += int(src.GrayAt(b.Min.X+sx, b.Min.Y+sy).Y)
					n++
				}
			}
			if sum < n*0x80 {
				c.img.Pix[c.img.PixOffset(x, y)] = 0
			}
		}
	}
}

// PencilPicture is the drawing board's icon, in a square of the side
// given: a pencil and the line it has drawn.
func PencilPicture(side int) *image.Gray {
	c := newCanvas(side, side)
	a := artist{img: c.img, s: float64(side)}
	a.curve(6, pt{10, 84}, pt{22, 70}, pt{34, 86}, pt{46, 74}, pt{56, 88}, pt{74, 86}, pt{92, 90})
	// The pencil, leaning to the right with its point on the paper.
	a.along(black, 26, []pt{{52, 48}, {78, 18}})
	a.along(white, 26-2*line, []pt{{53, 47}, {77, 19}})
	a.inside(black, []pt{{37, 76}, {42, 39}, {63, 57}})
	a.inside(white, []pt{{45, 62}, {46.5, 47.5}, {56, 56}})
	a.along(black, line, []pt{{66, 15}, {86, 32}})
	return c.img
}

// Board is a sheet of paper the size of the display, for the drawing
// board.
type Board struct {
	img *image.Gray
}

func NewBoard() *Board { return &Board{img: newCanvas(W, H).img} }

// Stroke draws a line w pixels thick through the points, in pixels, or
// with rub takes away what is there.
func (b *Board) Stroke(points [][2]float64, w float64, rub bool) {
	pts := make([]pt, len(points))
	for i, p := range points {
		pts[i] = pt{p[0], p[1]}
	}
	// One segment at a time: a long scribble is over most of the sheet,
	// and each of its pieces over very little.
	for i := range pts {
		b.segment(pts[max(i-1, 0)], pts[i], w, rub)
	}
}

func (b *Board) segment(p, q pt, w float64, rub bool) {
	v := level(rub == white)
	x0, y0, x1, y1 := bounds([]pt{p, q}, w/2+1)
	r := image.Rect(int(x0), int(y0), int(x1)+1, int(y1)+1).Intersect(b.img.Bounds())
	dx, dy := q.x-p.x, q.y-p.y
	l := dx*dx + dy*dy
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			fx, fy := float64(x)+0.5-p.x, float64(y)+0.5-p.y
			t := 0.0
			if l > 0 {
				t = min(max((fx*dx+fy*dy)/l, 0), 1)
			}
			if math.Hypot(fx-t*dx, fy-t*dy) <= w/2 {
				b.img.Pix[b.img.PixOffset(x, y)] = v
			}
		}
	}
}

// Picture is a copy of the sheet as it is now.
func (b *Board) Picture() *image.Gray {
	c := *b.img
	c.Pix = append([]uint8(nil), b.img.Pix...)
	return &c
}
