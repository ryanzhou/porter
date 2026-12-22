package display

import (
	"image"
	"math"
	"slices"
	"strconv"
)

// The lands, the riddles and the dragons of "Dragon quest".

func init() {
	for name, draw := range map[string]func(a artist){
		"dragon": artist.dragon, "baby dragon": artist.babyDragon, "fir tree": artist.fir, "rock": artist.rock,
		"mushroom": artist.mushroom, "gem": artist.gem, "lantern": artist.lantern, "boat": artist.boat, "door": artist.door,
		"whirlpool": artist.whirlpool, "way on": artist.wayOn, "way back": artist.wayBack,
	} {
		drawings[name] = draw
	}
	for name, c := range map[string][3]uint8{
		"dragon": {0xb9, 0x9c, 0xec}, "baby dragon": {0xd9, 0xc6, 0xfa}, "fir tree": {0x5d, 0xb3, 0x68}, "rock": {0xc2, 0xc0, 0xbb},
		"mushroom": {0xff, 0x8a, 0x78}, "gem": {0x7b, 0xe0, 0xf5}, "lantern": {0xff, 0xdc, 0x5e}, "boat": {0xd8, 0x9a, 0x62},
		"door": {0xc9, 0x8b, 0x4e}, "way on": {0xe3, 0xb7, 0x7c}, "way back": {0xe3, 0xb7, 0x7c},
	} {
		k := colours["key"]
		k.R, k.G, k.B = c[0], c[1], c[2]
		colours[name] = k
	}
}

func (a artist) dragon() {
	both(func(m func(float64) float64, _ float64) {
		// Horns, and ears like fins.
		a.outlined(4, smooth(pt{m(32), 28}, pt{m(22), 16}, pt{m(24), 3}, pt{m(33), 12}, pt{m(43), 22}))
		a.outlined(4, []pt{{m(20), 40}, {m(5), 27}, {m(9), 42}, {m(5), 52}, {m(18), 56}})
	})
	a.outlined(4, round(50, 45, 32, 27), round(50, 74, 27, 20))
	// Spikes down the forehead.
	for _, y := range []float64{20, 30} {
		a.inside(black, []pt{{44, y + 8}, {50, y}, {56, y + 8}})
	}
	a.eyes(15, 46, 6.4)
	a.oval(black, 41, 68, 3.4, 4.4, 20)
	a.oval(black, 59, 68, 3.4, 4.4, -20)
	a.curve(4, pt{33, 78}, pt{50, 85}, pt{67, 78})
	w := a.eyeWhites()
	for _, x := range []float64{39, 61} {
		w.inside(white, []pt{{x - 4, 81}, {x + 4, 81}, {x, 89}})
		a.along(black, 2.6, []pt{{x - 4, 81}, {x, 89}, {x + 4, 81}})
	}
}

func (a artist) babyDragon() {
	both(func(m func(float64) float64, _ float64) {
		a.outlined(4, []pt{{m(17), 54}, {m(5), 45}, {m(9), 56}, {m(5), 66}, {m(18), 70}})
	})
	a.outlined(4, round(50, 62, 35, 31))
	// Half an eggshell is still on its head.
	shell := append(spline(false, []pt{{17, 42}, {24, 18}, {50, 5}, {76, 18}, {83, 42}}),
		pt{74, 34}, pt{66, 45}, pt{58, 34}, pt{50, 45}, pt{42, 34}, pt{34, 45}, pt{26, 34})
	w := a.eyeWhites()
	w.inside(white, shell)
	a.along(black, 4, append(shell, shell[0]))
	a.eyes(15, 60, 7.4)
	a.oval(black, 45, 74, 2, 2.4, 0)
	a.oval(black, 55, 74, 2, 2.4, 0)
	a.curve(3.6, pt{38, 80}, pt{50, 86}, pt{62, 80})
	w.inside(white, []pt{{51, 85}, {58, 83}, {55, 90}})
	a.along(black, 2.4, []pt{{51, 85}, {55, 90}, {58, 83}})
}

func (a artist) fir() {
	a.inside(black, box(43, 78, 57, 95))
	a.outlined(6, []pt{{50, 5}, {74, 36}, {62, 36}, {82, 60}, {68, 60}, {92, 84}, {8, 84}, {32, 60}, {18, 60}, {38, 36}, {26, 36}})
	a.curve(4.5, pt{42, 34}, pt{50, 38}, pt{58, 34})
	a.curve(4.5, pt{36, 58}, pt{50, 64}, pt{64, 58})
}

