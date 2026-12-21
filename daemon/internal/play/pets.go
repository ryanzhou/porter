package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Feed the pets" is for learning to count to ten. A pet on the display
// thinks of so many carrots; on the phone they are put into its bowl,
// counted aloud, and the bell serves them. Too few are eaten all the
// same, and it asks for the rest. Too many make it burp, and it asks
// again. The bowl belongs to everyone who plays.

//go:embed pets.html
var petsHTML string

var pets = app{
	id: "pets", name: "Feed the pets",
	about: "How many carrots does the rabbit want? Count them into its bowl. For small children learning to count to ten.",
	icon:  func(side int) *image.Gray { return display.PetPicture(display.Pets[0], display.Happy, side) },
	start: func(show screen) session {
		return &petsGame{show: show, paint: display.MealPicture, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), phase: "start"}
	},
}

// bowlHolds is a little more than any pet wants, so that there can be too
// many.
const bowlHolds = 12

type petsGame struct {
	show  screen
	paint func(display.Meal) *image.Gray
	rng   *rand.Rand

	phase string // "start", "hungry", "full", "party"
	// turn counts up with everything that empties the bowl, for the page
	// to tell moves apart.
	turn  int
	scene int
	deck  []int // the pets to come
	pet   int
	fed   []int
	meals int // since the start, over all parties: the numbers grow
	asked int // what the last pet wanted at first
	want  int
	bowl  int
	last  string // how the last serving went: "", "few", "many", "right"
}

func (g *petsGame) page() []byte { return page("Feed the pets", petsHTML) }

type petsState struct {
	Phase string   `json:"phase"`
	Turn  int      `json:"turn"`
	Pet   string   `json:"pet"`
	Food  string   `json:"food"`
	Foods string   `json:"foods"`
	Want  int      `json:"want"`
	Asked int      `json:"asked"`
	Bowl  int      `json:"bowl"`
	Holds int      `json:"holds"`
	Last  string   `json:"last"`
	Fed   []string `json:"fed"`
	Total int      `json:"total"`
}

func (g *petsGame) state() any {
	p := display.Pets[g.pet]
	fed := []string{}
	for _, i := range g.fed {
		fed = append(fed, display.Pets[i].Name)
	}
	return petsState{Phase: g.phase, Turn: g.turn, Pet: p.Name, Food: p.Food, Foods: p.Foods, Want: g.want, Asked: g.asked,
		Bowl: g.bowl, Holds: bowlHolds, Last: g.last, Fed: fed, Total: len(display.Pets)}
}

func (g *petsGame) move(body []byte) error {
	var m struct {
		Do   string `json:"do"`
		Turn int    `json:"turn"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	if !slices.Contains([]string{"next", "add", "take", "serve"}, m.Do) {
		return errors.New("not a move")
	}
	if m.Turn != g.turn || (m.Do == "next") == (g.phase == "hungry") {
		// Meant for the bowl before, or for another moment: two children
		// tapped at once.
		return nil
	}
	switch m.Do {
	case "add":
		// The display does not follow the bowl: it is shown what is in it
		// when the bell rings.
		g.bowl = min(g.bowl+1, bowlHolds)
		return nil
	case "take":
		g.bowl = max(g.bowl-1, 0)
		return nil
	case "serve":
		if g.bowl == 0 {
			return nil
		}
		g.serve()
	case "next":
		g.scene++
		if g.phase == "full" && len(g.fed) == len(display.Pets) {
			g.phase = "party"
			g.turn++
			g.show(display.FullPicture(display.Pets), g.sceneName())
			return nil
		}
		if g.phase == "party" {
			g.fed = nil
		}
		g.nextPet()
	}
	g.turn++
	g.draw()
	return nil
}

func (g *petsGame) serve() {
	switch {
	case g.bowl < g.want:
		g.want -= g.bowl
		g.last = "few"
	case g.bowl > g.want:
		g.last = "many"
	default:
		g.last = "right"
		g.phase = "full"
		g.fed = append(g.fed, g.pet)
		g.meals++
		g.scene++
	}
	g.bowl = 0
}

func (g *petsGame) nextPet() {
	if len(g.deck) == 0 {
		g.deck = g.rng.Perm(len(display.Pets))
		if g.meals > 0 && g.deck[0] == g.pet {
			// Not the same pet twice in a row.
			g.deck[0], g.deck[1] = g.deck[1], g.deck[0]
		}
	}
	g.pet, g.deck = g.deck[0], g.deck[1:]
	lo, hi := appetite(g.meals)
	n := lo + g.rng.IntN(hi-lo+1)
	if n == g.asked {
		// Nor the same number.
		n = lo + (n-lo+1+g.rng.IntN(hi-lo))%(hi-lo+1)
	}
	g.asked, g.want, g.bowl = n, n, 0
	g.phase, g.last = "hungry", ""
}

// appetite is the range of numbers after so many meals: one to three to
// begin with, and ten in the second party.
func appetite(meals int) (lo, hi int) {
	return min(1+meals/2, 4), min(3+meals*3/4, 10)
}

func (g *petsGame) sceneName() string { return "pets " + strings.Repeat("i", g.scene%8) }

func (g *petsGame) draw() {
	m := display.Meal{Pet: display.Pets[g.pet], Want: g.want, Fed: len(g.fed), Total: len(display.Pets)}
	switch {
	case g.phase == "full":
		m.Mood = display.Happy
	case g.last == "many":
		m.Mood = display.Burp
	}
	g.show(g.paint(m), g.sceneName())
}

var petPictures sync.Map

// file draws "rabbit-0.png", a pet in a mood, or "carrot.png", when it is
// first asked for.
func (g *petsGame) file(name string) []byte {
	if b, ok := petPictures.Load(name); ok {
		return b.([]byte)
	}
	var b []byte
	for _, p := range display.Pets {
		if name == p.Food+".png" {
			b = display.FoodSticker(p, 240)
		}
		for mood := display.Hungry; mood <= display.Burp; mood++ {
			if name == p.Name+"-"+strconv.Itoa(int(mood))+".png" {
				b = display.PetSticker(p, mood, 600)
			}
		}
	}
	if b != nil {
		petPictures.Store(name, b)
	}
	return b
}
