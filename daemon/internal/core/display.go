package core

import (
	"fmt"
	"math"
	"net/netip"
	"strings"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/config"
	"github.com/ryanzhou/porter/daemon/internal/display"
	"github.com/ryanzhou/porter/daemon/internal/stats"
	"github.com/ryanzhou/porter/daemon/internal/wan"
)

// The status display: what the control loop hands the display (see
// internal/display), in the app's words. The display runs on its own and
// is only ever handed a model; nothing here waits for it, except the
// last picture before the router goes down.

// farewellLimit is how long the router waits, at most, for the last
// picture to be on the panel before it turns off or restarts. A full
// refresh takes about three seconds after the panel is woken.
const farewellLimit = 8 * time.Second

// showStatus hands the display the picture for this status. It must run
// on the control loop.
func (c *Core) showStatus(st *Status) {
	if c.disp == nil {
		return
	}
	in := displayInput{
		cfg: c.cfg, st: st, firmware: c.firmwareProgress(), paired: c.pairings.Count(),
		pairingLeft: time.Until(c.pairingUntil),
	}
	if minutes, _ := c.stats.Get(stats.Total, time.Now()); len(minutes) >= 2 {
		// The last whole minute.
		last := minutes[len(minutes)-2]
		in.down, in.up = float64(last.Down)*8/60, float64(last.Up)*8/60
	}
	if mac := st.Portal.Device; mac != "" {
		in.portalName = c.deviceName(mac)
	}
	c.disp.Update(displayModel(in), c.cfg.System.Display.Flip)
}

// deviceName is what a person calls a device: the name given to it, or
// the one it gives itself. It must run on the control loop.
func (c *Core) deviceName(mac string) string {
	if d := c.cfg.Device(mac); d != nil && d.Name != "" {
		return d.Name
	}
	for _, e := range c.devs.List() {
		if e.MAC == mac && e.Hostname != "" {
			return e.Hostname
		}
	}
	return ""
}

// displayInput is everything the picture is made from.
type displayInput struct {
	cfg         *config.Config
	st          *Status
	firmware    FirmwareProgress
	paired      int
	pairingLeft time.Duration
	down, up    float64
	portalName  string
}

func displayModel(in displayInput) display.Model {
	cfg, st := in.cfg, in.st
	m := display.Model{Name: cfg.System.Name, Zone: cfg.Location()}
	switch {
	case !cfg.Ready():
		m.Screen, m.Title, m.Phone = display.Setup, "Porter", true
		m.Lines = []string{"Open the Porter app on your iPhone to set up this router."}
		m.Note = "In the app, this router is called “" + cfg.System.Name + "”."
		return m
	case in.paired > 0 && in.pairingLeft > 0:
		// In whole minutes, rounded up: a countdown in seconds would
		// refresh the panel all the time.
		minutes := int(math.Ceil(in.pairingLeft.Minutes()))
		m.Screen, m.Title, m.Phone = display.Pairing, "Ready to pair", true
		m.Lines = []string{"Open Porter on the new phone and choose this router."}
		m.Note = fmt.Sprintf("It stays ready for %d more %s.", minutes, plural(minutes, "minute", "minutes"))
		return m
	case in.firmware.State == "installing" && in.firmware.Phase != "download":
		// While the update downloads the router works as ever, and the
		// footer says so; from then on it is about to restart.
		m.Screen, m.Title = display.Updating, "Updating"
		m.Lines = []string{"Version " + in.firmware.Version, "Keep the router plugged in. It restarts by itself."}
		return m
	}

	m.Screen = display.Main
	var active *wan.State
	for i := range st.WAN {
		if st.WAN[i].If == st.Active && st.Active != "" {
			active = &st.WAN[i]
		}
	}
	switch st.Internet {
	case wan.StOnline:
		m.State = "Online"
	case wan.StCaptive:
		m.State, m.Trouble = "Sign in needed", true
	case wan.StLimited, wan.StDown:
		m.State, m.Trouble = "No internet", true
	default:
		m.State = "Connecting"
	}
	m.Source = displaySource(st, active)
	switch {
	case st.Internet == wan.StCaptive && in.portalName != "":
		m.Notice = &display.Notice{Title: "Sign in on " + in.portalName, Detail: "Open any website on it to see the sign-in page."}
	case st.Internet == wan.StCaptive:
		m.Notice = &display.Notice{Title: "Sign in with one device", Detail: "Join your Wi-Fi with it and open any website."}
	case st.Internet == wan.StLimited && active != nil:
		why := "The network the router joins does not reach the internet."
		switch active.Kind {
		case "eth":
			why = "The network behind the cable does not reach the internet."
		case "phone":
			why = "The phone does not reach the internet."
		}
		m.Notice = &display.Notice{Title: "Internet not reached", Detail: why}
	}

	// The VPN that matters most: the one everything else goes through,
	// else the first that is enabled.
	var shown *VPNStatus
	enabled := 0
	for i := range st.VPNs {
		v := cfg.VPN(st.VPNs[i].ID)
		if v == nil || !v.Enabled {
			continue
		}
		enabled++
		if shown == nil || cfg.Policy.Default == config.ActVPN(v.ID) {
			shown = &st.VPNs[i]
		}
	}
	if shown != nil {
		v := cfg.VPN(shown.ID)
		down := shown.State != "up"
		m.VPN = &display.VPN{Name: shown.Name, State: vpnState(shown.State), More: enabled - 1, Trouble: down && v.KillSwitch}
		if m.VPN.Trouble {
			m.Trouble = true
			if m.Notice == nil {
				m.Notice = &display.Notice{Title: "Waiting for " + shown.Name, Detail: "Devices that use it are offline until it connects."}
			}
		}
	}
	m.Devices = st.LAN.Clients
	m.Down, m.Up = in.down, in.up
	if w := cfg.SSID(config.MainSSID); cfg.System.Display.Join && w != nil && w.Enabled && w.SSID != "" {
		m.Join = &display.Join{SSID: w.SSID, Password: w.Passphrase, Code: display.JoinCode(w.SSID, w.Passphrase, w.Hidden)}
	}
	m.Footer = displayFooter(in, active)
	return m
}

