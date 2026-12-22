package display

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

// The monsters of the game "Silly monsters" (see internal/play): a head,
// a body and legs that all fit each other. They are drawn in one square a
// hundred units wide, the head in the top 40 units, the body in the 30
// below and the legs in the last 30. Every part is drawn past its edge
// and cut off there, and at the two cuts every part has the same width,
// so that the outlines meet.

// The parts of a monster.
const (
	MonsterHead = iota
	MonsterBody
	MonsterLegs
	MonsterParts
)

// cuts are where the parts begin and end, in units.
var cuts = [MonsterParts + 1]float64{0, 40, 70, 100}

// The necks and waists: how wide a part is at a cut.
const (
	neckLeft, neckRight   = 36.0, 64.0
	waistLeft, waistRight = 32.0, 68.0
)

type monsterPart struct {
	// name is this part's share of the monster's name.
	name string
	draw func(a artist)
}

var monsterParts = [MonsterParts][]monsterPart{
	{
		{"Zog", artist.headCyclops}, {"Gru", artist.headHorns}, {"Blip", artist.headFeelers}, {"Rob", artist.headRobot},
		{"Fuz", artist.headFuzzy}, {"Snap", artist.headJaws}, {"Quo", artist.headBird}, {"Bloo", artist.headTongue},
		{"Hon", artist.headNose}, {"Raw", artist.headDino},
	},
	{
		{"ba", artist.bodyBelly}, {"ki", artist.bodyJumper}, {"lo", artist.bodySpots}, {"mu", artist.bodyRobot},
		{"fi", artist.bodyFuzzy}, {"za", artist.bodyWings}, {"do", artist.bodyHero}, {"nu", artist.bodyFourArms},
		{"ri", artist.bodyScales}, {"po", artist.bodyBow},
	},
	{
		{"bop", artist.legsFeet}, {"cluck", artist.legsBird}, {"squish", artist.legsTentacles}, {"zoom", artist.legsWheels},
		{"stomp", artist.legsBoots}, {"trot", artist.legsFour}, {"boing", artist.legsSpring}, {"splash", artist.legsFish},
		{"slurp", artist.legsSnail}, {"flap", artist.legsFlippers},
	},
}

// MonsterChoices is how many there are of each part.
const MonsterChoices = 10

// Monster says which head, body and legs a monster has.
type Monster [MonsterParts]int

// Name is the monster's name, a syllable for each part.
func (m Monster) Name() [MonsterParts]string {
	var out [MonsterParts]string
	for p, i := range m {
		out[p] = monsterParts[p][i].name
	}
	return out
}

// eyeWhite is white that stays white where the rest of a monster is
// coloured: eyes and teeth.
const eyeWhite = 0xFE

// monsterCut draws one part in a strip of its own, for a monster s pixels
// square.
func monsterCut(part, i, s int) *image.Gray {
	c := newCanvas(s, s)
	monsterParts[part][i].draw(artist{img: c.img, s: float64(s)})
	y0, y1 := int(cuts[part]*float64(s)/100), int(cuts[part+1]*float64(s)/100)
	return c.img.SubImage(image.Rect(0, y0, s, y1)).(*image.Gray)
}

// monsterStrips keeps the parts at the size of the display once they are
// drawn: somebody small will go through them quickly.
var monsterStrips [MonsterParts][MonsterChoices]struct {
	once sync.Once
	img  *image.Gray
}

// MonsterPicture draws the game: the monster, and beside each of its
// parts that part's share of the name.
func MonsterPicture(m Monster) *image.Gray {
	c := newCanvas(W, H)
	const left0 = 14
	for p, i := range m {
		strip := &monsterStrips[p][i]
		strip.once.Do(func() { strip.img = monsterCut(p, i, H) })
		b := strip.img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := 0; x < H; x++ {
				if strip.img.GrayAt(x, y).Y < 0x80 {
					c.img.Pix[c.img.PixOffset(left0+x, y)] = 0
				}
			}
		}
	}
	drawMu.Lock()
	defer drawMu.Unlock()
	f := face(bold, 48)
	for p, name := range m.Name() {
		mid := (cuts[p] + cuts[p+1]) / 2 * H / 100
		c.text(name, f, left0+H+8, W-8, int(mid)+16, left, black)
	}
	return c.img
}

// MonsterPart is one part for a phone: black lines, coloured inside, and
// nothing around it. Laid under each other the parts make the monster.
func MonsterPart(part, i, s int, inside color.RGBA) []byte {
	return cutOut(monsterCut(part, i, s), inside, func(x int, top bool) bool {
		// Not at the necks and waists, which are open.
		u := float64(x) * 100 / float64(s)
		if top {
			return part == MonsterHead || u < neckLeft-line || u > neckRight+line
		}
		return part == MonsterLegs || u < waistLeft-line || u > waistRight+line
	})
}

