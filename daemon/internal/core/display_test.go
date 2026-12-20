package core

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/config"
	"github.com/ryanzhou/porter/daemon/internal/display"
	"github.com/ryanzhou/porter/daemon/internal/proto"
	"github.com/ryanzhou/porter/daemon/internal/vpn"
	"github.com/ryanzhou/porter/daemon/internal/wan"
	"github.com/ryanzhou/porter/daemon/internal/wifi"
)

func displayConfig() *config.Config {
	cfg := config.Default()
	cfg.System.Country, cfg.System.Timezone = "DE", "Europe/Berlin"
	cfg.Wifi[0].SSID, cfg.Wifi[0].Passphrase = "Porter", "correct horse"
	cfg.Normalize()
	return cfg
}

func onWifi(internet string) *Status {
	return &Status{
		Internet: internet, Active: "wlan0",
		WAN:  []wan.State{{If: "wlan0", Kind: "wifi", Key: config.UplinkWifi, Internet: internet, IPv4: "10.1.2.3/24", Carrier: true}},
		STAs: []wifi.STAStatus{{Iface: "wlan0", State: "connected", SSID: "Harbour Hotel Guest", Freq: 5180, Signal: -60}},
		LAN:  LANStatus{Clients: 6},
	}
}

func TestDisplayMain(t *testing.T) {
	cfg := displayConfig()
	m := displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1, down: 12.4e6, up: 1.2e6})
	if m.Screen != display.Main || m.State != "Online" || m.Trouble || m.Notice != nil {
		t.Fatalf("a normal day: %+v", m)
	}
	if m.Source.Kind != display.WifiSource || m.Source.Title != "Harbour Hotel Guest" || m.Source.Detail != "5 GHz" || m.Source.Bars != 3 {
		t.Errorf("source: %+v", m.Source)
	}
	if m.Join == nil || m.Join.Code != "WIFI:T:WPA;S:Porter;P:correct horse;;" || m.Devices != 6 || len(m.Footer) != 0 {
		t.Errorf("join %+v, devices %d, footer %q", m.Join, m.Devices, m.Footer)
	}
	cfg.System.Display.Join = false
	if m := displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1}); m.Join != nil {
		t.Error("the join code is shown although switched off")
	}
}

func TestDisplayTrouble(t *testing.T) {
	cfg := displayConfig()
	m := displayModel(displayInput{cfg: cfg, st: onWifi(wan.StCaptive), paired: 1})
	if m.State != "Sign in needed" || !m.Trouble || m.Notice == nil || m.Notice.Title != "Sign in with one device" {
		t.Errorf("sign-in: %+v %+v", m, m.Notice)
	}
	st := onWifi(wan.StCaptive)
	st.Portal.Device = "02:00:00:00:00:01"
	m = displayModel(displayInput{cfg: cfg, st: st, paired: 1, portalName: "Anna’s iPhone"})
	if m.Notice == nil || m.Notice.Title != "Sign in on Anna’s iPhone" {
		t.Errorf("sign-in on a device: %+v", m.Notice)
	}
	m = displayModel(displayInput{cfg: cfg, st: onWifi(wan.StLimited), paired: 1})
	if m.State != "No internet" || !m.Trouble || m.Notice == nil || !strings.Contains(m.Notice.Detail, "network the router joins") {
		t.Errorf("no internet: %+v %+v", m, m.Notice)
	}
	none := &Status{Internet: wan.StDown, STAs: []wifi.STAStatus{{Iface: "wlan0", Failed: "Hotel", FailReason: "wrong_password"}}}
	m = displayModel(displayInput{cfg: cfg, st: none, paired: 1})
	if m.State != "No internet" || m.Source.Kind != display.NoSource || m.Source.Detail != "Wrong password for Hotel" {
		t.Errorf("nothing connected: %+v", m)
	}
}

// The VPN shown is the one everything else goes through, else the first
// enabled; a kill switch that holds devices offline is trouble.
func TestDisplayVPN(t *testing.T) {
	cfg := displayConfig()
	cfg.VPNs = []config.VPN{{ID: "a", Name: "Work", Enabled: true}, {ID: "b", Name: "Home", Enabled: true, KillSwitch: true}, {ID: "c", Name: "Off", Enabled: false}}
	st := onWifi(wan.StOnline)
	st.VPNs = []VPNStatus{{Status: vpn.Status{ID: "a", State: "up"}, Name: "Work"}, {Status: vpn.Status{ID: "b", State: "connecting"}, Name: "Home"}, {Status: vpn.Status{ID: "c", State: "off"}, Name: "Off"}}
	m := displayModel(displayInput{cfg: cfg, st: st, paired: 1})
	if m.VPN == nil || m.VPN.Name != "Work" || m.VPN.State != "Connected" || m.VPN.More != 1 || m.VPN.Trouble {
		t.Errorf("first enabled: %+v", m.VPN)
	}
	cfg.Policy.Default = config.ActVPN("b")
	m = displayModel(displayInput{cfg: cfg, st: st, paired: 1})
	if m.VPN == nil || m.VPN.Name != "Home" || m.VPN.State != "Connecting" || !m.VPN.Trouble || !m.Trouble || m.Notice == nil {
		t.Errorf("everything else through a VPN with a kill switch that is down: %+v %+v", m.VPN, m.Notice)
	}
	cfg.VPNs = cfg.VPNs[2:]
	if m := displayModel(displayInput{cfg: cfg, st: st, paired: 1}); m.VPN != nil {
		t.Errorf("no VPN enabled: %+v", m.VPN)
	}
}

