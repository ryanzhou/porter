package display

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// The maps of two games: an island to dig up and a town to build. Both
// are squares large enough for a small finger on a phone, where the same
// map is shown.
const (
	MapCols, MapRows = 7, 4
	MapCells         = MapCols * MapRows
	mapCell          = 64
	mapX             = (W - MapCols*mapCell) / 2
	mapY             = (H - MapRows*mapCell) / 2
)

// cellArtist draws in one square of a map, which is in units a hundred
// wide, inset pixels away from its edges.
func (c *canvas) cellArtist(cell, inset int) artist {
	return artist{img: c.img, x: mapX + cell%MapCols*mapCell + inset, y: mapY + cell/MapCols*mapCell + inset, s: float64(mapCell - 2*inset)}
}

func (c *canvas) put(name string, cell, inset int) {
	if draw := drawings[name]; draw != nil {
		draw(c.cellArtist(cell, inset))
	}
}

// seaPaper is white that is sea on a phone.
const seaPaper = 0xFD

// Island is the map of an island: which squares are land.
type Island struct {
	base *image.Gray
}

// NewIsland draws the coast around the squares that are land.
func NewIsland(land [MapCells]bool) *Island {
	c := newCanvas(W, H)
	const half, corner, soft = mapCell/2 - 2, 24.0, 26.0
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			// How far it is to the nearest squares, rounded where they
			// meet.
			d := 1e9
			for cell, is := range land {
				if !is {
					continue
				}
				dx := math.Abs(float64(x)+0.5-float64(mapX+cell%MapCols*mapCell+mapCell/2)) - half + corner
				dy := math.Abs(float64(y)+0.5-float64(mapY+cell/MapCols*mapCell+mapCell/2)) - half + corner
				if dx > 90 || dy > 90 {
					continue
				}
				e := math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - corner
				if h := max(soft-math.Abs(d-e), 0) / soft; true {
					d = min(d, e) - h*h*soft/4
				}
			}
			v := uint8(0xFF)
			switch {
			case d > 5:
				v = seaPaper
			case d > 1:
				v = 0
			}
			c.img.Pix[c.img.PixOffset(x, y)] = v
		}
	}
	// Dots between the squares, to see where one can dig.
	for cell := range land {
		x, y := mapX+cell%MapCols*mapCell, mapY+cell/MapCols*mapCell
		for k := 4; k < mapCell; k += 8 {
			if cell%MapCols > 0 && land[cell] && land[cell-1] {
				c.fill(image.Rect(x-1, y+k-1, x+1, y+k+1), black)
			}
			if cell >= MapCols && land[cell] && land[cell-MapCols] {
				c.fill(image.Rect(x+k-1, y-1, x+k+1, y+1), black)
			}
		}
	}
	// Waves, where there is sea enough.
	for i := range 60 {
		x, y := 20+(i*97)%(W-40), 14+(i*53)%(H-24)
		clear := true
		for dy := -9; dy <= 9 && clear; dy += 3 {
			for dx := -17; dx <= 17; dx += 2 {
				p := image.Pt(x+dx, y+dy)
				if p.In(c.img.Bounds()) && c.img.GrayAt(p.X, p.Y).Y != seaPaper {
					clear = false
					break
				}
			}
		}
		if clear {
			artist{img: c.img, x: x - 14, y: y - 14, s: 28}.curve(9, pt{8, 56}, pt{28, 38}, pt{50, 56}, pt{72, 38}, pt{92, 56})
		}
	}
	return &Island{base: c.img}
}

// Sticker is the island for a phone, without what is on it: sand, and
// nothing where there is sea.
func (i *Island) Sticker() []byte {
	pal := image.NewPaletted(i.base.Bounds(), color.Palette{color.Black, color.RGBA{0xff, 0xe3, 0xa0, 255}, color.Transparent})
	for k, v := range i.base.Pix {
		switch v {
		case 0:
		case seaPaper:
			pal.Pix[k] = 2
		default:
			pal.Pix[k] = 1
		}
	}
	var b bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, pal)
	return b.Bytes()
}

// Picture is the island with what is on it, square by square.
func (i *Island) Picture(things [MapCells]string) *image.Gray {
	c := &canvas{img: &image.Gray{Pix: append([]uint8(nil), i.base.Pix...), Stride: i.base.Stride, Rect: i.base.Rect}}
	for cell, name := range things {
		if name != "" {
			c.put(name, cell, 5)
		}
	}
	return c.img
}

