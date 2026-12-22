package display

import (
	"image/color"
	"math"
)

// Things the games on the display are made of, beside the animals: what
// is found on an island, what a town is built from, and food. They are
// drawn with a thicker line, to be told apart when they are small.

func init() {
	for name, draw := range map[string]func(a artist){
		"carrot": artist.carrot, "bone": artist.bone, "fish": artist.fish, "strawberry": artist.strawberry, "apple": artist.apple,
		"palm tree": artist.palm, "cave": artist.cave, "shipwreck": artist.wreck, "volcano": artist.volcano,
		"crab": artist.crab, "shell": artist.shell, "boot": artist.boot, "fishbone": artist.fishbone,
		"key": artist.key, "chest": artist.chest, "treasure": artist.treasure, "hole": artist.hole,
		"house": artist.house, "tower": artist.tower, "castle": artist.castle, "windmill": artist.windmill, "tree": artist.tree,
		"flower": artist.flower, "pond": artist.pond, "car": artist.car, "dinosaur": artist.dinosaur, "rocket": artist.rocket,
	} {
		drawings[name] = draw
	}
	for i := range 8 {
		drawings[Footprints(i)] = func(a artist) { a.footprints(i) }
	}
}

// Footprints names the footprints that lead in one of eight directions,
// clockwise from up.
func Footprints(direction int) string { return "footprints-" + string(rune('0'+direction)) }

// colours are what things are filled with on a phone.
var colours = map[string]color.RGBA{
	"cat": {0xff, 0xb8, 0x66, 255}, "dog": {0xee, 0xc9, 0x96, 255}, "rabbit": {0xd9, 0xcf, 0xf0, 255}, "pig": {0xf9, 0xb4, 0xc4, 255},
	"frog": {0x9b, 0xd6, 0x7c, 255}, "owl": {0xe2, 0xc2, 0x92, 255}, "penguin": {0xff, 0xff, 0xff, 255}, "elephant": {0xb9, 0xc6, 0xd3, 255},
	"lion": {0xff, 0xd0, 0x6b, 255}, "panda": {0xff, 0xff, 0xff, 255}, "cow": {0xff, 0xf1, 0xe0, 255}, "monkey": {0xf0, 0xc4, 0x98, 255},
	"carrot": {0xff, 0x9a, 0x3d, 255}, "bone": {0xff, 0xf4, 0xd8, 255}, "fish": {0x7f, 0xc4, 0xe8, 255}, "strawberry": {0xff, 0x6f, 0x6f, 255}, "apple": {0xa5, 0xdc, 0x5c, 255},
	"palm tree": {0xc9, 0x92, 0x5a, 255}, "cave": {0xb4, 0xb0, 0xa8, 255}, "shipwreck": {0xc4, 0x8a, 0x58, 255}, "volcano": {0xe0, 0x8a, 0x6a, 255},
	"crab": {0xff, 0x7d, 0x5c, 255}, "shell": {0xff, 0xc4, 0xd4, 255}, "boot": {0xb0, 0x8a, 0x66, 255}, "fishbone": {0xff, 0xff, 0xff, 255},
	"key": {0xff, 0xcf, 0x3f, 255}, "chest": {0xc9, 0x8b, 0x4e, 255}, "treasure": {0xff, 0xcf, 0x3f, 255},
	"house": {0xff, 0xb0, 0x9a, 255}, "tower": {0x9f, 0xc9, 0xee, 255}, "castle": {0xc9, 0xc2, 0xd8, 255}, "windmill": {0xff, 0xe2, 0x9a, 255}, "tree": {0x86, 0xcf, 0x6a, 255},
	"flower": {0xff, 0x9f, 0xc8, 255}, "pond": {0x8f, 0xd6, 0xf0, 255}, "car": {0xff, 0x6f, 0x61, 255}, "dinosaur": {0x8f, 0xd9, 0xb0, 255}, "rocket": {0xf2, 0xf4, 0xf7, 255},
}

// Sticker is an animal or a thing for a phone, in colour and with nothing
// around it; nil if there is no such thing.
func Sticker(name string, side int) []byte {
	img := AnimalPicture(name, side)
	if img == nil {
		return nil
	}
	coat, ok := colours[name]
	if !ok {
		coat = color.RGBA{255, 255, 255, 255}
	}
	return cutOut(img, coat, everywhere)
}

