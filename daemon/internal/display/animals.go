package display

import (
	"image"
	"math"
)

// The animals of the game on the display (see internal/game), drawn for
// a small child to know at a glance: a face from the front, thick lines,
// and one or two things only that animal has. They are shapes rather
// than pictures so that the same drawing serves the display, where it is
// large, and a button on a phone, where it is not.

// Animals are the names of the drawings, as they are said in the game.
var Animals = []string{
	"cat", "dog", "rabbit", "pig", "frog", "owl",
	"penguin", "elephant", "lion", "panda", "cow", "monkey",
}

var drawings = map[string]func(a artist){
	"cat": artist.cat, "dog": artist.dog, "rabbit": artist.rabbit, "pig": artist.pig,
	"frog": artist.frog, "owl": artist.owl, "penguin": artist.penguin, "elephant": artist.elephant,
	"lion": artist.lion, "panda": artist.panda, "cow": artist.cow, "monkey": artist.monkey,
}

// AnimalPicture is one animal alone in a square of the side given; nil
// if there is no such animal.
func AnimalPicture(name string, side int) *image.Gray {
	if drawings[name] == nil {
		return nil
	}
	c := newCanvas(side, side)
	c.animal(name, 0, 0, side)
	return c.img
}

// animal draws an animal in the square of side s at (x, y).
func (c *canvas) animal(name string, x, y, s int) {
	if draw := drawings[name]; draw != nil {
		draw(artist{img: c.img, x: x, y: y, s: float64(s)})
	}
}

// artist draws in a square a hundred units wide. A pixel is inked when
// its middle is inside the shape, which for black and white is all the
// smoothness there is.
type artist struct {
	img  *image.Gray
	x, y int
	s    float64
	// paper is what white is drawn as; zero is plain white (see
	// monsters.go).
	paper uint8
	// mood is what the eyes look like; see pets.go.
	mood Mood
}

type pt struct{ x, y float64 }

// line is the thickness of an outline.
const line = 3.4

// each inks the pixels of the box given, in units, for which in says so.
func (a artist) each(x0, y0, x1, y1 float64, ink bool, in func(x, y float64) bool) {
	u := a.s / 100
	r := image.Rect(int(math.Floor(x0*u)), int(math.Floor(y0*u)), int(math.Ceil(x1*u))+1, int(math.Ceil(y1*u))+1).
		Intersect(image.Rect(0, 0, int(a.s), int(a.s))).Add(image.Pt(a.x, a.y)).Intersect(a.img.Bounds())
	v := level(ink)
	if ink == white && a.paper != 0 {
		v = a.paper
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			if in((float64(px-a.x)+0.5)/u, (float64(py-a.y)+0.5)/u) {
				a.img.Pix[a.img.PixOffset(px, py)] = v
			}
		}
	}
}

// oval fills an ellipse, turned clockwise by deg.
func (a artist) oval(ink bool, cx, cy, rx, ry, deg float64) {
	sin, cos := math.Sincos(deg * math.Pi / 180)
	m := max(rx, ry)
	a.each(cx-m, cy-m, cx+m, cy+m, ink, func(x, y float64) bool {
		dx, dy := x-cx, y-cy
		ex, ey := (dx*cos+dy*sin)/rx, (-dx*sin+dy*cos)/ry
		return ex*ex+ey*ey <= 1
	})
}

// ring is an ellipse with an outline, white inside.
func (a artist) ring(cx, cy, rx, ry, deg float64) {
	a.oval(black, cx, cy, rx, ry, deg)
	a.oval(white, cx, cy, rx-line, ry-line, deg)
}

// spline runs a smooth curve through the points.
func spline(closed bool, pts []pt) []pt {
	n := len(pts)
	at := func(i int) pt {
		if closed {
			return pts[(i+n)%n]
		}
		return pts[min(max(i, 0), n-1)]
	}
	last := n - 1
	if closed {
		last = n
	}
	const steps = 12
	var out []pt
	for i := 0; i < last; i++ {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		for k := 0; k < steps; k++ {
			t := float64(k) / steps
			f := func(a, b, c, d float64) float64 {
				return 0.5 * (2*b + (c-a)*t + (2*a-5*b+4*c-d)*t*t + (3*b-a-3*c+d)*t*t*t)
			}
			out = append(out, pt{f(p0.x, p1.x, p2.x, p3.x), f(p0.y, p1.y, p2.y, p3.y)})
		}
	}
	return append(out, at(last))
}

