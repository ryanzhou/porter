package display

import (
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"rsc.io/qr"
)

// The picture: 480 × 280 in landscape, 16 pixels of margin.
const (
	W      = 480
	H      = 280
	margin = 16
)

// drawMu is held while a picture is drawn: the faces are shared.
var drawMu sync.Mutex

// Render draws the picture for a model, stamped with the time given
// (shown in the model's zone, if it has one).
func Render(m *Model, now time.Time) *image.Gray {
	return render(m, now).img
}

func render(m *Model, now time.Time) *canvas {
	if m.Screen == Play && m.Picture != nil {
		return &canvas{img: m.Picture}
	}
	drawMu.Lock()
	defer drawMu.Unlock()
	c := newCanvas(W, H)
	clock := ""
	if m.Zone != nil && !now.IsZero() {
		clock = now.In(m.Zone).Format("15:04")
	}
	switch m.Screen {
	case Main:
		c.main(m, clock)
	case Farewell:
		c.farewell(m)
	default:
		c.message(m, clock)
	}
	return c
}

// The main screen's columns: rows on the left, how to join your Wi-Fi on
// the right.
const (
	iconX    = margin
	iconSize = 20
	textX    = margin + iconSize + 12
	leftEnd  = 290
	rightX   = 300
	rightEnd = W - margin
	// headerEnd is where the band at the top ends.
	headerEnd = 64
	// footerTop is where the small print at the bottom begins.
	footerTop = 250
)

// header draws the band at the top: the big word on the left, and the
// router's name and the time on the right, both centred on the band. In
// trouble it is white on black, to be seen across a room.
func (c *canvas) header(title, name, clock string, trouble bool) {
	ink := black
	if trouble {
		c.fill(image.Rect(0, 0, W, headerEnd), black)
		ink = white
	} else {
		c.fill(image.Rect(margin, headerEnd-2, W-margin, headerEnd), black)
	}
	small := face(medium, sizeSmall)
	const meta = 37 // the small print's middle on the band's
	end := W - margin
	if clock != "" {
		x, _ := c.text(clock, small, end-60, end, meta, right, ink)
		end = x - 12
	}
	if name != "" {
		// The name gets what the state word leaves, and may be cut.
		x, _ := c.text(name, small, max(end-150, margin), end, meta, right, ink)
		end = x
	}
	c.text(title, face(bold, sizeBig), margin, end-16, 44, left, ink)
}

// footer draws the small print at the bottom: as many of the messages
// as fit whole, the first shortened only if it alone does not.
func (c *canvas) footer(messages []string) {
	f := face(medium, sizeSmall)
	line := messages[0]
	for _, m := range messages[1:] {
		if next := line + "   ·   " + m; width(f, next) <= W-2*margin {
			line = next
		}
	}
	c.fill(image.Rect(margin, footerTop, W-margin, footerTop+1), black)
	c.text(line, f, margin, W-margin, 271, left, black)
}

// FooterFits reports whether a message fits the footer whole.
func FooterFits(s string) bool {
	drawMu.Lock()
	defer drawMu.Unlock()
	return width(face(medium, sizeSmall), s) <= W-2*margin
}

// row is one row of the left column: an icon, a title in body size and a
// detail in small print under it, which takes a second line where a
// sentence needs one.
type row struct {
	icon   func(x, y int)
	title  string
	detail func(x, y, end int)
	lines  int
}

// rowHeight is from the top of a row's title to the foot of its detail,
// and lineSmall the step to a second line of small print.
const (
	rowHeight = 39
	lineSmall = 18
)