// cutOut colours a drawing for a phone: black lines, the colour given
// inside them, and nothing around. What can be reached from the sides
// without crossing a line is outside; ends says whether the drawing ends
// at x, at the top or the bottom, or goes on there.
func cutOut(img *image.Gray, inside color.RGBA, ends func(x int, top bool) bool) []byte {
	b := img.Bounds()
	outside := around(img, ends)
	pal := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), color.Palette{color.Black, inside, color.White, color.Transparent})
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			k := uint8(1)
			switch v := img.GrayAt(x, b.Min.Y+y).Y; {
			case v < 0x80:
				k = 0
			case outside[y*b.Dx()+x]:
				k = 3
			case v == eyeWhite:
				k = 2
			}
			pal.Pix[y*pal.Stride+x] = k
		}
	}
	var out bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, pal)
	return out.Bytes()
}

// --- shapes --------------------------------------------------------------------

func box(x0, y0, x1, y1 float64) []pt { return []pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }

// soft is a box with round corners.
func soft(x0, y0, x1, y1, r float64) []pt {
	var out []pt
	for _, p := range rounded(float32(x0), float32(y0), float32(x1), float32(y1), float32(r)) {
		out = append(out, pt{float64(p[0]), float64(p[1])})
	}
	return out
}

func round(cx, cy, rx, ry float64) []pt {
	const n = 40
	var out []pt
	for i := 0; i < n; i++ {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / n)
		out = append(out, pt{cx + rx*cos, cy + ry*sin})
	}
	return out
}

func smooth(pts ...pt) []pt { return spline(true, pts) }

// limb is the outline of a tube w thick along a smooth line, round at
// both ends.
func limb(w float64, pts ...pt) []pt {
	mid := spline(false, pts)
	n := len(mid)
	dir := func(i int) (float64, float64) {
		p, q := mid[max(i-1, 0)], mid[min(i+1, n-1)]
		l := max(math.Hypot(q.x-p.x, q.y-p.y), 1e-6)
		return (q.x - p.x) / l, (q.y - p.y) / l
	}
	var out []pt
	for i := range mid {
		dx, dy := dir(i)
		out = append(out, pt{mid[i].x - dy*w/2, mid[i].y + dx*w/2})
	}
	end := func(i int, sign float64) {
		dx, dy := dir(i)
		dx, dy = dx*sign, dy*sign
		for k := 1; k < 8; k++ {
			sin, cos := math.Sincos(math.Pi * float64(k) / 8)
			out = append(out, pt{mid[i].x + w/2*(-dy*cos+dx*sin), mid[i].y + w/2*(dx*cos+dy*sin)})
		}
	}
	end(n-1, 1)
	for i := n - 1; i >= 0; i-- {
		dx, dy := dir(i)
		out = append(out, pt{mid[i].x + dy*w/2, mid[i].y - dx*w/2})
	}
	end(0, -1)
	return out
}

func mirror(pts []pt) []pt {
	out := make([]pt, len(pts))
	for i, p := range pts {
		out[i] = pt{100 - p.x, p.y}
	}
	return out
}

// form draws several shapes as one: a single outline around all of them,
// and white inside.
func (a artist) form(shapes ...[]pt) { a.outlined(line, shapes...) }

// outlined is form with an outline w thick.
func (a artist) outlined(w float64, shapes ...[]pt) {
	closed := make([][]pt, len(shapes))
	for i, s := range shapes {
		closed[i] = append(append([]pt(nil), s...), s[0])
		a.along(black, w, closed[i])
	}
	// Every shape once more on a sheet of its own, to tell what is inside
	// it and not on its outline.
	sheet := artist{img: image.NewGray(image.Rect(0, 0, int(a.s), int(a.s))), s: a.s}
	for i, s := range shapes {
		clear(sheet.img.Pix)
		sheet.inside(white, s)
		sheet.along(black, w, closed[i])
		x0, y0, x1, y1 := bounds(s, 0)
		a.each(x0, y0, x1, y1, white, func(x, y float64) bool {
			return sheet.img.GrayAt(int(x*a.s/100), int(y*a.s/100)).Y != 0
		})
	}
}

func (a artist) eyeWhites() artist {
	a.paper = eyeWhite
	return a
}

