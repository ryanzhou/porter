package display

import "time"

// Action is what to do to the panel.
type Action int

const (
	None Action = iota
	Fast
	Full
)

// Policy decides when the panel is refreshed. E-paper wears with every
// refresh and a full one makes the panel flash, so nothing is sent unless
// something visible changed. A change that matters (another state,
// source, VPN, join code or screen) is shown with a full refresh, once
// things have settled: a reconnect passes through several states in a
// few seconds and would otherwise flash for each. Numbers that change
// are shown with a fast refresh, at most once a minute. Fast refreshes
// leave faint traces of the pictures before, so after a number of them,
// or after a while, the next refresh is a full one, and the panel is
// refreshed fully once a day whatever happens.
//
// While somebody is playing (see Live) the panel answers every move at
// once instead: for the minutes that takes, waiting would be the greater
// evil.
type Policy struct {
	// Settle is how long a change that matters has to stay before it is
	// shown, and MaxWait how long it waits at most while things keep
	// changing.
	Settle, MaxWait time.Duration
	// FastGap is the least time between refreshes for numbers.
	FastGap time.Duration
	// MaxFast fast refreshes, or FullAge since the last full one, and
	// the next is full; Daily is the longest the panel goes without one.
	MaxFast int
	FullAge time.Duration
	Daily   time.Duration
	// LiveFast is MaxFast while somebody is playing.
	LiveFast int

	shown    bool
	shownKey string
	lastFull time.Time
	last     time.Time
	fasts    int
	// pending is a change that matters, waiting to settle: since when
	// there has been one, and since when it has been this one.
	pending      string
	pendingSince time.Time
	keySince     time.Time
}

// NewPolicy returns the policy the router uses.
func NewPolicy() *Policy {
	return &Policy{Settle: 3 * time.Second, MaxWait: 20 * time.Second, FastGap: time.Minute,
		MaxFast: 10, FullAge: 30 * time.Minute, Daily: 24 * time.Hour, LiveFast: 20}
}

// Decide says what to do now, given whether the picture differs from
// the one on the panel and what about it matters (Model.Significant),
// and when to ask again if nothing else happens (zero: no need).
func (p *Policy) Decide(now time.Time, changed bool, key string) (Action, time.Time) {
	if !p.shown || now.Sub(p.lastFull) >= p.Daily {
		return Full, time.Time{}
	}
	daily := p.lastFull.Add(p.Daily)
	if !changed {
		p.pending, p.pendingSince = "", time.Time{}
		return None, daily
	}
	if key != p.shownKey {
		if key != p.pending {
			p.pending, p.keySince = key, now
			if p.pendingSince.IsZero() {
				p.pendingSince = now
			}
		}
		due := p.keySince.Add(p.Settle)
		if limit := p.pendingSince.Add(p.MaxWait); limit.Before(due) {
			due = limit
		}
		if now.Before(due) {
			return None, due
		}
		return Full, time.Time{}
	}
	// Only numbers changed (a change that matters may have come and gone
	// again meanwhile).
	p.pending, p.pendingSince = "", time.Time{}
	if next := p.last.Add(p.FastGap); now.Before(next) {
		return None, next
	}
	if p.fasts >= p.MaxFast || now.Sub(p.lastFull) >= p.FullAge {
		return Full, time.Time{}
	}
	return Fast, time.Time{}
}

// Live is Decide while an app has the display: another scene is a full
// refresh, any other change a fast one, and neither waits.
func (p *Policy) Live(now time.Time, changed bool, key string) (Action, time.Time) {
	switch {
	case !p.shown || (changed && key != p.shownKey):
		return Full, time.Time{}
	case !changed:
		return None, p.lastFull.Add(p.Daily)
	case p.fasts >= p.LiveFast:
		return Full, time.Time{}
	}
	return Fast, time.Time{}
}

// Done records a refresh that was made.
func (p *Policy) Done(now time.Time, a Action, key string) {
	p.shown, p.shownKey, p.last = true, key, now
	p.pending, p.pendingSince = "", time.Time{}
	if a == Full {
		p.lastFull, p.fasts = now, 0
	} else {
		p.fasts++
	}
}

// Forget is for a panel whose picture is not known: the next refresh is
// a full one.
func (p *Policy) Forget() {
	p.shown, p.shownKey, p.fasts = false, "", 0
	p.pending, p.pendingSince = "", time.Time{}
}
