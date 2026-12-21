package display

import (
	"image"
	"image/color"
	"strconv"
)

// The pets of the game "Feed the pets" (see internal/play): the faces of
// animals.go, and some of their own, on a sitting body whose tummy fills.

// Pet is a pet and the only thing it eats.
type Pet struct {
	Name, Food, Foods string
	coat, colour      color.RGBA
	face              func(a artist)
	body              func(a artist, full float64)
	food              func(a artist)
}

// Pets are all of them.
var Pets = []Pet{
	{"rabbit", "carrot", "carrots", color.RGBA{0xd9, 0xcf, 0xf0, 255}, color.RGBA{0xff, 0x9a, 0x3d, 255}, artist.rabbit, artist.bodyRabbit, artist.carrot},
	{"dog", "bone", "bones", color.RGBA{0xee, 0xc9, 0x96, 255}, color.RGBA{0xff, 0xf4, 0xd8, 255}, artist.dog, artist.bodyDog, artist.bone},
	{"cat", "fish", "fish", color.RGBA{0xff, 0xb8, 0x66, 255}, color.RGBA{0x7f, 0xc4, 0xe8, 255}, artist.cat, artist.bodyCat, artist.fish},
	{"hamster", "peanut", "peanuts", color.RGBA{0xf7, 0xd0, 0x85, 255}, color.RGBA{0xe2, 0xb3, 0x6b, 255}, artist.hamster, artist.bodyHamster, artist.peanut},
	{"turtle", "strawberry", "strawberries", color.RGBA{0x9b, 0xd6, 0x7c, 255}, color.RGBA{0xff, 0x6f, 0x6f, 255}, artist.turtle, artist.bodyTurtle, artist.strawberry},
	{"pony", "apple", "apples", color.RGBA{0xd9, 0xa6, 0x79, 255}, color.RGBA{0xa5, 0xdc, 0x5c, 255}, artist.pony, artist.bodyPony, artist.apple},
}

// Mood is how a pet feels.
type Mood int

const (
	Hungry Mood = iota
	Happy       // it has had what it wanted
	Burp        // and here more than that
)

// moodyEye is an eye closed with joy, or squeezed shut.
func (a artist) moodyEye(cx, cy, r float64) {
	if a.mood == Happy {
		a.curve(line*1.3, pt{cx - r*1.25, cy + r*0.6}, pt{cx, cy - r*0.8}, pt{cx + r*1.25, cy + r*0.6})
		return
	}
	d := r * 1.1
	if cx > 50 {
		d = -d
	}
	a.along(black, line*1.2, []pt{{cx - d, cy - r}, {cx + d, cy}, {cx - d, cy + r}})
}

// draw draws the pet sitting: its face in the upper two thirds, the body
// below and behind it.
func (p Pet) draw(a artist, mood Mood) {
	full := 0.0
	if mood != Hungry {
		full = 1
	}
	p.body(a, full)
	const share = 0.66
	head := a
	head.mood = mood
	head.s = a.s * share
	head.x += int(a.s * (1 - share) / 2)
	head.y += int(a.s * 0.01)
	p.face(head)
}

// PetPicture is a pet alone in a square of the side given.
func PetPicture(p Pet, mood Mood, side int) *image.Gray {
	c := newCanvas(side, side)
	p.draw(artist{img: c.img, s: float64(side)}, mood)
	return c.img
}

func everywhere(int, bool) bool { return true }

// PetSticker and FoodSticker are the same for a phone, in colour and
// with nothing around them.
func PetSticker(p Pet, mood Mood, side int) []byte {
	return cutOut(PetPicture(p, mood, side), p.coat, everywhere)
}

func FoodSticker(p Pet, side int) []byte {
	c := newCanvas(side, side)
	p.food(artist{img: c.img, s: float64(side)})
	return cutOut(c.img, p.colour, everywhere)
}

// Meal is what "Feed the pets" shows.
type Meal struct {
	Pet  Pet
	Mood Mood
	// Want is how many it would like, or would still.
	Want int
	// Fed of Total pets have eaten.
	Fed, Total int
}