// --- the island ----------------------------------------------------------------

func (a artist) palm() {
	a.outlined(6, smooth(pt{46, 42}, pt{55, 42}, pt{56, 66}, pt{64, 92}, pt{46, 92}, pt{47, 66}))
	for _, y := range []float64{56, 68, 80} {
		a.curve(4, pt{48, y}, pt{57, y - 2})
	}
	for _, f := range [][]pt{
		{{50, 38}, {34, 22}, {14, 26}, {5, 40}, {20, 36}, {36, 40}}, {{50, 38}, {40, 14}, {22, 7}, {31, 20}, {38, 32}},
		{{50, 38}, {54, 14}, {72, 6}, {66, 20}, {60, 32}}, {{50, 38}, {66, 22}, {86, 26}, {95, 42}, {80, 37}, {64, 41}},
		{{50, 38}, {32, 44}, {22, 62}, {36, 54}, {48, 46}}, {{50, 38}, {68, 44}, {79, 62}, {64, 54}, {53, 46}},
	} {
		a.inside(black, spline(true, f))
	}
}

func (a artist) cave() {
	a.outlined(6, smooth(pt{6, 90}, pt{12, 58}, pt{28, 30}, pt{46, 14}, pt{66, 22}, pt{84, 48}, pt{94, 90}, pt{50, 92}))
	a.inside(black, append(spline(false, []pt{{28, 90}, {30, 64}, {48, 48}, {68, 64}, {71, 90}}), pt{71, 92}, pt{28, 92}))
	w := a.eyeWhites()
	w.oval(white, 43, 68, 4, 5, 0)
	w.oval(white, 57, 68, 4, 5, 0)
	a.curve(4, pt{30, 40}, pt{38, 32})
	a.curve(4, pt{70, 38}, pt{76, 48})
}

func (a artist) wreck() {
	a.along(black, 7, []pt{{46, 62}, {56, 8}})
	a.outlined(6, []pt{{58, 14}, {88, 26}, {76, 34}, {82, 48}, {52, 46}})
	a.outlined(6, smooth(pt{6, 48}, pt{26, 58}, pt{60, 64}, pt{94, 58}, pt{86, 80}, pt{66, 92}, pt{34, 90}, pt{14, 74}))
	a.inside(black, []pt{{56, 72}, {66, 68}, {72, 76}, {66, 84}, {55, 82}})
	a.curve(4, pt{18, 66}, pt{34, 73}, pt{48, 75})
}

func (a artist) volcano() {
	a.oval(black, 34, 14, 9, 7, 0)
	a.oval(black, 48, 9, 9, 6, 0)
	a.oval(black, 60, 16, 8, 6, 0)
	a.outlined(6, []pt{{36, 32}, {64, 32}, {94, 92}, {6, 92}})
	a.inside(black, spline(true, []pt{{35, 31}, {65, 31}, {69, 44}, {61, 42}, {57, 60}, {50, 46}, {43, 70}, {38, 48}, {31, 46}}))
}

func (a artist) crab() {
	both(func(m func(float64) float64, _ float64) {
		for _, l := range [][]pt{{{30, 66}, {14, 68}, {8, 78}}, {{32, 72}, {20, 78}, {16, 90}}, {{38, 76}, {32, 86}, {32, 94}}} {
			a.curve(5, pt{m(l[0].x), l[0].y}, pt{m(l[1].x), l[1].y}, pt{m(l[2].x), l[2].y})
		}
		a.curve(6, pt{m(30), 58}, pt{m(16), 50}, pt{m(18), 38})
		a.outlined(5, smooth(pt{m(16), 40}, pt{m(6), 28}, pt{m(10), 12}, pt{m(18), 24}, pt{m(30), 14}, pt{m(29), 32}))
		a.curve(5, pt{m(43), 48}, pt{m(41), 34})
		a.oval(black, m(41), 31, 6, 6, 0)
	})
	a.outlined(6, round(50, 62, 26, 17))
	a.curve(4.5, pt{40, 64}, pt{50, 70}, pt{60, 64})
}

func (a artist) shell() {
	a.outlined(6, box(38, 78, 62, 92))
	a.outlined(6, smooth(pt{50, 86}, pt{22, 72}, pt{6, 44}, pt{18, 22}, pt{34, 14}, pt{50, 10}, pt{66, 14}, pt{82, 22}, pt{94, 44}, pt{78, 72}))
	for _, x := range []float64{18, 34, 50, 66, 82} {
		a.along(black, 4.5, []pt{{50, 82}, {x, 24 + math.Abs(x-50)*0.35}})
	}
}

