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

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// "Dragon quest": a baby dragon is lost, and somebody has to find it,
// through a forest, dark caves, the sea and a castle. Whoever is met on
// the way needs something, and has something the hero needs. One taps
// where to go on a map on the phone, and the display shows the same map;
// but some of it only the display shows: the way through the caves, and
// the riddles. Nothing is ever lost, and one can go on another day.
//
// Every quest is laid out anew. That it can be finished is what
// TestQuest is for, which plays hundreds of them.

//go:embed quest.html
var questHTML string

var quest = app{
	id: "quest", name: "Dragon quest",
	about: "Bring the lost baby dragon home. Cross the forest, the dark caves and the sea to the castle, help those you meet and solve riddles. You can carry on another day.",
	icon:  func(side int) *image.Gray { return display.AnimalPicture("baby dragon", side) },
	start: func(show screen) session {
		return newQuest(show, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	},
}

const (
	forest = iota
	caves
	sea
	castle
	landCount
)

var landNames = [landCount]string{"forest", "caves", "sea", "castle"}

// tickets are what is needed to get out of a land on the far side.
var tickets = [landCount]string{"lantern", "boat", "key", ""}

// loot is what lies about, and what somebody may want.
var loot = []string{"carrot", "bone", "fish", "strawberry", "apple", "mushroom", "flower", "boot"}

// solid things one cannot walk through.
var solid = []string{"tree", "fir tree", "rock", "chest"}

// land is one map. What is in it is by its square, and people are not
// among it.
type land struct {
	// Ground has a dot for every square there is something to stand on,
	// and a # for the others.
	Ground string
	Things [display.MapCells]string
	// Seen are the squares the phone knows about, where it is dark.
	Seen        [display.MapCells]bool
	Left, Right int // where one arrives, coming from either side
}

// person is somebody, or a door: with a wish or a riddle, and with
// something to give in return.
type person struct {
	Name      string
	Land, At  int
	Wants     string
	Riddle    string
	Gives     string
	Met, Done bool
}

// The people of a quest, in the order in which they have to be helped.
const (
	mother = iota
	first
	second
	guide
	crab
	sailor
	doorOne
	doorTwo
	baby
	peopleCount
)

// journey is all of a quest that is kept.
type journey struct {
	Version int
	Phase   string // "start", "walk", "home"
	Hero    string
	Heroes  []string // to choose from
	Land    int
	At      int
	Lands   [landCount]land
	People  []person
	Bag     []string
	Gems    int
	InAll   int // gems there are
	Homes   int // dragons brought home so far
}

// journeyVersion changes when a journey kept by an older router can no
// longer be gone on with.
const journeyVersion = 1

// talk is what is being said: Kind is "hello", "want", "riddle", "gift",
// "thanks" or "locked".
type talk struct {
	Kind  string `json:"kind"`
	Who   string `json:"who"`
	Thing string `json:"thing"`
	Have  bool   `json:"have"`

	person int
}

type riddle struct {
	kind   string
	about  string   // what to count
	choice []string // on the phone
	answer []string // one after the other
	step   int
	wrong  []string
	paint  func() *image.Gray
	person int
}

type questGame struct {
	show screen
	rng  *rand.Rand
	j    journey

	asleep bool // kept from another day, and not yet woken
	turn   int
	talk   *talk
	riddle *riddle
	note   string
	noted  int
	hint   int // a square to point at, or -1
	visit  int // counts what is a picture of its own on the display

	scenery [landCount]*display.Scenery
	files   map[string][]byte
	changed bool // since it was last kept
	worth   bool // enough to be kept at once
}

func newQuest(show screen, rng *rand.Rand) *questGame {
	g := &questGame{show: show, rng: rng, hint: -1}
	g.j = journey{Version: journeyVersion, Phase: "start"}
	g.choose()
	return g
}

func (g *questGame) page() []byte { return page("Dragon quest", questHTML) }

// choose has other animals offer themselves as heroes.
func (g *questGame) choose() {
	all := g.shuffled(display.Animals)
	slices.SortStableFunc(all, func(a, b string) int {
		return b2i(slices.Contains(g.j.Heroes, a)) - b2i(slices.Contains(g.j.Heroes, b))
	})
	g.j.Heroes = all[:4]
}

func (g *questGame) shuffled(s []string) []string {
	s = slices.Clone(s)
	g.rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
	return s
}

// --- keeping it ------------------------------------------------------------------

func (g *questGame) resume(kept []byte) {
	var j journey
	if json.Unmarshal(kept, &j) != nil || !j.sound() {
		return
	}
	g.j = j
	g.asleep = j.Phase == "walk"
	if j.Phase == "home" {
		// That one is over.
		g.j.Phase = "start"
		g.choose()
	}
}

// sound says whether a journey can be gone on with.
func (j *journey) sound() bool {
	cell := func(i int) bool { return i >= 0 && i < display.MapCells }
	if j.Version != journeyVersion || !slices.Contains([]string{"start", "walk", "home"}, j.Phase) || len(j.Heroes) != 4 || j.Homes < 0 {
		return false
	}
	if j.Phase == "start" {
		return true
	}
	if len(j.People) != peopleCount || j.Land < 0 || j.Land >= landCount || !cell(j.At) || !slices.Contains(display.Animals, j.Hero) {
		return false
	}
	for _, l := range j.Lands {
		if len(l.Ground) != display.MapCells || !cell(l.Left) || !cell(l.Right) {
			return false
		}
	}
	for _, p := range j.People {
		if p.Land < 0 || p.Land >= landCount || !cell(p.At) {
			return false
		}
	}
	return true
}

func (g *questGame) keep(ending bool) []byte {
	if !g.changed || !(ending || g.worth) {
		return nil
	}
	g.changed, g.worth = false, false
	b, _ := json.Marshal(g.j)
	return b
}

// --- what the phone sees ---------------------------------------------------------

type questState struct {
	Phase  string   `json:"phase"` // also "asleep" and "riddle"
	Turn   int      `json:"turn"`
	Heroes []string `json:"heroes"`
	Hero   string   `json:"hero"`
	Homes  int      `json:"homes"`
	Land   string   `json:"land"`
	Visit  int      `json:"visit"`
	At     int      `json:"at"`
	Afloat bool     `json:"afloat"`
	Ground string   `json:"ground"` // "?" is a square in the dark
	Things []string `json:"things"`
	Bag    []string `json:"bag"`
	Gems   int      `json:"gems"`
	InAll  int      `json:"inAll"`
	Hint   int      `json:"hint"`
	Talk   *talk    `json:"talk"`
	Note   string   `json:"note"`
	Noted  int      `json:"noted"`
	Riddle struct {
		Kind    string   `json:"kind"`
		About   string   `json:"about"`
		Choices []string `json:"choices"`
		Wrong   []string `json:"wrong"`
		Picked  []string `json:"picked"`
	} `json:"riddle"`
}

func (g *questGame) state() any {
	j := &g.j
	st := questState{Phase: j.Phase, Turn: g.turn, Heroes: j.Heroes, Hero: j.Hero, Homes: j.Homes, Things: []string{}, Bag: append([]string{}, j.Bag...),
		Gems: j.Gems, InAll: j.InAll, Hint: g.hint, Talk: g.talk, Note: g.note, Noted: g.noted, Visit: g.visit}
	st.Riddle.Choices, st.Riddle.Wrong, st.Riddle.Picked = []string{}, []string{}, []string{}
	if j.Phase != "walk" {
		return st
	}
	l := &j.Lands[j.Land]
	st.Land, st.At, st.Afloat = landNames[j.Land], j.At, j.Land == sea && l.Ground[j.At] == '#'
	ground := []byte(l.Ground)
	for c := range ground {
		thing := g.at(c)
		if !g.known(c) {
			// What is in the dark only the display shows.
			ground[c], thing = '?', ""
		}
		st.Things = append(st.Things, thing)
	}
	st.Ground = string(ground)
	switch r := g.riddle; {
	case g.asleep:
		st.Phase = "asleep"
	case r != nil:
		st.Phase = "riddle"
		st.Riddle.Kind, st.Riddle.About = r.kind, r.about
		st.Riddle.Choices = append(st.Riddle.Choices, r.choice...)
		st.Riddle.Wrong = append(st.Riddle.Wrong, r.wrong...)
		if r.kind == "order" {
			st.Riddle.Picked = append(st.Riddle.Picked, r.answer[:r.step]...)
		}
	}
	return st
}

// at is what is in a square of this land, person or thing.
func (g *questGame) at(c int) string {
	if p := g.who(c); p >= 0 {
		return g.j.People[p].Name
	}
	return g.j.Lands[g.j.Land].Things[c]
}

// who is in a square; -1 for nobody. A door that is open is not there.
func (g *questGame) who(c int) int {
	for i, p := range g.j.People {
		if p.Land == g.j.Land && p.At == c && !(p.Done && p.Name == "door") {
			return i
		}
	}
	return -1
}

func (g *questGame) known(c int) bool {
	return g.j.Land != caves || g.j.Lands[caves].Seen[c]
}

func (g *questGame) file(name string) []byte {
	if name == "sea.png" {
		if g.j.Phase != "walk" {
			return nil
		}
		return g.land(sea).Sticker()
	}
	return sticker(name)
}

// --- what the display shows --------------------------------------------------------

// land is the scenery of one, drawn when it is first needed.
func (g *questGame) land(i int) *display.Scenery {
	if g.scenery[i] == nil {
		var ground [display.MapCells]bool
		for c, r := range g.j.Lands[i].Ground {
			ground[c] = r == '.'
		}
		g.scenery[i] = display.NewScenery(landNames[i], ground)
	}
	return g.scenery[i]
}

func (g *questGame) draw() {
	if g.show == nil {
		return // in a test
	}
	var pic *image.Gray
	switch {
	case g.j.Phase == "start":
		pic = display.AskPicture()
	case g.j.Phase == "home":
		pic = display.HomePicture(g.j.Hero, g.j.Gems, g.j.InAll)
	case g.riddle != nil:
		pic = g.riddle.paint()
	default:
		var things [display.MapCells]string
		for c := range things {
			things[c] = g.at(c)
		}
		pic = g.land(g.j.Land).Picture(things, g.j.Hero, g.j.At)
	}
	g.show(pic, "quest "+strings.Repeat("i", g.visit%8))
}

// --- moves ---------------------------------------------------------------------------

func (g *questGame) move(body []byte) error {
	var m struct {
		Do   string `json:"do"`
		Turn int    `json:"turn"`
		Cell int    `json:"cell"`
		Pick string `json:"pick"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return err
	}
	if !slices.Contains([]string{"hero", "wake", "new", "go", "hint", "close", "give", "riddle", "leave", "answer"}, m.Do) || m.Cell < 0 || m.Cell >= display.MapCells {
		return errors.New("not a move")
	}
	if m.Turn != g.turn {
		return nil
	}
	walking := g.j.Phase == "walk" && !g.asleep
	switch {
	case m.Do == "new":
		if walking {
			return nil
		}
		g.j = journey{Version: journeyVersion, Phase: "start", Heroes: g.j.Heroes, Homes: g.j.Homes}
		g.choose()
		g.asleep, g.talk, g.riddle = false, nil, nil
		g.scene("Who will help the dragon?")
	case m.Do == "hero":
		if g.j.Phase != "start" {
			return nil
		}
		if !slices.Contains(g.j.Heroes, m.Pick) {
			return errors.New("no such hero")
		}
		g.setOut(m.Pick)
		g.scene("")
		g.meet(mother)
	case m.Do == "wake":
		if !g.asleep {
			return nil
		}
		g.asleep = false
		g.scene("There you are again! Tap where you want to go.")
	case !walking:
		return nil
	case g.riddle != nil:
		switch m.Do {
		case "leave":
			g.riddle = nil
			g.scene("Come back when you like.")
		case "answer":
			if !g.answer(m.Pick) {
				return nil
			}
		default:
			return nil
		}
	case g.talk != nil:
		switch t := g.talk; {
		case m.Do == "close":
			g.talk = nil
		case m.Do == "give" && t.Kind == "want" && t.Have:
			g.give(t.person)
		case m.Do == "riddle" && t.Kind == "riddle":
			g.ask(t.person)
		default:
			return nil
		}
	case m.Do == "go":
		g.walk(m.Cell)
	case m.Do == "hint":
		g.point()
		g.turn++
		return nil
	default:
		return nil
	}
	g.hint = -1
	g.turn++
	g.changed = true
	return nil
}

func (g *questGame) say(s string) { g.note = s; g.noted++ }

// scene is a new picture on the display, with something to say.
func (g *questGame) scene(s string) {
	if s != "" {
		g.say(s)
	}
	g.visit++
	g.worth = true
	g.draw()
}

func (g *questGame) has(thing string) bool { return slices.Contains(g.j.Bag, thing) }

// open says whether one can walk over a square, knowing what is there.
func (g *questGame) open(c int) bool {
	thing := g.j.Lands[g.j.Land].Things[c]
	if g.j.Land != sea && g.j.Lands[g.j.Land].Ground[c] == '#' || g.who(c) >= 0 {
		return false
	}
	return thing == "" || thing == "gem" || slices.Contains(loot, thing)
}

func neighbours(c int) []int {
	var out []int
	x, y := c%display.MapCols, c/display.MapCols
	if y > 0 {
		out = append(out, c-display.MapCols)
	}
	if x < display.MapCols-1 {
		out = append(out, c+1)
	}
	if y < display.MapRows-1 {
		out = append(out, c+display.MapCols)
	}
	if x > 0 {
		out = append(out, c-1)
	}
	return out
}

// path is the shortest way to a square over others that are open, and of
// which the hero knows it; nil if there is none.
func (g *questGame) path(to int) []int {
	from := map[int]int{g.j.At: -1}
	for todo := []int{g.j.At}; len(todo) > 0; todo = todo[1:] {
		c := todo[0]
		if c == to {
			var way []int
			for ; from[c] >= 0; c = from[c] {
				way = append(way, c)
			}
			slices.Reverse(way)
			return way
		}
		if c != g.j.At && !(g.known(c) && g.open(c)) {
			continue
		}
		for _, n := range neighbours(c) {
			if _, ok := from[n]; !ok {
				from[n] = c
				todo = append(todo, n)
			}
		}
	}
	return nil
}

func (g *questGame) walk(to int) {
	j := &g.j
	l := &j.Lands[j.Land]
	if to == j.At {
		return
	}
	way := g.path(to)
	if way == nil {
		if !g.known(to) {
			g.say("It is too dark to go that far. One step at a time! The display shows the way.")
		} else {
			g.say("You cannot get there from here.")
		}
		return
	}
	thing, p := l.Things[to], g.who(to)
	wall := j.Land != sea && l.Ground[to] == '#'
	if g.known(to) && p < 0 && (wall || slices.Contains(solid, thing)) {
		switch {
		case wall:
			g.say("That is a wall.")
		default:
			g.say("You cannot walk through " + a(thing) + ".")
		}
		return
	}
	before := j.At
	found := ""
	for _, c := range way[:len(way)-1] {
		found += g.stepOn(c)
	}
	l.Seen[to] = true
	switch {
	case p >= 0:
		if j.At != before {
			g.draw()
		}
		g.meet(p)
		return
	case wall:
		g.say("Bump! That is a wall. Look at the display.")
	case thing == "hole":
		j.At = l.Left
		g.say("Oops, a hole! Up you climb, and out at the start. The display shows where the holes are.")
	case thing == "whirlpool":
		for c, t := range l.Things {
			if t == "whirlpool" && c != to {
				j.At = c
				break
			}
		}
		g.say("Whoosh! Round and round, and out at the other end.")
	case to == l.Right+1 && j.Land < castle:
		if t := tickets[j.Land]; !g.has(t) {
			if j.At != before {
				g.draw()
			}
			g.talk = &talk{Kind: "locked", Who: thing, Thing: t, person: -1}
			g.say(map[string]string{
				"lantern": "It is much too dark in there. You need a lantern. Who could have one?",
				"boat":    "That is the sea! You need a boat. Who could have one?",
				"key":     "The castle is locked. You need a key. Who could have one?",
			}[t])
			return
		}
		j.Land++
		j.At = j.Lands[j.Land].Left
		g.arrive()
		return
	case to == l.Left-1 && j.Land > forest:
		j.Land--
		j.At = j.Lands[j.Land].Right
		g.arrive()
		return
	default:
		if found += g.stepOn(to); found != "" {
			g.say(strings.TrimSpace(found))
			g.worth = true
		}
	}
	g.draw()
}

// stepOn goes to a square, picks up what is there, and says so.
func (g *questGame) stepOn(c int) string {
	l := &g.j.Lands[g.j.Land]
	g.j.At, l.Seen[c] = c, true
	thing := l.Things[c]
	if thing == "" {
		return ""
	}
	l.Things[c] = ""
	if thing == "gem" {
		g.j.Gems++
		return "A gem! "
	}
	g.j.Bag = append(g.j.Bag, thing)
	return "You found " + a(thing) + "! "
}

func (g *questGame) arrive() {
	l := &g.j.Lands[g.j.Land]
	l.Seen[g.j.At] = true
	for _, n := range neighbours(g.j.At) {
		if strings.HasPrefix(l.Things[n], "way ") {
			l.Seen[n] = true
		}
	}
	g.scene([]string{"The forest.", "The caves. It is dark! Only the display shows the way. Mind the holes!", "The sea! Your boat takes you everywhere.", "The castle! The baby dragon must be here."}[g.j.Land])
}

func (g *questGame) meet(p int) {
	who := &g.j.People[p]
	who.Met = true
	g.worth = true
	t := &talk{Who: who.Name, Thing: who.Wants, Have: who.Wants != "" && g.has(who.Wants), person: p}
	g.talk = t
	switch {
	case p == mother:
		t.Kind, t.Thing = "hello", g.j.People[baby].Wants
		g.say("My baby is lost! Please find it. It likes nothing better than " + a(t.Thing) + ".")
	case who.Done:
		t.Kind, t.Thing = "thanks", ""
		g.say("Thank you for your help!")
	case who.Riddle != "":
		t.Kind = "riddle"
		if who.Name == "door" {
			g.say("A door with a riddle! Can you solve it?")
		} else {
			g.say("Hello, " + g.j.Hero + "! Solve my riddle, and I will give you something.")
		}
	case p == baby:
		t.Kind = "want"
		if t.Have {
			g.say("It is the baby dragon! It is hungry. You have " + a(t.Thing) + " for it!")
		} else {
			g.say("It is the baby dragon! It is hungry, and would like " + a(t.Thing) + ".")
		}
	default:
		t.Kind = "want"
		if t.Have {
			g.say("Oh, you have " + a(t.Thing) + "! May I have it?")
		} else {
			g.say("I would so like to have " + a(t.Thing) + ". Can you find one?")
		}
	}
}

// give hands over what somebody wants.
func (g *questGame) give(p int) {
	i := slices.Index(g.j.Bag, g.j.People[p].Wants)
	g.j.Bag = slices.Delete(g.j.Bag, i, i+1)
	g.helped(p)
}

func (g *questGame) helped(p int) {
	who := &g.j.People[p]
	who.Done = true
	g.worth = true
	g.talk = nil
	if p == baby {
		g.j.Phase = "home"
		g.j.Homes++
		g.scene("Yum! And now the baby dragon flies you home. You did it!")
		return
	}
	if who.Gives == "" {
		g.say("The door is open!")
		return
	}
	g.j.Bag = append(g.j.Bag, who.Gives)
	g.talk = &talk{Kind: "gift", Who: who.Name, Thing: who.Gives, person: p}
	line := "Thank you! Here is " + a(who.Gives) + " for you."
	if p == guide {
		// The way back is not to be a labour.
		for c := range g.j.Lands[caves].Seen {
			g.j.Lands[caves].Seen[c] = true
		}
		line += " And I will light up the caves for you."
	}
	g.say(line)
}

// goal is where the quest goes on: the person to see next, or the thing
// to get for them, and the land that is in.
func (g *questGame) goal() (in, at int, what string) {
	for i := first; i < peopleCount; i++ {
		p := &g.j.People[i]
		if p.Done {
			continue
		}
		if p.Met && p.Wants != "" && !g.has(p.Wants) {
			for l := range g.j.Lands {
				if c := slices.Index(g.j.Lands[l].Things[:], p.Wants); c >= 0 {
					return l, c, "Look for " + a(p.Wants) + "."
				}
			}
		}
		if p.Met && p.Wants != "" {
			return p.Land, p.At, "Take the " + p.Wants + " to the " + p.Name + "."
		}
		if p.Name == "door" {
			return p.Land, p.At, "Go to the door."
		}
		return p.Land, p.At, "Somebody needs you. Go and see the " + p.Name + "."
	}
	return g.j.Land, g.j.At, ""
}

// point is the hint: the square to go to now.
func (g *questGame) point() {
	in, at, what := g.goal()
	l := &g.j.Lands[g.j.Land]
	switch {
	case in > g.j.Land:
		at, what = l.Right+1, map[int]string{caves: "Go on into the caves.", sea: "Go on to the sea.", castle: "Go on to the castle."}[g.j.Land+1]
	case in < g.j.Land:
		if at, what = l.Left-1, what+" Go back to the "+landNames[g.j.Land-1]+"."; g.j.Land-1 != in {
			what = "You need something from the " + landNames[in] + ". Go back that way."
		}
	}
	if g.j.Land == sea && g.path(at) == nil {
		for _, c := range g.around() {
			if l.Things[c] == "whirlpool" {
				at, what = c, "There is no way round the rocks. But what does the whirlpool do?"
				break
			}
		}
	}
	if g.j.Land == caves && !g.known(at) {
		what += " Look at the display: it shows the way."
	}
	g.hint = at
	g.say(what)
}

// around are all the squares the hero can get to, or at.
func (g *questGame) around() []int {
	var out []int
	for c := range display.MapCells {
		if c != g.j.At && g.path(c) != nil {
			out = append(out, c)
		}
	}
	return out
}

// a puts the article before a thing.
func a(thing string) string {
	if strings.ContainsRune("aeiou", rune(thing[0])) {
		return "an " + thing
	}
	return "a " + thing
}

// --- the riddles -----------------------------------------------------------------------

var riddles = []string{"count", "next", "order", "shadow", "ropes"}

// countable can be told apart when small, and are many with an s.
var countable = []string{"cat", "dog", "pig", "frog", "owl", "penguin", "cow", "apple", "rocket", "car", "carrot", "key"}

// shadowy have a shadow of their own.
var shadowy = []string{"cat", "rabbit", "pig", "elephant", "frog", "castle", "windmill", "rocket", "car", "dinosaur", "key", "boot", "crab", "apple", "carrot", "fish", "bone", "house", "tree", "fir tree", "mushroom"}

// ask puts a riddle on the display. It is another one each time, a
// little harder the further one is, and the more dragons are home.
func (g *questGame) ask(p int) {
	who := g.j.People[p]
	hard := g.j.Homes + b2i(p > guide) + b2i(p > crab)
	r := &riddle{kind: who.Riddle, person: p}
	things := g.shuffled(countable)
	say := ""
	switch r.kind {
	case "count":
		n := min(3+hard/2+g.rng.IntN(3), 9)
		r.about = things[0]
		var all []string
		for range n {
			all = append(all, r.about)
		}
		for i := range min(2+hard, 14-n) {
			all = append(all, things[1+i%2])
		}
		for len(all) < 15 {
			all = append(all, "")
		}
		all = g.shuffled(all)
		r.paint = func() *image.Gray { return display.CountPicture(all) }
		low := n - 1 - g.rng.IntN(2)
		for i := range 4 {
			r.choice = append(r.choice, strconv.Itoa(low+i))
		}
		r.answer = []string{strconv.Itoa(n)}
		say = "How many " + r.about + "s are there on the display?"
	case "next":
		by := []string{"AB", "AB", "AAB", "ABB", "ABC"}[g.rng.IntN(min(3+hard, 5))]
		var row []string
		for i := range 6 {
			row = append(row, things[by[i%len(by)]-'A'])
		}
		r.paint = func() *image.Gray { return display.NextPicture(row[:5]) }
		r.choice, r.answer = g.shuffled(things[:3]), row[5:]
		say = "Look at the display. What comes next?"
	case "order":
		row := things[:min(3+hard/2, 5)]
		r.paint = func() *image.Gray { return display.OrderPicture(row) }
		r.answer = row
		for r.choice = g.shuffled(row); slices.Equal(r.choice, row); {
			r.choice = g.shuffled(row)
		}
		say = "Look at the display, and tap them in the same order."
	case "shadow":
		s := g.shuffled(shadowy)
		r.answer, r.choice = s[:1], g.shuffled(s[:4])
		r.paint = func() *image.Gray { return display.ShadowPicture(r.answer[0]) }
		say = "Look at the shadow on the display. What is it?"
	case "ropes":
		n := 3 + b2i(hard >= 2)
		row, places := things[:n], []int{0, 1, 2, 3}[:n]
		stage := func(from []int) []int {
			for {
				to := slices.Clone(places)
				g.rng.Shuffle(n, func(i, j int) { to[i], to[j] = to[j], to[i] })
				if display.RopesClear(from, to) && !slices.Equal(from, to) {
					return to
				}
			}
		}
		mid := stage(places)
		end := stage(mid)
		tied := g.rng.IntN(n)
		r.paint = func() *image.Gray { return display.RopesPicture(row, mid, end, tied) }
		r.answer, r.choice = row[tied:tied+1], row
		say = "Look at the ropes on the display. Who has the rope to the gem?"
	}
	g.riddle, g.talk = r, nil
	g.scene(say)
}

// answer is one tap at a riddle; false if it counts for nothing.
func (g *questGame) answer(pick string) bool {
	r := g.riddle
	if !slices.Contains(r.choice, pick) || slices.Contains(r.wrong, pick) || slices.Contains(r.answer[:r.step], pick) {
		return false
	}
	if pick != r.answer[r.step] {
		if r.kind == "order" {
			r.step = 0
			g.say("Not quite. Look at the display, and start again with the first one.")
			return true
		}
		r.wrong = append(r.wrong, pick)
		g.say("Not that one. Look at the display again!")
		return true
	}
	if r.step++; r.step < len(r.answer) {
		return true
	}
	g.riddle = nil
	g.helped(r.person)
	g.scene("Right! " + g.note)
	return true
}