// goggle is a big round eye that looks somewhere.
func (a artist) goggle(cx, cy, r, lookX, lookY float64) {
	a.oval(black, cx, cy, r, r, 0)
	w := a.eyeWhites()
	w.oval(white, cx, cy, r-line*0.8, r-line*0.8, 0)
	a.oval(black, cx+lookX, cy+lookY, r*0.42, r*0.46, 0)
	w.oval(white, cx+lookX+r*0.12, cy+lookY-r*0.16, r*0.14, r*0.14, 0)
}

// tooth is a pointed tooth hanging from (or, with h negative, standing
// on) y.
func (a artist) tooth(x, y, w, h float64) {
	t := []pt{{x - w/2, y}, {x + w/2, y}, {x, y + h}}
	a.eyeWhites().inside(white, t)
	a.along(black, line*0.6, append(t, t[0]))
}

// The pieces that join a part to the next.
var (
	neckOfHead  = box(neckLeft, 26, neckRight, 60)
	neckOfBody  = box(neckLeft, 20, neckRight, 50)
	waistOfBody = box(waistLeft, 60, waistRight, 90)
	waistOfLegs = box(waistLeft, 50, waistRight, 78)
)

// --- heads ---------------------------------------------------------------------

func (a artist) headCyclops() {
	a.form(round(50, 21, 27, 18), neckOfHead)
	a.goggle(50, 16.5, 10.5, 1.5, 1.5)
	a.curve(line*0.8, pt{37, 30}, pt{50, 34.5}, pt{63, 30})
	a.tooth(43, 33, 5, 4.5)
}

func (a artist) headHorns() {
	horn := smooth(pt{33, 15}, pt{21, 13}, pt{15, 2.5}, pt{27, 5}, pt{42, 9})
	a.form(horn, mirror(horn))
	a.form(round(50, 23, 25, 16), neckOfHead)
	both(func(m func(float64) float64, side float64) {
		a.goggle(m(40), 20, 6.6, 1.2*side, 0.8)
		a.curve(line*0.9, pt{m(31), 10.5}, pt{m(45), 14.5})
		a.curve(line*0.6, pt{m(24), 7}, pt{m(28), 10})
	})
	a.curve(line*0.8, pt{35, 30}, pt{50, 32}, pt{65, 30})
	a.tooth(41, 31, 5, 5.5)
	a.tooth(59, 31, 5, 5.5)
}

func (a artist) headFeelers() {
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.9, pt{m(42), 14}, pt{m(33), 9}, pt{m(29), 5})
		a.oval(black, m(28), 5, 4.2, 4.2, 0)
	})
	a.form(smooth(pt{50, 9}, pt{66, 13}, pt{76, 26}, pt{70, 36}, pt{50, 38}, pt{30, 36}, pt{24, 26}, pt{34, 13}), neckOfHead)
	a.goggle(50, 16.5, 5.8, 0, 1)
	a.goggle(37, 23.5, 5.8, 1, 1)
	a.goggle(63, 23.5, 5.8, -1, 1)
	a.oval(black, 50, 31, 5, 3.6, 0)
}

func (a artist) headRobot() {
	a.curve(line, pt{50, 10}, pt{50, 4})
	a.oval(black, 50, 4.2, 3.6, 3.6, 0)
	a.form(box(21, 17, 30, 27), box(70, 17, 79, 27))
	a.form(soft(27, 9.5, 73, 35.5, 4), box(neckLeft, 30, neckRight, 60))
	w := a.eyeWhites()
	for _, x := range []float64{39, 61} {
		a.inside(black, box(x-7, 13, x+7, 23.5))
		w.inside(white, box(x-4.6, 15.4, x+4.6, 21.1))
		a.inside(black, box(x-1.5, 16.4, x+2, 20.1))
	}
	a.inside(black, box(36, 26.5, 64, 32.5))
	for x := 38.5; x < 62; x += 5.2 {
		w.inside(white, box(x, 28, x+3, 31))
	}
	a.curve(line*0.6, pt{36, 38}, pt{64, 38})
}

func (a artist) headFuzzy() {
	var fur []pt
	const n = 20
	for i := 0; i < 2*n; i++ {
		r := 1.0
		if i%2 == 1 {
			r = 0.78
		}
		sin, cos := math.Sincos(float64(i) * math.Pi / n)
		fur = append(fur, pt{50 + 34*r*cos, 21 + 19.4*r*sin})
	}
	a.inside(black, fur)
	a.inside(black, box(neckLeft-line/2, 30, neckRight+line/2, 50))
	w := a.eyeWhites()
	w.oval(white, 40, 19, 8, 8, 0)
	w.oval(white, 60, 19, 8, 8, 0)
	a.oval(black, 42, 20, 3.4, 3.8, 0)
	a.oval(black, 58, 20, 3.4, 3.8, 0)
	a.along(white, line*0.9, spline(false, []pt{{41, 30.5}, {50, 34}, {59, 30.5}}))
}

