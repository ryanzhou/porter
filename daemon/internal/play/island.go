package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Treasure island": somewhere on the island are a key and a chest. A
// tap on a square digs there. Footprints lead the way, first to the key
// and then to the chest; now and then there is only a crab. Everybody
// digs on the same island, and every one of them is found in the end.

//go:embed island.html
var islandHTML string

var island = app{
	id: "island", name: "Treasure island",
	about: "Dig for the key, then for the treasure, and follow the footprints. Everyone searches the same island.",
	icon:  func(side int) *image.Gray { return display.AnimalPicture("treasure", side) },
	start: func(show screen) session {
		return &islandGame{show: show, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), phase: "start"}
	},
}

// What is on an island to begin with, one of each, and what is dug up
// that is of no use.
var (
	landmarks = []string{"palm tree", "cave", "shipwreck", "volcano"}
	junk      = []string{"crab", "shell", "boot", "fishbone"}
)

type islandGame struct {
	show  screen
	rng   *rand.Rand
	phase string // "start", "key", "chest", "found"
	round int
	scene int
	found int

	land   [display.MapCells]bool
	base   *display.Island
	marks  [display.MapCells]string
	dug    [display.MapCells]string
	key    int
	chest  int
	steps  int // squares dug since there were footprints; negative before the first
	junk   int
	last   islandFind
	mapPNG []byte // the island for the phones, once one has asked
}

// islandFind is what the last dig brought up.
type islandFind struct {
	Cell int    `json:"cell"`
	What string `json:"what"`
}

func (g *islandGame) page() []byte { return page("Treasure island", islandHTML) }

type islandState struct {
	Phase string                   `json:"phase"`
	Round int                      `json:"round"`
	Land  [display.MapCells]bool   `json:"land"`
	Marks [display.MapCells]string `json:"marks"`
	Dug   [display.MapCells]string `json:"dug"`
	Last  islandFind               `json:"last"`
	Key   bool                     `json:"key"`   // they have it
	Chest bool                     `json:"chest"` // they have seen it
	Found int                      `json:"found"`
}

func (g *islandGame) state() any {
	return islandState{Phase: g.phase, Round: g.round, Land: g.land, Marks: g.marks, Dug: g.dug, Last: g.last,
		Key: g.phase == "chest" || g.phase == "found", Chest: g.phase != "start" && g.dug[g.chest] != "", Found: g.found}
}