func TestDisplayScreens(t *testing.T) {
	cfg := displayConfig()
	m := displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1, pairingLeft: 61 * time.Second})
	if m.Screen != display.Pairing || m.Note != "It stays ready for 2 more minutes." {
		t.Errorf("pairing: %+v", m)
	}
	m = displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1, firmware: FirmwareProgress{State: "installing", Phase: "verify", Version: "0.4.0"}})
	if m.Screen != display.Updating || m.Lines[0] != "Version 0.4.0" {
		t.Errorf("updating: %+v", m)
	}
	m = displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1, firmware: FirmwareProgress{State: "installing", Phase: "download", Percent: 45, Version: "0.4.0"}})
	if m.Screen != display.Main || len(m.Footer) != 1 || m.Footer[0] != "Downloading version 0.4.0: 45 %" {
		t.Errorf("downloading: %+v", m.Footer)
	}
	fresh := config.Default()
	if m := displayModel(displayInput{cfg: fresh, st: &Status{}}); m.Screen != display.Setup || !strings.Contains(m.Note, "“Porter”") {
		t.Errorf("not set up: %+v", m)
	}

	at := time.Date(2026, 12, 20, 13, 32, 0, 0, time.UTC)
	if m := farewell(cfg, "off", "", at); m.Title != "Turned off" || len(m.Lines) != 1 || m.Lines[0] != "at 14:32" {
		t.Errorf("turned off: %+v", m)
	}
	cfg.System.Timezone = ""
	if m := farewell(cfg, "restart", "", at); m.Title != "Restarting" || len(m.Lines) != 0 {
		t.Errorf("restarting without a time zone: %+v", m)
	}
}

// Every kind of footer message fits whole at realistic values.
func TestDisplayFooterFits(t *testing.T) {
	cfg := displayConfig()
	cfg.Groups = []config.Group{{ID: "kids", Name: "Children’s devices", Members: []string{}, Schedules: []config.Schedule{}}}
	cfg.Wifi = append(cfg.Wifi, config.SSID{ID: "g", SSID: "Guests of the house", Network: config.MainNetwork, Enabled: true}, config.SSID{ID: "o", SSID: "Office upstairs", Network: config.MainNetwork, Enabled: true})
	st := onWifi(wan.StOnline)
	st.WAN = append(st.WAN, wan.State{If: "usb0", Kind: "phone", Key: config.UplinkPhone, Carrier: true})
	st.Active = "usb0"
	st.Data = []DataStatus{
		{Key: config.UplinkWifi, SSID: "Free Public WiFi Hamburg Hbf ICE", Period: "month", Limit: 5e9, Used: 5e9, Reached: true},
		{Key: "eth:eth0", Period: "month", Limit: 500e9, Used: 470.5e9},
		{Key: config.UplinkPhone, Period: "day", Limit: 10e9, Used: 3.4e9},
	}
	st.Groups = []GroupStatus{{ID: "kids", Offline: true, Until: time.Date(2026, 12, 21, 6, 0, 0, 0, time.UTC).Unix()}}
	st.OffAir = []string{"g", "o"}
	m := displayModel(displayInput{cfg: cfg, st: st, paired: 0, firmware: FirmwareProgress{State: "installing", Phase: "download", Percent: 100, Version: "v10.12.3"}})
	want := []string{
		"Free Public WiFi Hamburg Hbf ICE: data limit reached",
		"Ethernet: 471 of 500 GB this month",
		"Phone on USB: 3.4 of 10 GB today",
		"Downloading version v10.12.3: 100 %",
		"No phone is paired yet. Open Porter on your iPhone.",
		"Children’s devices paused until 07:00",
		"“Guests of the house” and “Office upstairs” are not broadcast",
	}
	if strings.Join(m.Footer, "\n") != strings.Join(want, "\n") {
		t.Errorf("footer:\n%s\nwant:\n%s", strings.Join(m.Footer, "\n"), strings.Join(want, "\n"))
	}
	for _, s := range m.Footer {
		if !display.FooterFits(s) {
			t.Errorf("%q does not fit the footer", s)
		}
	}
}

func TestAmounts(t *testing.T) {
	for _, c := range []struct {
		used, limit uint64
		want        string
	}{{3.4e9, 10e9, "3.4 of 10 GB today"}, {650e6, 2e9, "650 MB of 2 GB today"}, {120e6, 500e6, "120 of 500 MB today"}} {
		if got := usedText(DataStatus{Used: c.used, Limit: c.limit, Period: "day"}); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// The preview travels in one packet of the protocol, base64 and all.
func TestPreviewFitsAPacket(t *testing.T) {
	cfg := displayConfig()
	m := displayModel(displayInput{cfg: cfg, st: onWifi(wan.StOnline), paired: 1, down: 12.4e6, up: 1.2e6})
	png := display.EncodePNG(display.Render(&m, time.Now()))
	b, _ := json.Marshal(proto.Response{ID: 1, Result: map[string]string{"png": base64.StdEncoding.EncodeToString(png)}})
	if len(b) > proto.MaxPacket/4 {
		t.Errorf("a preview takes %d bytes of a packet of %d", len(b), proto.MaxPacket)
	}
}