func (a artist) headJaws() {
	a.form(round(35, 9, 8, 8), round(65, 9, 8, 8), smooth(pt{12, 22}, pt{30, 11}, pt{50, 12}, pt{70, 11}, pt{88, 22}, pt{82, 34}, pt{50, 37}, pt{18, 34}), neckOfHead)
	a.goggle(35, 9, 7.6, 1.5, 0.5)
	a.goggle(65, 9, 7.6, -1.5, 0.5)
	// All mouth.
	a.inside(black, spline(true, []pt{{18, 22}, {50, 19.5}, {82, 22}, {74, 31}, {50, 33}, {26, 31}}))
	w := a.eyeWhites()
	for i := 0; i < 8; i++ {
		x := 25 + float64(i)*7.15
		w.inside(white, []pt{{x - 3, 21.2}, {x + 3, 21.2}, {x, 26.4}})
	}
	for i := 0; i < 6; i++ {
		x := 32 + float64(i)*7.15
		w.inside(white, []pt{{x - 2.8, 31.4}, {x + 2.8, 31.4}, {x, 27}})
	}
}

func (a artist) headBird() {
	for _, f := range [][]pt{{{46, 12}, {38, 7}, {36, 2.5}}, {{50, 11}, {50, 5}, {51, 2.5}}, {{54, 12}, {62, 7}, {65, 3.5}}} {
		a.curve(line*1.5, f...)
	}
	a.form(round(50, 22, 23, 15), neckOfHead)
	a.goggle(39, 18, 7.6, 1.6, 0)
	a.goggle(61, 18, 7.6, -1.6, 0)
	a.form(smooth(pt{40, 23}, pt{50, 19.5}, pt{60, 23}, pt{56, 30}, pt{50, 37}, pt{44, 30}))
	a.curve(line*0.8, pt{42, 26}, pt{50, 28}, pt{58, 26})
}

func (a artist) headTongue() {
	a.form(smooth(pt{58, 2.5}, pt{59, 10}, pt{74, 20}, pt{76, 34}, pt{50, 38}, pt{24, 34}, pt{27, 18}, pt{44, 9}), neckOfHead)
	a.goggle(39, 17, 7.4, -1.2, -1.4)
	a.goggle(59, 19, 5.4, 1.2, 1)
	a.inside(black, spline(true, []pt{{33, 27}, {50, 28}, {67, 27}, {60, 34}, {40, 34}}))
	a.form(soft(46, 28.5, 59, 40, 5.5))
	a.along(white, line, []pt{{47.5, 29}, {57.5, 29}})
	a.curve(line*0.5, pt{52.5, 30}, pt{52.5, 35})
}

func (a artist) headNose() {
	a.form(round(20, 21, 10, 11), round(80, 21, 10, 11))
	a.form(round(50, 21, 26, 17.5), neckOfHead)
	both(func(m func(float64) float64, _ float64) {
		a.oval(black, m(20), 21, 4.4, 5.6, 0)
		a.goggle(m(42), 12.5, 5.6, 0, 1.6)
		// A moustache.
		a.inside(black, spline(true, []pt{{m(50), 30}, {m(39), 28}, {m(26), 33}, {m(22), 28}, {m(28), 37}, {m(42), 36}}))
	})
	a.form(round(50, 23.5, 9.5, 7.5))
	a.oval(black, 46.4, 25.5, 1.7, 2.1, 0)
	a.oval(black, 53.6, 25.5, 1.7, 2.1, 0)
}

func (a artist) headDino() {
	for _, s := range []pt{{30, 11}, {42, 6}, {55, 5.5}, {67, 10}} {
		dx, dy := (s.x-50)*0.35, -8.0
		a.inside(black, []pt{{s.x - 6, s.y + 4}, {s.x + 6, s.y + 4}, {s.x + dx, max(s.y+dy, 1.5)}})
	}
	a.form(smooth(pt{24, 18}, pt{38, 8.5}, pt{60, 8}, pt{76, 17}, pt{88, 24}, pt{84, 31}, pt{60, 37}, pt{34, 37}, pt{23, 28}), neckOfHead)
	a.goggle(44, 17.5, 7.4, 1.8, 0)
	a.oval(black, 78, 21, 1.8, 1.5, 0)
	a.curve(line*0.9, pt{48, 31.5}, pt{66, 30.5}, pt{84, 26.5})
	for i, x := range []float64{56, 64.5, 73} {
		a.tooth(x, 31-float64(i)*0.9, 5, 4.6)
	}
}

