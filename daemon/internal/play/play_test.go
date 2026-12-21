package play

import (
	"bytes"
	"encoding/json"
	"image"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// screenRec remembers what was put on the display.
type screenRec struct {
	mu     sync.Mutex
	scenes []string
	last   *image.Gray
}

func (s *screenRec) show(p *image.Gray, scene string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scenes, s.last = append(s.scenes, scene), p
}

func (s *screenRec) scene() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scenes[len(s.scenes)-1]
}

func do(t *testing.T, s session, m map[string]any) {
	t.Helper()
	b, _ := json.Marshal(m)
	if err := s.move(b); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
}

// Many games, played badly: every one can be won, nobody hides twice at
// one party, and the answer is always among the choices and never told.
func TestHidingIsAlwaysWon(t *testing.T) {
	for seed := uint64(0); seed < 30; seed++ {
		rec := &screenRec{}
		g := newHiding(rec.show, rand.New(rand.NewPCG(seed, 1)))
		g.paint = func(display.Hiding) *image.Gray { return nil }
		do(t, g, map[string]any{"do": "next", "round": 0})
		for party := 0; party < 4; party++ {
			for n := 0; n < perParty; n++ {
				st := g.state().(hidingState)
				if st.Phase != "hide" || st.Animal != "" || len(st.Choices) != choices || !slices.Contains(st.Choices, g.animal) || !st.Peek || g.open != firstOpen {
					t.Fatalf("seed %d: a new animal: %+v", seed, st)
				}
				scene, open := rec.scene(), g.open
				for _, c := range st.Choices {
					if c != g.animal {
						do(t, g, map[string]any{"do": "guess", "animal": c, "round": st.Round})
						if g.open <= open || g.phase != "hide" {
							t.Fatal("a wrong guess takes no tiles away")
						}
						open = g.open
					}
				}
				for i := 0; i < tiles; i++ {
					do(t, g, map[string]any{"do": "peek", "round": st.Round})
				}
				if g.open != tiles || g.state().(hidingState).Peek || g.phase != "hide" || rec.scene() != scene {
					t.Fatalf("all tiles off: %d, scene %q then %q", g.open, scene, rec.scene())
				}
				do(t, g, map[string]any{"do": "guess", "animal": g.animal, "round": st.Round})
				if st = g.state().(hidingState); st.Phase != "found" || st.Animal != g.animal || rec.scene() == scene {
					t.Fatalf("found: %+v", st)
				}
				do(t, g, map[string]any{"do": "next", "round": st.Round})
			}
			st := g.state().(hidingState)
			if st.Phase != "party" || len(slices.Compact(slices.Sorted(slices.Values(st.Found)))) != perParty {
				t.Fatalf("seed %d: party: %+v", seed, st)
			}
			do(t, g, map[string]any{"do": "next", "round": st.Round})
		}
	}
}

func TestHidingMovesThatDoNotCount(t *testing.T) {
	rec := &screenRec{}
	g := newHiding(rec.show, rand.New(rand.NewPCG(1, 1)))
	do(t, g, map[string]any{"do": "next", "round": 0})
	animal, n := g.animal, len(rec.scenes)
	// A tap meant for the animal before.
	do(t, g, map[string]any{"do": "guess", "animal": animal, "round": 0})
	// Next, before this one is found.
	do(t, g, map[string]any{"do": "next", "round": 1})
	if g.phase != "hide" || g.animal != animal || len(rec.scenes) != n {
		t.Errorf("%s %s, %d pictures", g.phase, g.animal, len(rec.scenes)-n)
	}
	for _, bad := range []string{``, `[]`, `{"do":"win","round":1}`, `{"do":"guess","animal":"dragon","round":1}`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%q was taken for a move", bad)
		}
	}
	// Every animal has something to show first.
	for _, a := range display.Animals {
		telling := 0
		for _, yes := range tellingTiles(a) {
			telling += b2i(yes)
		}
		if telling < 6 {
			t.Errorf("%s: only %d tiles give anything away", a, telling)
		}
	}
}

func TestDrawing(t *testing.T) {
	rec := &screenRec{}
	b := drawing.start(rec.show)
	do(t, b, map[string]any{"do": "stroke", "points": [][2]float64{{10, 10}, {200, 100}}, "width": 5})
	first := rec.last
	if first.GrayAt(105, 55).Y != 0 || first.GrayAt(105, 90).Y != 0xFF {
		t.Error("the line is not where it was drawn")
	}
	do(t, b, map[string]any{"do": "stroke", "points": [][2]float64{{105, 55}}, "width": 34, "rub": true})
	if rec.last.GrayAt(105, 55).Y != 0xFF || first.GrayAt(105, 55).Y != 0 {
		t.Error("not rubbed out, or a picture already on the display was changed")
	}
	scene := rec.scene()
	do(t, b, map[string]any{"do": "new"})
	if rec.scene() == scene {
		t.Error("a new sheet is the same scene")
	}
	many := make([][2]float64, maxPoints+1)
	for _, bad := range []map[string]any{
		{"do": "stroke", "width": 5}, {"do": "stroke", "points": many, "width": 5},
		{"do": "stroke", "points": [][2]float64{{1e9, 0}}, "width": 5}, {"do": "stroke", "points": [][2]float64{{1, 1}}, "width": 1e9}, {"do": "x"},
	} {
		j, _ := json.Marshal(bad)
		if b.move(j) == nil {
			t.Errorf("%.80s was taken for a move", j)
		}
	}
}

