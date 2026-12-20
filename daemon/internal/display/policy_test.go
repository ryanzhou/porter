package display

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) at(d time.Duration) time.Time { c.t = c.t.Add(d); return c.t }

func TestPolicyFirstPictureIsFull(t *testing.T) {
	p, c := NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	if a, _ := p.Decide(c.t, true, "a"); a != Full {
		t.Fatalf("first picture: %v", a)
	}
	p.Done(c.t, Full, "a")
	if a, next := p.Decide(c.at(time.Second), false, "a"); a != None || !next.Equal(c.t.Add(24*time.Hour-time.Second)) {
		t.Errorf("nothing changed: %v, next %v", a, next)
	}
}

// A change that matters waits for things to settle, and a reconnect that
// passes through several states flashes once.
func TestPolicyDebounce(t *testing.T) {
	p, c := NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "online")
	c.at(10 * time.Minute)
	if a, next := p.Decide(c.t, true, "connecting"); a != None || !next.Equal(c.t.Add(3*time.Second)) {
		t.Fatalf("a change: %v, next %v", a, next)
	}
	c.at(time.Second)
	if a, next := p.Decide(c.t, true, "no internet"); a != None || !next.Equal(c.t.Add(3*time.Second)) {
		t.Fatalf("another change: %v, next %v", a, next)
	}
	c.at(time.Second)
	if a, _ := p.Decide(c.t, true, "online2"); a != None {
		t.Fatalf("a third: %v", a)
	}
	if a, _ := p.Decide(c.at(3*time.Second), true, "online2"); a != Full {
		t.Fatalf("settled: %v", a)
	}
	p.Done(c.t, Full, "online2")

	// Back where it was before it could be shown: numbers at most.
	c.at(5 * time.Minute)
	p.Decide(c.t, true, "flap")
	if a, _ := p.Decide(c.at(time.Second), true, "online2"); a != Fast {
		t.Errorf("a change that went away again: %v", a)
	}
}

// Something that never settles is shown all the same.
func TestPolicyMaxWait(t *testing.T) {
	p, c := NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "a")
	c.at(time.Hour)
	var a Action
	for i := 0; i < 30 && a == None; i++ {
		a, _ = p.Decide(c.at(time.Second), true, string(rune('b'+i%2)))
	}
	if a != Full || c.t.Sub(time.Unix(1_800_000_000, 0).Add(time.Hour)) > 21*time.Second {
		t.Errorf("%v after %v", a, c.t.Sub(time.Unix(1_800_000_000, 0)))
	}
}

// Numbers: a fast refresh at most once a minute; after ten of them, or
// half an hour, a full one; and a full one every day regardless.
func TestPolicyNumbers(t *testing.T) {
	p, c := NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "k")
	if a, next := p.Decide(c.at(10*time.Second), true, "k"); a != None || !next.Equal(c.t.Add(50*time.Second)) {
		t.Fatalf("numbers within the minute: %v, next %v", a, next)
	}
	fasts := 0
	for i := 0; i < 12; i++ {
		a, _ := p.Decide(c.at(time.Minute), true, "k")
		if a == Full {
			if fasts != 10 {
				t.Fatalf("full after %d fast refreshes", fasts)
			}
			p.Done(c.t, a, "k")
			fasts = 0
			continue
		}
		if a != Fast {
			t.Fatalf("numbers after a minute: %v", a)
		}
		p.Done(c.t, a, "k")
		fasts++
	}

	// Half an hour since the last full refresh.
	p, c = NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "k")
	p.Done(c.at(5*time.Minute), Fast, "k")
	if a, _ := p.Decide(c.at(26*time.Minute), true, "k"); a != Full {
		t.Errorf("31 minutes after a full refresh: %v", a)
	}

	// A day.
	p, c = NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "k")
	if a, _ := p.Decide(c.at(24*time.Hour), false, "k"); a != Full {
		t.Errorf("a day without a change: %v", a)
	}
}

func TestPolicyForget(t *testing.T) {
	p, c := NewPolicy(), &clock{time.Unix(1_800_000_000, 0)}
	p.Done(c.t, Full, "k")
	p.Forget()
	if a, _ := p.Decide(c.at(time.Second), true, "k"); a != Full {
		t.Errorf("after the panel came back: %v", a)
	}
}
