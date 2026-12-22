package play

import (
	"math/rand/v2"
	"slices"

	"github.com/ryanzhou/porter/daemon/internal/display"
)

// How the lands of a quest are laid out: at random, and again until
// everything can be got at.

const cols, rows, cells = display.MapCols, display.MapRows, display.MapCells

// setOut makes a new quest for a hero.
func (g *questGame) setOut(hero string) {
	names := slices.DeleteFunc(g.shuffled(display.Animals), func(s string) bool { return s == hero })
	things, asked := g.shuffled(loot), g.shuffled(riddles)
	wanted, inReturn := things[0], things[1]
	// One more lies in each of the first three lands. The baby wants one
	// of them, and the rest is for the feast.
	extra := things[2:5]
	j := &g.j
	*j = journey{Version: journeyVersion, Phase: "walk", Hero: hero, Heroes: j.Heroes, Homes: j.Homes}
	j.People = []person{
		mother:  {Name: "dragon", Land: forest, Done: true},
		first:   {Name: names[0], Land: forest, Wants: wanted, Gives: inReturn},
		second:  {Name: names[1], Land: forest, Wants: inReturn, Gives: "lantern"},
		guide:   {Name: names[2], Land: caves, Riddle: asked[0], Gives: "boat"},
		crab:    {Name: "crab", Land: sea, Riddle: asked[1], Gives: "shell"},
		sailor:  {Name: names[3], Land: sea, Wants: "shell", Gives: "key"},
		doorOne: {Name: "door", Land: castle, Riddle: asked[2]},
		doorTwo: {Name: "door", Land: castle, Riddle: asked[3]},
		baby:    {Name: "baby dragon", Land: castle, Wants: extra[g.rng.IntN(3)]},
	}
	g.scenery = [landCount]*display.Scenery{}
	g.layForest(wanted, extra[0])
	g.layCaves(extra[1])
	g.laySea(extra[2])
	g.layCastle()
	j.At = j.Lands[forest].Left
	for _, l := range j.Lands {
		for _, t := range l.Things {
			j.InAll += b2i(t == "gem")
		}
	}
}

// sketch is a land being laid out.
type sketch struct {
	rng    *rand.Rand
	ground [cells]bool
	things [cells]string
	people map[int]int // who is where
	keep   [cells]bool // squares that have to stay empty
}

func newSketch(rng *rand.Rand, ground bool) *sketch {
	s := &sketch{rng: rng, people: map[int]int{}}
	for c := range s.ground {
		s.ground[c] = ground
	}
	return s
}

// spot finds an empty square for something, among those ok says yes to;
// -1 if there is none.
func (s *sketch) spot(ok func(c int) bool) int {
	for _, c := range s.rng.Perm(cells) {
		if _, taken := s.people[c]; !taken && s.things[c] == "" && !s.keep[c] && ok(c) {
			return c
		}
	}
	return -1
}

// reach is every square one can walk to, and those beside them.
func (s *sketch) reach(from int, water bool) (walked, beside [cells]bool) {
	walked[from], beside[from] = true, true
	for todo := []int{from}; len(todo) > 0; todo = todo[1:] {
		for _, n := range neighbours(todo[0]) {
			beside[n] = true
			_, taken := s.people[n]
			free := s.things[n] == "" || s.things[n] == "gem" || slices.Contains(loot, s.things[n])
			if !walked[n] && !taken && free && (s.ground[n] || water) {
				walked[n] = true
				todo = append(todo, n)
			}
		}
	}
	return walked, beside
}

// whole says whether everything worth going to can be got at.
func (s *sketch) whole(from int, water bool) bool {
	walked, beside := s.reach(from, water)
	for c := range cells {
		_, taken := s.people[c]
		t := s.things[c]
		switch {
		case taken || t == "cave" || t == "castle" || t == "way on" || t == "way back" || t == "whirlpool":
			if !beside[c] {
				return false
			}
		case t == "gem" || slices.Contains(loot, t) || s.keep[c]:
			if !walked[c] {
				return false
			}
		}
	}
	return true
}

// lay puts a finished sketch into the journey. left and right are where
// one arrives.
func (g *questGame) lay(at int, s *sketch, left, right int) {
	l := land{Things: s.things, Left: left, Right: right}
	for _, is := range s.ground {
		if is {
			l.Ground += "."
		} else {
			l.Ground += "#"
		}
	}
	g.j.Lands[at] = l
	for c, p := range s.people {
		g.j.People[p].At = c
	}
}

func anywhere(int) bool { return true }

func (g *questGame) layForest(wanted, extra string) {
	for {
		s := newSketch(g.rng, true)
		left, right := g.rng.IntN(rows)*cols+1, g.rng.IntN(rows)*cols+cols-2
		s.keep[left], s.keep[right] = true, true
		s.people[left-1] = mother
		s.things[right+1] = "cave"
		for i := range 7 {
			s.things[s.spot(anywhere)] = []string{"fir tree", "tree"}[i%2]
		}
		// Not all of it on the doorstep.
		away := func(c int) bool { return c%cols >= 2 }
		s.people[s.spot(away)] = first
		s.people[s.spot(away)] = second
		for _, t := range []string{wanted, extra, "gem", "gem"} {
			s.things[s.spot(away)] = t
		}
		if s.whole(left, false) {
			g.lay(forest, s, left, right)
			return
		}
	}
}

