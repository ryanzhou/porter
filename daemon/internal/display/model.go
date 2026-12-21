// Package display draws the router's status for an e-paper panel and
// decides when the panel is refreshed. The words are chosen by the
// control loop (see core), which hands over a Model; this package lays
// it out in black and white at 480 × 280 and looks after the panel.
package display

import (
	"fmt"
	"image"
	"strings"
	"time"
)

// Screen is which picture is drawn.
type Screen int

const (
	// Main is the status: how the router is online, the VPN, devices,
	// traffic, and how to join your Wi-Fi.
	Main Screen = iota
	// Setup is a router that has not been set up yet.
	Setup
	// Pairing is the pairing window open.
	Pairing
	// Updating is a new version being installed.
	Updating
	// Farewell is the last picture before the router turns off or
	// restarts: e-paper keeps it without power.
	Farewell
	// Play is a picture an app has drawn (see internal/play).
	Play
)

// Model is everything a picture shows, worded already.
type Model struct {
	Screen Screen
	// Name is the router's name. Zone is the time zone of the household;
	// nil when none is set, and then no time is shown (UTC would be
	// wrong).
	Name string
	Zone *time.Location

	// The main screen. State is the big word ("Online"); Trouble draws
	// it white on black. Source is the first row, Notice what to do
	// about a problem (nil for none), VPN the VPN that matters most (nil
	// for none).
	State   string
	Trouble bool
	Source  Source
	Notice  *Notice
	VPN     *VPN
	Devices int
	// Down and Up are the traffic of the last minute, in bit/s.
	Down, Up float64
	// Join is how to join your Wi-Fi; nil to leave it out.
	Join *Join
	// Footer is what is worth saying in small print, the most important
	// first; as many as fit are shown.
	Footer []string

	// Picture is the picture of the Play screen, and Scene the name of
	// what it shows: another scene is worth a full refresh, another
	// picture of the same one is not.
	Picture *image.Gray
	Scene   string

	// The other screens: Title is the big word, Lines the sentences
	// under it, in body size, and Note one in small print, which is
	// where what changes by the minute goes. A farewell is a quieter
	// picture: the big word, a line under it ("at 14:32"), and the
	// small print at the bottom.
	Title string
	Lines []string
	Note  string
	// Phone draws a phone beside the sentences (setting up, pairing).
	Phone bool
}

// SourceKind is what an internet source is, for its icon.
type SourceKind int

const (
	NoSource SourceKind = iota
	WifiSource
	CableSource
	PhoneSource
)

// Source is the row about the internet source in use.
type Source struct {
	Kind SourceKind
	// Title is its name ("Harbour Hotel Guest", "Ethernet"), Detail the
	// small print under it ("5 GHz", an address).
	Title  string
	Detail string
	// Bars is the Wi-Fi signal, 0 to 4; -1 for none to show.
	Bars int
}

// Notice is a row that says what to do about a problem, or why there is
// one: a title in body size and a sentence in small print.
type Notice struct {
	Title  string
	Detail string
}

// VPN is the row about a VPN: its name, how it stands ("Connected"), and
// how many other VPNs are enabled. Trouble draws the state white on
// black: a kill switch holds its devices offline.
type VPN struct {
	Name    string
	State   string
	More    int
	Trouble bool
}

// Join is how to join your Wi-Fi: the network's name and password, and
// the code a phone's camera reads.
type Join struct {
	SSID     string
	Password string
	Code     string
}

// Significant returns what makes a change worth a full refresh: another
// screen, state, source, VPN or join code, or another title or sentence
// on the other screens. The rest (traffic, devices, the footer, the
// detail under the source, the small print) is numbers and changes
// often; the time is not a change at all, only stamped on the picture.
func (m *Model) Significant() string {
	if m.Screen == Play {
		return "play|" + m.Scene
	}
	code, notice, vpn := "", "", ""
	if m.Join != nil {
		code = m.Join.Code
	}
	if m.Notice != nil {
		notice = m.Notice.Title
	}
	if m.VPN != nil {
		vpn = fmt.Sprintf("%q %q %v", m.VPN.Name, m.VPN.State, m.VPN.Trouble)
	}
	return fmt.Sprintf("%v|%q|%q|%v|%v|%q|%q|%s|%q|%q|%q", m.Screen, m.Name, m.State, m.Trouble, m.Source.Kind, m.Source.Title, notice, vpn, m.Title, m.Lines, code)
}

// JoinCode is the text a phone's camera turns into "Join this network",
// escaped as the app escapes it.
func JoinCode(ssid, password string, hidden bool) string {
	esc := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if strings.ContainsRune(`\;,:"`, r) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		}
		return b.String()
	}
	code := "WIFI:T:WPA;S:" + esc(ssid) + ";P:" + esc(password) + ";"
	if hidden {
		code += "H:true;"
	}
	return code + ";"
}
