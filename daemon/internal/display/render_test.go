package display

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"rsc.io/qr"
)

var berlin, _ = time.LoadLocation("Europe/Berlin")

// sampleTime is 14:32 in Berlin.
var sampleTime = time.Date(2026, 12, 20, 14, 32, 0, 0, berlin)

func normalDay() Model {
	return Model{
		Screen: Main, Name: "Porter", Zone: berlin, State: "Online",
		Source:  Source{Kind: WifiSource, Title: "Harbour Hotel Guest", Detail: "5 GHz", Bars: 3},
		VPN:     &VPN{Name: "Home", State: "Connected"},
		Devices: 6, Down: 12.4e6, Up: 1.2e6,
		Join: &Join{SSID: "Porter", Password: "correct horse", Code: JoinCode("Porter", "correct horse", false)},
	}
}

// Samples are the statuses the previews are made of and the tests run
// over, in the order of the contact sheet.
func Samples() []Sample {
	var out []Sample
	add := func(name string, m Model) { out = append(out, Sample{name, m}) }
	add("normal-day", normalDay())

	m := normalDay()
	m.Name = "Ferienwohnung Ostsee"
	m.Source.Title = "Free Public WiFi Hamburg Hbf ICE"
	m.Source.Detail = "2.4 GHz"
	m.VPN = &VPN{Name: "Office in Frankfurt am Main (WireGuard)", State: "Connecting", More: 2}
	m.Devices = 128
	m.Down, m.Up = 940.4e6, 512e6
	ssid := "The Quick Brown Fox Jumps Over 3"
	pass := "a long passphrase; with: \"quotes\", 63 bytes......."
	m.Join = &Join{SSID: ssid, Password: pass, Code: JoinCode(ssid, pass, true)}
	m.Footer = []string{"Phone on USB: 9.6 of 10 GB this month", "Kids paused until 07:00"}
	add("long-names", m)

	m = normalDay()
	pass = "Tr0ub4dor&3-correct-horse-battery-staple-and-more-words-than-fit"
	m.Join = &Join{SSID: "Porter", Password: pass, Code: JoinCode("Porter", pass, false)}
	add("password-too-long", m)

	m = normalDay()
	m.State, m.Trouble = "No internet", true
	m.Source.Bars = 1
	m.Notice = &Notice{Title: "Internet not reached", Detail: "The network the router joins does not reach the internet."}
	m.VPN = nil
	m.Down, m.Up = 0, 0
	add("no-internet", m)

	m = normalDay()
	m.State, m.Trouble = "No internet", true
	m.Source = Source{Kind: NoSource, Title: "No internet source", Detail: "Wrong password for Harbour Hotel Guest", Bars: -1}
	m.VPN = nil
	m.Down, m.Up = 0, 0
	m.Devices = 2
	add("no-source", m)

	m = normalDay()
	m.State, m.Trouble = "Sign in needed", true
	m.Notice = &Notice{Title: "Sign in on Anna’s iPhone", Detail: "Open any website on it to see the sign-in page."}
	m.Down, m.Up = 3e3, 1e3
	add("sign-in-needed", m)

	m = normalDay()
	m.State, m.Trouble = "Sign in needed", true
	m.Notice = &Notice{Title: "Sign in with one device", Detail: "Join your Wi-Fi with it and open any website."}
	m.VPN = nil
	m.Down, m.Up = 0, 0
	add("sign-in-needed-no-device", m)

	m = normalDay()
	m.Trouble = true
	m.VPN = &VPN{Name: "Home", State: "Connecting", Trouble: true}
	m.Notice = &Notice{Title: "Waiting for Home", Detail: "Devices that use it are offline until it connects."}
	add("vpn-kill-switch-down", m)

	m = normalDay()
	m.Join = nil
	add("no-join-code", m)

	m = normalDay()
	m.Join = nil
	m.VPN.More = 1
	m.Source = Source{Kind: CableSource, Title: "Ethernet", Detail: "192.168.178.23", Bars: -1}
	m.Footer = []string{"“Guests” is not broadcast"}
	add("no-join-code-cable", m)

	m = normalDay()
	m.Source = Source{Kind: PhoneSource, Title: "iPhone", Detail: "172.20.10.2", Bars: -1}
	m.Footer = []string{"Phone on USB: 3.4 of 10 GB today"}
	add("phone-on-usb", m)

	m = normalDay()
	m.State = "Connecting"
	m.Source.Detail, m.Source.Bars = "", -1
	m.VPN = nil
	add("connecting", m)

	add("not-set-up", Model{Screen: Setup, Name: "Porter", Zone: berlin, Title: "Porter",
		Lines: []string{"Open the Porter app on your iPhone to set up this router."},
		Note:  "In the app, this router is called “Porter”.", Phone: true})
	add("not-set-up-long-name", Model{Screen: Setup, Name: "Ferienwohnung Ostsee", Title: "Porter",
		Lines: []string{"Open the Porter app on your iPhone to set up this router."},
		Note:  "In the app, this router is called “Ferienwohnung Ostsee”.", Phone: true})
	add("pairing", Model{Screen: Pairing, Name: "Porter", Zone: berlin, Title: "Ready to pair",
		Lines: []string{"Open Porter on the new phone and choose this router."},
		Note:  "It stays ready for 2 more minutes.", Phone: true})
	add("updating", Model{Screen: Updating, Name: "Porter", Zone: berlin, Title: "Updating",
		Lines: []string{"Version 0.4.0", "Keep the router plugged in. It restarts by itself."}})
	add("turned-off", Model{Screen: Farewell, Title: "Turned off", Lines: []string{"at 14:32"},
		Note: "Press the power button to start it again."})
	add("turned-off-no-zone", Model{Screen: Farewell, Title: "Turned off",
		Note: "Press the power button to start it again."})
	add("restarting", Model{Screen: Farewell, Title: "Restarting", Lines: []string{"since 14:32"},
		Note: "The status appears here again once the router has started."})
	add("restarting-update", Model{Screen: Farewell, Title: "Restarting", Lines: []string{"into version 0.4.0"},
		Note: "Keep the router plugged in."})
	add("erased", Model{Screen: Farewell, Title: "Erased", Lines: []string{"at 14:32"},
		Note: "All settings are gone. The router restarts and can then be set up again."})

	for i, f := range [][]string{
		{"Phone on USB: data limit reached"},
		{"Harbour Hotel Guest: 4.6 of 5 GB this month"},
		{"Phone on USB: 3.4 of 10 GB today"},
		{"Downloading version 0.4.0: 45 %"},
		{"No phone is paired yet. Open Porter on your iPhone."},
		{"Kids paused until 07:00"},
		{"“Guests” and “Office” are not broadcast"},
		{"Phone on USB: 3.4 of 10 GB today", "Kids paused until 07:00", "“Guests” is not broadcast"},
	} {
		m := normalDay()
		m.Footer = f
		add("footer-"+string(rune('a'+i)), m)
	}
	return out
}