// --- bodies --------------------------------------------------------------------

func (a artist) bodyBelly() {
	arm := limb(8.5, pt{30, 55}, pt{17, 54}, pt{10, 45})
	a.form(arm, mirror(arm), round(50, 56, 27, 15), neckOfBody, waistOfBody)
	a.oval(black, 50, 60, 2.2, 2.2, 0)
	both(func(m func(float64) float64, _ float64) {
		for _, y := range []float64{53, 58, 63} {
			a.curve(line*0.7, pt{m(26.5), y}, pt{m(33), y + 0.6})
		}
	})
}

func (a artist) bodyJumper() {
	arm := limb(10, pt{31, 50}, pt{19, 57}, pt{14, 65})
	a.form(arm, mirror(arm), soft(27, 43, 73, 90, 9), neckOfBody)
	a.along(black, 4.4, []pt{{29, 52}, {71, 52}})
	a.along(black, 4.4, []pt{{29, 61}, {71, 61}})
	// The outline tapers to the waist below the last stripe.
	a.joinWaist(27, 73)
	both(func(m func(float64) float64, _ float64) { a.oval(black, m(13.5), 65.5, 4.6, 3.8, 0) })
}

// joinWaist narrows a body with straight sides at x0 and x1 to the waist.
func (a artist) joinWaist(x0, x1 float64) {
	a.each(0, 64.5, 100, 100, white, func(x, y float64) bool { return x > x0-line && x < x1+line })
	a.along(black, line, spline(false, []pt{{x0, 63}, {x0 + 1, 66.5}, {waistLeft, 69}, {waistLeft, 74}}))
	a.along(black, line, spline(false, []pt{{x1, 63}, {x1 - 1, 66.5}, {waistRight, 69}, {waistRight, 74}}))
}

func (a artist) bodySpots() {
	arm := limb(7.5, pt{32, 52}, pt{20, 60}, pt{10, 56}, pt{9, 46})
	a.form(arm, mirror(arm), smooth(pt{36, 42}, pt{64, 42}, pt{72, 54}, pt{69, 68}, pt{31, 68}, pt{28, 54}), neckOfBody, waistOfBody)
	for _, s := range [][3]float64{{40, 47, 3.4}, {57, 50, 4.6}, {42, 59, 4.8}, {60, 62.5, 3.2}, {50, 66, 2.2}, {66, 56, 2}} {
		a.oval(black, s[0], s[1], s[2], s[2]*0.94, 0)
	}
	both(func(m func(float64) float64, _ float64) {
		for _, s := range []pt{{16, 59}, {10.6, 54}} {
			a.oval(black, m(s.x), s.y, 1.3, 1.3, 0)
		}
	})
}

func (a artist) bodyRobot() {
	arm := box(16, 50, 32, 57)
	claw := smooth(pt{17, 49}, pt{9, 46}, pt{4, 53}, pt{9, 61}, pt{17, 58}, pt{11, 56}, pt{11, 51})
	a.form(arm, mirror(arm))
	a.inside(black, claw)
	a.inside(black, mirror(claw))
	a.form(soft(28, 44, 72, 66.5, 3), neckOfBody, waistOfBody)
	a.form(round(41, 54, 6.5, 6.5))
	a.along(black, line*0.7, []pt{{41, 54}, {44, 50.8}})
	a.inside(black, box(53, 48.5, 66, 51.5))
	for _, x := range []float64{54.5, 59.5, 64.5} {
		a.oval(black, x, 58, 1.9, 1.9, 0)
	}
	a.curve(line*0.6, pt{36, 42}, pt{64, 42})
}

func (a artist) bodyFuzzy() {
	shape := func(m func(float64) float64) []pt {
		return []pt{{m(50), 36}, {m(36), 36}, {m(34), 42}, {m(24), 43}, {m(27), 48}, {m(8), 50}, {m(14), 53}, {m(6), 57}, {m(15), 58}, {m(11), 63}, {m(25), 59},
			{m(22), 65}, {m(31), 65}, {m(waistLeft - line/2), 69}, {m(waistLeft - line/2), 80}, {m(50), 80}}
	}
	both(func(m func(float64) float64, _ float64) { a.inside(black, shape(m)) })
	for _, t := range []pt{{42, 48}, {54, 47}, {48, 54}, {60, 55}, {38, 57}, {52, 61}, {43, 65}, {62, 64}} {
		a.along(white, line*0.6, []pt{{t.x - 2.6, t.y - 1.6}, {t.x, t.y + 1.6}, {t.x + 2.6, t.y - 1.6}})
	}
}

