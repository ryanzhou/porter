// Package play runs the small apps for the status display: games and the
// like, meant for children while travelling. The router has a display
// but nothing to press, so an app is played from a phone or tablet: the
// display shows a code to scan, which opens a page the router serves on
// its own networks. No app has to be installed on that device, and
// nothing has to be online.
//
// One app runs at a time, started from the Porter app. While one does,
// the page can be opened by anyone on the router's networks, without
// pairing: it can make moves in the app that runs and nothing else, and
// it is gone with it.
package play

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/netutil"

	"github.com/ryanzhou/porter/daemon/internal/config"
	"github.com/ryanzhou/porter/daemon/internal/display"
)

// Info is an app as the gallery shows it.
type Info struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	// Icon is a black and white PNG, square. The Porter app shows what it
	// is sent, so that an app the router gains needs nothing of it.
	Icon []byte `json:"icon"`
}

// Status is the app that runs; empty while none does.
type Status struct {
	ID  string `json:"id"`
	URL string `json:"url,omitempty"`
}

// session is an app being played. Its methods are called one at a time.
type session interface {
	// page is what a phone opens.
	page() []byte
	// state is what the page asks for again and again.
	state() any
	// move is something done on the page.
	move(body []byte) error
	// file is a picture the page uses; nil if there is no such thing.
	file(name string) []byte
}

// keeper is a session that can be gone on with another day.
type keeper interface {
	// resume is given what was kept, before anything else happens. What
	// it cannot use it leaves alone.
	resume(kept []byte)
	// keep is asked after every move, and once more at the end, for what
	// there is to keep: nil if that has not changed, or not enough to
	// write it down for.
	keep(ending bool) []byte
}

// screen puts a picture on the display; see display.Manager.Play.
type screen func(picture *image.Gray, scene string)

type app struct {
	id, name, about string
	icon            func(side int) *image.Gray
	start           func(show screen) session
}

// apps are the apps the router comes with, in the gallery's order.
var apps = []app{quest, hiding, monsters, pets, island, town, missing, drawing}

const iconSide = 192

// List is the gallery.
var List = sync.OnceValue(func() []Info {
	var out []Info
	for _, a := range apps {
		out = append(out, Info{ID: a.id, Name: a.name, About: a.about, Icon: display.EncodePNG(a.icon(iconSide))})
	}
	return out
})

// ErrUnknown is returned for an app there is none of.
var ErrUnknown = errors.New("there is no such app")

// Host runs an app.
type Host struct {
	Log  *slog.Logger
	Show func(picture *image.Gray, scene string)
	// Alive says whether there still is a display to play on.
	Alive func() bool
	// Ended is told when an app has ended by itself: nobody played for
	// Idle, or the display is gone.
	Ended func()
	// Idle is how long nobody has to have played for the display to go
	// back to the status.
	Idle time.Duration
	// Dir is where games are kept that take longer than a day; "" for
	// nowhere.
	Dir string

	mu   sync.Mutex
	run  *running
	last time.Time
}

type running struct {
	status Status
	srv    *http.Server
	stop   chan struct{}
	s      session
}

// Start starts an app, ending the one that runs. listen is the address
// to serve its page on, and url what the page is reached at.
func (h *Host) Start(id, listen, url string) error {
	for _, a := range apps {
		if a.id == id {
			return h.start(a, listen, url)
		}
	}
	return ErrUnknown
}

func (h *Host) start(a app, listen, url string) error {
	h.Stop()
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Show(display.InvitePicture(display.Invite{Title: a.name, URL: url, Icon: a.icon(400)}), "invite "+a.id)
	r := &running{status: Status{ID: a.id, URL: url}, stop: make(chan struct{}), s: a.start(h.Show)}
	if k, ok := r.s.(keeper); ok && h.Dir != "" {
		if b, err := os.ReadFile(h.kept(a.id)); err == nil {
			k.resume(b)
		}
	}
	r.srv = &http.Server{
		Handler: h.handler(r), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: slog.NewLogLogger(h.Log.Handler(), slog.LevelDebug),
	}
	h.run, h.last = r, time.Now()
	go r.srv.Serve(netutil.LimitListener(ln, 64))
	go h.watch(r)
	h.Log.Info("app started on the display", "app", a.id, "url", url)
	return nil
}

func (h *Host) kept(id string) string { return filepath.Join(h.Dir, id+".json") }