func (a artist) boot() {
	a.outlined(6, smooth(pt{28, 12}, pt{62, 12}, pt{60, 46}, pt{84, 56}, pt{94, 72}, pt{92, 84}, pt{60, 84}, pt{28, 84}, pt{30, 48}))
	a.along(black, 9, []pt{{28, 88}, {92, 88}})
	a.along(black, 5, []pt{{29, 26}, {60, 26}})
	for _, y := range []float64{38, 48} {
		a.along(black, 4.5, []pt{{48, y}, {60, y}})
	}
}

func (a artist) fishbone() {
	a.along(black, 6, []pt{{30, 50}, {84, 50}})
	for i, x := range []float64{42, 54, 66} {
		h := 20 - float64(i)*4
		a.along(black, 5.5, []pt{{x + 5, 50 - h}, {x, 50}, {x + 5, 50 + h}})
	}
	a.along(black, 6, []pt{{94, 34}, {82, 50}, {94, 66}})
	a.outlined(6, smooth(pt{6, 50}, pt{18, 34}, pt{33, 34}, pt{36, 50}, pt{33, 66}, pt{18, 66}))
	a.oval(black, 22, 46, 4, 4, 0)
}

func (a artist) key() {
	a.outlined(6, round(28, 34, 21, 21), []pt{{38, 40}, {46, 32}, {90, 76}, {82, 84}}, []pt{{66, 68}, {74, 60}, {86, 52}, {94, 60}, {82, 72}}, []pt{{54, 56}, {62, 48}, {72, 40}, {79, 47}, {70, 56}})
	a.oval(black, 26, 32, 9, 9, 0)
}

func (a artist) chest() {
	a.outlined(6, append(spline(false, []pt{{8, 48}, {14, 26}, {30, 18}, {70, 18}, {86, 26}, {92, 48}}), pt{92, 88}, pt{8, 88}))
	a.along(black, 6, []pt{{8, 50}, {92, 50}})
	a.along(black, 6, []pt{{26, 20}, {26, 88}})
	a.along(black, 6, []pt{{74, 20}, {74, 88}})
	a.inside(black, soft(39, 42, 61, 70, 5))
	w := a.eyeWhites()
	w.oval(white, 50, 53, 4.4, 4.4, 0)
	w.inside(white, box(48, 54, 52, 64))
}

func (a artist) treasure() {
	a.outlined(6, append(spline(false, []pt{{10, 46}, {8, 24}, {20, 8}, {80, 8}, {92, 24}, {90, 46}}), pt{90, 48}, pt{10, 48}))
	a.along(black, 5, []pt{{16, 26}, {84, 26}})
	for _, c := range []pt{{24, 50}, {76, 50}, {40, 44}, {60, 44}, {50, 38}, {32, 56}, {50, 54}, {68, 56}} {
		a.outlined(4.5, round(c.x, c.y, 9.5, 9.5))
	}
	a.outlined(6, box(8, 58, 92, 92))
	a.along(black, 6, []pt{{27, 58}, {27, 92}})
	a.along(black, 6, []pt{{73, 58}, {73, 92}})
	a.inside(black, soft(42, 56, 58, 74, 4))
}

func (a artist) hole() {
	a.oval(black, 50, 56, 24, 13, 0)
	a.oval(black, 78, 44, 7, 5, 0)
	a.oval(black, 70, 36, 5, 4, 0)
}

// footprints are two bare feet and, so that nobody can take them for
// leading the other way, an arrow.
func (a artist) footprints(direction int) {
	deg := float64(direction) * 45
	sin, cos := math.Sincos(deg * math.Pi / 180)
	at := func(x, y float64) pt { return pt{50 + x*cos - y*sin, 50 + x*sin + y*cos} }
	foot := func(x, y, side float64) {
		p := at(x, y)
		a.oval(black, p.x, p.y, 7, 12.5, deg)
		for _, t := range [][3]float64{{-6.5, -15, 3.6}, {-1, -17.5, 3}, {4, -16.5, 2.7}, {8, -13.5, 2.4}} {
			q := at(x+side*t[0], y+t[1])
			a.oval(black, q.x, q.y, t[2], t[2], 0)
		}
	}
	foot(-14, 28, -1)
	foot(14, 12, 1)
	a.along(black, 8, []pt{at(-17, -21), at(0, -38), at(17, -21)})
}

