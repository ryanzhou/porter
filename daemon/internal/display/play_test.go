package display

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The apps' pictures: with PORTER_EPD_PREVIEWS set they are written there
// (see TestPreviews).
func TestPlayPictures(t *testing.T) {
	out := os.Getenv("PORTER_EPD_PREVIEWS")
	save := func(name string, png []byte) {
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, "play-"+name+".png"), png, 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	h := Hiding{Animal: "elephant", Stars: 2, Total: 5}
	covered := HidingPicture(h)
	// Nothing of the animal shows between the tiles.
	for y := playEdge; y < playEdge+playSide; y++ {
		if x := playEdge + playSide/HidingGrid; covered.GrayAt(x, y).Y == 0 {
			t.Fatalf("the animal shows through at %d, %d", x, y)
		}
	}
	h.Open[5], h.Open[9] = true, true
	save("hiding", EncodePNG(HidingPicture(h)))
	h.Found, h.Stars = true, 3
	save("found", EncodePNG(HidingPicture(h)))
	save("party", EncodePNG(PartyPicture([]string{"elephant", "cat", "owl", "frog", "monkey"})))
	save("invite", EncodePNG(InvitePicture(Invite{Title: "Who’s hiding?", URL: "http://10.83.0.1/", Icon: AnimalPicture("cat", 400)})))
	save("invite-drawing", EncodePNG(InvitePicture(Invite{Title: "Drawing board", URL: "http://192.168.100.254/", Icon: PencilPicture(400)})))
}

// While somebody plays, moves are shown at once: a new scene with a full
// refresh, anything else with a fast one.
func TestManagerPlay(t *testing.T) {
	panel := &fakePanel{}
	m := testManager(func() (Panel, error) { return panel, nil })
	m.Policy.Settle, m.Policy.MaxWait, m.Policy.FastGap, m.Policy.LiveFast = time.Hour, time.Hour, time.Hour, 3
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)
	m.Update(Model{Screen: Main, State: "Online"}, false)
	expect := func(what string, full, fast int) {
		t.Helper()
		eventually(t, what, func() bool { a, b := panel.counts(); return a == full && b == fast })
	}
	expect("the status", 1, 0)
	h := Hiding{Animal: "cat", Total: 5}
	m.Play(HidingPicture(h), "one")
	expect("the app's first picture", 2, 0)
	for i := 0; i < 3; i++ {
		h.Open[i] = true
		m.Play(HidingPicture(h), "one")
		expect("a move", 2, i+1)
	}
	h.Open[3] = true
	m.Play(HidingPicture(h), "one")
	expect("the traces of many moves cleared", 3, 3)
	m.Play(HidingPicture(Hiding{Animal: "dog", Total: 5}), "two")
	expect("another scene", 4, 3)
	// The status changing meanwhile is not shown, but a phone to be
	// paired is.
	m.Update(Model{Screen: Main, State: "No internet"}, false)
	m.Policy.Settle = 0
	time.Sleep(50 * time.Millisecond)
	expect("the status kept back", 4, 3)
	m.Update(Model{Screen: Pairing, Title: "Ready to pair"}, false)
	expect("the pairing screen", 5, 3)
	m.Update(Model{Screen: Main, State: "No internet"}, false)
	expect("the app again", 6, 3)
	m.Play(nil, "")
	expect("the status again", 7, 3)
}

func TestMonsterPictures(t *testing.T) {
	out := os.Getenv("PORTER_EPD_PREVIEWS")
	for i, m := range []Monster{{0, 1, 2}, {5, 9, 7}, {8, 4, 1}, {4, 6, 3}} {
		img := MonsterPicture(m)
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, "play-monster-"+string(rune('a'+i))+".png"), EncodePNG(img), 0o644); err != nil {
				t.Error(err)
			}
		}
	}
	// The name fits beside the monster whatever its parts.
	f := face(bold, 48)
	for _, part := range monsterParts {
		for _, p := range part {
			if w := width(f, p.name); w > W-8-(14+H+8) {
				t.Errorf("%q is %d pixels wide", p.name, w)
			}
		}
	}
}
