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
	"strconv"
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

// Every island can be searched to the end, and whoever follows the
// footprints is led to the key and the chest.
func TestIsland(t *testing.T) {
	rec := &screenRec{}
	g := island.start(rec.show).(*islandGame)
	st := func() islandState { return g.state().(islandState) }
	dig := func(c int) { t.Helper(); do(t, g, map[string]any{"do": "dig", "cell": c, "round": st().Round}) }
	dig(9)
	if st().Phase != "start" {
		t.Fatal("dug before there was an island")
	}
	lockedFirst := 0
	for n := range 60 {
		do(t, g, map[string]any{"do": "next", "round": st().Round})
		s := st()
		marks, land := 0, 0
		for i := range s.Land {
			if s.Marks[i] != "" {
				marks++
				if !s.Land[i] {
					t.Fatal("a landmark at sea")
				}
				dig(i)
			}
			if s.Land[i] {
				land++
			} else {
				dig(i)
			}
		}
		if s = st(); marks != len(landmarks) || land < 18 || !onePiece(s.Land) || s.Dug != [display.MapCells]string{} || s.Phase != "key" || s.Key || s.Chest {
			t.Fatalf("a new island: %+v", s)
		}
		if g.key == g.chest || !g.land[g.key] || !g.land[g.chest] || g.marks[g.key] != "" || g.marks[g.chest] != "" {
			t.Fatalf("hidden in %d and %d", g.key, g.chest)
		}
		scene := rec.scene()
		digs := 0
		for _, c := range g.rng.Perm(display.MapCells) {
			before := st()
			target := g.key
			if before.Phase == "chest" {
				target = g.chest
			}
			if !before.Land[c] || before.Marks[c] != "" || before.Dug[c] != "" {
				continue
			}
			dig(c)
			digs++
			s = st()
			if s.Last.Cell != c || s.Last.What == "" || s.Last.What != s.Dug[c] {
				t.Fatalf("dug at %d: %+v", c, s.Last)
			}
			if before.Phase == "key" {
				target = g.key
			}
			if digs == 1 && (c == g.key || s.Phase != "key") {
				t.Error("the key was under the first square")
			}
			if digs == 1 && c != g.chest && s.Dug[c] != display.Footprints(heading(c, target)) {
				t.Errorf("the first find is %s", s.Dug[c])
			}
			if s.Phase == "found" {
				break
			}
			if (rec.scene() != scene) != (before.Phase != s.Phase) {
				t.Error("the display flashes for a hole, or not for the key")
			}
			scene = rec.scene()
			if s.Phase == "key" && s.Chest {
				lockedFirst++
			}
			// Footprints on the map always lead to what is looked for now.
			for i, what := range s.Dug {
				if len(what) == len("footprints-0") && what[:10] == "footprints" {
					want := g.key
					if s.Phase == "chest" {
						want = g.chest
					}
					if what != display.Footprints(heading(i, want)) {
						t.Fatalf("%s at %d leads astray", what, i)
					}
				}
			}
		}
		if s = st(); s.Phase != "found" || s.Found != n+1 || !s.Key || !s.Chest {
			t.Fatalf("searched everywhere: %+v", s)
		}
	}
	if lockedFirst == 0 {
		t.Error("never came upon the locked chest first")
	}
	for from, want := range map[[2]int]int{{8, 1}: 0, {8, 2}: 1, {8, 9}: 2, {8, 16}: 3, {8, 15}: 4, {8, 14}: 5, {8, 7}: 6, {8, 0}: 7, {0, 6}: 2, {0, 13}: 2} {
		if got := heading(from[0], from[1]); got != want {
			t.Errorf("from %d to %d: %d, not %d", from[0], from[1], got, want)
		}
	}
	for _, bad := range []string{`{"do":"dig","cell":28}`, `{"do":"dig","cell":-1}`, `{"do":"sink"}`, `x`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%s was taken for a move", bad)
		}
	}
	for _, name := range append(append([]string{"key", "chest", "treasure", "hole", "map7", "footprints-7"}, landmarks...), junk...) {
		if g.file(name+".png") == nil {
			t.Errorf("no picture of %q", name)
		}
	}
	if g.file("unicorn.png") != nil || g.file("cat") != nil {
		t.Error("a picture there is none of")
	}
}