// --- the town ------------------------------------------------------------------

func (a artist) house() {
	a.outlined(6, box(68, 12, 80, 40))
	a.outlined(6, box(18, 44, 82, 91))
	a.inside(black, []pt{{50, 6}, {96, 48}, {4, 48}})
	a.inside(black, box(54, 62, 70, 91))
	w := a.eyeWhites()
	w.oval(white, 66, 77, 2, 2, 0)
	a.outlined(5, box(28, 58, 44, 74))
}

func (a artist) tower() {
	a.along(black, 5, []pt{{50, 14}, {50, 4}})
	a.outlined(6, box(24, 14, 76, 92))
	for y := 22.0; y < 72; y += 15 {
		for _, x := range []float64{33, 45.5, 58} {
			a.inside(black, box(x, y, x+9, y+9))
		}
	}
	a.inside(black, box(42, 77, 58, 92))
}

func (a artist) castle() {
	both(func(m func(float64) float64, _ float64) {
		a.outlined(6, []pt{{m(8), 30}, {m(8), 22}, {m(15), 22}, {m(15), 29}, {m(21), 29}, {m(21), 22}, {m(28), 22}, {m(28), 29}, {m(34), 29}, {m(34), 92}, {m(8), 92}})
		a.inside(black, box(min(m(17), m(25)), 42, max(m(17), m(25)), 56))
	})
	a.outlined(6, []pt{{34, 48}, {42, 48}, {42, 54}, {47, 54}, {47, 48}, {53, 48}, {53, 54}, {58, 54}, {58, 48}, {66, 48}, {66, 92}, {34, 92}})
	a.inside(black, append(spline(false, []pt{{41, 92}, {42, 74}, {50, 67}, {58, 74}, {59, 92}}), pt{41, 92}))
	a.along(black, 4.5, []pt{{50, 48}, {50, 10}})
	a.inside(black, []pt{{50, 8}, {74, 16}, {50, 25}})
}

func (a artist) windmill() {
	a.outlined(6, []pt{{38, 40}, {62, 40}, {72, 92}, {28, 92}})
	a.inside(black, []pt{{34, 42}, {50, 24}, {66, 42}})
	a.inside(black, box(43, 72, 57, 92))
	for i := range 4 {
		sin, cos := math.Sincos((float64(i)*90 + 30) * math.Pi / 180)
		at := func(x, y float64) pt { return pt{50 + x*cos - y*sin, 40 + x*sin + y*cos} }
		a.along(black, 4.5, []pt{{50, 40}, at(35, 0)})
		a.outlined(4, []pt{at(11, 0), at(34, 0), at(34, 11), at(11, 11)})
	}
	a.oval(black, 50, 40, 5.5, 5.5, 0)
}

func (a artist) tree() {
	a.inside(black, []pt{{44, 60}, {56, 60}, {60, 93}, {40, 93}})
	a.outlined(6, round(50, 28, 22, 20), round(29, 46, 21, 19), round(71, 46, 21, 19), round(50, 52, 22, 18))
	a.curve(4.5, pt{36, 32}, pt{42, 26})
	a.curve(4.5, pt{62, 48}, pt{70, 44})
	a.curve(4.5, pt{26, 50}, pt{32, 46})
}

func (a artist) flower() {
	for _, f := range [][3]float64{{28, 40, 1}, {70, 32, 1}, {54, 62, 0.8}} {
		a.curve(5, pt{f[0], f[1]}, pt{f[0] + 3, f[1] + 16}, pt{f[0], min(f[1]+52, 93)})
		var petals [][]pt
		for i := range 5 {
			sin, cos := math.Sincos(float64(i) * 2 * math.Pi / 5)
			petals = append(petals, round(f[0]+10.5*f[2]*sin, f[1]-10.5*f[2]*cos, 7.5*f[2], 7.5*f[2]))
		}
		a.outlined(5, petals...)
		a.oval(black, f[0], f[1], 5, 5, 0)
	}
}