func testHost(rec *screenRec) *Host {
	return &Host{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Show: rec.show, Alive: func() bool { return true }, Idle: time.Hour}
}

func freeAddr(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestHost(t *testing.T) {
	rec := &screenRec{}
	h := testHost(rec)
	addr := freeAddr(t)
	url := "http://" + addr
	if err := h.Start("chess", addr, url); err != ErrUnknown {
		t.Errorf("an app there is none of: %v", err)
	}
	if err := h.Start("hiding", addr, url); err != nil {
		t.Fatal(err)
	}
	if st := h.Status(); st.ID != "hiding" || st.URL != url || rec.scene() != "invite hiding" {
		t.Errorf("%+v, %q", st, rec.scene())
	}
	get := func(path string) (int, string, string) {
		r, err := http.Get(url + path)
		if err != nil {
			return 0, "", ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header.Get("Content-Type"), string(b)
	}
	if code, kind, body := get("/"); code != 200 || !strings.HasPrefix(kind, "text/html") || !strings.Contains(body, "speechSynthesis") || strings.Contains(body, "{{") || strings.Contains(body, "http") {
		t.Errorf("the page: %d %s", code, kind)
	}
	if code, kind, _ := get("/files/owl.png"); code != 200 || kind != "image/png" {
		t.Errorf("a picture: %d %s", code, kind)
	}
	for _, p := range []string{"/files/dragon.png", "/files/..%2fstate", "/etc/passwd", "/move"} {
		if code, _, _ := get(p); code != 404 && code != 405 {
			t.Errorf("%s: %d", p, code)
		}
	}
	post := func(body string, header bool) int {
		req, _ := http.NewRequest("POST", url+"/move", bytes.NewBufferString(body))
		if header {
			req.Header.Set(moveHeader, "1")
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := post(`{"do":"next","round":0}`, false); c != 403 {
		t.Errorf("a move from another site's page: %d", c)
	}
	if c := post(`{"do":"next","round":0}`, true); c != 200 || !strings.HasPrefix(rec.scene(), "hiding hide") {
		t.Errorf("a move: %d, %q", c, rec.scene())
	}
	if c := post(strings.Repeat(" ", 70<<10), true); c != 413 {
		t.Errorf("a move that is too long: %d", c)
	}
	// Another app takes its place, on the same port; then none.
	if err := h.Start("drawing", addr, url); err != nil {
		t.Fatal(err)
	}
	if _, _, body := get("/state"); !strings.Contains(body, "version") || h.Status().ID != "drawing" {
		t.Errorf("the second app: %s", body)
	}
	h.Stop()
	h.Stop()
	if code, _, _ := get("/state"); code != 0 || h.Status().ID != "" || rec.last != nil {
		t.Error("still there after it was ended")
	}
}

func TestHostEndsByItself(t *testing.T) {
	for name, set := range map[string]func(*Host){
		"nobody plays":        func(h *Host) { h.Idle = 40 * time.Millisecond },
		"the display is gone": func(h *Host) { h.Idle = time.Second; h.Alive = func() bool { return false } },
	} {
		rec := &screenRec{}
		h := testHost(rec)
		ended := make(chan struct{})
		h.Ended = func() { close(ended) }
		set(h)
		if err := h.Start("drawing", freeAddr(t), "http://x/"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ended:
			if h.Status().ID != "" || rec.last != nil {
				t.Errorf("%s: the display was not given back", name)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("%s: goes on for ever", name)
		}
	}
}

func TestList(t *testing.T) {
	size := 0
	for _, a := range List() {
		if a.ID == "" || a.Name == "" || a.About == "" || !bytes.HasPrefix(a.Icon, []byte("\x89PNG")) {
			t.Errorf("%+v", a)
		}
		size += len(a.Icon)
	}
	if len(List()) != len(apps) || size > 20<<10 {
		t.Errorf("%d apps, %d bytes of icons to send over Bluetooth", len(List()), size)
	}
}

func TestMonsters(t *testing.T) {
	rec := &screenRec{}
	g := monsters.start(rec.show).(*monsterGame)
	if g.state().(monsterState).Started {
		t.Error("begun before anybody has tapped")
	}
	do(t, g, map[string]any{"do": "start"})
	first := g.state().(monsterState)
	do(t, g, map[string]any{"do": "start"})
	if g.state() != any(first) || !first.Started {
		t.Error("a second phone took the monster away")
	}
	// Swapping goes round in both directions, one part at a time, and is
	// the same scene; a new monster is not, and differs in every part.
	scene := rec.scene()
	for i := 0; i < display.MonsterChoices; i++ {
		do(t, g, map[string]any{"do": "swap", "part": 1, "step": -1})
		if s := g.state().(monsterState); s.Parts[0] != first.Parts[0] || s.Parts[2] != first.Parts[2] || (i < display.MonsterChoices-1) == (s.Parts[1] == first.Parts[1]) {
			t.Fatalf("after %d swaps: %v, was %v", i+1, s.Parts, first.Parts)
		}
	}
	if rec.scene() != scene {
		t.Error("a swap makes the display flash")
	}
	g.paint = func(display.Monster) *image.Gray { return nil }
	for i := 0; i < 199; i++ {
		before := g.m
		do(t, g, map[string]any{"do": "mix"})
		for p := range g.m {
			if g.m[p] == before[p] || g.m[p] < 0 || g.m[p] >= display.MonsterChoices {
				t.Fatalf("mixed %v into %v", before, g.m)
			}
		}
	}
	if rec.scene() == scene {
		t.Error("a new monster is the same scene")
	}
	for _, bad := range []string{`{"do":"swap","part":3,"step":1}`, `{"do":"swap","part":-1,"step":1}`, `{"do":"swap","part":0,"step":7}`, `{"do":"eat"}`, `x`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%s was taken for a move", bad)
		}
	}
	for name, there := range map[string]bool{"0-0.png": true, "2-9.png": true, "3-0.png": false, "0-10.png": false, "0--1.png": false, "cat.png": false, "": false} {
		if (g.file(name) != nil) != there {
			t.Errorf("picture %q: %v", name, !there)
		}
	}
}

func TestPets(t *testing.T) {
	rec := &screenRec{}
	g := pets.start(rec.show).(*petsGame)
	painted := 0
	g.paint = func(m display.Meal) *image.Gray { painted++; return nil }
	st := func() petsState { return g.state().(petsState) }
	act := func(what string) { t.Helper(); do(t, g, map[string]any{"do": what, "turn": st().Turn}) }
	fill := func(n int) {
		t.Helper()
		before := painted
		for range n {
			act("add")
		}
		if painted != before {
			t.Fatal("filling the bowl changes the display")
		}
	}

	last, lastPet, most := 0, "", 0
	for party := range 5 {
		seen := map[string]bool{}
		for range display.Pets {
			act("next")
			s := st()
			if s.Phase != "hungry" || s.Want < 1 || s.Want > 10 || s.Want == last || s.Pet == lastPet || seen[s.Pet] || s.Bowl != 0 {
				t.Fatalf("party %d, after %d and %s: %+v", party, last, lastPet, s)
			}
			if party == 0 && len(seen) < 2 && s.Want > 3 {
				t.Errorf("the first pets want %d", s.Want)
			}
			last, lastPet, seen[s.Pet], most = s.Want, s.Pet, true, max(most, s.Want)
			scene, want := rec.scene(), s.Want

			// The bell does nothing for an empty bowl.
			act("serve")
			if st().Turn != s.Turn {
				t.Error("an empty bowl was served")
			}
			// Too many: it asks for the same again.
			fill(want + 1)
			act("serve")
			if s = st(); s.Last != "many" || s.Want != want || s.Bowl != 0 || s.Phase != "hungry" {
				t.Fatalf("one too many: %+v", s)
			}
			// Too few: it asks for the rest.
			if want > 1 {
				fill(want)
				act("take")
				act("serve")
				if s = st(); s.Last != "few" || s.Want != 1 || s.Asked != want || s.Phase != "hungry" {
					t.Fatalf("one too few: %+v", s)
				}
			}
			if rec.scene() != scene {
				t.Error("a serving that was not right makes the display flash")
			}
			fill(s.Want)
			act("serve")
			if s = st(); s.Phase != "full" || s.Last != "right" || !seen[s.Fed[len(s.Fed)-1]] {
				t.Fatalf("just right: %+v", s)
			}
			if rec.scene() == scene {
				t.Error("a pet that is full is the same scene")
			}
		}
		act("next")
		if s := st(); s.Phase != "party" || len(s.Fed) != s.Total {
			t.Fatalf("all fed: %+v", s)
		}
	}
	if most != 10 {
		t.Errorf("after five parties the most was %d", most)
	}

	// What was meant for the bowl before does not count, and the bowl has
	// a bottom and a brim.
	act("next")
	do(t, g, map[string]any{"do": "add", "turn": st().Turn - 1})
	act("take")
	if st().Bowl != 0 {
		t.Errorf("in the bowl: %d", st().Bowl)
	}
	fill(bowlHolds + 5)
	if st().Bowl != bowlHolds {
		t.Errorf("in the bowl: %d", st().Bowl)
	}
	pet := st().Pet
	act("next")
	if st().Pet != pet {
		t.Error("a hungry pet was skipped")
	}
	for _, bad := range []string{`{"do":"eat"}`, `{}`, `x`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%s was taken for a move", bad)
		}
	}
	for name, there := range map[string]bool{"rabbit-0.png": true, "pony-2.png": true, "carrot.png": true, "rabbit-3.png": false, "lion-0.png": false, "": false} {
		if (g.file(name) != nil) != there {
			t.Errorf("picture %q: %v", name, !there)
		}
	}
}