// keep writes down what a session wants kept.
func (h *Host) keep(r *running, ending bool) {
	k, ok := r.s.(keeper)
	if !ok || h.Dir == "" {
		return
	}
	b := k.keep(ending)
	if b == nil {
		return
	}
	err := os.MkdirAll(h.Dir, 0o700)
	if err == nil {
		err = config.WriteFileAtomic(h.kept(r.status.ID), b, 0o600)
	}
	if err != nil {
		h.Log.Warn("the game could not be saved", "app", r.status.ID, "err", err)
	}
}

// Stop ends the app that runs, if one does, and gives the display back.
func (h *Host) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.end(h.run)
}

// end does so for one particular run, with h.mu held, and reports whether
// it was still running.
func (h *Host) end(r *running) bool {
	if r == nil || h.run != r {
		return false
	}
	h.run = nil
	h.keep(r, true)
	close(r.stop)
	r.srv.Close()
	h.Show(nil, "")
	h.Log.Info("app on the display ended", "app", r.status.ID)
	return true
}

// Status says which app runs.
func (h *Host) Status() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.run == nil {
		return Status{}
	}
	return h.run.status
}

// hungFor is how long a picture stays that was hung up to be looked at:
// an app with a method hung says whether one is.
const hungFor = 24 * time.Hour

// watch ends an app nobody plays any more.
func (h *Host) watch(r *running) {
	tick := time.NewTicker(min(h.Idle/4, 15*time.Second))
	defer tick.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-tick.C:
		}
		h.mu.Lock()
		idle := h.Idle
		if s, ok := r.s.(interface{ hung() bool }); ok && s.hung() {
			idle = max(idle, hungFor)
		}
		ended := (time.Since(h.last) >= idle || !h.Alive()) && h.end(r)
		h.mu.Unlock()
		if ended && h.Ended != nil {
			h.Ended()
		}
	}
}

// moveHeader has to be on every move. A page from elsewhere, open on a
// device in the house, cannot send it.
const moveHeader = "X-Porter-Play"

func (h *Host) handler(r *running) http.Handler {
	mux := http.NewServeMux()
	// with runs f while this run is the one that runs.
	with := func(w http.ResponseWriter, f func()) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.run != r {
			http.Error(w, "ended", http.StatusGone)
			return
		}
		f()
	}
	send := func(w http.ResponseWriter, kind string, b []byte) {
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Write(b)
	}
	sendState := func(w http.ResponseWriter) {
		var b []byte
		with(w, func() { b, _ = json.Marshal(r.s.state()) })
		if b != nil {
			send(w, "application/json", b)
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
		send(w, "text/html; charset=utf-8", r.s.page())
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, _ *http.Request) { sendState(w) })
	mux.HandleFunc("GET /files/{name}", func(w http.ResponseWriter, req *http.Request) {
		var b []byte
		with(w, func() {
			if b = r.s.file(req.PathValue("name")); b == nil {
				http.NotFound(w, req)
			}
		})
		if b != nil {
			send(w, "image/png", b)
		}
	})
	mux.HandleFunc("POST /move", func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get(moveHeader) == "" {
			http.Error(w, "not from the app's page", http.StatusForbidden)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 64<<10))
		if err != nil {
			http.Error(w, "too much", http.StatusRequestEntityTooLarge)
			return
		}
		ok := false
		with(w, func() {
			if err := r.s.move(body); err != nil {
				http.Error(w, "not a move", http.StatusBadRequest)
				return
			}
			h.last, ok = time.Now(), true
			h.keep(r, false)
		})
		if ok {
			sendState(w)
		}
	})
	return mux
}

// stickers are the pictures of animals and things for the phone, drawn
// when they are first asked for.
var stickers sync.Map

func sticker(name string) []byte {
	if b, ok := stickers.Load(name); ok {
		return b.([]byte)
	}
	thing, ok := strings.CutSuffix(name, ".png")
	if !ok {
		return nil
	}
	b := display.Sticker(thing, 320)
	if b != nil {
		stickers.Store(name, b)
	}
	return b
}

// page puts an app's part of a page into the frame they all have.
func page(name, part string) []byte {
	b := bytes.Replace(frameHTML, []byte("<!--PART-->"), []byte(part), 1)
	return []byte(strings.ReplaceAll(string(b), "{{name}}", name))
}