// MealPicture draws the pet, and what it is thinking of.
func MealPicture(m Meal) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	const side = 252
	m.Pet.draw(artist{img: c.img, x: -8, y: H - side - 6, s: side}, m.Mood)
	x0, x1 := 228, W-10
	if m.Mood == Happy {
		c.text("Yum!", face(bold, 76), x0, x1, 138, center, black)
		c.stars(x0+4, 214, x1-x0, m.Fed, m.Total)
		return c.img
	}
	// The bubble, and the smaller ones that lead to it.
	bubble := image.Rect(x0, 8, x1, 190)
	c.shape(bubble, black, func(p *path) {
		p.poly(rounded(0, 0, float32(bubble.Dx()), float32(bubble.Dy()), 34)...)
	})
	inner := bubble.Inset(5)
	c.shape(inner, white, func(p *path) {
		p.poly(rounded(0, 0, float32(inner.Dx()), float32(inner.Dy()), 29)...)
	})
	dots := artist{img: c.img, x: 170, y: 120, s: 100}
	dots.ring(58, 68, 10, 8, 0)
	dots.ring(42, 80, 6.5, 5.5, 0)
	// Rows a child can take in at a glance.
	perRow := m.Want
	if perRow > 3 {
		perRow = (m.Want + 1) / 2
	}
	rows := (m.Want + perRow - 1) / max(perRow, 1)
	size := 76
	if m.Want == 1 {
		size = 120
	}
	for size*perRow > inner.Dx()-14 || size*rows > inner.Dy()-10 {
		size--
	}
	y := inner.Min.Y + (inner.Dy()-rows*size)/2
	for i := 0; i < m.Want; i++ {
		in := min(perRow, m.Want-i/perRow*perRow)
		x := inner.Min.X + (inner.Dx()-in*size)/2 + i%perRow*size
		m.Pet.food(artist{img: c.img, x: x + 2, y: y + i/perRow*size + 2, s: float64(size - 4)})
	}
	if m.Mood == Burp {
		c.text("Burp!", face(bold, 56), x0, x1, 254, center, black)
		return c.img
	}
	// The number, for whoever is learning to read those.
	c.text(strconv.Itoa(m.Want), face(bold, 64), x0+10, x0+90, 258, left, black)
	c.stars(x0+92, 220, x1-x0-92, m.Fed, m.Total)
	return c.img
}

// FullPicture is shown when every pet has eaten.
func FullPicture(pets []Pet) *image.Gray {
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	c.text("Everyone is full!", face(bold, 48), margin, W-margin, 54, center, black)
	if n := len(pets); n > 0 {
		// Two rows, the one in front lower and between the ones behind.
		const side = 106
		back := n / 2
		for i, p := range pets {
			x, y := 0, 64
			if i < back {
				x = (W-back*150)/2 + i*150 + (150-side)/2
			} else {
				x, y = (W-(n-back)*150)/2+(i-back)*150+(150-side)/2, 64+106
			}
			if n%2 == 0 {
				// Even rows are set off against each other instead.
				x += 24
				if i < back {
					x -= 48
				}
			}
			p.draw(artist{img: c.img, x: x, y: y, s: side}, Happy)
		}
	}
	return c.img
}

// --- faces ---------------------------------------------------------------------

func (a artist) hamster() {
	both(func(m func(float64) float64, _ float64) {
		a.ring(m(22), 24, 13, 13, 0)
		a.oval(black, m(23), 25, 5.5, 5.5, 0)
	})
	// All cheeks.
	a.blob(white, pt{50, 16}, pt{72, 21}, pt{84, 42}, pt{95, 64}, pt{84, 86}, pt{50, 91}, pt{16, 86}, pt{5, 64}, pt{16, 42}, pt{28, 21})
	// A dark cap, with a blaze down the middle.
	both(func(m func(float64) float64, _ float64) {
		a.inside(black, spline(true, []pt{{m(45), 17.5}, {m(30), 21}, {m(19), 40}, {m(29), 36}, {m(40), 32}, {m(45), 26}}))
		a.curve(line*0.6, pt{m(21), 66}, pt{m(1.5), 62})
		a.curve(line*0.6, pt{m(21), 72}, pt{m(2.5), 75})
	})
	a.eyes(17, 50, 6)
	a.oval(black, 50, 61, 4.4, 3.2, 0)
	a.inside(white, []pt{{45.5, 71}, {54.5, 71}, {54.5, 80}, {45.5, 80}})
	a.along(black, line*0.75, []pt{{45.5, 71}, {45.5, 80}, {54.5, 80}, {54.5, 71}})
	a.along(black, line*0.6, []pt{{50, 71}, {50, 80}})
	a.smile(64.5, 13, 7)
}