// Sample is a model with a name for its preview.
type Sample struct {
	Name  string
	Model Model
}

// Every string is drawn whole where it fits, and where it does not, it
// ends in an ellipsis inside its box; no box crosses the edge.
func TestTextFits(t *testing.T) {
	screen := image.Rect(0, 0, W, H)
	for _, sample := range Samples() {
		name, m := sample.Name, sample.Model
		c := render(&m, sampleTime)
		for _, p := range c.texts {
			if !p.box.In(screen) {
				t.Errorf("%s: %q has a box %v beyond the picture", name, p.want, p.box)
			}
			if p.width > p.box.Dx() {
				t.Errorf("%s: %q is %d wide in a box of %d", name, p.drew, p.width, p.box.Dx())
			}
			fits := width(p.face, p.want) <= p.box.Dx()
			switch {
			case fits && p.drew != p.want:
				t.Errorf("%s: %q was cut to %q though it fits", name, p.want, p.drew)
			case !fits && !strings.HasSuffix(p.drew, ellipsis):
				t.Errorf("%s: %q does not fit and was drawn as %q", name, p.want, p.drew)
			}
		}
	}
}

// What the samples are meant to show whole is shown whole.
func TestNormalDayWhole(t *testing.T) {
	m := normalDay()
	c := render(&m, sampleTime)
	want := map[string]bool{"Online": false, "Porter": false, "14:32": false,
		"Harbour Hotel Guest": false, "5 GHz": false, "Home": false, "Connected": false, "6 devices": false,
		"12.4": false, "1.2 Mbit/s": false, "correct horse": false}
	for _, p := range c.texts {
		if _, ok := want[p.drew]; ok {
			want[p.drew] = true
		}
	}
	for s, seen := range want {
		if !seen {
			t.Errorf("%q is not on the picture", s)
		}
	}
}

