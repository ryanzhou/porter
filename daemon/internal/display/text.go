package display

import (
	"image"
	"image/draw"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Typefaces. The Go fonts are drawn for screens, with open shapes that
// tell 1, l and I and 0 and O apart, and are part of the Go project's own
// modules: there is no font file to ship. Medium for everything but the
// big words, which are bold: the regular weight loses too much when it
// is cut to black and white.
type typeface int

const (
	medium typeface = iota
	bold
)

// Sizes in pixels per em, for about 150 dots per inch: the state word
// big enough to read across a room, the body like a book's, the small
// print like a footnote. Nothing is smaller than small.
const (
	sizeHuge  = 44
	sizeBig   = 36
	sizeLarge = 30
	sizeBody  = 19
	sizeSmall = 15
)

var (
	fontsOnce sync.Once
	fonts     map[typeface]*sfnt.Font
	facesMu   sync.Mutex
	faces     = map[faceKey]font.Face{}
)

type faceKey struct {
	t    typeface
	size float64
}

func loadFonts() {
	fonts = map[typeface]*sfnt.Font{}
	for t, ttf := range map[typeface][]byte{medium: gomedium.TTF, bold: gobold.TTF} {
		f, err := opentype.Parse(ttf)
		if err != nil {
			panic(err) // compiled in; cannot fail
		}
		fonts[t] = f
	}
}

// face returns a typeface at a size. The opentype package does not run a
// font's hinting instructions: its "full" hinting only rounds advances
// and metrics, which at these sizes opens gaps inside words. Here every
// baseline is on a whole pixel, and every glyph starts on one because
// text puts it there (see layout); the spacing in between is the font's.
// Faces are shared and font.Face is not safe for concurrent use, so a
// picture is drawn under drawMu.
func face(t typeface, size float64) font.Face {
	fontsOnce.Do(loadFonts)
	facesMu.Lock()
	defer facesMu.Unlock()
	k := faceKey{t, size}
	if f, ok := faces[k]; ok {
		return f
	}
	f, err := opentype.NewFace(fonts[t], &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingVertical})
	if err != nil {
		panic(err)
	}
	faces[k] = f
	return f
}

// layout places the glyphs of s: each starts on the whole pixel nearest
// to where the font puts it, so that a letter comes out the same wherever
// it stands, and the weight of a word does not depend on how its letters
// fall between pixels. It returns their origins and where the ink or the
// advance ends, whichever is further.
func layout(f font.Face, s string) (xs []int, end int) {
	var pos fixed.Int26_6
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			pos += f.Kern(prev, r)
		}
		x := pos.Round()
		xs = append(xs, x)
		b, adv, _ := f.GlyphBounds(r)
		end = max(end, x+adv.Ceil(), x+b.Max.X.Ceil())
		pos += adv
		prev = r
	}
	return xs, end
}

// width is how far a string reaches from its origin.
func width(f font.Face, s string) int {
	_, end := layout(f, s)
	return end
}

const ellipsis = "…"

// fit shortens s to the width given, ending it with an ellipsis where it
// had to be cut.
func fit(f font.Face, s string, w int) string {
	if width(f, s) <= w {
		return s
	}
	r := []rune(s)
	for n := len(r) - 1; n > 0; n-- {
		t := strings.TrimRight(string(r[:n]), " ") + ellipsis
		if width(f, t) <= w {
			return t
		}
	}
	if width(f, ellipsis) <= w {
		return ellipsis
	}
	return ""
}

// wrap breaks s into lines of the width given at spaces, at most n of
// them; the last line ends with an ellipsis if there was more.
func wrap(f font.Face, s string, w, n int) []string {
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for i, word := range words {
		next := word
		if cur != "" {
			next = cur + " " + word
		}
		if width(f, next) <= w || cur == "" {
			cur = next
			continue
		}
		if len(lines) == n-1 {
			lines = append(lines, fit(f, cur+" "+strings.Join(words[i:], " "), w))
			return lines
		}
		lines = append(lines, cur)
		cur = word
	}
	if cur != "" {
		lines = append(lines, fit(f, cur, w))
	}
	return lines
}

// breakAnywhere breaks s into lines of the width given wherever a line
// is full, for a password, which is shown whole or not at all: nil if it
// needs more than n lines.
func breakAnywhere(f font.Face, s string, w, n int) []string {
	var lines []string
	r := []rune(s)
	for len(r) > 0 {
		if len(lines) == n {
			return nil
		}
		k := len(r)
		for k > 0 && width(f, string(r[:k])) > w {
			k--
		}
		if k == 0 {
			return nil
		}
		lines = append(lines, string(r[:k]))
		r = r[k:]
	}
	return lines
}

// metrics returns how far a face reaches above and below its baseline.
func metrics(f font.Face) (ascent, descent int) {
	m := f.Metrics()
	return m.Ascent.Ceil(), m.Descent.Ceil()
}

// placed is a string as it was put on the picture, for the tests to
// check: what was asked for, what was drawn, and the box it had.
type placed struct {
	want, drew string
	box        image.Rectangle
	width      int
	face       font.Face
}

// Alignment of a string in its box.
type align int

const (
	left align = iota
	right
	center
)

// text draws s with its baseline at y inside the columns x0 to x1,
// shortened to fit, and returns the columns it took.
func (c *canvas) text(s string, f font.Face, x0, x1, y int, a align, ink bool) (int, int) {
	drew := fit(f, s, x1-x0)
	xs, w := layout(f, drew)
	asc, desc := metrics(f)
	box := image.Rect(x0, y-asc, x1, y+desc)
	c.texts = append(c.texts, placed{want: s, drew: drew, box: box, width: w, face: f})
	x := x0
	switch a {
	case right:
		x = x1 - w
	case center:
		x = x0 + (x1-x0-w)/2
	}
	if drew == "" {
		return x, x
	}
	mask := image.NewAlpha(box.Intersect(c.img.Bounds()))
	i := 0
	for _, r := range drew {
		dr, gm, gp, _, ok := f.Glyph(fixed.P(x+xs[i], y), r)
		i++
		if ok {
			draw.DrawMask(mask, dr, image.Opaque, image.Point{}, gm, gp, draw.Over)
		}
	}
	c.stamp(mask, ink)
	return x, x + w
}
