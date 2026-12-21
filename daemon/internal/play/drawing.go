package play

import (
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// The drawing board: what a finger draws on the phone appears on the
// display. Several can draw on the same sheet.

//go:embed drawing.html
var drawingHTML string

var drawing = app{
	id: "drawing", name: "Drawing board",
	about: "Draw with a finger on a phone or tablet, and the picture appears on the display. Several can draw together.",
	icon:  display.PencilPicture,
	start: func(show screen) session { return &board{show: show, sheet: display.NewBoard()} },
}

type board struct {
	show    screen
	sheet   *display.Board
	sheets  int // a new sheet is another scene: it is worth the flash
	version int // counts up with every change
}

func (b *board) page() []byte { return page("Drawing board", drawingHTML) }

func (b *board) state() any { return map[string]int{"version": b.version, "sheet": b.sheets} }

// maxPoints is more than a finger makes in one stroke; the page sends a
// longer one in pieces.
const maxPoints = 600

func (b *board) move(body []byte) error {
	var m struct {
		Do     string       `json:"do"`
		Points [][2]float64 `json:"points"`
		Width  float64      `json:"width"`
		Rub    bool         `json:"rub"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	switch m.Do {
	case "stroke":
		if len(m.Points) == 0 || len(m.Points) > maxPoints || m.Width < 1 || m.Width > 60 {
			return errors.New("not a stroke")
		}
		for _, p := range m.Points {
			if p[0] < -60 || p[0] > display.W+60 || p[1] < -60 || p[1] > display.H+60 {
				return errors.New("beside the sheet")
			}
		}
		b.sheet.Stroke(m.Points, m.Width, m.Rub)
	case "new":
		b.sheet = display.NewBoard()
		b.sheets++
	default:
		return errors.New("not a move")
	}
	b.version++
	b.show(b.sheet.Picture(), "drawing "+string(rune('a'+b.sheets%26)))
	return nil
}

func (b *board) file(name string) []byte {
	if name != "sheet.png" {
		return nil
	}
	return display.EncodePNG(b.sheet.Picture())
}