func (c *canvas) main(m *Model, clock string) {
	c.header(m.State, m.Name, clock, m.Trouble)
	bottom := H
	if len(m.Footer) > 0 {
		c.footer(m.Footer)
		bottom = footerTop
	}
	end := leftEnd
	if m.Join == nil {
		end = rightX - 12
	}
	small := face(medium, sizeSmall)
	// sentence is a detail in words, on up to two lines.
	sentence := func(icon func(x, y int), title, s string) row {
		lines := wrap(small, s, end-textX, 2)
		return row{icon: icon, title: title, lines: max(len(lines), 1), detail: func(x, y, end int) {
			for _, l := range lines {
				c.text(l, small, x, end, y, left, black)
				y += lineSmall
			}
		}}
	}

	src := m.Source
	var first row
	icon := func(x, y int) {
		switch src.Kind {
		case WifiSource:
			c.wifiIcon(x, y, iconSize, black)
		case CableSource:
			c.cableIcon(x, y, iconSize, black)
		case PhoneSource:
			c.smallPhoneIcon(x+4, y-1, iconSize-8, iconSize+2, black)
		default:
			c.noSourceIcon(x, y, iconSize, black)
		}
	}
	if src.Kind == WifiSource && src.Bars >= 0 {
		first = row{icon: icon, title: src.Title, lines: 1, detail: func(x, y, end int) {
			if src.Detail != "" {
				_, x = c.text(src.Detail, small, x, end-30, y, left, black)
				x += 8
			}
			c.bars(x, y, src.Bars, black)
		}}
	} else {
		first = sentence(icon, src.Title, src.Detail)
	}
	rows := []row{first}
	if n := m.Notice; n != nil {
		rows = append(rows, sentence(func(x, y int) { c.noticeIcon(x, y, iconSize, black) }, n.Title, n.Detail))
	}
	if v := m.VPN; v != nil {
		rows = append(rows, row{
			icon:  func(x, y int) { c.lockIcon(x, y, iconSize, black) },
			title: v.Name,
			lines: 1,
			detail: func(x, y, end int) {
				more := ""
				if v.More > 0 {
					more = fmt.Sprintf(", and %d more", v.More)
				}
				if !v.Trouble {
					c.text(v.State+more, small, x, end, y, left, black)
					return
				}
				// White on black, like the header in trouble.
				w := width(small, v.State)
				asc, _ := metrics(small)
				c.fill(image.Rect(x-4, y-asc+1, x+w+4, y+5), black)
				c.text(v.State, small, x, x+w, y, left, white)
				if more != "" {
					c.text(more, small, x+w+4, end, y, left, black)
				}
			},
		})
	}
	if m.Join != nil {
		rows = append(rows, row{
			icon:   func(x, y int) { c.devicesIcon(x, y, iconSize, black) },
			title:  devices(m.Devices),
			lines:  1,
			detail: func(x, y, end int) { c.traffic(m.Down, m.Up, x, y, end) },
		})
	}
	// The rows share the height there is: what is left over goes
	// evenly around each.
	used := 0
	for _, r := range rows {
		used += rowHeight + (r.lines-1)*lineSmall
	}
	spare := max(bottom-headerEnd-used, 0) / len(rows)
	body := face(medium, sizeBody)
	y := headerEnd
	for _, r := range rows {
		base := y + spare/2 + 15
		r.icon(iconX, base-iconSize+3)
		c.text(r.title, body, textX, end, base, left, black)
		r.detail(textX, base+20, end)
		y += spare + rowHeight + (r.lines-1)*lineSmall
	}

	if m.Join != nil {
		c.joinColumn(m.Join, bottom)
	} else {
		c.countsColumn(m, bottom)
	}
}

func devices(n int) string {
	switch n {
	case 0:
		return "No devices"
	case 1:
		return "1 device"
	}
	return fmt.Sprintf("%d devices", n)
}

// traffic draws "↓ 12.4  ↑ 1.2 Mbit/s" in small print.
func (c *canvas) traffic(down, up float64, x, y, end int) {
	small := face(medium, sizeSmall)
	dn, du := splitRate(down)
	un, uu := splitRate(up)
	first := dn
	if du != uu {
		first = dn + " " + du
	}
	c.arrowIcon(x-1, y-11, 12, false, black)
	_, x = c.text(first, small, x+13, end, y, left, black)
	x += 12
	c.arrowIcon(x-1, y-11, 12, true, black)
	c.text(un+" "+uu, small, x+13, end, y, left, black)
}

// rate puts a speed in words: "850 kbit/s", "12.4 Mbit/s", "940 Mbit/s".
func rate(bps float64) string {
	n, unit := splitRate(bps)
	return n + " " + unit
}

func splitRate(bps float64) (string, string) {
	switch {
	case bps < 1e6:
		return fmt.Sprintf("%.0f", math.Round(bps/1e3)), "kbit/s"
	case bps < 100e6:
		return trimZero(fmt.Sprintf("%.1f", bps/1e6)), "Mbit/s"
	case bps < 1e9:
		return fmt.Sprintf("%.0f", bps/1e6), "Mbit/s"
	}
	return trimZero(fmt.Sprintf("%.2f", bps/1e9)), "Gbit/s"
}

