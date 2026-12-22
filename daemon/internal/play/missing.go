package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "What's missing?": the display shows a few things for as long as
// somebody wants to look. A tap, the display flashes, as it does anyway,
// and one of them is gone. Which one? One can always look again.

//go:embed missing.html
var missingHTML string

var missing = app{
	id: "missing", name: "What’s missing?",
	about: "Look at the things on the display. It flashes, and one has gone. Which one? A memory game that slowly gets harder.",
	icon:  func(side int) *image.Gray { return display.GapPicture(side) },
	start: func(show screen) session {
		return &missingGame{show: show, paint: display.ThingsPicture, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), phase: "start"}
	},
}

// memorable are the things it is played with, beside the animals.
var memorable = []string{
	"carrot", "bone", "fish", "strawberry", "apple", "key", "crab", "shell", "boot", "volcano",
	"house", "castle", "windmill", "tree", "flower", "car", "dinosaur", "rocket",
}

type missingGame struct {
	show  screen
	paint func([]string) *image.Gray
	rng   *rand.Rand

	phase  string // "start", "look", "gone", "found", "party"
	turn   int
	won    int // since the start, over all parties
	pool   []string
	things []string
	after  []string // what the display shows once one is gone
	gone   string
	choice []string
	wrong  []string
	found  []string
}

func (g *missingGame) page() []byte { return page("What’s missing?", missingHTML) }

type missingState struct {
	Phase   string   `json:"phase"`
	Turn    int      `json:"turn"`
	Count   int      `json:"count"`
	Choices []string `json:"choices"`
	Wrong   []string `json:"wrong"`
	// Still says of the wrong ones whether they are there to be seen.
	Still []bool `json:"still"`
	// Gone is the answer, and only there once it is found.
	Gone  string   `json:"gone"`
	Found []string `json:"found"`
	Total int      `json:"total"`
}

func (g *missingGame) state() any {
	st := missingState{Phase: g.phase, Turn: g.turn, Count: len(g.things), Choices: []string{}, Wrong: append([]string{}, g.wrong...), Still: []bool{},
		Found: append([]string{}, g.found...), Total: perParty}
	switch g.phase {
	case "gone":
		st.Choices = append(st.Choices, g.choice...)
	case "found":
		st.Gone = g.gone
	}
	for _, w := range g.wrong {
		st.Still = append(st.Still, slices.Contains(g.things, w))
	}
	return st
}

func (g *missingGame) move(body []byte) error {
	var m struct {
		Do    string `json:"do"`
		Turn  int    `json:"turn"`
		Thing string `json:"thing"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	if m.Turn != g.turn {
		return nil
	}
	switch m.Do {
	case "next":
		switch g.phase {
		case "found":
			if len(g.found) >= perParty {
				g.phase = "party"
				break
			}
			g.lay()
		case "party":
			g.found = nil
			g.lay()
		case "start":
			g.lay()
		default:
			return nil
		}
	case "ready":
		if g.phase != "look" {
			return nil
		}
		g.phase = "gone"
	case "again":
		if g.phase != "gone" {
			return nil
		}
		g.phase = "look"
	case "guess":
		if g.phase != "gone" || slices.Contains(g.wrong, m.Thing) {
			return nil
		}
		if !slices.Contains(g.choice, m.Thing) {
			return errors.New("not one of the choices")
		}
		if m.Thing != g.gone {
			// The display has nothing new to show.
			g.wrong = append(g.wrong, m.Thing)
			return nil
		}
		g.phase = "found"
		g.found = append(g.found, g.gone)
		g.won++
	default:
		return errors.New("not a move")
	}
	g.turn++
	var pic *image.Gray
	switch g.phase {
	case "look":
		pic = g.paint(g.things)
	case "gone":
		pic = g.paint(g.after)
	case "found":
		pic = display.FoundPicture(g.gone, len(g.found), perParty)
	case "party":
		pic = display.PartyPicture(g.found)
	}
	// Always another scene: the flash is the trick.
	g.show(pic, "missing "+strings.Repeat("i", g.turn%8))
	return nil
}

// lay puts new things on the table: three to begin with, six in the end.
func (g *missingGame) lay() {
	n := min(3+(g.won+1)/2, 6)
	if len(g.pool) < n+choices {
		all := append(slices.Clone(display.Animals), memorable...)
		g.rng.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		// Not what has just been there.
		slices.SortStableFunc(all, func(a, b string) int { return b2i(g.recent(a)) - b2i(g.recent(b)) })
		g.pool = all
	}
	g.things, g.pool = slices.Clone(g.pool[:n]), g.pool[n:]
	at := g.rng.IntN(n)
	g.gone, g.wrong = g.things[at], nil
	g.after = slices.Clone(g.things)
	if n < 5 {
		// A gap where it was.
		g.after[at] = "?"
	} else {
		// No gap to give it away, and the rest has moved.
		g.after = slices.Delete(g.after, at, at+1)
		g.rng.Shuffle(len(g.after), func(i, j int) { g.after[i], g.after[j] = g.after[j], g.after[i] })
	}
	// At first the others to choose from can still be seen; later one or
	// two never were there.
	rest := slices.DeleteFunc(slices.Clone(g.things), func(s string) bool { return s == g.gone })
	g.rng.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	strange := 0
	if g.won >= 3 {
		strange = 1 + b2i(g.won >= 7)
	}
	g.choice = append([]string{g.gone}, rest[:min(choices-1-strange, len(rest))]...)
	g.choice = append(g.choice, g.pool[:strange]...)
	g.rng.Shuffle(len(g.choice), func(i, j int) { g.choice[i], g.choice[j] = g.choice[j], g.choice[i] })
	g.phase = "look"
}

func (g *missingGame) recent(s string) bool {
	return slices.Contains(g.things, s) || slices.Contains(g.found, s)
}

func (g *missingGame) file(name string) []byte { return sticker(name) }