func bounds(pts []pt, by float64) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
	}
	return x0 - by, y0 - by, x1 + by, y1 + by
}

// inside fills a closed line of points.
func (a artist) inside(ink bool, pts []pt) {
	x0, y0, x1, y1 := bounds(pts, 0)
	a.each(x0, y0, x1, y1, ink, func(x, y float64) bool {
		in := false
		for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
			p, q := pts[i], pts[j]
			if (p.y > y) != (q.y > y) && x < (q.x-p.x)*(y-p.y)/(q.y-p.y)+p.x {
				in = !in
			}
		}
		return in
	})
}

// along inks a stroke w thick with round ends.
func (a artist) along(ink bool, w float64, pts []pt) {
	// One segment at a time: a line round something is over all of it,
	// and each of its pieces over very little.
	for i := 1; i < len(pts); i++ {
		p, q := pts[i-1], pts[i]
		dx, dy := q.x-p.x, q.y-p.y
		l := dx*dx + dy*dy
		x0, y0, x1, y1 := bounds([]pt{p, q}, w/2)
		a.each(x0, y0, x1, y1, ink, func(x, y float64) bool {
			t := 0.0
			if l > 0 {
				t = min(max(((x-p.x)*dx+(y-p.y)*dy)/l, 0), 1)
			}
			ex, ey := x-p.x-t*dx, y-p.y-t*dy
			return ex*ex+ey*ey <= w*w/4
		})
	}
}

// curve is a smooth stroke through the points.
func (a artist) curve(w float64, pts ...pt) { a.along(black, w, spline(false, pts)) }

// blob is a smooth closed shape through the points, with an outline when
// it is white.
func (a artist) blob(ink bool, pts ...pt) {
	p := spline(true, pts)
	a.inside(ink, p)
	a.along(black, line, p)
}

// both does the same on the left and, mirrored, on the right.
func both(draw func(m func(x float64) float64, side float64)) {
	draw(func(x float64) float64 { return x }, 1)
	draw(func(x float64) float64 { return 100 - x }, -1)
}

// eye is a round black eye with a glint, which is what makes a face
// friendly.
func (a artist) eye(cx, cy, r float64) {
	if a.mood != Hungry {
		a.moodyEye(cx, cy, r)
		return
	}
	a.oval(black, cx, cy, r, r*1.12, 0)
	a.oval(white, cx+r*0.3, cy-r*0.4, r*0.36, r*0.36, 0)
}

func (a artist) eyes(dx, y, r float64) {
	a.eye(50-dx, y, r)
	a.eye(50+dx, y, r)
}

// smile is a mouth of two curves meeting under the nose.
func (a artist) smile(y, w, h float64) {
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.85, pt{m(50), y}, pt{m(50 - w*0.45), y + h}, pt{m(50 - w), y + h*0.35})
	})
}

func (a artist) cat() {
	both(func(m func(float64) float64, _ float64) {
		ear := []pt{{m(18), 44}, {m(15), 9}, {m(45), 27}}
		a.inside(white, ear)
		a.along(black, line, ear)
		a.inside(black, []pt{{m(21), 33}, {m(21.5), 19}, {m(34), 26}})
	})
	a.ring(50, 57, 39, 33, 0)
	// Stripes and whiskers.
	a.curve(line*1.2, pt{50, 26}, pt{50, 36})
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*1.2, pt{m(41), 27.5}, pt{m(42.5), 34})
		for _, w := range []pt{{61, 58}, {67, 67}, {73, 76}} {
			a.curve(line*0.62, pt{m(29), w.x}, pt{m(3), w.y - 6})
		}
	})
	a.eyes(16, 52, 6)
	a.inside(black, spline(true, []pt{{44.5, 62}, {55.5, 62}, {50, 68}}))
	a.smile(68, 12, 7)
}