func (a artist) pond() {
	a.outlined(6, smooth(pt{8, 58}, pt{20, 40}, pt{46, 38}, pt{74, 32}, pt{93, 50}, pt{88, 74}, pt{60, 82}, pt{26, 82}))
	a.curve(4.5, pt{22, 66}, pt{29, 62}, pt{36, 66}, pt{43, 62})
	a.curve(4.5, pt{58, 70}, pt{65, 66}, pt{72, 70}, pt{79, 66})
	// A duck.
	a.outlined(4.5, smooth(pt{38, 50}, pt{48, 48}, pt{54, 38}, pt{62, 38}, pt{64, 48}, pt{60, 58}, pt{44, 58}))
	a.inside(black, []pt{{63, 41}, {73, 45}, {63, 49}})
}

func (a artist) car() {
	a.outlined(6, append(spline(false, []pt{{6, 56}, {24, 52}, {34, 32}, {62, 32}, {74, 52}, {94, 58}}), pt{94, 74}, pt{6, 74}))
	a.inside(black, []pt{{34, 40}, {46, 40}, {46, 52}, {29, 52}})
	a.inside(black, []pt{{52, 40}, {60, 40}, {67, 52}, {52, 52}})
	for _, x := range []float64{27, 73} {
		a.oval(black, x, 75, 12, 12, 0)
		a.eyeWhites().oval(white, x, 75, 5, 5, 0)
	}
}

func (a artist) dinosaur() {
	for _, s := range []pt{{22, 50}, {34, 41}, {47, 40}, {58, 38}} {
		a.inside(black, []pt{{s.x - 7, s.y + 8}, {s.x + 7, s.y + 8}, {s.x - 2, s.y - 10}})
	}
	a.outlined(6,
		smooth(pt{4, 72}, pt{16, 58}, pt{34, 47}, pt{54, 46}, pt{64, 34}, pt{66, 16}, pt{78, 8}, pt{94, 16}, pt{92, 26}, pt{79, 28}, pt{77, 48}, pt{72, 68}, pt{54, 76}, pt{32, 74}, pt{18, 68}),
		box(30, 66, 42, 92), box(58, 64, 70, 92))
	a.oval(black, 78, 17, 3.4, 3.4, 0)
	a.curve(4, pt{84, 22.5}, pt{91, 21})
}

func (a artist) rocket() {
	a.inside(black, spline(true, []pt{{40, 78}, {60, 78}, {58, 90}, {50, 97}, {42, 90}}))
	both(func(m func(float64) float64, _ float64) {
		a.inside(black, []pt{{m(35), 50}, {m(14), 74}, {m(16), 86}, {m(37), 76}})
	})
	a.outlined(6, smooth(pt{50, 5}, pt{64, 24}, pt{68, 50}, pt{62, 76}, pt{50, 78}, pt{38, 76}, pt{32, 50}, pt{36, 24}))
	a.inside(black, spline(true, []pt{{50, 4}, {60, 18}, {62, 25}, {50, 27}, {38, 25}, {40, 18}}))
	a.outlined(5, round(50, 43, 9, 9))
	a.along(black, 5, []pt{{36, 64}, {64, 64}})
}

// road is a stretch of road that goes on to the sides given: 1 up, 2
// right, 4 down and 8 left, added up.
func (a artist) road(sides int) {
	if sides == 0 {
		sides = 2 | 8
	}
	const w = 17
	arms := []struct {
		box  []pt
		x, y float64
	}{{box(50-w, 0, 50+w, 50), 0, -1}, {box(50, 50-w, 100, 50+w), 1, 0}, {box(50-w, 50, 50+w, 100), 0, 1}, {box(0, 50-w, 50, 50+w), -1, 0}}
	a.oval(black, 50, 50, w, w, 0)
	for i, arm := range arms {
		if sides>>i&1 == 1 {
			a.inside(black, arm.box)
			for _, d := range []float64{22, 40} {
				a.along(white, 4, []pt{{50 + arm.x*(d-4), 50 + arm.y*(d-4)}, {50 + arm.x*(d+4), 50 + arm.y*(d+4)}})
			}
		}
	}
}

// RoadSticker is a stretch of road for a phone.
func RoadSticker(sides, side int) []byte {
	c := newCanvas(side, side)
	artist{img: c.img, s: float64(side)}.road(sides)
	return cutOut(c.img, color.RGBA{255, 255, 255, 255}, everywhere)
}