func (a artist) rock() {
	a.outlined(6, smooth(pt{8, 84}, pt{12, 56}, pt{30, 40}, pt{44, 18}, pt{62, 22}, pt{74, 46}, pt{92, 62}, pt{92, 84}, pt{50, 88}))
	a.along(black, 4.5, []pt{{50, 34}, {44, 50}, {52, 60}})
	a.along(black, 4.5, []pt{{72, 62}, {66, 74}})
	a.along(black, 4.5, []pt{{26, 60}, {30, 72}})
}

func (a artist) mushroom() {
	a.outlined(6, smooth(pt{38, 52}, pt{62, 52}, pt{66, 86}, pt{50, 92}, pt{34, 86}))
	a.outlined(6, append(spline(false, []pt{{6, 56}, {14, 26}, {50, 8}, {86, 26}, {94, 56}}), pt{50, 62}))
	w := a.eyeWhites()
	for _, s := range [][3]float64{{32, 36, 8}, {56, 26, 7}, {72, 45, 7}, {50, 48, 5}} {
		w.oval(white, s[0], s[1], s[2], s[2]*0.9, 0)
		a.along(black, 3, append(round(s[0], s[1], s[2], s[2]*0.9), round(s[0], s[1], s[2], s[2]*0.9)[0]))
	}
}

func (a artist) gem() {
	a.outlined(6, []pt{{28, 20}, {72, 20}, {94, 44}, {50, 92}, {6, 44}})
	a.along(black, 4.5, []pt{{8, 44}, {92, 44}})
	a.along(black, 4.5, []pt{{28, 21}, {36, 44}, {50, 89}, {64, 44}, {72, 21}})
	a.along(black, 4.5, []pt{{36, 44}, {50, 21}, {64, 44}})
}

func (a artist) lantern() {
	a.curve(5.5, pt{30, 30}, pt{34, 8}, pt{50, 3}, pt{66, 8}, pt{70, 30})
	a.outlined(6, box(28, 32, 72, 82))
	a.inside(black, []pt{{38, 18}, {62, 18}, {78, 34}, {22, 34}})
	a.inside(black, soft(20, 78, 80, 92, 4))
	a.inside(black, spline(true, []pt{{50, 40}, {60, 56}, {58, 70}, {50, 75}, {42, 70}, {40, 56}}))
	a.eyeWhites().inside(white, spline(true, []pt{{50, 56}, {54, 64}, {50, 71}, {46, 64}}))
}

func (a artist) boat() {
	a.along(black, 6, []pt{{48, 62}, {48, 6}})
	a.outlined(6, []pt{{54, 10}, {86, 54}, {54, 54}})
	a.outlined(6, []pt{{42, 20}, {42, 54}, {18, 54}})
	a.hull()
}

// hull is a boat without its sails; somebody may sit in it.
func (a artist) hull() {
	a.outlined(6, append(spline(false, []pt{{5, 64}, {14, 82}, {30, 92}, {70, 92}, {86, 82}, {95, 64}}), pt{5, 64}))
	a.along(black, 4.5, []pt{{17, 76}, {83, 76}})
}

func (a artist) door() {
	a.outlined(7, append(spline(false, []pt{{16, 94}, {16, 40}, {28, 14}, {50, 5}, {72, 14}, {84, 40}, {84, 94}}), pt{16, 94}))
	for _, x := range []float64{38, 62} {
		a.along(black, 4, []pt{{x, 12}, {x, 92}})
	}
	a.inside(black, soft(34, 44, 66, 76, 6))
	a.text("?", 30, 50, 71)
}

// text writes white on black, for the door.
func (a artist) text(s string, size, x, y float64) {
	c := &canvas{img: a.img}
	u := a.s / 100
	c.text(s, face(bold, size*u), a.x+int((x-20)*u), a.x+int((x+20)*u), a.y+int(y*u), center, white)
}

func (a artist) whirlpool() {
	for arm := range 2 {
		var p []pt
		for i := range 40 {
			t := float64(i) / 39
			sin, cos := math.Sincos(t*2.6*math.Pi + float64(arm)*math.Pi)
			r := 5 + 40*t
			p = append(p, pt{50 + r*cos, 50 + r*0.86*sin})
		}
		a.along(black, 6.5, p)
	}
}

func (a artist) sign(m func(float64) float64) {
	a.along(black, 9, []pt{{50, 50}, {50, 94}})
	a.outlined(6, []pt{{m(10), 16}, {m(66), 16}, {m(92), 38}, {m(66), 60}, {m(10), 60}})
	a.along(black, 7, []pt{{m(22), 38}, {m(66), 38}})
	a.along(black, 7, []pt{{m(52), 26}, {m(66), 38}, {m(52), 50}})
}