// displaySource is the row about the internet source in use.
func displaySource(st *Status, active *wan.State) display.Source {
	if active == nil {
		s := display.Source{Kind: display.NoSource, Title: "No internet source", Bars: -1,
			Detail: "Plug in a cable or a phone, or choose a Wi-Fi network in the app."}
		// A network or a provider that turned the router away says more.
		for _, sta := range st.STAs {
			if sta.Failed != "" {
				switch sta.FailReason {
				case "wrong_password":
					s.Detail = "Wrong password for " + sta.Failed
				case "rejected":
					s.Detail = sta.Failed + " rejected the router"
				default:
					s.Detail = "Could not join " + sta.Failed
				}
				return s
			}
		}
		for _, w := range st.WAN {
			switch {
			case !w.Carrier:
			case w.PPPoE == wan.PPPWrongLogin:
				s.Detail = "Wrong PPPoE user name or password"
				return s
			case w.PPPoE == wan.PPPNoAnswer:
				s.Detail = "No answer from your internet provider"
				return s
			}
		}
		return s
	}
	address := ""
	if p, err := netip.ParsePrefix(active.IPv4); err == nil {
		address = p.Addr().String()
	}
	switch active.Kind {
	case "wifi":
		s := display.Source{Kind: display.WifiSource, Title: "Wi-Fi", Bars: -1}
		for _, sta := range st.STAs {
			if sta.Iface != active.If {
				continue
			}
			if sta.SSID != "" {
				s.Title = sta.SSID
			}
			if sta.Freq > 0 {
				s.Detail = bandLabel(sta.Freq)
			}
			if sta.State == "connected" && sta.Signal != 0 {
				s.Bars = signalBars(sta.Signal)
			}
		}
		return s
	case "phone":
		title := active.Label
		if title == "" || title == "Phone" {
			title = "Phone on USB"
		}
		return display.Source{Kind: display.PhoneSource, Title: title, Detail: address, Bars: -1}
	}
	return display.Source{Kind: display.CableSource, Title: "Ethernet", Detail: address, Bars: -1}
}

// bandLabel and signalBars are the app's: "5 GHz", and four bars for a
// signal in dBm.
func bandLabel(freq int) string {
	switch {
	case freq >= 5925:
		return "6 GHz"
	case freq >= 4900:
		return "5 GHz"
	}
	return "2.4 GHz"
}

func signalBars(dbm int) int {
	for i, floor := range []int{-55, -67, -78, -89} {
		if dbm >= floor {
			return 4 - i
		}
	}
	return 0
}