func (a artist) dog() {
	a.ring(50, 52, 34, 38, 0)
	// A patch around one eye, and long ears hanging down.
	a.oval(black, 65.5, 43, 12.5, 15, 12)
	both(func(m func(float64) float64, _ float64) {
		a.blob(black, pt{m(31), 15}, pt{m(16), 17}, pt{m(6), 38}, pt{m(6), 62}, pt{m(16), 70}, pt{m(24), 56}, pt{m(26), 34})
	})
	a.eye(35, 45, 5.6)
	a.oval(white, 65, 45, 7, 7.6, 0)
	a.eye(65, 45, 5.2)
	// The tongue under the muzzle.
	a.blob(white, pt{43, 76}, pt{57, 76}, pt{57, 88}, pt{50, 94}, pt{43, 88})
	a.curve(line*0.6, pt{50, 79}, pt{50, 86})
	a.oval(white, 50, 68, 19, 10.5, 0)
	a.oval(black, 50, 60.5, 9, 6.6, 0)
	a.oval(white, 47, 58, 2.6, 1.5, 0)
	a.curve(line*0.85, pt{50, 66}, pt{50, 71})
	a.smile(71, 17, 7)
}

func (a artist) rabbit() {
	both(func(m func(float64) float64, side float64) {
		a.ring(m(36), 27, 11, 26, -8*side)
		a.oval(black, m(36), 28, 4.2, 17, -8*side)
	})
	a.ring(50, 66, 33, 30, 0)
	a.eyes(14, 60, 5.8)
	a.oval(black, 50, 69, 4.6, 3.4, 0)
	// Two front teeth.
	a.inside(white, []pt{{44.5, 77}, {55.5, 77}, {55.5, 88}, {44.5, 88}})
	a.along(black, line*0.75, []pt{{44.5, 77}, {44.5, 88}, {55.5, 88}, {55.5, 77}, {44.5, 77}})
	a.along(black, line*0.75, []pt{{50, 77}, {50, 88}})
	a.smile(71.5, 13, 7)
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.6, pt{m(31), 71}, pt{m(8), 67})
		a.curve(line*0.6, pt{m(31), 76}, pt{m(9), 80})
	})
}

func (a artist) pig() {
	both(func(m func(float64) float64, _ float64) {
		a.blob(white, pt{m(18), 41}, pt{m(9), 16}, pt{m(26), 13}, pt{m(45), 24})
		a.blob(black, pt{m(19), 29}, pt{m(17), 22}, pt{m(26), 21}, pt{m(31), 26})
	})
	a.ring(50, 56, 40, 36, 0)
	a.eyes(20, 45, 5.4)
	// The snout is the pig.
	a.ring(50, 62, 19, 13.5, 0)
	a.oval(black, 43, 62, 3.6, 5.6, 0)
	a.oval(black, 57, 62, 3.6, 5.6, 0)
	a.curve(line*0.85, pt{38, 80}, pt{50, 85}, pt{62, 80})
}

func (a artist) frog() {
	// Eyes on top of the head, and a mouth from ear to ear.
	both(func(m func(float64) float64, _ float64) { a.ring(m(27), 27, 17, 17, 0) })
	a.ring(50, 59, 46, 32, 0)
	both(func(m func(float64) float64, _ float64) {
		a.oval(white, m(27), 28, 17-line, 17-line, 0)
		a.eye(m(28), 28, 8.6)
		a.oval(black, m(45), 49, 1.8, 2.4, 0)
	})
	a.curve(line*1.1, pt{14, 60}, pt{30, 74}, pt{50, 78}, pt{70, 74}, pt{86, 60})
	both(func(m func(float64) float64, _ float64) {
		a.curve(line, pt{m(10.5), 61}, pt{m(17), 57.5})
		for _, s := range []pt{{20, 74}, {28, 81}} {
			a.oval(black, m(s.x), s.y, 2.2, 1.8, 0)
		}
	})
}