func (a artist) wayOn()   { a.sign(func(x float64) float64 { return x }) }
func (a artist) wayBack() { a.sign(func(x float64) float64 { return 100 - x }) }

// Scenery is one land of the quest, without what moves in it.
type Scenery struct {
	base   *image.Gray
	kind   string
	ground [MapCells]bool
}

// NewScenery draws a "forest", "caves", "sea" or "castle". ground is
// where there is something to stand on; the rest is rock, water or wall.
func NewScenery(kind string, ground [MapCells]bool) *Scenery {
	s := &Scenery{kind: kind, ground: ground}
	c := newCanvas(W, H)
	switch kind {
	case "sea":
		s.base = NewIsland(ground).base
		return s
	case "caves":
		// The way through is what is white.
		isle := NewIsland(ground).base
		for i, v := range isle.Pix {
			if v == seaPaper {
				isle.Pix[i] = 0
			}
		}
		// What dots there were between the squares would be in the way
		// of small feet here; there are only the walls.
		s.base = isle
		return s
	case "castle":
		// Bricks everywhere, and rooms cut out of them.
		for y := 0; y < H; y += 16 {
			c.fill(image.Rect(0, y, W, y+3), black)
			for x := y / 16 % 2 * 16; x < W; x += 32 {
				c.fill(image.Rect(x, y, x+3, y+16), black)
			}
		}
		for _, l := range []struct {
			grow int
			ink  bool
		}{{5, black}, {0, white}} {
			for cell, is := range ground {
				if is {
					x, y := mapX+cell%MapCols*mapCell, mapY+cell/MapCols*mapCell
					c.fill(image.Rect(x, y, x+mapCell, y+mapCell).Inset(-l.grow), l.ink)
				}
			}
		}
		// Tiles on the floor.
		for cell, is := range ground {
			if is {
				x, y := mapX+cell%MapCols*mapCell, mapY+cell/MapCols*mapCell
				c.fill(image.Rect(x+1, y+1, x+4, y+4), black)
			}
		}
	default:
		// Grass, where nothing else is: a tuft or two in every square.
		for cell := range MapCells {
			x, y := mapX+cell%MapCols*mapCell, mapY+cell/MapCols*mapCell
			c.fill(image.Rect(x-1, y-1, x+2, y+2), black)
		}
	}
	s.base = c.img
	return s
}

// Sticker is the scenery for a phone; there is one for the sea alone.
func (s *Scenery) Sticker() []byte { return (&Island{base: s.base}).Sticker() }

// Picture is the land with what is in it and the hero, who takes to the
// boat where there is no ground.
func (s *Scenery) Picture(things [MapCells]string, hero string, at int) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := &canvas{img: &image.Gray{Pix: slices.Clone(s.base.Pix), Stride: s.base.Stride, Rect: s.base.Rect}}
	for cell, name := range things {
		switch {
		case name != "" && cell != at:
			c.put(name, cell, 4)
		case s.kind == "forest" && cell != at:
			a := c.cellArtist(cell, 0)
			for _, t := range [][2]float64{{float64(24 + cell*37%40), float64(32 + cell*23%30)}} {
				a.curve(3.5, pt{t[0] - 6, t[1] - 7}, pt{t[0] - 1, t[1]})
				a.curve(3.5, pt{t[0], t[1] - 11}, pt{t[0], t[1]})
				a.curve(3.5, pt{t[0] + 6, t[1] - 7}, pt{t[0] + 1, t[1]})
			}
		}
	}
	x, y := mapX+at%MapCols*mapCell, mapY+at/MapCols*mapCell
	if s.kind == "sea" && !s.ground[at] {
		// Waves behind the boat make way for it.
		c.fill(image.Rect(x+2, y+2, x+mapCell-2, y+mapCell-2), white)
		c.animal(hero, x+13, y+4, 38)
		c.cellArtist(at, 1).hull()
		return c.img
	}
	// An arrow above: this one is you.
	c.animal(hero, x+8, y+15, 48)
	for i := range 13 {
		c.fill(image.Rect(x+mapCell/2-13+i, y+i, x+mapCell/2+13-i, y+1+i), white)
	}
	for i := range 9 {
		c.fill(image.Rect(x+mapCell/2-9+i, y+2+i, x+mapCell/2+9-i, y+3+i), black)
	}
	return c.img
}

// --- the riddles ---------------------------------------------------------------