func (g *islandGame) move(body []byte) error {
	var m struct {
		Do    string `json:"do"`
		Cell  int    `json:"cell"`
		Round int    `json:"round"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	digging := g.phase == "key" || g.phase == "chest"
	switch m.Do {
	case "next":
		if m.Round != g.round || digging {
			return nil
		}
		g.sail()
	case "dig":
		if m.Cell < 0 || m.Cell >= display.MapCells {
			return errors.New("not on the map")
		}
		if m.Round != g.round || !digging || !g.land[m.Cell] || g.marks[m.Cell] != "" || g.dug[m.Cell] != "" {
			return nil
		}
		g.dig(m.Cell)
	default:
		return errors.New("not a move")
	}
	if g.phase == "found" {
		g.show(display.TreasurePicture(g.found), g.sceneName())
		return nil
	}
	things := g.marks
	for i, what := range g.dug {
		if what != "" {
			things[i] = what
		}
	}
	g.show(g.base.Picture(things), g.sceneName())
	return nil
}

// sail goes to a new island.
func (g *islandGame) sail() {
	const cols, rows = display.MapCols, display.MapRows
	for i := range g.land {
		g.land[i] = true
	}
	for _, c := range []int{0, cols - 1, (rows - 1) * cols, rows*cols - 1} {
		g.land[c] = false
	}
	// A few bays, which leave it in one piece.
	for n, i := 0, 0; n < 3 && i < 40; i++ {
		c := g.rng.IntN(display.MapCells)
		x, y := c%cols, c/cols
		if !g.land[c] || (x > 0 && x < cols-1 && y > 0 && y < rows-1) {
			continue
		}
		if g.land[c] = false; onePiece(g.land) {
			n++
		} else {
			g.land[c] = true
		}
	}
	g.base, g.mapPNG = display.NewIsland(g.land), nil
	g.marks, g.dug = [display.MapCells]string{}, [display.MapCells]string{}
	var free []int
	for _, c := range g.rng.Perm(display.MapCells) {
		if g.land[c] {
			free = append(free, c)
		}
	}
	for _, name := range landmarks {
		g.marks[free[0]], free = name, free[1:]
	}
	// The chest is some way from the key.
	g.key = free[0]
	g.chest = free[1]
	for _, c := range free[1:] {
		if apart(c, g.key) > apart(g.chest, g.key) && apart(g.chest, g.key) < 4 {
			g.chest = c
		}
	}
	g.phase, g.steps, g.last = "key", -1, islandFind{}
	g.round++
	g.scene++
}

func apart(a, b int) int {
	const cols = display.MapCols
	dx, dy := a%cols-b%cols, a/cols-b/cols
	return max(dx, -dx, dy, -dy)
}

func onePiece(land [display.MapCells]bool) bool {
	const cols = display.MapCols
	seen, all, first := 0, 0, -1
	for i, l := range land {
		if l {
			all++
			first = i
		}
	}
	var been [display.MapCells]bool
	var walk func(int)
	walk = func(c int) {
		if c < 0 || c >= display.MapCells || !land[c] || been[c] {
			return
		}
		been[c] = true
		seen++
		walk(c - cols)
		walk(c + cols)
		if c%cols > 0 {
			walk(c - 1)
		}
		if c%cols < cols-1 {
			walk(c + 1)
		}
	}
	walk(first)
	return seen == all
}

func (g *islandGame) dig(cell int) {
	defer func() { g.last = islandFind{Cell: cell, What: g.dug[cell]} }()
	if g.steps < 0 {
		// Luck does not end the search with its first dig: nobody has seen
		// where it is, so it can as well be somewhere else.
		if cell == g.key {
			g.key = g.elsewhere(cell, g.chest)
		} else if cell == g.chest && g.phase == "chest" {
			g.chest = g.elsewhere(cell, cell)
		}
	}
	switch {
	case cell == g.key:
		g.dug[cell] = "key"
		g.phase, g.steps = "chest", -1
		g.scene++
		if g.dug[g.chest] != "" {
			g.win()
			return
		}
		// The footprints that led to the key would lead astray now: a wave
		// has been over them.
		for i, what := range g.dug {
			if strings.HasPrefix(what, "footprints") {
				g.dug[i] = "hole"
			}
		}
	case cell == g.chest:
		g.dug[cell] = "chest"
		if g.phase == "chest" {
			g.scene++
			g.win()
		}
	case g.steps < 0 || g.steps > 0 || g.rng.IntN(5) < 2:
		target := g.key
		if g.phase == "chest" {
			target = g.chest
		}
		g.dug[cell] = display.Footprints(heading(cell, target))
		g.steps = 0
	default:
		g.dug[cell] = junk[g.junk%len(junk)]
		g.junk++
		g.steps++
	}
}

// elsewhere is a square nobody has dug, as far from here as there is one;
// here if there is none.
func (g *islandGame) elsewhere(here, not int) int {
	best := here
	for _, c := range g.rng.Perm(display.MapCells) {
		if g.land[c] && g.marks[c] == "" && g.dug[c] == "" && c != not && apart(c, here) > apart(best, here) {
			best = c
		}
	}
	return best
}

func (g *islandGame) win() {
	g.phase = "found"
	g.found++
}

// heading is the nearest of eight directions from one square to another,
// clockwise from up.
func heading(from, to int) int {
	const cols = display.MapCols
	dx, dy := float64(to%cols-from%cols), float64(to/cols-from/cols)
	return (int(math.Round(math.Atan2(dx, -dy)/(math.Pi/4))) + 8) % 8
}

func (g *islandGame) sceneName() string { return "island " + strings.Repeat("i", g.scene%8) }

func (g *islandGame) file(name string) []byte {
	if strings.HasPrefix(name, "map") {
		if g.mapPNG == nil && g.base != nil {
			g.mapPNG = g.base.Sticker()
		}
		return g.mapPNG
	}
	return sticker(name)
}