func (a artist) turtle() {
	a.blob(white, pt{50, 13}, pt{75, 21}, pt{87, 46}, pt{82, 72}, pt{50, 88}, pt{18, 72}, pt{13, 46}, pt{25, 21})
	a.eyes(20, 45, 8.4)
	both(func(m func(float64) float64, _ float64) {
		a.oval(black, m(46.5), 57, 1.7, 2.2, 0)
		a.curve(line*0.8, pt{m(25), 65}, pt{m(29), 61.5})
	})
	a.curve(line, pt{27, 63}, pt{38, 71.5}, pt{50, 74}, pt{62, 71.5}, pt{73, 63})
	for _, s := range [][3]float64{{50, 23, 4}, {38, 27, 2.6}, {62, 27, 2.6}} {
		a.oval(black, s[0], s[1], s[2], s[2]*0.8, 0)
	}
}

func (a artist) pony() {
	both(func(m func(float64) float64, _ float64) {
		a.blob(white, pt{m(27), 32}, pt{m(22), 6}, pt{m(33), 9}, pt{m(43), 22})
	})
	a.blob(white, pt{50, 14}, pt{72, 24}, pt{75, 45}, pt{67, 66}, pt{50, 72}, pt{33, 66}, pt{25, 45}, pt{28, 24})
	// The mane falls over the forehead, and down one side.
	a.inside(black, spline(true, []pt{{40, 11}, {50, 6}, {62, 11}, {65, 22}, {58, 37}, {56, 28}, {50, 42}, {47, 29}, {41, 36}, {38, 22}}))
	a.inside(black, spline(true, []pt{{69, 14}, {82, 24}, {86, 44}, {82, 66}, {77, 58}, {77, 40}, {72, 26}}))
	a.eyes(16, 46, 5.8)
	a.ring(50, 75, 25, 19, 0)
	both(func(m func(float64) float64, _ float64) { a.oval(black, m(41), 70, 3, 4.2, 0) })
	a.curve(line*0.85, pt{39, 83}, pt{50, 87}, pt{61, 83})
}

// --- bodies --------------------------------------------------------------------

// sitting is a body with a tummy, arms resting on it, and two feet.
func (a artist) sitting(full float64) {
	rx := 21 + 9*full
	a.form(round(50, 76, rx, 21), round(35-4*full, 92.4, 10.5, 4.8), round(65+4*full, 92.4, 10.5, 4.8))
	a.eyeWhites().oval(white, 50, 80, rx*0.6, 12.5, 0)
	a.curve(line*0.5, pt{50 - rx*0.6, 80}, pt{50 - rx*0.45, 88.6}, pt{50, 92.4}, pt{50 + rx*0.45, 88.6}, pt{50 + rx*0.6, 80})
	both(func(m func(float64) float64, side float64) {
		arm := limb(8, pt{m(33 - 6*full), 68}, pt{m(29 - 7*full), 76}, pt{m(37 - 5*full), 81})
		a.form(arm)
		for _, x := range []float64{31, 36} {
			a.along(black, line*0.5, []pt{{m(x - 4*full), 91.5}, {m(x - 4*full), 94.5}})
		}
	})
}

func (a artist) bodyRabbit(full float64) { a.sitting(full) }

func (a artist) bodyDog(full float64) {
	tail := limb(7, pt{68, 88}, pt{84, 86}, pt{90, 74})
	a.form(tail)
	a.sitting(full)
}

func (a artist) bodyCat(full float64) {
	tail := limb(7, pt{66, 90}, pt{82, 91}, pt{87, 80}, pt{81, 70})
	a.form(tail)
	a.curve(line*0.9, pt{83.6, 81}, pt{90, 80})
	a.curve(line*0.9, pt{79.5, 87.6}, pt{83, 93})
	a.sitting(full)
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.7, pt{m(27.5 - 7.5*full), 85}, pt{m(33.5 - 6*full), 85.6})
	})
}

func (a artist) bodyHamster(full float64) { a.sitting(full) }

