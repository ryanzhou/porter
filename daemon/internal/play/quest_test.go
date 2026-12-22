package play

import (
	"encoding/json"
	"image"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// questPlayer plays a quest by the hints alone, as somebody who also
// looks at the display.
type questPlayer struct {
	t     *testing.T
	seed  uint64
	g     *questGame
	moves int
}

func (p *questPlayer) st() questState { return p.g.state().(questState) }

func (p *questPlayer) do(m map[string]any) questState {
	p.t.Helper()
	p.moves++
	m["turn"] = p.g.turn
	do(p.t, p.g, m)
	st := p.st()
	for c, r := range st.Ground {
		if r == '?' && (st.Things[c] != "" || st.Land != "caves") {
			p.t.Fatalf("seed %d: the phone is told what is in the dark: %+v", p.seed, st)
		}
	}
	return st
}

// safely goes to a square step by step round the holes, which is what
// the display is for.
func (p *questPlayer) safely(to int) {
	p.t.Helper()
	g := p.g
	from := map[int]int{g.j.At: -1}
	for todo := []int{g.j.At}; len(todo) > 0; todo = todo[1:] {
		c := todo[0]
		if c != g.j.At && !g.open(c) {
			continue
		}
		for _, n := range neighbours(c) {
			if _, ok := from[n]; !ok {
				from[n] = c
				todo = append(todo, n)
			}
		}
	}
	if _, ok := from[to]; !ok {
		p.t.Fatalf("seed %d: no way in the %s from %d to %d\n%+v", p.seed, landNames[g.j.Land], g.j.At, to, g.j.Lands[g.j.Land])
	}
	var way []int
	for c := to; from[c] >= 0; c = from[c] {
		way = append(way, c)
	}
	slices.Reverse(way)
	for i, c := range way {
		p.do(map[string]any{"do": "go", "cell": c})
		if i < len(way)-1 && g.j.At != c {
			p.t.Fatalf("seed %d: a step to %d ended at %d: %s", p.seed, c, g.j.At, g.note)
		}
	}
}

func (p *questPlayer) riddle() {
	p.t.Helper()
	st := p.st()
	r := p.g.riddle
	for _, a := range r.answer {
		if !slices.Contains(st.Riddle.Choices, a) {
			p.t.Fatalf("seed %d: %s: %q is not among %q", p.seed, r.kind, a, st.Riddle.Choices)
		}
	}
	sorted := slices.Clone(st.Riddle.Choices)
	slices.Sort(sorted)
	if n := len(slices.Compact(sorted)); n != len(st.Riddle.Choices) || n < 3 {
		p.t.Fatalf("seed %d: %s: choices %q", p.seed, r.kind, st.Riddle.Choices)
	}
	// Wrong first, which costs nothing.
	for _, c := range st.Riddle.Choices {
		if c != r.answer[0] {
			if s := p.do(map[string]any{"do": "answer", "pick": c}); s.Phase != "riddle" || (r.kind != "order" && !slices.Contains(s.Riddle.Wrong, c)) {
				p.t.Fatalf("seed %d: a wrong answer: %+v", p.seed, s)
			}
		}
	}
	for _, a := range r.answer {
		p.do(map[string]any{"do": "answer", "pick": a})
	}
	if p.g.riddle != nil || !p.g.j.People[r.person].Done {
		p.t.Fatalf("seed %d: %s was not solved", p.seed, r.kind)
	}
}

// again is the same quest after the router was off.
func (p *questPlayer) again() {
	p.t.Helper()
	p.g.changed = true
	b := p.g.keep(true)
	g := newQuest(p.g.show, p.g.rng)
	g.resume(b)
	want, _ := json.Marshal(p.g.j)
	if got, _ := json.Marshal(g.j); string(got) != string(want) || !g.asleep || g.state().(questState).Phase != "asleep" {
		p.t.Fatalf("seed %d: kept\n%s\nresumed\n%s", p.seed, want, got)
	}
	p.g = g
	if st := p.do(map[string]any{"do": "wake"}); st.Phase != "walk" {
		p.t.Fatalf("not awake: %+v", st)
	}
}

func (p *questPlayer) quest() {
	p.t.Helper()
	st := p.st()
	if st.Phase != "start" || len(st.Heroes) != 4 {
		p.t.Fatalf("seed %d: the start: %+v", p.seed, st)
	}
	st = p.do(map[string]any{"do": "hero", "pick": st.Heroes[1]})
	if st.Talk == nil || st.Talk.Kind != "hello" || !slices.Contains(loot, st.Talk.Thing) {
		p.t.Fatalf("seed %d: the dragon says nothing: %+v", p.seed, st)
	}
	homes := st.Homes
	for n := 0; ; n++ {
		if n > 200 {
			_, _, what := p.g.goal()
			p.t.Fatalf("seed %d: no end to it: %s", p.seed, what)
		}
		if n%25 == 24 {
			p.again()
		}
		st = p.st()
		switch {
		case st.Phase == "home":
			if st.Homes != homes+1 || st.InAll != 8 || st.Gems > st.InAll {
				p.t.Fatalf("seed %d: home: %+v", p.seed, st)
			}
			return
		case st.Phase == "riddle":
			p.riddle()
		case st.Talk != nil && st.Talk.Kind == "riddle":
			p.do(map[string]any{"do": "riddle"})
		case st.Talk != nil && st.Talk.Have:
			p.do(map[string]any{"do": "give"})
		case st.Talk != nil:
			p.do(map[string]any{"do": "close"})
		default:
			st = p.do(map[string]any{"do": "hint"})
			if st.Hint < 0 || st.Note == "" {
				p.t.Fatalf("seed %d: no hint: %+v", p.seed, st)
			}
			p.safely(st.Hint)
		}
	}
}

func TestQuest(t *testing.T) {
	least, most, kinds := 1<<30, 0, map[string]int{}
	for seed := range uint64(1000) {
		scenes := 0
		p := &questPlayer{t: t, seed: seed, g: newQuest(nil, rand.New(rand.NewPCG(seed, 7)))}
		drawn := seed < 6
		if drawn {
			p.g.show = func(*image.Gray, string) { scenes++ }
		}
		p.quest()
		least, most = min(least, p.moves), max(most, p.moves)
		for _, who := range p.g.j.People {
			kinds[who.Riddle]++
		}
		if seed%10 == 0 {
			// And another, a little harder.
			p.do(map[string]any{"do": "new"})
			p.quest()
		}
		if drawn && scenes < 20 {
			t.Fatal("nothing on the display")
		}
	}
	t.Logf("%d to %d moves; riddles %v", least, most, kinds)
	for _, r := range riddles {
		if kinds[r] == 0 {
			t.Errorf("no %s", r)
		}
	}
}

// Every land can be explored to the last gem.
func TestQuestGems(t *testing.T) {
	for seed := range uint64(500) {
		p := &questPlayer{t: t, seed: seed, g: newQuest(nil, rand.New(rand.NewPCG(seed, 8)))}
		p.do(map[string]any{"do": "hero", "pick": p.st().Heroes[0]})
		p.do(map[string]any{"do": "close"})
		g := p.g
		g.j.Bag = []string{"lantern", "boat", "key"}
		for l := range landCount {
			if l == castle {
				g.j.People[doorOne].Done, g.j.People[doorTwo].Done = true, true
			}
			for {
				at := slices.IndexFunc(g.j.Lands[l].Things[:], func(s string) bool { return s == "gem" || slices.Contains(loot, s) })
				if at < 0 {
					break
				}
				if l == sea && g.path(at) == nil {
					p.do(map[string]any{"do": "go", "cell": pool(g)})
				}
				p.safely(at)
			}
			if l == sea && g.path(g.j.Lands[l].Right) == nil {
				p.do(map[string]any{"do": "go", "cell": pool(g)})
			}
			if l < castle {
				p.safely(g.j.Lands[l].Right + 1)
			}
			if l < castle && g.j.Land != l+1 {
				t.Fatalf("seed %d: still in the %s", seed, landNames[g.j.Land])
			}
		}
		if g.j.Gems != g.j.InAll || len(g.j.Bag) != 3+4 {
			t.Errorf("seed %d: %d of %d gems, bag %q", seed, g.j.Gems, g.j.InAll, g.j.Bag)
		}
	}
}

// pool is the whirlpool one can get at.
func pool(g *questGame) int {
	for _, c := range g.around() {
		if g.at(c) == "whirlpool" {
			return c
		}
	}
	return g.j.At
}

func TestQuestMovesThatDoNotCount(t *testing.T) {
	g := newQuest(func(*image.Gray, string) {}, rand.New(rand.NewPCG(3, 3)))
	p := &questPlayer{t: t, g: g}
	for _, bad := range []string{`x`, `{"do":"fly"}`, `{"do":"go","cell":28}`, `{"do":"go","cell":-1}`, `{"do":"hero","pick":"unicorn"}`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%s was taken for a move", bad)
		}
	}
	for _, m := range []string{"go", "give", "riddle", "answer", "leave", "close", "wake", "hint"} {
		if p.do(map[string]any{"do": m}).Phase != "start" {
			t.Errorf("%s before the start", m)
		}
	}
	st := p.do(map[string]any{"do": "hero", "pick": g.j.Heroes[0]})
	// Not while the dragon speaks, and nothing late.
	if p.do(map[string]any{"do": "go", "cell": g.j.Lands[forest].Right}).At != st.At {
		t.Error("walked off")
	}
	do(t, g, map[string]any{"do": "close", "turn": g.turn - 1})
	if g.talk == nil {
		t.Error("a late move counts")
	}
	p.do(map[string]any{"do": "close"})
	if st = p.do(map[string]any{"do": "new"}); st.Phase != "walk" {
		t.Error("a quest under way was thrown away")
	}
	// The caves are shut without a lantern.
	st = p.do(map[string]any{"do": "go", "cell": g.j.Lands[forest].Right + 1})
	if st.Land != "forest" || st.Talk == nil || st.Talk.Kind != "locked" || st.Talk.Thing != "lantern" {
		t.Errorf("at the caves: %+v", st.Talk)
	}
	p.do(map[string]any{"do": "close"})
	// A hole leads back to where one came in.
	g.j.Bag = append(g.j.Bag, "lantern")
	p.do(map[string]any{"do": "go", "cell": g.j.Lands[forest].Right + 1})
	l := &g.j.Lands[caves]
	bag := len(g.j.Bag)
	for c := range l.Seen {
		l.Seen[c] = true
	}
	for c, thing := range l.Things {
		if thing == "hole" && g.path(c) != nil {
			if p.do(map[string]any{"do": "go", "cell": c}).At != l.Left || len(g.j.Bag) < bag {
				t.Errorf("fell down a hole to %d", g.j.At)
			}
		}
	}
	// What cannot be used is left alone.
	good, _ := json.Marshal(g.j)
	for _, bad := range []string{``, `{}`, `[]`, strings.Replace(string(good), `"Version":1`, `"Version":9`, 1), strings.Replace(string(good), `"Left":`, `"Left":99,"x":`, 1),
		strings.Replace(string(good), `"People":`, `"x":`, 1)} {
		n := newQuest(func(*image.Gray, string) {}, rand.New(rand.NewPCG(1, 1)))
		n.resume([]byte(bad))
		if n.state().(questState).Phase != "start" {
			t.Errorf("went on with %.60s", bad)
		}
	}
}

// A quest is still there when the app is started again, and one that
// cannot be read is no reason not to start.
func TestHostKeeps(t *testing.T) {
	h := testHost(&screenRec{})
	h.Dir = filepath.Join(t.TempDir(), "games")
	start := func() *questGame {
		t.Helper()
		if err := h.Start("quest", freeAddr(t), "http://10.83.0.1/"); err != nil {
			t.Fatal(err)
		}
		return h.run.s.(*questGame)
	}
	g := start()
	h.mu.Lock()
	do(t, g, map[string]any{"do": "hero", "pick": g.j.Heroes[2], "turn": 0})
	hero := g.j.Hero
	h.keep(h.run, false)
	h.mu.Unlock()
	if _, err := os.Stat(filepath.Join(h.Dir, "quest.json")); err != nil {
		t.Error("not kept at once:", err)
	}
	h.Stop()
	if g = start(); !g.asleep || g.j.Hero != hero {
		t.Errorf("not gone on with: %+v", g.state())
	}
	h.Stop()
	if err := os.WriteFile(filepath.Join(h.Dir, "quest.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g = start(); g.asleep || g.j.Phase != "start" {
		t.Errorf("started with a broken one: %+v", g.state())
	}
	h.Stop()
}