func (a artist) owl() {
	// Ear tufts, a dark coat and very large eyes.
	a.blob(black, pt{10, 8}, pt{30, 17}, pt{50, 19}, pt{70, 17}, pt{90, 8}, pt{90, 34}, pt{88, 68}, pt{72, 91}, pt{50, 96}, pt{28, 91}, pt{12, 68}, pt{10, 34})
	a.oval(white, 50, 79, 26, 14, 0)
	both(func(m func(float64) float64, _ float64) {
		a.oval(white, m(31), 43, 20, 20, 0)
		a.oval(black, m(31), 43, 16.5, 16.5, 0)
		a.oval(white, m(31), 43, 13.5, 13.5, 0)
	})
	a.eyes(18, 43, 8.6)
	a.inside(white, []pt{{41, 53}, {59, 53}, {50, 72}})
	a.inside(black, []pt{{44.5, 55}, {55.5, 55}, {50, 67.5}})
	// Feathers.
	for _, f := range []pt{{34, 76}, {50, 76}, {66, 76}, {42, 84}, {58, 84}} {
		a.curve(line*0.7, pt{f.x - 5, f.y - 2}, pt{f.x, f.y + 3}, pt{f.x + 5, f.y - 2})
	}
}

func (a artist) penguin() {
	// The whole bird, for its coat and feet.
	both(func(m func(float64) float64, side float64) {
		a.oval(black, m(17), 60, 7.5, 23, 22*side)
		a.oval(black, m(37), 94, 12, 5, 0)
		a.oval(white, m(37), 94, 12-line*0.8, 5-line*0.8, 0)
	})
	a.blob(black, pt{50, 4}, pt{74, 13}, pt{80, 36}, pt{83, 64}, pt{74, 87}, pt{50, 93}, pt{26, 87}, pt{17, 64}, pt{20, 36}, pt{26, 13})
	a.oval(white, 50, 67, 25, 23, 0)
	both(func(m func(float64) float64, _ float64) { a.oval(white, m(38.5), 33, 14, 16, 0) })
	a.oval(white, 50, 48, 18, 10, 0)
	a.eyes(12, 33, 5.4)
	a.inside(black, spline(true, []pt{{39, 43}, {50, 39}, {61, 43}, {50, 54}}))
	a.along(white, 1.8, spline(false, []pt{{43, 44.6}, {50, 46.6}, {57, 44.6}}))
}

func (a artist) elephant() {
	both(func(m func(float64) float64, _ float64) {
		a.blob(white, pt{m(34), 22}, pt{m(17), 13}, pt{m(5), 28}, pt{m(6), 52}, pt{m(16), 66}, pt{m(32), 58})
		a.blob(black, pt{m(28), 30}, pt{m(18), 24}, pt{m(11), 34}, pt{m(12), 48}, pt{m(20), 55}, pt{m(28), 49})
	})
	a.ring(50, 41, 27, 31, 0)
	a.eyes(13, 37, 5)
	// Tusks on either side of the trunk, which hangs down and curls to
	// one side.
	both(func(m func(float64) float64, _ float64) {
		tusk := spline(false, []pt{{m(39), 62}, {m(34), 72}, {m(25), 77}})
		a.along(black, 9.5, tusk)
		a.along(white, 9.5-1.6*line, tusk)
	})
	trunk := spline(false, []pt{{50, 52}, {50, 68}, {53, 81}, {64, 87}, {76, 82}})
	a.along(black, 20, trunk)
	a.along(white, 20-2*line, trunk)
	// Where the trunk begins there is no line across the face.
	a.oval(white, 50, 47, 13, 9, 0)
	for _, y := range []float64{59, 66, 73} {
		a.curve(line*0.7, pt{45, y}, pt{50, y + 1.8}, pt{55, y})
	}
	a.oval(black, 78.5, 81, 1.8, 2.6, -20)
}

