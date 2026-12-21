package play

import (
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Silly monsters": a head, a body and legs are swapped on the phone, and
// the monster that comes out stands on the display with its name. Nothing
// about it can be wrong. Several can play, each with a part of their own.

//go:embed monsters.html
var monstersHTML string

var monsters = app{
	id: "monsters", name: "Silly monsters",
	about: "Swap heads, bodies and legs. A thousand monsters, each with a silly name. For small children; no reading needed.",
	icon:  func(side int) *image.Gray { return display.MonsterIcon(display.Monster{0, 0, 0}, side) },
	start: func(show screen) session {
		return &monsterGame{show: show, paint: display.MonsterPicture, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))}
	},
}

type monsterGame struct {
	show    screen
	paint   func(display.Monster) *image.Gray
	rng     *rand.Rand
	started bool
	m       display.Monster
	mixes   int
	version int
}

func (g *monsterGame) page() []byte { return page("Silly monsters", monstersHTML) }

type monsterState struct {
	Started bool                         `json:"started"`
	Version int                          `json:"version"`
	Parts   display.Monster              `json:"parts"`
	Name    [display.MonsterParts]string `json:"name"`
	Choices int                          `json:"choices"`
}

func (g *monsterGame) state() any {
	return monsterState{Started: g.started, Version: g.version, Parts: g.m, Name: g.m.Name(), Choices: display.MonsterChoices}
}

func (g *monsterGame) move(body []byte) error {
	var m struct {
		Do   string `json:"do"`
		Part int    `json:"part"`
		Step int    `json:"step"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	const n = display.MonsterChoices
	switch m.Do {
	case "start":
		if g.started {
			// Another phone joining is no reason to take the monster away.
			return nil
		}
		g.mix()
	case "mix":
		g.mix()
	case "swap":
		if m.Part < 0 || m.Part >= display.MonsterParts || (m.Step != 1 && m.Step != -1) {
			return errors.New("not a swap")
		}
		g.m[m.Part] = (g.m[m.Part] + m.Step + n) % n
	default:
		return errors.New("not a move")
	}
	g.started = true
	g.version++
	// A swap is the same scene and shown without a flash; a whole new
	// monster is worth one.
	g.show(g.paint(g.m), "monsters "+strings.Repeat("i", g.mixes%8))
	return nil
}

// mix makes a new monster, different in every part.
func (g *monsterGame) mix() {
	for p := range g.m {
		g.m[p] = (g.m[p] + 1 + g.rng.IntN(display.MonsterChoices-1)) % display.MonsterChoices
	}
	g.mixes++
}

// coats are the monsters' colours on a phone, one for every choice, so
// that each swap is a change of colour as well.
var coats = [display.MonsterChoices]color.RGBA{
	{0x9b, 0xdc, 0x7a, 255}, {0xff, 0x9f, 0x8a, 255}, {0x7f, 0xd3, 0xe6, 255}, {0xc4, 0xcd, 0xd6, 255}, {0xc9, 0xa6, 0xf0, 255},
	{0x8f, 0xd9, 0xb0, 255}, {0xff, 0xc9, 0x5c, 255}, {0xf7, 0xa8, 0xcf, 255}, {0xe8, 0xb4, 0x8a, 255}, {0xff, 0xe0, 0x6e, 255},
}

var monsterPictures sync.Map

func (g *monsterGame) file(name string) []byte {
	// "1-7.png": body number seven.
	part, rest, ok := strings.Cut(strings.TrimSuffix(name, ".png"), "-")
	p, err1 := strconv.Atoi(part)
	i, err2 := strconv.Atoi(rest)
	if !ok || err1 != nil || err2 != nil || p < 0 || p >= display.MonsterParts || i < 0 || i >= display.MonsterChoices {
		return nil
	}
	if b, ok := monsterPictures.Load([2]int{p, i}); ok {
		return b.([]byte)
	}
	b := display.MonsterPart(p, i, 600, coats[(i+p*3)%len(coats)])
	monsterPictures.Store([2]int{p, i}, b)
	return b
}