func TestNoTimeWithoutZone(t *testing.T) {
	m := normalDay()
	m.Zone = nil
	for _, p := range render(&m, sampleTime).texts {
		if strings.Contains(p.drew, ":") && utf8.RuneCountInString(p.drew) == 5 {
			t.Errorf("a time (%q) is shown without a time zone", p.drew)
		}
	}
}

// The picture is black and white, nothing between.
func TestPureBlackAndWhite(t *testing.T) {
	m := normalDay()
	img := Render(&m, sampleTime)
	for _, v := range img.Pix {
		if v != 0 && v != 0xFF {
			t.Fatalf("a pixel of %#02x", v)
		}
	}
}

// The code on the picture reads back as the one asked for: each module a
// square of whole pixels, the quiet zone clear.
func TestJoinCodeDrawn(t *testing.T) {
	m := normalDay()
	img := Render(&m, sampleTime)
	code, err := qr.Encode(m.Join.Code, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	// Find the code's top left module: the first black pixel right of
	// the left column, below the header.
	x0, y0 := -1, -1
	for y := headerEnd + 2; y < H && x0 < 0; y++ {
		for x := rightX; x < W; x++ {
			if img.GrayAt(x, y).Y == 0 {
				x0, y0 = x, y
				break
			}
		}
	}
	scale := 0
	for x := x0; img.GrayAt(x, y0).Y == 0; x++ {
		scale++
	}
	scale /= 7 // the finder pattern is seven modules wide
	if scale < 4 {
		t.Fatalf("modules of %d pixels, want 4 for a short code", scale)
	}
	for my := -quiet; my < code.Size+quiet; my++ {
		for mx := -quiet; mx < code.Size+quiet; mx++ {
			want := code.Black(mx, my)
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					got := img.GrayAt(x0+mx*scale+dx, y0+my*scale+dy).Y == 0
					if got != want {
						t.Fatalf("module %d,%d pixel %d,%d: black %v, want %v", mx, my, dx, dy, got, want)
					}
				}
			}
		}
	}
}

func TestJoinCodeEscaping(t *testing.T) {
	if got, want := JoinCode(`a;b`, `p:"q",\`, true), `WIFI:T:WPA;S:a\;b;P:p\:\"q\"\,\\;H:true;;`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestRate(t *testing.T) {
	for bps, want := range map[float64]string{0: "0 kbit/s", 850e3: "850 kbit/s", 12.44e6: "12.4 Mbit/s", 3e6: "3 Mbit/s", 940.4e6: "940 Mbit/s", 1.25e9: "1.25 Gbit/s"} {
		if got := rate(bps); got != want {
			t.Errorf("%v: %q, want %q", bps, got, want)
		}
	}
}

// With PORTER_EPD_PREVIEWS naming a directory, every sample is written
// there as a PNG twice the size of the panel, to be looked at.
func TestPreviews(t *testing.T) {
	dir := os.Getenv("PORTER_EPD_PREVIEWS")
	if dir == "" {
		t.Skip("PORTER_EPD_PREVIEWS is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	samples := Samples()
	// The contact sheet: every picture at its own size, three across,
	// with a grey gap between.
	const across, gap = 3, 12
	rows := (len(samples) + across - 1) / across
	sheet := image.NewGray(image.Rect(0, 0, across*(W+gap)+gap, rows*(H+gap)+gap))
	for i := range sheet.Pix {
		sheet.Pix[i] = 0xA0
	}
	for i, sample := range samples {
		img := Render(&sample.Model, sampleTime)
		big := image.NewGray(image.Rect(0, 0, 2*W, 2*H))
		for y := 0; y < 2*H; y++ {
			for x := 0; x < 2*W; x++ {
				big.Pix[big.PixOffset(x, y)] = img.Pix[img.PixOffset(x/2, y/2)]
			}
		}
		writePNG(t, filepath.Join(dir, sample.Name+".png"), big)
		ox, oy := gap+(i%across)*(W+gap), gap+(i/across)*(H+gap)
		for y := 0; y < H; y++ {
			copy(sheet.Pix[sheet.PixOffset(ox, oy+y):], img.Pix[img.PixOffset(0, y):img.PixOffset(W, y)])
		}
	}
	writePNG(t, filepath.Join(dir, "all.png"), sheet)
}

func writePNG(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