func vpnState(state string) string {
	switch state {
	case "up":
		return "Connected"
	case "connecting":
		return "Connecting"
	case "off":
		return "Off"
	}
	return "Could not connect"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// displayFooter is the small print, the most important first: a data
// limit reached or nearly reached, the source in use when it has a
// limit, an update downloading, no phone paired, groups paused, Wi-Fi
// networks that are not broadcast. Each is short enough to fit whole.
func displayFooter(in displayInput, active *wan.State) []string {
	cfg, st := in.cfg, in.st
	var reached, nearly, inUse, out []string
	for _, d := range st.Data {
		name := dataName(d)
		switch {
		case d.Reached && !d.Lifted:
			reached = append(reached, name+": data limit reached")
		case d.Limit > 0 && d.Used*10 >= d.Limit*9:
			nearly = append(nearly, name+": "+usedText(d))
		case active != nil && d.Key == active.Key && (d.SSID == "" || sourceSSID(st, active) == d.SSID):
			inUse = append(inUse, name+": "+usedText(d))
		}
	}
	out = append(append(append(out, reached...), nearly...), inUse...)
	if f := in.firmware; f.State == "installing" {
		out = append(out, fmt.Sprintf("Downloading version %s: %d %%", f.Version, f.Percent))
	}
	if in.paired == 0 {
		out = append(out, "No phone is paired yet. Open Porter on your iPhone.")
	}
	loc := cfg.Location()
	for _, g := range st.Groups {
		group := cfg.Group(g.ID)
		if !g.Offline || group == nil {
			continue
		}
		if g.Until > 0 && loc != nil {
			out = append(out, group.Name+" paused until "+time.Unix(g.Until, 0).In(loc).Format("15:04"))
		} else {
			out = append(out, group.Name+" paused")
		}
	}
	var hidden []string
	for _, id := range st.OffAir {
		if w := cfg.SSID(id); w != nil {
			hidden = append(hidden, "“"+w.SSID+"”")
		}
	}
	switch len(hidden) {
	case 0:
	case 1:
		out = append(out, hidden[0]+" is not broadcast")
	default:
		out = append(out, strings.Join(hidden[:len(hidden)-1], ", ")+" and "+hidden[len(hidden)-1]+" are not broadcast")
	}
	return out
}

// sourceSSID is the network the Wi-Fi source in use is on.
func sourceSSID(st *Status, active *wan.State) string {
	for _, sta := range st.STAs {
		if sta.Iface == active.If {
			return sta.SSID
		}
	}
	return ""
}

// dataName is the line a data limit belongs to, as the app names it.
func dataName(d DataStatus) string {
	switch {
	case d.SSID != "":
		return d.SSID
	case d.Key == config.UplinkPhone:
		return "Phone on USB"
	case d.Key == config.UplinkWifi:
		return "Wi-Fi"
	}
	return "Ethernet"
}

// usedText is "3.4 of 10 GB today": the amounts as the app writes them,
// the unit once where both have the same.
func usedText(d DataStatus) string {
	used, limit := amount(d.Used), amount(d.Limit)
	if u, unit, ok := strings.Cut(used, " "); ok && strings.HasSuffix(limit, " "+unit) {
		used = u
	}
	when := "this month"
	if d.Period == "day" {
		when = "today"
	}
	return used + " of " + limit + " " + when
}

// amount is the app's DataLimit.amountText: decimal megabytes below a
// gigabyte, gigabytes with one decimal where it says something.
func amount(bytes uint64) string {
	mb := float64(bytes) / 1e6
	if mb < 1000 {
		return fmt.Sprintf("%d MB", int(math.Round(mb)))
	}
	gb := mb / 1000
	if gb >= 100 || math.Round(gb*10) == math.Round(gb)*10 {
		return fmt.Sprintf("%d GB", int(math.Round(gb)))
	}
	return fmt.Sprintf("%.1f GB", gb)
}

// farewell is the last picture: kind is "off", "restart", "erased", or
// "update" with the version the router restarts into.
func farewell(cfg *config.Config, kind, version string, now time.Time) display.Model {
	m := display.Model{Screen: display.Farewell}
	at := func(prefix string) []string {
		if loc := cfg.Location(); loc != nil {
			return []string{prefix + " " + now.In(loc).Format("15:04")}
		}
		return nil
	}
	switch kind {
	case "off":
		m.Title, m.Lines, m.Note = "Turned off", at("at"), "Press the power button to start it again."
	case "erased":
		m.Title, m.Lines, m.Note = "Erased", at("at"), "All settings are gone. The router restarts and can then be set up again."
	case "update":
		m.Title, m.Lines, m.Note = "Restarting", []string{"into version " + version}, "Keep the router plugged in."
	default:
		m.Title, m.Lines, m.Note = "Restarting", at("since"), "The status appears here again once the router has started."
	}
	return m
}

// goodbye puts the last picture on the display before the router turns
// off or restarts, waiting for it a few seconds at most. It must not run
// on the control loop.
func (c *Core) goodbye(kind, version string) {
	if c.disp == nil {
		return
	}
	var cfg *config.Config
	c.do(func() { cfg = c.cfg })
	c.disp.Farewell(farewell(cfg, kind, version, time.Now()), farewellLimit)
}