func (a artist) bodyWings() {
	both(func(m func(float64) float64, _ float64) {
		wing := append(spline(false, []pt{{m(36), 50}, {m(22), 41.5}, {m(3), 43}}), spline(false, []pt{{m(3), 43}, {m(7), 51}, {m(6), 60}})...)
		wing = append(wing, spline(false, []pt{{m(6), 60}, {m(12), 55.5}, {m(18), 62}})...)
		wing = append(wing, spline(false, []pt{{m(18), 62}, {m(24), 58}, {m(34), 63}})...)
		a.inside(black, wing)
		a.along(white, line*0.45, spline(false, []pt{{m(33), 52}, {m(20), 48}, {m(8), 46.5}}))
		a.along(white, line*0.45, spline(false, []pt{{m(31), 54}, {m(22), 53}, {m(17), 57}}))
	})
	a.form(smooth(pt{37, 42}, pt{63, 42}, pt{68, 54}, pt{67, 68}, pt{33, 68}, pt{32, 54}), neckOfBody, waistOfBody)
	for _, y := range []float64{51, 57, 63} {
		a.curve(line*0.7, pt{41, y}, pt{50, y + 2.2}, pt{59, y})
	}
}

func (a artist) bodyHero() {
	// Hands on hips, a star on the chest and a cape behind.
	both(func(m func(float64) float64, _ float64) {
		a.inside(black, []pt{{m(38), 42}, {m(24), 47}, {m(15), 71}, {m(36), 71}})
		a.inside(white, []pt{{m(30), 56}, {m(26), 64}, {m(33), 64}})
	})
	arm := limb(8, pt{33, 48}, pt{20, 55}, pt{31, 63})
	a.form(arm, mirror(arm), smooth(pt{36, 42}, pt{64, 42}, pt{71, 50}, pt{66, 68}, pt{34, 68}, pt{29, 50}), neckOfBody, waistOfBody)
	var star []pt
	for k := 0; k < 10; k++ {
		r := 10.5
		if k%2 == 1 {
			r = 4.6
		}
		sin, cos := math.Sincos((float64(k)/5 - 0.5) * math.Pi)
		star = append(star, pt{50 + r*cos, 55.5 + r*sin})
	}
	a.inside(black, star)
}

func (a artist) bodyFourArms() {
	up := limb(7, pt{34, 50}, pt{20, 50}, pt{12, 44})
	down := limb(7, pt{34, 60}, pt{21, 60}, pt{13, 65.5})
	a.form(up, down, mirror(up), mirror(down), smooth(pt{37, 42}, pt{63, 42}, pt{69, 55}, pt{67, 68}, pt{33, 68}, pt{31, 55}), neckOfBody, waistOfBody)
	for _, y := range []float64{48, 55, 62} {
		a.oval(black, 50, y, 2, 2, 0)
	}
	a.curve(line*0.6, pt{43, 43}, pt{43, 67})
	a.curve(line*0.6, pt{57, 43}, pt{57, 67})
}

func (a artist) bodyScales() {
	arm := limb(8, pt{32, 50}, pt{22, 54}, pt{19, 61})
	a.form(arm, mirror(arm), smooth(pt{36, 42}, pt{64, 42}, pt{73, 55}, pt{68, 68}, pt{32, 68}, pt{27, 55}), neckOfBody, waistOfBody)
	for row, y := range []float64{45, 51, 57, 63} {
		for i := -2; i <= 2; i++ {
			x := 50 + float64(i)*8.4
			if row%2 == 1 {
				x += 4.2
			}
			if math.Abs(x-50) > 16.5 {
				continue
			}
			a.along(black, line*0.65, spline(false, []pt{{x - 4.2, y}, {x, y + 4}, {x + 4.2, y}}))
		}
	}
	both(func(m func(float64) float64, _ float64) {
		for _, dx := range []float64{-3.4, 0, 3.4} {
			a.curve(line*0.7, pt{m(18.6 + dx), 63}, pt{m(18 + dx*1.3), 67})
		}
	})
}

func (a artist) bodyBow() {
	// Long arms like noodles, and a bow tie.
	left0 := limb(5.6, pt{34, 52}, pt{24, 46}, pt{17, 53}, pt{11, 62}, pt{5, 55})
	a.form(left0, mirror(left0), smooth(pt{37, 42}, pt{63, 42}, pt{68, 56}, pt{66, 68}, pt{34, 68}, pt{32, 56}), neckOfBody, waistOfBody)
	both(func(m func(float64) float64, _ float64) {
		a.inside(black, []pt{{m(50), 47}, {m(38), 41.6}, {m(38), 52.4}})
	})
	a.oval(black, 50, 47, 3.2, 3.2, 0)
	for _, y := range []float64{56, 63} {
		a.oval(black, 50, y, 1.9, 1.9, 0)
	}
}