func trimZero(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// joinColumn draws the code for joining your Wi-Fi, as large as whole
// pixels allow (its quiet zone may reach into the margin, which is light
// anyway), with the network's name and password centred under it. The
// password is never cut short: it takes two lines if it must, and is left
// out, with the name, if it needs more; the code still works.
func (c *canvas) joinColumn(j *Join, bottom int) {
	name, pass := face(bold, sizeSmall), face(medium, sizeSmall)
	const line = 19
	top := headerEnd + 2
	pw := breakAnywhere(pass, j.Password, rightEnd-rightX, 2)
	place := func(withText bool) (*qr.Code, int, int) {
		text := 0
		if withText {
			text = 6 + line*(1+len(pw))
		}
		code, scale := joinCode(j.Code, func(side int) bool {
			return side <= W-rightX+4 && side+text <= bottom-top-2
		})
		return code, scale, text
	}
	withText := pw != nil
	code, scale, text := place(withText)
	if withText && scale < 2 {
		withText = false
		code, scale, text = place(false)
	}
	if code == nil {
		return
	}
	full := (code.Size + 2*quiet) * scale
	mid := (rightX + rightEnd) / 2
	y := top + (bottom-top-full-text)/2
	c.code(code, mid-full/2, y, scale)
	if !withText {
		return
	}
	y += full + 13
	c.text(j.SSID, name, rightX, rightEnd, y, center, black)
	for _, l := range pw {
		y += line
		c.text(l, pass, rightX, rightEnd, y, center, black)
	}
}

// countsColumn is the right column without a join code: the devices
// online and the traffic, large.
func (c *canvas) countsColumn(m *Model, bottom int) {
	big, body, small := face(bold, sizeLarge), face(medium, sizeBody), face(medium, sizeSmall)
	x := rightX + 8
	pitch := min((bottom-headerEnd)/3, 52)
	y := headerEnd + (bottom-headerEnd-3*pitch)/2 + pitch - 12
	c.devicesIcon(x, y-22, 24, black)
	_, nx := c.text(fmt.Sprint(m.Devices), big, x+34, rightEnd, y, left, black)
	word := "devices"
	if m.Devices == 1 {
		word = "device"
	}
	c.text(word, body, nx+8, rightEnd, y, left, black)
	for i, v := range []float64{m.Down, m.Up} {
		y += pitch
		c.arrowIcon(x+2, y-21, 20, i == 1, black)
		n, unit := splitRate(v)
		_, nx := c.text(n, big, x+34, rightEnd, y, left, black)
		c.text(unit, small, nx+6, rightEnd, y, left, black)
	}
}

// message is setting up, pairing and updating: the header with a big
// word, sentences under it, small print at the foot, and a phone beside
// them where one is needed.
func (c *canvas) message(m *Model, clock string) {
	name := m.Name
	if m.Screen == Setup {
		// The big word is the name already.
		name = ""
	}
	c.header(m.Title, name, clock, false)
	end := W - margin
	if m.Phone {
		end = 370
		c.phoneIcon(398, headerEnd+30, 50, 104, black)
	}
	body, small := face(medium, sizeBody), face(medium, sizeSmall)
	y := headerEnd + 40
	for _, s := range m.Lines {
		for _, l := range wrap(body, s, end-margin, 3) {
			c.text(l, body, margin, end, y, left, black)
			y += 26
		}
		y += 10
	}
	c.note(m.Note, small, end, y)
}

// note draws small print at the foot of the picture, or under what is
// above it where that reaches further down.
func (c *canvas) note(s string, f font.Face, end, y int) {
	if s == "" {
		return
	}
	lines := wrap(f, s, end-margin, 2)
	y = max(y, H-margin-6-20*(len(lines)-1))
	for _, l := range lines {
		c.text(l, f, margin, end, y, left, black)
		y += 20
	}
}

// farewell is the last picture: the big word, the line under it, and the
// small print at the bottom, on an otherwise empty panel.
func (c *canvas) farewell(m *Model) {
	c.text(m.Title, face(bold, sizeHuge), margin, W-margin, 112, left, black)
	y := 152
	for _, s := range m.Lines {
		c.text(s, face(medium, sizeLarge-6), margin, W-margin, y, left, black)
		y += 32
	}
	c.note(m.Note, face(medium, sizeSmall), W-margin, y)
}