// TreasurePicture is shown when the chest is open; found islands have
// been searched so far.
func TreasurePicture(found int) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.animal("treasure", playEdge, playEdge+6, playSide-12)
	size := 46.0
	for width(face(bold, size), "Treasure!") > W-margin-playTextX {
		size--
	}
	c.text("Treasure!", face(bold, size), playTextX, W-margin, 128, left, black)
	n := min(found, 5)
	c.stars(playTextX, 180, 5*38, n, n)
	return c.img
}

// Town is a map of what has been built, square by square; "road" and
// "car" join up with their neighbours.
type Town [MapCells]string

func paved(s string) bool { return s == "road" || s == "car" }

// Roads says to which sides the road in a square goes on (see
// artist.road); ok is false where there is none.
func (t *Town) Roads(cell int) (sides int, ok bool) {
	if !paved(t[cell]) {
		return 0, false
	}
	x, y := cell%MapCols, cell/MapCols
	if y > 0 && paved(t[cell-MapCols]) {
		sides |= 1
	}
	if x < MapCols-1 && paved(t[cell+1]) {
		sides |= 2
	}
	if y < MapRows-1 && paved(t[cell+MapCols]) {
		sides |= 4
	}
	if x > 0 && paved(t[cell-1]) {
		sides |= 8
	}
	return sides, true
}

// Picture draws the town: with dots where one can build, or finished, in
// a frame.
func (t *Town) Picture(framed bool) *image.Gray {
	c := newCanvas(W, H)
	for cell := range t {
		if sides, ok := t.Roads(cell); ok {
			c.cellArtist(cell, 0).road(sides)
		}
	}
	for cell, name := range t {
		if name != "" && name != "road" {
			c.put(name, cell, 2)
		}
	}
	if framed {
		for _, r := range []struct{ in, w int }{{0, 5}, {8, 2}} {
			b := c.img.Bounds().Inset(r.in)
			c.fill(image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+r.w), black)
			c.fill(image.Rect(b.Min.X, b.Max.Y-r.w, b.Max.X, b.Max.Y), black)
			c.fill(image.Rect(b.Min.X, b.Min.Y, b.Min.X+r.w, b.Max.Y), black)
			c.fill(image.Rect(b.Max.X-r.w, b.Min.Y, b.Max.X, b.Max.Y), black)
		}
		return c.img
	}
	for y := 0; y <= MapRows; y++ {
		for x := 0; x <= MapCols; x++ {
			px, py := mapX+x*mapCell, mapY+y*mapCell
			c.fill(image.Rect(px-2, py-2, px+2, py+2), black)
		}
	}
	return c.img
}

// ThingsPicture lays out up to six things for the game "What's missing?";
// "?" is a gap where something was.
func ThingsPicture(things []string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	perRow := 3
	switch len(things) {
	case 1, 2, 4:
		perRow = 2
	}
	rows := max((len(things)+perRow-1)/perRow, 1)
	size := 126
	if rows == 1 {
		size = 148
	}
	const gap = 10
	for i, name := range things {
		in := min(perRow, len(things)-i/perRow*perRow)
		x := (W-in*size-(in-1)*gap)/2 + i%perRow*(size+gap)
		y := (H-rows*size-(rows-1)*gap)/2 + i/perRow*(size+gap)
		if name != "?" {
			c.animal(name, x, y, size)
			continue
		}
		c.gap(x, y, size)
	}
	return c.img
}

// gap is where something was: a dashed ring and a question mark.
func (c *canvas) gap(x, y, size int) {
	a := artist{img: c.img, x: x, y: y, s: float64(size)}
	for k := range 14 {
		s0, c0 := math.Sincos(float64(k) / 14 * 2 * math.Pi)
		s1, c1 := math.Sincos((float64(k) + 0.5) / 14 * 2 * math.Pi)
		a.along(black, 4.5, []pt{{50 + 42*c0, 50 + 42*s0}, {50 + 42*c1, 50 + 42*s1}})
	}
	c.text("?", face(bold, float64(size)*0.6), x, x+size, y+size/2+size*22/100, center, black)
}

// GapPicture is the icon of "What's missing?".
func GapPicture(side int) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(side, side)
	c.gap(0, 0, side)
	return c.img
}

// FoundPicture is one thing, large, with its name and the stars so far.
func FoundPicture(name string, stars, total int) *image.Gray {
	return HidingPicture(Hiding{Animal: name, Found: true, Stars: stars, Total: total})
}