// --- legs ----------------------------------------------------------------------

func (a artist) legsFeet() {
	leg := box(35, 70, 46, 92)
	foot := smooth(pt{47, 97}, pt{47, 89}, pt{36, 87}, pt{22, 90}, pt{20, 97})
	a.form(waistOfLegs, leg, mirror(leg), foot, mirror(foot))
	both(func(m func(float64) float64, _ float64) {
		for _, x := range []float64{26, 32} {
			a.curve(line*0.7, pt{m(x), 92.5}, pt{m(x), 96})
		}
	})
}

func (a artist) legsBird() {
	a.form(smooth(pt{36, 73}, pt{64, 73}, pt{71, 78}, pt{61, 85}, pt{39, 85}, pt{29, 78}), box(waistLeft, 50, waistRight, 77))
	both(func(m func(float64) float64, _ float64) {
		a.curve(line, pt{m(41), 82}, pt{m(41), 95})
		for _, x := range []float64{30, 39, 47} {
			a.curve(line, pt{m(41), 91}, pt{m(x), 97})
		}
		a.curve(line*0.7, pt{m(39), 74}, pt{m(43), 77}, pt{m(47), 74})
	})
}

func (a artist) legsTentacles() {
	l1 := limb(8, pt{38, 74}, pt{30, 84}, pt{20, 90}, pt{11, 85})
	l2 := limb(8, pt{44, 74}, pt{43, 86}, pt{36, 95}, pt{27, 95})
	a.form(l1, mirror(l1), l2, mirror(l2), limb(8, pt{50, 74}, pt{50, 86}, pt{54, 94}), waistOfLegs)
	both(func(m func(float64) float64, _ float64) {
		for _, s := range []pt{{31, 83.5}, {25, 88}, {18, 89.4}, {43, 85}, {39, 91.5}} {
			a.oval(black, m(s.x), s.y, 1.3, 1.3, 0)
		}
	})
	a.oval(black, 50, 82, 1.3, 1.3, 0)
}

func (a artist) legsWheels() {
	a.form(soft(20, 74, 80, 85, 4), waistOfLegs)
	a.along(white, line*1.6, []pt{{waistLeft + 3, 74}, {waistRight - 3, 74}})
	both(func(m func(float64) float64, _ float64) {
		a.oval(black, m(31), 87.5, 11, 11, 0)
		a.oval(white, m(31), 87.5, 5.6, 5.6, 0)
		a.oval(black, m(31), 87.5, 2.2, 2.2, 0)
		a.curve(line*0.7, pt{m(3), 84}, pt{m(13), 84})
		a.curve(line*0.7, pt{m(6), 91}, pt{m(15), 91})
	})
	a.oval(black, 50, 79.5, 2, 2, 0)
}

func (a artist) legsBoots() {
	leg := box(35, 70, 46, 90)
	a.form(waistOfLegs, leg, mirror(leg))
	both(func(m func(float64) float64, _ float64) {
		a.inside(black, spline(true, []pt{{m(33), 82}, {m(48), 82}, {m(48), 97}, {m(18), 97.5}, {m(17), 91}, {m(31), 89}}))
		a.along(white, line*0.6, []pt{{m(35), 86}, {m(46), 86}})
		a.along(white, line*0.45, []pt{{m(20), 94.6}, {m(46), 94.6}})
	})
	a.curve(line*0.7, pt{36, 74}, pt{64, 74})
}

func (a artist) legsFour() {
	// A pony's hindquarters, with a tail.
	a.curve(line*2, pt{84, 77}, pt{93, 80}, pt{94, 90})
	legs := [][]pt{box(20, 80, 28, 96), box(33, 80, 41, 96), box(63, 80, 71, 96), box(76, 80, 84, 96)}
	a.form(append(legs, soft(18, 74, 86, 87, 7), waistOfLegs)...)
	for _, x := range []float64{24, 37, 67, 80} {
		a.inside(black, box(x-5.6, 92.5, x+5.6, 97.6))
	}
	for _, s := range [][3]float64{{52, 81, 3}, {74, 79.5, 2.4}, {30, 80, 2.2}} {
		a.oval(black, s[0], s[1], s[2], s[2]*0.8, 0)
	}
}

