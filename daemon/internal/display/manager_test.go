package display

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/epd"
)

// fakePanel counts refreshes; failing makes them time out as a panel
// that has been unplugged does.
type fakePanel struct {
	mu      sync.Mutex
	full    int
	fast    int
	failing bool
	closed  bool
}

func (p *fakePanel) Full([]byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failing {
		return epd.ErrTimeout
	}
	p.full++
	return nil
}

func (p *fakePanel) Fast(_, _ []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failing {
		return epd.ErrTimeout
	}
	p.fast++
	return nil
}

func (p *fakePanel) Close() { p.mu.Lock(); p.closed = true; p.mu.Unlock() }

func (p *fakePanel) counts() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.full, p.fast
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("%s did not happen", what)
}

func testManager(open func() (Panel, error)) *Manager {
	p := NewPolicy()
	p.Settle, p.MaxWait, p.FastGap = 20*time.Millisecond, 200*time.Millisecond, 50*time.Millisecond
	return &Manager{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Open: open, Look: 30 * time.Millisecond,
		Policy: p, Freeze: time.Hour, Now: time.Now}
}

func TestManager(t *testing.T) {
	var mu sync.Mutex
	var panel *fakePanel
	opened := 0
	m := testManager(func() (Panel, error) {
		mu.Lock()
		defer mu.Unlock()
		opened++
		if panel == nil {
			return nil, nil
		}
		return panel, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	model := normalDay()
	m.Update(model, false)

	// Nothing connected: looked for again and again, nothing present.
	eventually(t, "looking twice", func() bool { mu.Lock(); defer mu.Unlock(); return opened >= 2 })
	if m.Status().Present || m.Refresh() {
		t.Fatal("a display without one")
	}
	if len(m.Preview()) < 100 {
		t.Error("no preview without a display")
	}

	// Plugged in: found, and the picture drawn with a full refresh.
	p := &fakePanel{}
	mu.Lock()
	panel = p
	mu.Unlock()
	eventually(t, "the first picture", func() bool { f, _ := p.counts(); return f == 1 && m.Status().Refreshed != 0 })
	if st := m.Status(); !st.Present || st.Model != epd.Model || st.Refreshed == 0 {
		t.Errorf("status: %+v", st)
	}

	// The same model again: nothing.
	m.Update(model, false)
	time.Sleep(80 * time.Millisecond)
	if f, s := p.counts(); f != 1 || s != 0 {
		t.Fatalf("an unchanged picture was sent: %d full, %d fast", f, s)
	}
	// Numbers: a fast refresh.
	model.Devices = 7
	m.Update(model, false)
	eventually(t, "a fast refresh", func() bool { _, s := p.counts(); return s == 1 })
	// Another state: a full one.
	model.State = "Connecting"
	m.Update(model, false)
	eventually(t, "a full refresh", func() bool { f, _ := p.counts(); return f == 2 })

	// Unplugged: the next refresh times out, and the display is gone.
	p.mu.Lock()
	p.failing = true
	p.mu.Unlock()
	model.State = "Online"
	m.Update(model, false)
	eventually(t, "the display gone", func() bool { return !m.Status().Present })
	mu.Lock()
	panel = nil
	mu.Unlock()
	if !p.closed {
		t.Error("the lost panel was not let go of")
	}
}

func TestManagerFarewell(t *testing.T) {
	p := &fakePanel{}
	m := testManager(func() (Panel, error) { return p, nil })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	model := normalDay()
	m.Update(model, false)
	eventually(t, "the first picture", func() bool { f, _ := p.counts(); return f == 1 })
	m.Farewell(Model{Screen: Farewell, Title: "Turned off"}, time.Second)
	if f, _ := p.counts(); f != 2 {
		t.Fatalf("the farewell was not on the panel when Farewell returned: %d full refreshes", f)
	}
	// Nothing after it.
	model.State = "No internet"
	m.Update(model, false)
	time.Sleep(100 * time.Millisecond)
	if f, s := p.counts(); f != 2 || s != 0 {
		t.Errorf("drawn over the farewell: %d full, %d fast", f, s)
	}
}