func (g *questGame) layCaves(extra string) {
	for {
		s := newSketch(g.rng, true)
		left, right := g.rng.IntN(rows)*cols+1, g.rng.IntN(rows)*cols+cols-2
		s.keep[left], s.keep[right] = true, true
		s.things[left-1], s.things[right+1] = "way back", "way on"
		for range 7 {
			s.ground[s.spot(func(c int) bool { return s.ground[c] })] = false
		}
		floor := func(c int) bool { return s.ground[c] }
		for range 5 {
			s.things[s.spot(floor)] = "hole"
		}
		far := func(c int) bool { return s.ground[c] && c%cols >= 3 }
		at := s.spot(far)
		if at < 0 {
			continue
		}
		s.people[at] = guide
		for _, t := range []string{extra, "gem", "gem"} {
			if at = s.spot(floor); at < 0 {
				break
			}
			s.things[at] = t
		}
		if at < 0 || !s.whole(left, false) {
			continue
		}
		// The holes are in the way, or there would be nothing to look
		// out for.
		walked, _ := s.reach(left, false)
		near := 0
		for c, t := range s.things {
			if t == "hole" && slices.ContainsFunc(neighbours(c), func(n int) bool { return walked[n] }) {
				near++
			}
		}
		if near < 4 {
			continue
		}
		g.lay(caves, s, left, right)
		l := &g.j.Lands[caves]
		l.Seen[left], l.Seen[left-1] = true, true
		return
	}
}

func (g *questGame) laySea(extra string) {
	for {
		s := newSketch(g.rng, false)
		// The crab lives in a corner behind rocks, where only the
		// whirlpool goes; the castle is in the other corner.
		flip := func(c int) int { return c }
		if g.rng.IntN(2) == 1 {
			flip = func(c int) int { return (rows-1-c/cols)*cols + c%cols }
		}
		at := func(x, y int) int { return flip(y*cols + x) }
		left, right := g.rng.IntN(rows)*cols+1, at(5, 3)
		s.keep[left], s.keep[right] = true, true
		s.things[left-1], s.things[right+1] = "way back", "castle"
		s.ground[left-1], s.ground[left], s.ground[right+1] = true, true, true
		s.things[at(5, 0)] = "whirlpool"
		s.things[at(6, 0)], s.ground[at(6, 0)] = "gem", true
		s.people[at(6, 1)], s.ground[at(6, 1)] = crab, true
		for _, c := range []int{at(4, 0), at(5, 1), at(6, 2)} {
			s.things[c] = "rock"
		}
		open := func(c int) bool { return !s.ground[c] && c%cols >= 1 && c%cols <= 4 }
		s.things[s.spot(open)] = "whirlpool"
		// Two small islands, one with somebody on it.
		for i, n := 0, 0; i < 2; i++ {
			c := s.spot(func(c int) bool {
				return open(c) && c%cols >= 2 && !slices.ContainsFunc(neighbours(c), func(n int) bool { return s.ground[n] })
			})
			if c < 0 {
				break
			}
			s.ground[c] = true
			if i == 0 {
				s.people[c] = sailor
			} else {
				s.things[c] = extra
			}
			// With a beach, if there is room for one.
			if n = s.spot(func(b int) bool { return open(b) && slices.Contains(neighbours(c), b) }); n >= 0 {
				s.ground[n] = true
			}
		}
		if !slices.Contains(s.things[:], extra) {
			continue
		}
		if c := s.spot(open); c >= 0 {
			s.things[c] = "gem"
		}
		for range 2 {
			if c := s.spot(open); c >= 0 {
				s.things[c] = "rock"
			}
		}
		// Everything can be got at from one of the two sides, and the crab
		// from the far one alone.
		near, nearBy := s.reach(left, true)
		far, farBy := s.reach(at(5, 0), true)
		ok := near[right] && !nearBy[at(6, 1)] && farBy[at(6, 1)]
		for c, t := range s.things {
			if t == "gem" || t == extra {
				ok = ok && (near[c] || far[c])
			}
			if t == "castle" || t == "whirlpool" {
				ok = ok && (nearBy[c] || farBy[c])
			}
		}
		pools := 0
		for c, t := range s.things {
			if t != "whirlpool" || c%cols > 4 {
				continue
			}
			pools += b2i(nearBy[c])
			// Whichever side of it one comes out at, it is the open sea.
			out, _ := s.reach(c, true)
			for n := range out {
				ok = ok && (!out[n] || near[n] || n == c)
			}
		}
		for c, p := range s.people {
			if p == sailor {
				ok = ok && nearBy[c]
			}
		}
		if ok && pools == 1 {
			g.lay(sea, s, left, right)
			return
		}
	}
}

func (g *questGame) layCastle() {
	for {
		s := newSketch(g.rng, true)
		left := g.rng.IntN(rows)*cols + 1
		one, two := g.rng.IntN(rows)*cols+2, g.rng.IntN(rows)*cols+5
		for y := range rows {
			s.ground[y*cols+2], s.ground[y*cols+5] = false, false
		}
		s.ground[one], s.ground[two] = true, true
		s.keep[left] = true
		s.things[left-1] = "way back"
		s.people[one], s.people[two], s.people[two+1] = doorOne, doorTwo, baby
		hall := func(c int) bool { return c%cols == 3 || c%cols == 4 }
		s.things[s.spot(hall)] = "chest"
		s.things[s.spot(hall)] = "gem"
		s.things[s.spot(func(c int) bool { return c%cols < 2 })] = "gem"
		// With the doors open everything can be got at.
		delete(s.people, one)
		delete(s.people, two)
		ok := s.whole(left, false)
		s.people[one], s.people[two] = doorOne, doorTwo
		if ok {
			g.lay(castle, s, left, cells-2)
			return
		}
	}
}