func (a artist) legsSpring() {
	a.form(waistOfLegs)
	pts := []pt{{50, 78}}
	for i := 0; i < 4; i++ {
		x := 37.0
		if i%2 == 1 {
			x = 63
		}
		pts = append(pts, pt{x, 80.5 + float64(i)*3.6})
	}
	a.along(black, line*1.1, append(pts, pt{50, 94}))
	a.form(soft(30, 92, 70, 97.5, 2.6))
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.7, pt{m(24), 82}, pt{m(20), 87}, pt{m(24), 92})
		a.curve(line*0.7, pt{m(16), 80}, pt{m(11), 87}, pt{m(16), 94})
	})
}

func (a artist) legsFish() {
	fin := smooth(pt{52, 88}, pt{42, 90}, pt{26, 85}, pt{20, 92}, pt{30, 97.5}, pt{46, 96})
	a.form(smooth(pt{36, 73}, pt{64, 73}, pt{67, 78}, pt{58, 89}, pt{50, 93}, pt{42, 89}, pt{33, 78}), box(waistLeft, 50, waistRight, 77), fin, mirror(fin))
	for row, y := range []float64{71, 76, 81} {
		n := 2 - row/2
		for i := -n; i <= n; i++ {
			x := 50 + float64(i)*8
			if row%2 == 1 {
				x += 4
			}
			if math.Abs(x-50) > 14-float64(row)*3 {
				continue
			}
			a.along(black, line*0.65, spline(false, []pt{{x - 4, y}, {x, y + 3.8}, {x + 4, y}}))
		}
	}
	both(func(m func(float64) float64, _ float64) { a.curve(line*0.6, pt{m(41), 92.5}, pt{m(28), 91.5}) })
}

func (a artist) legsSnail() {
	a.form(smooth(pt{36, 74}, pt{64, 74}, pt{73, 84}, pt{90, 92}, pt{94, 97.5}, pt{50, 97.5}, pt{12, 97.5}, pt{10, 91}, pt{27, 84}), waistOfLegs)
	for i := 0; i < 8; i++ {
		x := 18 + float64(i)*9.2
		a.curve(line*0.7, pt{x, 92}, pt{x + 1, 95.5})
	}
	a.curve(line*0.7, pt{38, 77}, pt{50, 80}, pt{62, 77})
	a.curve(line*0.7, pt{35, 83}, pt{50, 86.5}, pt{65, 83})
}

func (a artist) legsFlippers() {
	leg := box(36, 70, 45, 90)
	flipper := []pt{{45, 86}, {36, 86}, {10, 93}, {8, 97.5}, {16, 97.5}, {24, 97.5}, {46, 97.5}}
	a.form(waistOfLegs, leg, mirror(leg), flipper, mirror(flipper))
	both(func(m func(float64) float64, _ float64) {
		a.curve(line*0.7, pt{m(38), 90}, pt{m(20), 95})
		a.curve(line*0.7, pt{m(41), 92}, pt{m(31), 95.6})
		for _, y := range []float64{78.5, 82.5} {
			a.along(black, line*0.8, []pt{{m(36), y}, {m(45), y}})
		}
	})
}

// MonsterIcon is a whole monster in a square of the side given.
func MonsterIcon(m Monster, side int) *image.Gray {
	c := newCanvas(side, side)
	for p, i := range m {
		img := monsterCut(p, i, side)
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := 0; x < side; x++ {
				if img.GrayAt(x, y).Y < 0x80 {
					c.img.Pix[c.img.PixOffset(x, y)] = 0
				}
			}
		}
	}
	return c.img
}

// around says of every pixel whether it is outside of what is drawn:
// white that can be reached from the edges.
func around(img *image.Gray, ends func(x int, top bool) bool) []bool {
	b := img.Bounds()
	outside := make([]bool, b.Dx()*b.Dy())
	var todo []image.Point
	reach := func(x, y int) {
		if (image.Point{X: x, Y: y}).In(b) && img.GrayAt(x, y).Y >= 0x80 && !outside[(y-b.Min.Y)*b.Dx()+x] {
			outside[(y-b.Min.Y)*b.Dx()+x] = true
			todo = append(todo, image.Pt(x, y))
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		reach(0, y)
		reach(b.Max.X-1, y)
	}
	for x := 0; x < b.Dx(); x++ {
		if ends(x, true) {
			reach(x, b.Min.Y)
		}
		if ends(x, false) {
			reach(x, b.Max.Y-1)
		}
	}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		reach(p.X+1, p.Y)
		reach(p.X-1, p.Y)
		reach(p.X, p.Y+1)
		reach(p.X, p.Y-1)
	}
	return outside
}
