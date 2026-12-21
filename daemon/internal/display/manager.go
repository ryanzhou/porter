package display

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"sync"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/epd"
)

// Panel is a connected panel.
type Panel interface {
	Full(frame []byte) error
	Fast(before, frame []byte) error
	Close()
}

// Status is the display as the router's status reports it: present
// false and nothing else while there is none.
type Status struct {
	Present bool   `json:"present"`
	Model   string `json:"model,omitempty"`
	// Refreshed is when the picture last changed (unix time).
	Refreshed int64  `json:"refreshed,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Manager runs the display in a goroutine of its own, fed with models
// by the control loop, which it never makes wait: finding the panel,
// drawing and refreshing all happen here.
type Manager struct {
	Log *slog.Logger
	// Open looks for a panel and returns nil, nil when there is none.
	Open func() (Panel, error)
	// OnChange is told when Status changes in a way the app should hear
	// of: a panel found or lost, an error.
	OnChange func()
	// Look is how often to look for a panel while there is none.
	Look   time.Duration
	Policy *Policy
	// Freeze is how long a farewell stays on the panel before anything
	// else may be drawn: long enough for the router to have gone, short
	// enough that a restart that did not happen is not left announced.
	Freeze time.Duration
	Now    func() time.Time

	mu      sync.Mutex
	model   *Model
	play    *Model // what an app shows in its place; nil for none
	flip    bool
	status  Status
	onPanel *image.Gray // what the panel shows; nil when not known
	wake    chan struct{}
	reqs    chan request
	once    sync.Once
}

type request struct {
	full     bool   // a full refresh now (display.refresh)
	farewell *Model // the last picture
	done     chan struct{}
}

// NewManager returns a manager for the panel wired to this Pi.
func NewManager(log *slog.Logger, onChange func()) *Manager {
	return &Manager{Log: log, Open: openHardware, OnChange: onChange, Look: 3 * time.Minute,
		Policy: NewPolicy(), Freeze: 3 * time.Minute, Now: time.Now}
}

func (m *Manager) init() {
	m.once.Do(func() {
		m.wake = make(chan struct{}, 1)
		m.reqs = make(chan request)
	})
}

// hardware is a panel wired to this Pi.
type hardware struct {
	hw *epd.Hardware
	*epd.Panel
}

func (h hardware) Close() { h.hw.Close() }

func openHardware() (Panel, error) {
	hw, err := epd.Open()
	if errors.Is(err, epd.ErrAbsent) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := hw.Panel()
	found, err := p.Detect()
	if !found {
		hw.Close()
		return nil, err
	}
	return hardware{hw: hw, Panel: p}, nil
}

// Update hands over the model to show and whether the panel is mounted
// upside down. It never waits.
func (m *Manager) Update(model Model, flip bool) {
	m.init()
	m.mu.Lock()
	m.model, m.flip = &model, flip
	m.mu.Unlock()
	m.nudge()
}

func (m *Manager) nudge() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Play shows an app's picture in place of the status, or with nil the
// status again. The picture must not be changed afterwards. Like Update,
// it never waits; of pictures that come faster than the panel can show
// them, the last one counts.
func (m *Manager) Play(picture *image.Gray, scene string) {
	m.init()
	m.mu.Lock()
	m.play = nil
	if picture != nil {
		m.play = &Model{Screen: Play, Picture: picture, Scene: scene}
	}
	m.mu.Unlock()
	m.nudge()
}

// current is what to show, with m.mu held: an app's picture if there is
// one, except that pairing a phone and installing an update are not to
// be missed.
func (m *Manager) current() *Model {
	if m.play != nil && (m.model == nil || (m.model.Screen != Pairing && m.model.Screen != Updating)) {
		return m.play
	}
	return m.model
}

// Status says whether there is a display and how it is doing.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Refresh asks for a full refresh now, to clear what earlier pictures
// left. It reports whether there is a panel to refresh.
func (m *Manager) Refresh() bool {
	m.init()
	if !m.Status().Present {
		return false
	}
	select {
	case m.reqs <- request{full: true}:
	case <-time.After(time.Second):
		// Busy refreshing already, which clears the panel as well.
	}
	return true
}

// Farewell draws the last picture before the router turns off or
// restarts, and waits for it to be on the panel, for at most the time
// given. Nothing else is drawn after it.
func (m *Manager) Farewell(model Model, limit time.Duration) {
	m.init()
	if !m.Status().Present {
		return
	}
	done := make(chan struct{})
	timeout := time.After(limit)
	select {
	case m.reqs <- request{farewell: &model, done: done}:
	case <-timeout:
		return
	}
	select {
	case <-done:
	case <-timeout:
	}
}

// Preview is the picture as a PNG: what is on the panel, or, with none,
// what would be.
func (m *Manager) Preview() []byte {
	m.mu.Lock()
	img, model := m.onPanel, m.current()
	m.mu.Unlock()
	if img == nil {
		if model == nil {
			model = &Model{Screen: Main}
		}
		img = Render(model, m.Now())
	}
	return EncodePNG(img)
}

// EncodePNG writes a picture as a PNG of one bit per pixel: a few
// kilobytes.
func EncodePNG(img *image.Gray) []byte {
	pal := image.NewPaletted(img.Bounds(), color.Palette{color.Black, color.White})
	for i, v := range img.Pix {
		if v >= 0x80 {
			pal.Pix[i] = 1
		}
	}
	var b bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, pal)
	return b.Bytes()
}

func (m *Manager) setStatus(s Status) {
	m.mu.Lock()
	changed := m.status.Present != s.Present || m.status.Error != s.Error
	m.status = s
	m.mu.Unlock()
	if changed && m.OnChange != nil {
		m.OnChange()
	}
}

// key is what matters about a picture for the policy; turning it upside
// down is a change that matters.
func key(model *Model, flip bool) string {
	k := model.Significant()
	if flip {
		k += "|upside down"
	}
	return k
}

// bare is the picture without the time, packed: what is compared to tell
// whether anything changed. The time alone is no reason to refresh; it
// says when the picture was last drawn.
func bare(model *Model, flip bool) []byte {
	b := *model
	b.Zone = nil
	return epd.Pack(Render(&b, time.Time{}), flip)
}

// Run looks after the display until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	m.init()
	var (
		panel    Panel
		shown    []byte    // the picture on the panel, packed
		shownCmp []byte    // the same without the time
		lookAt   time.Time // when to look for a panel next
		frozen   time.Time // a farewell is on the panel until then
		failures int       // refreshes that failed in a row
		reported string    // the last error put in the log
		timer    = time.NewTimer(time.Hour)
	)
	defer func() {
		if panel != nil {
			panel.Close()
		}
	}()
	gone := func(why string) {
		if panel != nil {
			panel.Close()
		}
		panel, shown, shownCmp, failures = nil, nil, nil, 0
		m.Policy.Forget()
		m.mu.Lock()
		m.onPanel = nil
		m.mu.Unlock()
		m.setStatus(Status{})
		lookAt = m.Now().Add(m.Look)
		m.Log.Warn("the display is gone; looking for it again every few minutes", "why", why)
	}
	refresh := func(model *Model, flip bool, a Action) {
		now := m.Now()
		img := Render(model, now)
		frame := epd.Pack(img, flip)
		var err error
		if a == Fast && shown != nil {
			err = panel.Fast(shown, frame)
		} else {
			a = Full
			err = panel.Full(frame)
		}
		switch {
		case errors.Is(err, epd.ErrTimeout):
			gone(err.Error())
			return
		case err != nil:
			failures++
			if failures >= 3 {
				gone(err.Error())
				return
			}
			// What is on the panel now is anybody's guess.
			m.Policy.Forget()
			shown = nil
			if err.Error() != reported {
				reported = err.Error()
				m.Log.Warn("drawing on the display", "err", err)
			}
			st := m.Status()
			st.Error = "The last picture could not be drawn: " + err.Error()
			m.setStatus(st)
			return
		}
		failures = 0
		shown, shownCmp = frame, bare(model, flip)
		m.Policy.Done(now, a, key(model, flip))
		m.mu.Lock()
		m.onPanel = img
		m.mu.Unlock()
		m.setStatus(Status{Present: true, Model: epd.Model, Refreshed: now.Unix()})
	}

	for {
		now := m.Now()
		var next time.Time
		if panel == nil && !now.Before(lookAt) {
			p, err := m.Open()
			switch {
			case err != nil:
				if err.Error() != reported {
					reported = err.Error()
					m.Log.Warn("looking for a display", "err", err)
				}
			case p != nil:
				panel, reported = p, ""
				m.Policy.Forget()
				m.Log.Info("display found", "model", epd.Model)
				m.setStatus(Status{Present: true, Model: epd.Model})
			}
			if panel == nil {
				lookAt = m.Now().Add(m.Look)
			}
		}
		if panel == nil {
			next = lookAt
		}
		m.mu.Lock()
		model, flip := m.current(), m.flip
		m.mu.Unlock()
		if panel != nil && model != nil && !now.Before(frozen) {
			changed := !bytes.Equal(bare(model, flip), shownCmp)
			decide := m.Policy.Decide
			if model.Screen == Play {
				decide = m.Policy.Live
			}
			a, again := decide(now, changed, key(model, flip))
			if a != None {
				refresh(model, flip, a)
			}
			next = again
		}
		if now.Before(frozen) {
			next = frozen
		}
		// And once a minute whatever happens.
		wait := time.Minute
		if !next.IsZero() {
			wait = min(max(next.Sub(m.Now()), 10*time.Millisecond), wait)
		}
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		case <-timer.C:
		case r := <-m.reqs:
			switch {
			case panel == nil:
			case r.farewell != nil:
				refresh(r.farewell, flip, Full)
				frozen = m.Now().Add(m.Freeze)
			case r.full && model != nil && !m.Now().Before(frozen):
				refresh(model, flip, Full)
			}
			if r.done != nil {
				close(r.done)
			}
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}
}