func (a artist) bodyTurtle(full float64) {
	// The shell behind it, wide enough to be seen on both sides.
	rx := 36 + 6*full
	a.form(round(50, 72, rx, 23))
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.8, pt{m(50 - rx + 8), 57}, pt{m(50 - rx + 13), 72}, pt{m(50 - rx + 8), 87})
		a.curve(line*0.8, pt{m(50 - rx + 2), 72}, pt{m(50 - rx + 13), 72})
	})
	a.sitting(full)
}

func (a artist) bodyPony(full float64) {
	a.inside(black, spline(true, []pt{{66, 80}, {80, 72}, {92, 78}, {91, 94}, {83, 88}, {76, 90}}))
	a.sitting(full)
	// Hooves.
	both(func(m func(float64) float64, _ float64) {
		a.oval(black, m(35-4*full), 92.4, 10.5, 4.8, 0)
		a.oval(black, m(37-5*full), 81, 4.8, 4.4, 0)
	})
}

// --- food ----------------------------------------------------------------------

// thick is the outline of food, which is drawn small.
const thick = 7.0

func (a artist) carrot() {
	for _, l := range [][]pt{{{50, 34}, {42, 20}, {32, 12}}, {{50, 34}, {50, 20}, {51, 6}}, {{50, 34}, {59, 20}, {69, 12}}} {
		a.curve(9, l...)
	}
	a.outlined(thick, smooth(pt{33, 36}, pt{50, 30}, pt{67, 36}, pt{67, 50}, pt{58, 76}, pt{50, 94}, pt{42, 76}, pt{33, 50}))
	a.curve(4.5, pt{36, 52}, pt{47, 54})
	a.curve(4.5, pt{61, 66}, pt{52, 68})
}

func (a artist) bone() {
	shaft := []pt{{30, 58}, {58, 30}, {70, 42}, {42, 70}}
	a.outlined(thick, shaft, round(20, 65, 13, 13), round(35, 80, 13, 13), round(65, 20, 13, 13), round(80, 35, 13, 13))
}

func (a artist) fish() {
	a.outlined(thick, smooth(pt{62, 50}, pt{78, 34}, pt{94, 26}, pt{89, 50}, pt{94, 74}, pt{78, 66}))
	a.outlined(thick, smooth(pt{6, 52}, pt{22, 34}, pt{44, 27}, pt{64, 38}, pt{74, 50}, pt{64, 64}, pt{44, 75}, pt{22, 69}))
	a.oval(black, 24, 47, 5, 5, 0)
	a.curve(4.5, pt{40, 38}, pt{46, 51}, pt{40, 64})
}

func (a artist) peanut() {
	a.outlined(thick, smooth(pt{50, 6}, pt{70, 14}, pt{74, 32}, pt{66, 48}, pt{75, 66}, pt{70, 87}, pt{50, 95}, pt{30, 87}, pt{25, 66}, pt{34, 48}, pt{26, 32}, pt{30, 14}))
	for _, s := range []pt{{43, 22}, {58, 30}, {44, 38}, {56, 58}, {41, 66}, {59, 76}, {46, 82}} {
		a.oval(black, s.x, s.y, 3.4, 3.4, 0)
	}
}

func (a artist) strawberry() {
	a.outlined(thick, smooth(pt{50, 26}, pt{72, 22}, pt{88, 38}, pt{78, 66}, pt{50, 94}, pt{22, 66}, pt{12, 38}, pt{28, 22}))
	a.curve(6, pt{50, 20}, pt{52, 5})
	star := []pt{{50, 14}, {60, 18}, {76, 16}, {67, 28}, {62, 38}, {50, 32}, {38, 38}, {33, 28}, {24, 16}, {40, 18}}
	a.inside(black, star)
	for _, s := range []pt{{30, 48}, {50, 46}, {70, 48}, {40, 62}, {60, 62}, {50, 77}} {
		a.oval(black, s.x, s.y, 2.8, 4, 0)
	}
}

func (a artist) apple() {
	a.outlined(thick, smooth(pt{50, 32}, pt{68, 25}, pt{88, 38}, pt{86, 66}, pt{68, 92}, pt{50, 88}, pt{32, 92}, pt{14, 66}, pt{12, 38}, pt{32, 25}))
	a.curve(6.5, pt{50, 34}, pt{49, 20}, pt{44, 8})
	a.inside(black, spline(true, []pt{{52, 22}, {60, 8}, {78, 6}, {70, 19}}))
	a.curve(5, pt{25, 56}, pt{25, 46}, pt{31, 39})
}
