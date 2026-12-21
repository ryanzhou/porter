package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Who's hiding?" is for a child too young to read. An animal is behind
// tiles on the display. The phone has four animals to choose from and a
// button that takes tiles away. A wrong guess takes tiles away as well:
// there is no losing, only finding out. Five animals found is a party.

//go:embed frame.html
var frameHTML []byte

//go:embed hiding.html
var hidingHTML string

var hiding = app{
	id: "hiding", name: "Who’s hiding?",
	about: "An animal hides on the display. Tap the picture of who it is. For small children; no reading needed.",
	icon:  func(side int) *image.Gray { return display.AnimalPicture("cat", side) },
	start: func(show screen) session { return newHiding(show, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))) },
}

const (
	perParty = 5
	choices  = 4
	tiles    = display.HidingGrid * display.HidingGrid
	// firstOpen tiles are off to begin with, and more with every peek
	// and every wrong guess.
	firstOpen = 2
	morePeek  = 2
)

type hidingGame struct {
	show screen
	rng  *rand.Rand
	// paint draws the picture; tests that play for long leave it out.
	paint func(display.Hiding) *image.Gray

	deck   []string // animals to come
	phase  string   // "start", "hide", "found", "party"
	round  int      // counts up with every animal, for the page to tell moves apart
	animal string
	choice []string
	wrong  []string
	order  []int // the tiles in the order they come off
	open   int
	found  []string
}

func newHiding(show screen, rng *rand.Rand) *hidingGame {
	return &hidingGame{show: show, rng: rng, paint: display.HidingPicture, phase: "start"}
}

func (g *hidingGame) page() []byte { return page("Who’s hiding?", hidingHTML) }

type hidingState struct {
	Phase   string   `json:"phase"`
	Round   int      `json:"round"`
	Choices []string `json:"choices"`
	Wrong   []string `json:"wrong"`
	// Animal is the answer, and only there once it is found.
	Animal string   `json:"animal"`
	Found  []string `json:"found"`
	Total  int      `json:"total"`
	Peek   bool     `json:"peek"` // there are tiles left to take away
}

func (g *hidingGame) state() any {
	st := hidingState{Phase: g.phase, Round: g.round, Choices: append([]string{}, g.choice...), Wrong: append([]string{}, g.wrong...),
		Found: append([]string{}, g.found...), Total: perParty, Peek: g.phase == "hide" && g.open < tiles}
	if g.phase == "found" {
		st.Animal = g.animal
	}
	return st
}

func (g *hidingGame) move(body []byte) error {
	var m struct {
		Do     string `json:"do"`
		Animal string `json:"animal"`
		Round  int    `json:"round"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	if m.Round != g.round {
		// Meant for the animal before: two children tapped at once.
		return nil
	}
	switch m.Do {
	case "next":
		if g.phase == "hide" {
			return nil
		}
		if g.phase == "found" && len(g.found) >= perParty {
			g.phase = "party"
			g.round++
			g.show(display.PartyPicture(g.found), g.scene())
			return nil
		}
		if g.phase == "party" {
			g.found = nil
		}
		g.deal()
	case "peek":
		if g.phase != "hide" || g.open >= tiles {
			return nil
		}
		g.open = min(g.open+morePeek, tiles)
	case "guess":
		if g.phase != "hide" || slices.Contains(g.wrong, m.Animal) {
			return nil
		}
		switch {
		case m.Animal == g.animal:
			g.phase = "found"
			g.found = append(g.found, g.animal)
		case slices.Contains(g.choice, m.Animal):
			g.wrong = append(g.wrong, m.Animal)
			g.open = min(g.open+morePeek, tiles)
		default:
			return errors.New("not one of the choices")
		}
	default:
		return errors.New("not a move")
	}
	g.draw()
	return nil
}

// deal hides the next animal.
func (g *hidingGame) deal() {
	if len(g.deck) == 0 {
		g.deck = slices.Clone(display.Animals)
		g.rng.Shuffle(len(g.deck), func(i, j int) { g.deck[i], g.deck[j] = g.deck[j], g.deck[i] })
		// Nobody twice in a row, nor twice at a party.
		slices.SortStableFunc(g.deck, func(a, b string) int {
			return b2i(slices.Contains(g.found, a) || a == g.animal) - b2i(slices.Contains(g.found, b) || b == g.animal)
		})
	}
	g.animal, g.deck = g.deck[0], g.deck[1:]
	g.round++
	g.phase, g.wrong, g.open = "hide", nil, firstOpen
	others := slices.DeleteFunc(slices.Clone(display.Animals), func(a string) bool { return a == g.animal })
	g.rng.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
	g.choice = append(others[:choices-1:choices-1], g.animal)
	g.rng.Shuffle(len(g.choice), func(i, j int) { g.choice[i], g.choice[j] = g.choice[j], g.choice[i] })
	g.order = g.rng.Perm(tiles)
	// The first tiles off show something of the animal, not the empty
	// paper beside it.
	telling := tellingTiles(g.animal)
	slices.SortStableFunc(g.order, func(a, b int) int { return b2i(!telling[a]) - b2i(!telling[b]) })
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// tellingTiles says which tiles have enough of both black and white
// behind them to give something away.
func tellingTiles(animal string) [tiles]bool {
	const side = 20 * display.HidingGrid
	img := display.AnimalPicture(animal, side)
	var ink [tiles]int
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			if img.GrayAt(x, y).Y < 0x80 {
				ink[y/20*display.HidingGrid+x/20]++
			}
		}
	}
	var out [tiles]bool
	for i, n := range ink {
		out[i] = n >= 400*15/100 && n <= 400*85/100
	}
	return out
}

func (g *hidingGame) scene() string {
	return "hiding " + g.phase + " " + strings.Repeat("i", g.round%8)
}

func (g *hidingGame) draw() {
	h := display.Hiding{Animal: g.animal, Found: g.phase == "found", Stars: len(g.found), Total: perParty}
	for _, i := range g.order[:g.open] {
		h.Open[i] = true
	}
	g.show(g.paint(h), g.scene())
}

// pictures are the animals as the phone shows them, larger than it needs
// so that they come out smooth.
var pictures = sync.OnceValue(func() map[string][]byte {
	out := map[string][]byte{}
	for _, a := range display.Animals {
		out[a+".png"] = display.EncodePNG(display.AnimalPicture(a, 480))
	}
	return out
})

func (g *hidingGame) file(name string) []byte { return pictures()[name] }