func (a artist) lion() {
	// The mane, in tufts all the way round.
	const tufts = 13
	for i := 0; i < tufts; i++ {
		sin, cos := math.Sincos((float64(i)/tufts*2 - 0.5) * math.Pi)
		a.oval(black, 50+37*cos, 50+37*sin, 12, 12, 0)
	}
	a.oval(black, 50, 50, 38, 38, 0)
	both(func(m func(float64) float64, _ float64) {
		a.oval(white, m(27), 28, 8.5, 8.5, 0)
		a.oval(black, m(27), 28, 4.6, 4.6, 0)
	})
	a.oval(white, 50, 53, 30, 29, 0)
	a.eyes(12.5, 46, 5.2)
	a.inside(black, spline(true, []pt{{42, 56}, {50, 54.5}, {58, 56}, {50, 64}}))
	a.curve(line*0.85, pt{50, 63}, pt{50, 67})
	a.smile(67, 13, 6.5)
	both(func(m func(float64) float64, _ float64) {
		for _, d := range []pt{{36, 63}, {31, 66}, {36, 69}} {
			a.oval(black, m(d.x), d.y, 1.4, 1.4, 0)
		}
	})
}

func (a artist) panda() {
	both(func(m func(float64) float64, _ float64) { a.oval(black, m(19), 21, 14.5, 14.5, 0) })
	a.ring(50, 55, 42, 38, 0)
	both(func(m func(float64) float64, side float64) {
		a.oval(black, m(32), 51, 11, 14, 28*side)
		a.oval(white, m(34), 49.5, 5.4, 5.4, 0)
		a.oval(black, m(34.6), 50, 3.5, 3.7, 0)
	})
	a.oval(black, 50, 65, 7, 4.8, 0)
	a.curve(line*0.85, pt{50, 68}, pt{50, 72})
	a.smile(72, 11, 6.5)
}

func (a artist) cow() {
	both(func(m func(float64) float64, side float64) {
		a.blob(white, pt{m(33), 20}, pt{m(23), 15}, pt{m(23), 5}, pt{m(31), 10}, pt{m(41), 14})
		a.oval(black, m(14.5), 32, 12.8, 8, 14*side)
	})
	a.blob(white, pt{50, 12}, pt{70, 16}, pt{78, 36}, pt{74, 62}, pt{50, 70}, pt{26, 62}, pt{22, 36}, pt{30, 16})
	// One big patch, over an eye.
	a.inside(black, spline(true, []pt{{55, 13.5}, {69, 17}, {77, 36}, {75, 52}, {62, 54}, {54, 42}, {58, 28}}))
	a.eye(37, 40, 5.4)
	a.oval(white, 64, 40, 7, 7.6, 0)
	a.eye(64, 40, 5.2)
	// A broad muzzle.
	a.ring(50, 74, 32, 20, 0)
	a.oval(black, 38, 69, 4, 5.2, 0)
	a.oval(black, 62, 69, 4, 5.2, 0)
	a.curve(line*0.85, pt{36, 82}, pt{50, 87}, pt{64, 82})
}

func (a artist) monkey() {
	both(func(m func(float64) float64, _ float64) {
		a.oval(black, m(14), 49, 12.8, 14, 0)
		a.oval(white, m(14.6), 49, 7.4, 8.4, 0)
	})
	a.oval(black, 50, 49, 37, 41, 0)
	a.blob(black, pt{44, 11}, pt{47, 6}, pt{54, 5.5}, pt{53, 9.5}, pt{58, 11})
	// The bare face: round the eyes, and a wide muzzle below.
	both(func(m func(float64) float64, _ float64) { a.oval(white, m(37.5), 43, 15.5, 17, 0) })
	a.oval(white, 50, 67, 29, 19, 0)
	a.eyes(11.5, 44, 5.4)
	a.oval(black, 46.4, 58, 1.7, 2.3, 0)
	a.oval(black, 53.6, 58, 1.7, 2.3, 0)
	a.curve(line, pt{32, 67}, pt{40, 75}, pt{50, 77.5}, pt{60, 75}, pt{68, 67})
}
