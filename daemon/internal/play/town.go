package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Build a town": pick something, tap a square, and there it stands. No
// aim and no end. Everybody builds the same town, and it can be hung up
// on the display when it is finished.

//go:embed town.html
var townHTML string

var town = app{
	id: "town", name: "Build a town",
	about: "Houses, roads, a castle, a dinosaur. Everyone builds the same town, and you can leave it up on the display.",
	icon:  func(side int) *image.Gray { return display.AnimalPicture("castle", side) },
	start: func(show screen) session { return &townGame{show: show, town: &keptTown} },
}

// keptTown outlives the app, until the router restarts: a town somebody
// small has worked on is still there after lunch.
var keptTown display.Town

var buildings = []string{"road", "car", "house", "tower", "castle", "windmill", "tree", "flower", "pond", "cow", "dinosaur", "rocket"}

type townGame struct {
	show    screen
	town    *display.Town
	framed  bool
	scene   int
	version int
}

func (g *townGame) page() []byte { return page("Build a town", townHTML) }

// hung keeps the picture up; see Host.watch.
func (g *townGame) hung() bool { return g.framed }

type townState struct {
	Version int          `json:"version"`
	Town    display.Town `json:"town"`
	// Roads is what the road in a square looks like; -1 for none.
	Roads  [display.MapCells]int `json:"roads"`
	Pieces []string              `json:"pieces"`
	Hung   bool                  `json:"hung"`
}

func (g *townGame) state() any {
	st := townState{Version: g.version, Town: *g.town, Pieces: buildings, Hung: g.framed}
	for i := range st.Roads {
		sides, ok := g.town.Roads(i)
		if !ok {
			sides = -1
		}
		st.Roads[i] = sides
	}
	return st
}

func (g *townGame) move(body []byte) error {
	var m struct {
		Do    string `json:"do"`
		Cell  int    `json:"cell"`
		Piece string `json:"piece"` // "" takes away what is there
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	switch m.Do {
	case "build":
		if m.Cell < 0 || m.Cell >= display.MapCells || (m.Piece != "" && !slices.Contains(buildings, m.Piece)) {
			return errors.New("not something to build")
		}
		if g.framed {
			// Taken down again, to go on.
			g.framed = false
			g.scene++
		}
		g.town[m.Cell] = m.Piece
	case "hang":
		if g.framed {
			return nil
		}
		g.framed = true
		g.scene++
	case "new":
		*g.town = display.Town{}
		g.framed = false
		g.scene++
	case "show":
		// The first tap: from the invitation to the town.
	default:
		return errors.New("not a move")
	}
	g.version++
	g.show(g.town.Picture(g.framed), "town "+strings.Repeat("i", g.scene%8))
	return nil
}

func (g *townGame) file(name string) []byte {
	if s, ok := strings.CutPrefix(name, "road-"); ok {
		sides, err := strconv.Atoi(strings.TrimSuffix(s, ".png"))
		if err != nil || sides < 0 || sides > 15 {
			return nil
		}
		return display.RoadSticker(sides, 160)
	}
	return sticker(name)
}