func (c *canvas) question(s string, y int) {
	size := 38.0
	for width(face(bold, size), s) > W-2*margin {
		size--
	}
	c.text(s, face(bold, size), margin, W-margin, y, center, black)
}

// CountPicture is up to fifteen things to count some of; "" is an empty
// place.
func CountPicture(things []string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	for i, name := range things {
		c.animal(name, 20+i%5*88+4, 8+i/5*88+4, 80)
	}
	return c.img
}

// NextPicture is a row that goes on in a way one can guess.
func NextPicture(row []string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.question("What comes next?", 62)
	n := len(row) + 1
	side := (W - 16) / n
	for i, name := range row {
		c.animal(name, 8+i*side+3, 120, side-6)
	}
	c.gap(8+len(row)*side+3, 120, side-6)
	return c.img
}

// OrderPicture is things in the order they are to be touched in.
func OrderPicture(things []string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.question("One after the other!", 56)
	side := min((W-20)/len(things), 116)
	x0 := (W - side*len(things)) / 2
	for i, name := range things {
		c.animal(name, x0+i*side+5, 88+(116-side)/2, side-10)
		c.text(strconv.Itoa(i+1), face(bold, 46), x0+i*side, x0+(i+1)*side, 256, center, black)
	}
	return c.img
}

// ShadowPicture is the shadow of something.
func ShadowPicture(name string) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	const side = 236
	img := newCanvas(side, side)
	img.animal(name, 0, 0, side)
	out := around(img.img, everywhere)
	c := newCanvas(W, H)
	for i, is := range out {
		if !is {
			c.img.Pix[c.img.PixOffset(22+i%side, 22+i/side)] = 0
		}
	}
	c.text("What is", face(bold, 42), 276, W-6, 130, left, black)
	c.text("this?", face(bold, 42), 276, W-6, 178, left, black)
	return c.img
}

// RopesPicture is ropes in a tangle, one of them tied to a gem. mid and
// end say where each rope is in the middle and at its end.
func RopesPicture(holders []string, mid, end []int, tied int) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	n := len(holders)
	row := H / n
	side := min(row-8, 84)
	a := artist{img: c.img, s: W}
	const u = 100.0 / W
	y := func(i int) float64 { return float64(i*row+row/2) * u }
	x0, x1 := float64(side+14)*u, float64(W-side-14)*u
	for i := range holders {
		// Level at both ends and in the middle, so that where two ropes
		// cross, each goes on the way it came.
		var p []pt
		for k := range 41 {
			t := float64(k) / 40
			from, to, s := y(i), y(mid[i]), t*2
			if t > 0.5 {
				from, to, s = y(mid[i]), y(end[i]), t*2-1
			}
			s = s * s * (3 - 2*s)
			p = append(p, pt{x0 + (x1-x0)*t, from + (to-from)*s})
		}
		a.along(white, 14*u, p[1:len(p)-1])
		a.along(black, 6*u, p)
		c.animal(holders[i], 8, i*row+(row-side)/2, side)
		if i == tied {
			c.animal("gem", W-side-10, end[i]*row+(row-side)/2, side)
		} else {
			a.oval(black, x1, y(end[i]), 9*u, 9*u, 0)
		}
	}
	return c.img
}

// RopesClear says whether ropes that go from places a to places b can be
// told apart: no third one passes where two of them cross.
func RopesClear(a, b []int) bool {
	at := func(i int, s float64) float64 { return float64(a[i]) + float64(b[i]-a[i])*s }
	for i := range a {
		for j := range i {
			d0, d1 := a[i]-a[j], b[i]-b[j]
			if d0*d1 >= 0 {
				continue
			}
			s := float64(d0) / float64(d0-d1)
			for k := range a {
				if k != i && k != j && math.Abs(at(k, s)-at(i, s)) < 0.4 {
					return false
				}
			}
		}
	}
	return true
}

// AskPicture is a dragon that needs somebody.
func AskPicture() *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.animal("dragon", 14, 26, 228)
	c.text("Who will", face(bold, 48), 258, W-6, 126, left, black)
	c.text("help me?", face(bold, 48), 258, W-6, 182, left, black)
	return c.img
}

// HomePicture is the end of the quest: all together again.
func HomePicture(hero string, gems, total int) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.question("Home at last!", 50)
	c.animal("dragon", 20, 62, 158)
	c.animal("baby dragon", 180, 104, 116)
	c.animal(hero, 316, 84, 136)
	c.animal("gem", W/2-62, 232, 42)
	c.text(strconv.Itoa(gems)+" of "+strconv.Itoa(total), face(bold, 34), W/2-10, W, 264, left, black)
	return c.img
}