func TestTown(t *testing.T) {
	keptTown = display.Town{}
	rec := &screenRec{}
	g := town.start(rec.show).(*townGame)
	st := func() townState { return g.state().(townState) }
	do(t, g, map[string]any{"do": "show"})
	scene := rec.scene()
	for i, p := range buildings {
		do(t, g, map[string]any{"do": "build", "cell": i, "piece": p})
		if g.file(p+".png") == nil && p != "road" {
			t.Errorf("no picture of %q", p)
		}
	}
	if s := st(); s.Town[2] != "house" || s.Roads[0] != 2 || s.Roads[1] != 8 || s.Roads[2] != -1 || rec.scene() != scene || g.hung() {
		t.Errorf("built: %+v", s)
	}
	do(t, g, map[string]any{"do": "hang"})
	if !g.hung() || rec.scene() == scene {
		t.Error("not hung up")
	}
	// Started again, it is still there, and building goes on.
	g = town.start(rec.show).(*townGame)
	if s := st(); s.Town[4] != "castle" || s.Hung {
		t.Errorf("after a break: %+v", s)
	}
	do(t, g, map[string]any{"do": "hang"})
	do(t, g, map[string]any{"do": "build", "cell": 2, "piece": ""})
	if s := st(); s.Town[2] != "" || s.Hung {
		t.Errorf("taken down and changed: %+v", s)
	}
	do(t, g, map[string]any{"do": "new"})
	if st().Town != (display.Town{}) {
		t.Error("a new town is not empty")
	}
	for _, bad := range []string{`{"do":"build","cell":28,"piece":"car"}`, `{"do":"build","cell":-1}`, `{"do":"build","cell":1,"piece":"prison"}`, `{"do":"burn"}`, `x`} {
		if g.move([]byte(bad)) == nil {
			t.Errorf("%s was taken for a move", bad)
		}
	}
	for name, there := range map[string]bool{"road-0.png": true, "road-15.png": true, "road-16.png": false, "road--1.png": false, "road-x.png": false} {
		if (g.file(name) != nil) != there {
			t.Errorf("picture %q: %v", name, !there)
		}
	}
}

// A picture that is hung up stays when nobody plays.
func TestHungPictureStays(t *testing.T) {
	keptTown = display.Town{}
	rec := &screenRec{}
	h := testHost(rec)
	h.Idle = 80 * time.Millisecond
	if err := h.Start("town", freeAddr(t), "http://x/"); err != nil {
		t.Fatal(err)
	}
	defer h.Stop()
	h.mu.Lock()
	do(t, h.run.s, map[string]any{"do": "hang"})
	h.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	if h.Status().ID != "town" {
		t.Fatal("the picture was taken down")
	}
	h.mu.Lock()
	do(t, h.run.s, map[string]any{"do": "build", "cell": 0, "piece": "car"})
	h.mu.Unlock()
	for range 100 {
		if h.Status().ID == "" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("goes on for ever")
}

func TestMissing(t *testing.T) {
	rec := &screenRec{}
	g := missing.start(rec.show).(*missingGame)
	var shown []string
	g.paint = func(things []string) *image.Gray { shown = slices.Clone(things); return nil }
	st := func() missingState { return g.state().(missingState) }
	act := func(what, thing string) {
		t.Helper()
		do(t, g, map[string]any{"do": what, "thing": thing, "turn": st().Turn})
	}
	most, strangers := 0, 0
	for range 4 {
		for range perParty {
			last := g.things
			act("next", "")
			before := shown
			s := st()
			if s.Phase != "look" || s.Count != len(before) || len(before) < 3 || len(before) > 6 || len(s.Choices) != 0 || s.Gone != "" {
				t.Fatalf("to look at: %+v, %v", s, before)
			}
			if len(last) > 0 && slices.Contains(last, before[0]) {
				t.Errorf("%s was there just now", before[0])
			}
			most = max(most, len(before))
			act("ready", "")
			s = st()
			// What is gone is what was there and is not now.
			gone := slices.DeleteFunc(slices.Clone(before), func(x string) bool { return slices.Contains(shown, x) })
			if len(gone) != 1 || !slices.Contains(s.Choices, gone[0]) || s.Gone != "" || len(s.Choices) != min(len(before), choices) {
				t.Fatalf("%v, then %v: %+v", before, shown, s)
			}
			act("again", "")
			if !slices.Equal(shown, before) {
				t.Error("something else to look at again")
			}
			act("ready", "")
			for _, c := range s.Choices {
				if c == gone[0] {
					continue
				}
				act("guess", c)
				w := st()
				if w.Phase != "gone" || !slices.Contains(w.Wrong, c) || w.Still[len(w.Still)-1] != slices.Contains(before, c) {
					t.Fatalf("a wrong guess: %+v", w)
				}
				if !slices.Contains(before, c) {
					strangers++
				}
			}
			act("guess", gone[0])
			if s = st(); s.Phase != "found" || s.Gone != gone[0] {
				t.Fatalf("a right guess: %+v", s)
			}
		}
		act("next", "")
		if s := st(); s.Phase != "party" || len(s.Found) != perParty {
			t.Fatalf("all found: %+v", s)
		}
	}
	if most != 6 || strangers == 0 {
		t.Errorf("at most %d things, %d that were never there", most, strangers)
	}
	for _, x := range memorable {
		if g.file(x+".png") == nil {
			t.Errorf("no picture of %q", x)
		}
	}
	act("next", "")
	act("ready", "")
	if g.move([]byte(`{"do":"guess","thing":"unicorn","turn":`+strconv.Itoa(st().Turn)+`}`)) == nil || g.move([]byte(`{"do":"cheat","turn":`+strconv.Itoa(st().Turn)+`}`)) == nil {
		t.Error("not a move, and taken for one")
	}
}
