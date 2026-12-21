// Package core is the router's control loop. It owns the configuration
// and continuously reconciles every subsystem (radios, uplinks, LAN,
// firewall, routing, DNS, VPN) against it and against what is happening
// on the network.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/adblock"
	"github.com/ryanzhou/porter/daemon/internal/config"
	"github.com/ryanzhou/porter/daemon/internal/ddns"
	"github.com/ryanzhou/porter/daemon/internal/devices"
	"github.com/ryanzhou/porter/daemon/internal/display"
	"github.com/ryanzhou/porter/daemon/internal/dnsfwd"
	"github.com/ryanzhou/porter/daemon/internal/flows"
	"github.com/ryanzhou/porter/daemon/internal/fw"
	"github.com/ryanzhou/porter/daemon/internal/geoip"
	"github.com/ryanzhou/porter/daemon/internal/lan"
	"github.com/ryanzhou/porter/daemon/internal/mdns"
	"github.com/ryanzhou/porter/daemon/internal/mpquic"
	"github.com/ryanzhou/porter/daemon/internal/netctl"
	"github.com/ryanzhou/porter/daemon/internal/netx"
	"github.com/ryanzhou/porter/daemon/internal/play"
	"github.com/ryanzhou/porter/daemon/internal/proto"
	"github.com/ryanzhou/porter/daemon/internal/sched"
	"github.com/ryanzhou/porter/daemon/internal/shape"
	"github.com/ryanzhou/porter/daemon/internal/speedtest"
	"github.com/ryanzhou/porter/daemon/internal/stats"
	"github.com/ryanzhou/porter/daemon/internal/system"
	"github.com/ryanzhou/porter/daemon/internal/update"
	"github.com/ryanzhou/porter/daemon/internal/usage"
	"github.com/ryanzhou/porter/daemon/internal/vpn"
	"github.com/ryanzhou/porter/daemon/internal/wan"
	"github.com/ryanzhou/porter/daemon/internal/wifi"
)

type Options struct {
	DataDir string // persistent state
	RunDir  string // runtime files
	// Hook executables (symlinks to this binary) called by dhcpcd and
	// dnsmasq, and by pppd for each of its events ("ip-up", "ip-down",
	// "ipv6-up", "ipv6-down").
	DHCPHook  string
	LeaseHook string
	PPPHooks  map[string]string
	// WGUserspace is a wireguard-go binary to use instead of the kernel
	// module (tests).
	WGUserspace string
	// GeoIPPath is the country database; a missing file only disables
	// country rules and country display.
	GeoIPPath string
	// MPQUIC lists where the mpquic program may be, in order of
	// preference.
	MPQUIC []string
	// PhoneRecords is where usbmuxd keeps its records of iPhones that
	// trust the router; a factory reset empties it. Empty: there is none.
	PhoneRecords string
	Version      string
	// Update installs new versions; nil where that is not possible.
	// UpdateURL is where the newest release's files are, ending in a
	// slash. UpdateSettle is how long a new version has to run before it
	// is kept.
	Update       *update.System
	UpdateURL    string
	UpdateSettle time.Duration
	BuildTime    time.Time
	Log          *slog.Logger
	Logs         *LogRing
}

// Event is an entry of the router's activity log.
type Event struct {
	Time int64  `json:"t"`
	Kind string `json:"kind"`
	Msg  string `json:"msg"`
	MAC  string `json:"mac,omitempty"`
}

type Core struct {
	opt Options
	log *slog.Logger

	firmware firmware

	store    *config.Store
	cfg      *config.Config
	identity proto.Identity
	pairings *proto.Pairings

	fwm  *fw.Manager
	dns  *dnsfwd.Server
	lan  *lan.Manager
	wan  *wan.Manager
	vpn  *vpn.Manager
	mpq  *mpquic.Manager
	mdns *mdns.Relay
	devs *devices.Table
	// srv is the router's own WireGuard server and ddns keeps its name
	// up to date. reach is what the address check last learned (see
	// runAddressCheck, which reachNow makes ask again at once), and
	// forwards the forwarded ports as the firewall last had them.
	srv      *vpn.Server
	ddns     *ddns.Manager
	reach    addressCheck
	reachNow chan struct{}
	forwards []fw.PlanForward

	// shape holds the uplinks to the speeds set for them. shaped is what
	// the last pass asked of it, and measuring the key of an uplink whose
	// speed is being measured, which is left unshaped meanwhile.
	shape     *shape.Manager
	shaped    []shape.Source
	measuring string

	// usage counts what the uplinks with a data limit have carried, and
	// data is how each stood on the last pass. inUse says, for whoever
	// asks from another goroutine, which uplinks are out of data and
	// whether the one in use is one that is counted (see sources.go).
	usage *usage.Store
	data  []DataStatus
	inUse atomic.Pointer[inUse]

	// clockTrusted: the time schedules go by has been confirmed since the
	// router started (see groups.go). heard is the time they go by in
	// place of the machine's clock: what a site gave, while the clock is
	// behind it and has not been set itself. Where virtualClock is set
	// it is what system.set_time gave: the end-to-end tests run that
	// way, so that they can make it bedtime without setting the clock of
	// the machine they run on. groupWas is how each group stood on the
	// last pass, with the configuration's revision then (groupRev).
	clockTrusted bool
	virtualClock bool
	heard        atomic.Pointer[heardTime]
	groupWas     map[string]sched.State
	groupRev     uint64

	// disp is the status display, which runs on its own and is handed
	// the status as a picture to show (see display.go).
	disp *display.Manager
	// apps runs the app that has the display, if one does (see play.go).
	apps *play.Host

	geo *geoip.DB
	ads *adblock.Manager
	// geoCheck asks the updater to look for a newer country database now.
	geoCheck chan struct{}
	flows    *flows.Tracker
	stats    *stats.Store

	speedMu      sync.Mutex // held while a speed test runs
	speedHistMu  sync.Mutex
	speedHistory []speedtest.Result
	acctEnabled  bool

	radios []wifi.Radio
	aps    map[string]*wifi.AP  // by radio id
	apKeys map[string]string    // spec fingerprint by radio id
	stas   map[string]*wifi.STA // by radio id
	staMAC map[string]string    // address policy last applied, by interface
	apAuto map[string]int       // 5 GHz channel chosen to keep clear of an uplink, by radio id
	// apShared is the frequency last used by the access point of a radio
	// that is also the uplink, by radio id. The access point stays there
	// until the uplink needs it elsewhere.
	apShared map[string]int
	// offAir lists the Wi-Fi networks that are switched on but that no
	// radio carries, and ports the wired ports as last seen.
	offAir []string
	ports  []wiredPort
	// global holds, by network id, the router's address in the /64 the
	// network has of the prefix delegated by the uplink in use; vlanErr
	// is the last problem making a port's interface for a VLAN, said once.
	global  map[string]netip.Prefix
	vlanErr string
	// apStarted is when each access point was last (re)started, by radio.
	apStarted map[string]time.Time

	reqs chan func()
	kick chan struct{}

	started      time.Time
	pairingUntil time.Time
	portalDev    string
	portalManual bool
	wasCaptive   bool

	// Fingerprints of what was last applied, to skip no-op work.
	// cfgUnreadable: there were settings at start and they could not be
	// used.
	cfgUnreadable bool
	// resetting: a factory reset has wiped the data directory and the
	// router is about to restart.
	resetting  bool
	planKey    string
	classKey   string // the part of planKey that decides where connections go
	forwarding bool
	routeKey   string
	movedKey   string // the part of routeKey that moves connections
	dnsKey     string
	sysKey     string
	statusKey  string
	lanApplied bool
	overrideIf string
	regdom     string
	lastAcct   time.Time
	lastSave   time.Time

	evMu   sync.Mutex
	events []Event

	sessMu   sync.Mutex
	sessions map[*apiSession]struct{}

	// ctl is the listener for the app on the router's own networks, nil
	// while it is switched off or could not be started (ctlFailed), and
	// ctlNets is where it accepts connections from.
	ctl       *netctl.Server
	ctlFailed bool
	ctlNets   atomic.Pointer[controlNets]
	// writes are the last configuration writes that named themselves,
	// oldest first: see config.set.
	writes []appliedWrite
}

// appliedWrite is a config.set that was carried out, and the revision it
// produced.
type appliedWrite struct {
	id  string
	rev uint64
}

func New(opt Options) (*Core, error) {
	for _, d := range []string{opt.DataDir, opt.RunDir, filepath.Join(opt.RunDir, "hostapd"), filepath.Join(opt.RunDir, "wpa")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	c := &Core{
		opt: opt, log: opt.Log,
		store:     config.NewStore(opt.DataDir),
		fwm:       fw.NewManager(),
		aps:       map[string]*wifi.AP{},
		apKeys:    map[string]string{},
		stas:      map[string]*wifi.STA{},
		staMAC:    map[string]string{},
		apAuto:    map[string]int{},
		apShared:  map[string]int{},
		apStarted: map[string]time.Time{},
		reqs:      make(chan func(), 64),
		kick:      make(chan struct{}, 1),
		started:   time.Now(),
		sessions:  map[*apiSession]struct{}{},
	}
	c.virtualClock = os.Getenv("PORTER_VIRTUAL_CLOCK") != ""
	if !c.virtualClock {
		system.RestoreClock(filepath.Join(opt.DataDir, "clock"), opt.BuildTime, c.log)
	}

	cfg, err := c.store.Load()
	if err != nil {
		c.log.Error("configuration", "err", err)
		c.cfgUnreadable = true
	}
	if cfg == nil {
		cfg = config.Default()
	}
	cfg.Normalize()
	c.cfg = cfg

	if c.identity, err = proto.LoadIdentity(filepath.Join(opt.DataDir, "identity.json")); err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	if c.pairings, err = proto.LoadPairings(filepath.Join(opt.DataDir, "pairings.json")); err != nil {
		return nil, fmt.Errorf("pairings: %w", err)
	}
	// The country database comes with the image and is refreshed into
	// the data partition; use whichever is newer.
	if c.geo = geoip.Newest(opt.GeoIPPath, c.geoDataPath()); c.geo == nil {
		c.log.Warn("no country database yet; country rules match nothing until one is downloaded")
	} else {
		c.log.Info("country database loaded", "date", c.geo.Date)
	}
	c.geoCheck = make(chan struct{}, 1)
	c.ads = &adblock.Manager{Log: c.log, Dir: filepath.Join(opt.DataDir, "blocklists")}
	c.stats = stats.Load(filepath.Join(opt.DataDir, "stats.json"))
	c.usage = usage.Load(filepath.Join(opt.DataDir, "usage.json"))
	c.devs = devices.Load(filepath.Join(opt.DataDir, "devices.json"))
	c.devs.OnTraffic = func(mac string, up, down uint64) { c.stats.Add(mac, up, down, time.Now()) }
	// The flow tracker is polled from the control loop, so its hooks may
	// read the configuration directly.
	c.flows = flows.New(flows.Hooks{
		LAN:       c.ownAddress,
		LookupMAC: c.devs.LookupMAC,
		NameFor:   func(a netip.Addr) string { return c.dns.NameFor(a) },
		Country:   func(a netip.Addr) string { return c.geo.Lookup(a) },
		Path: func(mark uint32) string {
			switch class := mark & fw.ClassMask; {
			case class == fw.MarkBlock:
				return config.ActBlock
			case class >= fw.MarkSource(0):
				// Through one uplink, whether it had to be that one or
				// not.
				if key, ok := fw.SourceKey(c.cfg, int(class&0x3f)); ok {
					return config.ActSource(key)
				}
			case class >= fw.MarkVPN(0):
				if i := int(class - fw.MarkVPN(0)); i < len(c.cfg.VPNs) {
					return config.ActVPN(c.cfg.VPNs[i].ID)
				}
			}
			return config.ActDirect
		},
	})
	c.devs.OnNew = func(e devices.Entry) {
		c.addEvent("device", "New device joined", e.MAC)
		c.Kick()
	}
	// A device that has only just arrived is not in the device table yet;
	// the kernel knows it all the same, and rules by device have to hold
	// from its first lookup.
	whose := func(ip netip.Addr) string {
		if mac := c.devs.LookupMAC(ip); mac != "" {
			return mac
		}
		return netx.NeighborOf(ip, "br-")
	}
	c.dns = dnsfwd.New(dnsfwd.Hooks{LookupMAC: whose, Learn: c.fwm.Learn, AdBlocked: c.ads.Blocked}, c.log)
	hookEnv := []string{HookSocketEnv + "=" + HookSocket(opt.RunDir)}
	c.lan = &lan.Manager{Log: c.log, RunDir: opt.RunDir, HookPath: opt.LeaseHook, HookEnv: hookEnv,
		Verbose: c.log.Enabled(context.Background(), slog.LevelDebug)}
	c.wan = &wan.Manager{Log: c.log, RunDir: opt.RunDir, HookPath: opt.DHCPHook, PPPHooks: opt.PPPHooks, HookEnv: hookEnv, OnChange: c.Kick}
	// The time a site gives is one more way to learn it. Not worth
	// holding a probe up for: one that finds the loop busy is dropped,
	// and the next comes within the minute.
	c.wan.OnTime = func(said time.Time) {
		heard := time.Now()
		select {
		case c.reqs <- func() { c.timeFromSite(said, heard) }:
		default:
		}
	}
	c.mpq = &mpquic.Manager{Log: c.log, RunDir: opt.RunDir, Binaries: opt.MPQUIC, OnChange: c.Kick}
	c.mdns = &mdns.Relay{Log: c.log}
	c.shape = &shape.Manager{Log: c.log}
	c.srv = &vpn.Server{Log: c.log, OnChange: c.Kick, UserspaceImpl: opt.WGUserspace}
	c.ddns = &ddns.Manager{Log: c.log, OnChange: c.Kick}
	c.reachNow = make(chan struct{}, 1)
	c.disp = display.NewManager(c.log, c.Kick)
	c.apps = c.newPlay()
	c.vpn = &vpn.Manager{Log: c.log, OnChange: c.Kick, UserspaceImpl: opt.WGUserspace, Resolve: c.resolveDirect}
	c.vpn.Carrying = func(id string) (bool, string) {
		if paths, running := c.mpq.Health(id); !running || paths == 0 {
			return false, "No path to the server"
		}
		return true, ""
	}
	// An access point that is up has its interfaces in their bridges.
	// hostapd puts them there as it starts, but can take one out again
	// (see wifi.STA.Steer) and not put it back.
	lan.APPorts = func(bridge string) []string {
		var out []string
		for _, ap := range c.aps {
			if ap.Status().State != "up" {
				continue
			}
			for _, iface := range ap.Ifaces() {
				if b, ok := ap.Bridge(iface); ok && b == bridge {
					out = append(out, iface)
				}
			}
		}
		return out
	}
	lan.APBridge = func(name string) (string, bool) {
		// Only this package's goroutine mutates aps, but the bridge sync
		// runs on it too, so no locking is needed.
		for _, ap := range c.aps {
			if b, ok := ap.Bridge(name); ok {
				return b, true
			}
		}
		return "", false
	}
	return c, nil
}

// ownAddress reports whether an address is one of a device on the
// router's networks: in a network's private ranges, or in its share of a
// delegated prefix. It reads what the control loop writes, and is called
// from there.
func (c *Core) ownAddress(a netip.Addr) bool {
	if c.cfg.NetworkOf(a) != nil {
		return true
	}
	for _, g := range c.global {
		if g.Masked().Contains(a) {
			return true
		}
	}
	return false
}

// Kick schedules a reconcile. Safe from any goroutine.
func (c *Core) Kick() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// do runs f on the control loop and waits for it.
func (c *Core) do(f func()) {
	done := make(chan struct{})
	c.reqs <- func() { f(); close(done) }
	<-done
}

func (c *Core) addEvent(kind, msg, mac string) {
	c.evMu.Lock()
	c.events = append(c.events, Event{Time: time.Now().Unix(), Kind: kind, Msg: msg, MAC: mac})
	if len(c.events) > 200 {
		c.events = c.events[len(c.events)-200:]
	}
	ev := c.events[len(c.events)-1]
	c.evMu.Unlock()
	c.log.Info("event", "kind", kind, "msg", msg, "mac", mac)
	c.broadcast("event", ev)
}

// Run is the control loop. It returns when ctx is cancelled.
func (c *Core) Run(ctx context.Context) error {
	wifi.Unblock()
	_ = os.WriteFile(filepath.Join(c.opt.RunDir, "resolv.conf"), []byte("nameserver 127.0.0.1\n"), 0o644)
	c.wan.Start()
	c.vpn.Start()
	if err := c.serveHooks(ctx); err != nil {
		return err
	}
	if err := c.serveControlSocket(ctx); err != nil {
		return err
	}
	system.WatchPowerButton(c.log, func(short bool) {
		if short {
			c.reqs <- func() { c.openPairing(2 * time.Minute) }
		} else {
			c.log.Info("power button held: shutting down")
			c.goodbye("off", "")
			system.Poweroff()
		}
	})

	c.reconcile()
	go c.ads.Run(ctx, c.online, c.sparing)
	go c.runGeoUpdates(ctx)
	go c.settleUpdate(ctx)
	go c.ddns.Run(ctx)
	go c.runAddressCheck(ctx)
	go c.disp.Run(ctx)
	system.Notify("READY=1")
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var fed time.Time
	for {
		select {
		case <-ctx.Done():
			c.shutdown()
			return nil
		case f := <-c.reqs:
			f()
		case <-c.kick:
			c.reconcile()
		case <-tick.C:
			c.periodic()
			c.reconcile()
		}
		// The loop has come round: that, and not the ticker having fired,
		// is what the watchdog is told.
		if time.Since(fed) >= time.Second {
			fed = time.Now()
			system.Notify("WATCHDOG=1")
		}
	}
}

func (c *Core) shutdown() {
	c.log.Info("shutting down")
	c.apps.Stop()
	if !c.resetting {
		// After a factory reset nothing is written back.
		system.SaveClock(filepath.Join(c.opt.DataDir, "clock"))
		c.devs.Save()
		c.stats.Save()
		c.usage.Save()
	}
	for _, ap := range c.aps {
		ap.Stop()
	}
	for _, sta := range c.stas {
		sta.Stop()
	}
	if c.ctl != nil {
		c.ctl.Close()
	}
	c.wan.Stop()
	c.vpn.Stop()
	c.srv.Stop()
	c.mpq.Stop()
	c.mdns.Stop()
	c.lan.Stop()
	c.dns.Close()
	// The firewall table is left in place on purpose: a router whose
	// daemon is restarting must keep filtering.
}

func (c *Core) periodic() {
	now := time.Now()
	// Who is here, and on which network: from each network's neighbour
	// table and from the access points.
	neigh := map[netip.Addr]string{}
	home := map[string]string{}
	for _, n := range c.cfg.Networks {
		for ip, mac := range netx.Neighbors(fw.Bridge(n.ID)) {
			neigh[ip], home[mac] = mac, n.ID
		}
	}
	var stations []devices.Station
	stationsKnown := true
	for _, ap := range c.aps {
		list, ok := ap.Stations()
		stationsKnown = stationsKnown && ok
		for _, s := range list {
			stations = append(stations, devices.Station{MAC: s.MAC, Iface: s.Iface, Signal: s.Signal})
			if b, ok := ap.Bridge(s.Iface); ok {
				home[s.MAC] = strings.TrimPrefix(b, "br-")
			}
		}
	}
	c.devs.Observe(neigh, stations, home, stationsKnown)

	// Read traffic counters often while someone is looking, rarely
	// otherwise.
	every := 20 * time.Second
	c.sessMu.Lock()
	if len(c.sessions) > 0 {
		every = 5 * time.Second
	}
	c.sessMu.Unlock()
	if now.Sub(c.lastAcct) >= every && c.planKey != "" {
		c.lastAcct = now
		if ctr, err := fw.ReadCounters(); err == nil {
			c.devs.Account(ctr)
		}
	}
	if c.planKey != "" {
		if err := c.flows.Poll(); err != nil {
			c.log.Debug("reading connection table", "err", err)
		}
	}
	if now.Sub(c.lastSave) >= 10*time.Minute && !c.resetting {
		c.lastSave = now
		c.devs.Prune(func(mac string) bool { return c.cfg.Device(mac) != nil || c.cfg.GroupOf(mac) != nil })
		c.devs.Save()
		c.stats.Save()
		c.usage.Save()
		system.SaveClock(filepath.Join(c.opt.DataDir, "clock"))
	}
	c.updateLED()
}

func (c *Core) pairingOpen() bool {
	return c.pairings.Count() == 0 || time.Now().Before(c.pairingUntil)
}

func (c *Core) openPairing(d time.Duration) {
	c.pairingUntil = time.Now().Add(d)
	c.addEvent("pairing", "Ready to pair a new phone for the next two minutes", "")
	c.updateLED()
}

func (c *Core) updateLED() {
	switch {
	case c.pairings.Count() > 0 && time.Now().Before(c.pairingUntil):
		system.SetLED(system.LEDPairing)
	case c.pairings.Count() == 0 || !c.cfg.Ready():
		system.SetLED(system.LEDSetup)
	default:
		system.SetLED(system.LEDNormal)
	}
}

// setConfig validates, persists and applies a new configuration. The
// whole of it takes effect in one pass of the control loop, so a change
// to several things at once never passes through a state in which only
// some of them have been made.
func (c *Core) setConfig(next *config.Config) error {
	next.Normalize()
	c.pinForwards(next)
	if err := next.Validate(); err != nil {
		return err
	}
	// A configuration that does not hang together is refused, unless the
	// one in force does not either (it was not made here): then refusing
	// would leave no way to mend it one step at a time.
	if err := next.Consistent(); err != nil && c.cfg.Consistent() == nil {
		return err
	}
	next.Rev = c.cfg.Rev + 1
	if err := c.store.Save(next); err != nil {
		return fmt.Errorf("saving configuration: %w", err)
	}
	c.cfg = next
	c.Kick()
	// What is set up to come in may have changed, and with it whether
	// the router's public address is worth asking for.
	select {
	case c.reachNow <- struct{}{}:
	default:
	}
	return nil
}

// --- reconcile ----------------------------------------------------------------

func (c *Core) reconcile() {
	cfg := c.cfg
	changedCfg := false

	// Hardware inventory. New radios and ports are added to the
	// configuration (radios switched off) so the app can assign them.
	c.radios = wifi.Discover()
	for _, r := range c.radios {
		if cfg.Radio(r.ID) == nil {
			cfg.Radios = append(cfg.Radios, config.Radio{ID: r.ID, Role: config.RoleOff})
			changedCfg = true
			c.addEvent("radio", "Wi-Fi adapter plugged in: "+r.Product, "")
		}
	}
	c.ports = wiredPorts()
	present := map[string]wiredPort{}
	for _, p := range c.ports {
		present[p.Name] = p
		if p.Phone {
			// A phone is an uplink for as long as it is plugged in, and
			// nothing about it is worth remembering.
			continue
		}
		known := false
		for _, e := range cfg.Ethernet {
			known = known || e.Name == p.Name
		}
		if !known {
			cfg.Ethernet = append(cfg.Ethernet, config.EthPort{Name: p.Name, Role: config.EthWAN, Network: config.MainNetwork})
			changedCfg = true
		}
	}
	if changedCfg {
		cfg.Normalize() // ranks the new ports among the uplinks
	}

	// Radios.
	ready := cfg.Ready()
	if ready && c.regdom != cfg.System.Country {
		if err := wifi.SetRegDomain(cfg.System.Country); err != nil {
			c.log.Warn("setting regulatory domain", "err", err)
		}
		c.regdom = cfg.System.Country
		// Channel availability depends on the domain. The kernel takes a
		// moment to apply it, so it is looked at now and once more.
		c.radios = wifi.Discover()
		time.AfterFunc(1500*time.Millisecond, func() { wifi.Forget(); c.Kick() })
	}
	wantAP := map[string]wifi.APSpec{}
	wantSTA := map[string]wifi.STASpec{}
	staStatus := map[string]wifi.STAStatus{}
	for id, sta := range c.stas {
		staStatus[id] = sta.Status()
	}
	c.offAir = nil
	if ready {
		plan := planRadios(cfg, c.radios)
		c.offAir = plan.offAir
		for _, rc := range cfg.Radios {
			hw := plan.hw[rc.ID]
			if hw == nil {
				continue
			}
			role := plan.role[rc.ID]
			if role == config.RoleWAN || role == config.RoleAPWAN {
				spec := wifi.STASpec{Radio: rc.ID, Iface: hw.Iface, Country: cfg.System.Country, Networks: cfg.WAN.Networks}
				if role == config.RoleAPWAN && len(plan.ssids[rc.ID]) > 0 {
					// The access point has to share the uplink's channel,
					// and it is not allowed on every channel the uplink
					// could use.
					spec.Shared = true
					spec.Only5 = []int{}
					if b := hw.Band("5"); b != nil {
						for _, ch := range b.Channels {
							if ch.Usable() {
								spec.Only5 = append(spec.Only5, ch.Freq)
							}
						}
					}
				}
				wantSTA[rc.ID] = spec
			}
			ssids := plan.ssids[rc.ID]
			if len(ssids) == 0 {
				continue
			}
			spec := wifi.APSpec{Radio: *hw, Iface: hw.Iface, Country: cfg.System.Country, Width: rc.Width}
			band, channel := rc.Band, rc.Channel
			// must: the access point goes on exactly this channel or not
			// at all, because the uplink is connected there.
			must := false
			if role == config.RoleAPWAN {
				spec.Iface, spec.Virtual = wifi.VifName(hw.Phy, 0), true
				// A shared radio has one channel, and the uplink decides
				// it: the access point sits on the channel the station
				// is using or, while it is not connected, on the channel
				// of the saved network it is most likely to join. An
				// access point parked elsewhere would stop the station
				// from ever associating. With nothing to follow it stays
				// where it last was: moving costs every device its
				// connection, and is only worth it for an uplink.
				freq := 0
				if st := staStatus[rc.ID]; st.State == "connected" && st.Freq != 0 {
					freq, must = st.Freq, true
				} else if sta := c.stas[rc.ID]; sta != nil {
					if f, ok := sta.KnownInRange(); ok {
						freq = f
					}
				}
				if freq == 0 {
					freq = c.apShared[rc.ID]
				}
				if freq != 0 && hw.Band(wifi.BandOfFreq(freq)) != nil {
					band, channel = wifi.BandOfFreq(freq), wifi.FreqToChannel(freq)
					c.apShared[rc.ID] = freq
				} else if must {
					// Joined on a band this radio cannot broadcast on.
					for _, w := range ssids {
						c.offAir = append(c.offAir, w.ID)
					}
					continue
				}
			} else {
				delete(c.apShared, rc.ID)
			}
			if band == "" || hw.Band(band) == nil {
				band = "2.4"
				if b := hw.Band("5"); b != nil {
					if _, ok := wifi.PickChannel(b, 0); ok {
						band = "5"
					}
				}
			}
			if b := hw.Band(band); b != nil {
				ch, ok := wifi.PickChannel(b, channel)
				if must && (!ok || ch != channel) {
					// A channel the uplink may use and an access point may
					// not. Starting it elsewhere would only knock the
					// uplink off; the network stays off air until the
					// uplink moves.
					for _, w := range ssids {
						c.offAir = append(c.offAir, w.ID)
					}
					continue
				}
				if !ok {
					ch, ok = wifi.PickChannel(b, 0)
				}
				if role == config.RoleAP && channel == 0 && band == "5" {
					// Left to choose, keep clear of an uplink on
					// another radio: two radios a few centimetres
					// apart on neighbouring channels deafen each
					// other.
					if away, found := wifi.ChannelAwayFrom(b, c.uplinkFreq(rc.ID), c.apAuto[rc.ID]); found {
						ch, ok = away, true
						c.apAuto[rc.ID] = away
					}
				}
				if ok {
					spec.Band, spec.Channel = band, ch
					spec.BSS = wifi.Networks(*hw, spec.Iface, ssids, fw.Bridge)
					wantAP[rc.ID] = spec
				}
			}
		}
	}

	// Uplinks, ranked as configured. They are worked out before anything
	// is started so that an interface that stops being an uplink is let
	// go of first: an access point must not start on an interface that
	// still has the upstream network's address on it.
	// The order is carried out by the routing override further down, not
	// by route metrics: those stay what the kind of uplink gives them, so
	// that reordering never costs an uplink its lease.
	rank := func(key string) int {
		for i, k := range cfg.WAN.Order {
			if k == key {
				return i
			}
		}
		return len(cfg.WAN.Order)
	}
	ethMAC := ""
	if cfg.WAN.EthMAC.Mode != config.MACHardware {
		ethMAC = cfg.WAN.EthMAC.Address
	}
	var uplinks []wan.Uplink
	lanPorts := map[string][]string{}
	// tagged are the sub-interfaces of ports that are wanted: of a port
	// whose internet arrives under a VLAN tag, and of a port that carries
	// networks tagged, one for each. Any other the router once made goes,
	// further down.
	tagged := map[string]bool{}
	vlanErr := ""
	// vlanOf makes sure a port has its sub-interface for a tag, on every
	// pass: one that went with its port (an adapter unplugged and plugged
	// in again) is made anew.
	vlanOf := func(port string, id int) (string, bool) {
		sub := config.VLANIfName(port, id)
		tagged[sub] = true
		if err := netx.EnsureVLAN(sub, port, id); err != nil {
			vlanErr = fmt.Sprintf("%s: %v", sub, err)
			return sub, false
		}
		// A sub-interface has its port's hardware address, and on the
		// kernels of the last years keeps to it when that changes. Where
		// it does not, it is told.
		if hw, _, err := netx.HardwareAddr(port); err == nil {
			if own, _, _ := netx.HardwareAddr(sub); own != hw {
				_ = netx.SetMAC(sub, hw)
			}
		}
		return sub, true
	}
	for i, e := range cfg.Ethernet {
		hw, here := present[e.Name]
		if !here {
			continue
		}
		switch e.Role {
		case config.EthWAN:
			if err := netx.SetMAC(e.Name, ethMAC); err != nil {
				c.log.Warn("setting wired MAC", "if", e.Name, "err", err)
			}
			up := wan.Uplink{If: e.Name, Kind: "eth", Key: config.UplinkEth(e.Name), Label: hw.Label, Metric: 100 + i, Rank: rank(config.UplinkEth(e.Name)), IP: e.IP}
			// A prefix for the router's networks is asked for wherever
			// the network is asked for IPv6 addresses at all.
			up.PD = cfg.LAN.IPv6 && !e.IP.V6.Static()
			if e.VLAN != 0 {
				// The uplink is the port's sub-interface for the tag.
				// The port under it stays what it is to everything
				// else: the uplink's key, its place in the order and
				// its metric are the port's.
				var made bool
				if up.If, made = vlanOf(e.Name, e.VLAN); !made {
					continue
				}
			}
			if e.PPPoE.Enabled {
				// The session runs over the port (or its tag) and is an
				// interface of its own, which is the one that reaches
				// the internet.
				up.Link, up.If, up.PPPoE = up.If, config.PPPIfName(e.Name), e.PPPoE
			}
			uplinks = append(uplinks, up)
		case config.EthLAN:
			_ = netx.SetMAC(e.Name, "")
			// What arrives without a tag belongs to the port's own
			// network, if it has one: the port itself is in that
			// network's bridge. Each network it carries tagged has a
			// sub-interface of the port in its bridge, and the kernel
			// hands a tagged frame to the sub-interface for its tag
			// before the port's bridge sees it. Everything that goes by
			// a network's bridge (addresses, the firewall, rules, which
			// network a device is on) is therefore the same for a device
			// that arrives tagged.
			if e.Network != "" {
				lanPorts[e.Network] = append(lanPorts[e.Network], e.Name)
			}
			for _, id := range e.Tagged {
				n := cfg.Network(id)
				if n == nil || n.VLAN == 0 {
					continue
				}
				if sub, made := vlanOf(e.Name, n.VLAN); made {
					lanPorts[id] = append(lanPorts[id], sub)
				}
			}
		}
	}
	nPhone := 0
	for _, p := range c.ports {
		if p.Phone {
			uplinks = append(uplinks, wan.Uplink{If: p.Name, Kind: "phone", Key: config.UplinkPhone, Label: p.Label, Metric: 300 + nPhone, Rank: rank(config.UplinkPhone), PD: cfg.LAN.IPv6})
			nPhone++
		}
	}
	staIDs := make([]string, 0, len(wantSTA))
	for id := range wantSTA {
		staIDs = append(staIDs, id)
	}
	sort.Strings(staIDs)
	// joined is the network each wireless uplink is on, by interface.
	joined := map[string]string{}
	for i, id := range staIDs {
		up := wan.Uplink{If: wantSTA[id].Iface, Kind: "wifi", Key: config.UplinkWifi, Metric: 200 + i, Rank: rank(config.UplinkWifi)}
		// How a wireless uplink gets its addresses belongs to the network
		// it is on (or is joining).
		if ssid := staStatus[id].SSID; ssid != "" {
			joined[up.If] = ssid
			for _, n := range cfg.WAN.Networks {
				if n.SSID == ssid {
					up.IP = n.IP
				}
			}
		}
		up.PD = cfg.LAN.IPv6 && !up.IP.V6.Static()
		uplinks = append(uplinks, up)
	}

	for id, sta := range c.stas {
		if _, ok := wantSTA[id]; !ok {
			delete(c.staMAC, sta.Spec().Iface)
			sta.Stop()
			delete(c.stas, id)
		}
	}
	for id, ap := range c.aps {
		if _, ok := wantAP[id]; !ok {
			ap.Stop()
			delete(c.aps, id)
			delete(c.apKeys, id)
		}
	}
	wifiMAC := ""
	if cfg.WAN.WifiMAC.Mode != config.MACHardware {
		wifiMAC = cfg.WAN.WifiMAC.Address
	}
	apKey := func(spec wifi.APSpec) string {
		return fmt.Sprintf("%s|%v|%s|%d|%d|%s|%+v", spec.Iface, spec.Virtual, spec.Band, spec.Channel, spec.Width, spec.Country, spec.BSS)
	}
	// An access point that is about to change is stopped before stations
	// start: when a radio changes role, its interface has to be free.
	for id, spec := range wantAP {
		if ap := c.aps[id]; ap != nil && c.apKeys[id] != apKey(spec) {
			ap.Stop()
		}
	}
	c.wan.Apply(uplinks, cfg.WAN.Probe)
	netx.PruneVLANs(config.MadeIf, tagged)
	if vlanErr != c.vlanErr {
		c.vlanErr = vlanErr
		if vlanErr != "" {
			c.log.Warn("a port's interface for a VLAN could not be set up", "err", vlanErr)
		}
	}
	for id, spec := range wantSTA {
		sta := c.stas[id]
		// The address is set when the policy for it changes, and once
		// when a radio is first used. Not whenever the interface's
		// address differs from the one wanted: an adapter that will not
		// take the address would have its connection torn down on every
		// pass.
		if applied, seen := c.staMAC[spec.Iface]; !seen || applied != wifiMAC {
			c.staMAC[spec.Iface] = wifiMAC
			cur, perm, _ := netx.HardwareAddr(spec.Iface)
			want := wifiMAC
			if want == "" {
				want = perm
			}
			if cur != want {
				if sta != nil {
					sta.Stop()
				}
				if err := netx.SetMAC(spec.Iface, wifiMAC); err != nil {
					c.log.Warn("setting Wi-Fi MAC", "if", spec.Iface, "err", err)
				} else if now, _, _ := netx.HardwareAddr(spec.Iface); now != want {
					c.log.Warn("this Wi-Fi adapter does not take the address asked for", "if", spec.Iface, "wanted", want, "has", now)
				}
			}
		}
		if sta == nil {
			sta = &wifi.STA{Log: c.log, RunDir: c.opt.RunDir, OnChange: c.Kick}
			c.stas[id] = sta
		}
		restarted, err := sta.Start(spec)
		if err != nil {
			c.log.Error("starting station", "err", err)
		}
		// On a shared radio the station keeps quiet while the access
		// point starts or moves: see wifi.STA.Steer. It waits until the
		// access point is up, or has shown that it cannot be, or has had
		// long enough: the uplink matters more than being tidy.
		hold := false
		connected := staStatus[id].State == "connected" && !restarted
		if ap, shared := wantAP[id]; shared && !connected {
			cur := c.aps[id]
			switch {
			case cur == nil || c.apKeys[id] != apKey(ap):
				hold = true // about to be started, further down
			default:
				st := cur.Status().State
				hold = st != "up" && st != "failed" && time.Since(c.apStarted[id]) < 25*time.Second
			}
		}
		sta.Steer(hold)
	}
	for id, spec := range wantAP {
		key := apKey(spec)
		if c.apKeys[id] == key {
			continue
		}
		ap := c.aps[id]
		if ap == nil {
			ap = &wifi.AP{Log: c.log, RunDir: c.opt.RunDir, OnChange: c.Kick}
			c.aps[id] = ap
		}
		if !spec.Virtual {
			// A radio that used to be an uplink goes back to its own
			// address.
			_ = netx.SetMAC(spec.Iface, "")
			delete(c.staMAC, spec.Iface)
		}
		ap.Start(spec)
		c.apKeys[id] = key
		c.apStarted[id] = time.Now()
	}

	// An uplink that has used up its data is stepped past as one that is
	// down would be.
	states := c.wan.States()
	spent := c.countData(cfg, uplinks, joined)
	inOrder := usable(states, spent)
	active := wan.Active(inOrder)
	c.inUse.Store(&inUse{spent: spent, metered: active != nil && cfg.DataLimitOf(active.Key, joined[active.If]).Enabled})
	src := sources(cfg, states, spent)

	// Move a network out of the way of the upstream network (and of the
	// router's other networks, should it have to move onto one's range).
	if cfg.LAN.AutoRenumber {
		var upstream []netip.Prefix
		for _, s := range states {
			if p, err := netip.ParsePrefix(s.IPv4); err == nil {
				upstream = append(upstream, p)
			}
		}
		for i := range cfg.Networks {
			n := &cfg.Networks[i]
			// Not onto the WireGuard server's range either, which cannot
			// move: the devices' configurations have its addresses.
			avoid := append([]netip.Prefix{netip.MustParsePrefix(cfg.Inbound.Server.Address)}, upstream...)
			cur := netip.MustParsePrefix(n.Address)
			collides := false
			for _, u := range upstream {
				collides = collides || u.Masked().Overlaps(cur.Masked())
			}
			if !collides {
				continue
			}
			for j, o := range cfg.Networks {
				if j != i {
					avoid = append(avoid, netip.MustParsePrefix(o.Address))
				}
			}
			next, ok := lan.Renumber(cur, avoid)
			if !ok {
				continue
			}
			c.addEvent("lan", fmt.Sprintf("%s now uses the addresses %s. The network the router joined uses %s as well.", n.Name, next.Masked(), cur.Masked()), "")
			n.Address = next.String()
			for d := range cfg.Devices {
				if a, err := netip.ParseAddr(cfg.Devices[d].IP); err == nil && cur.Masked().Contains(a) {
					if m, ok := lan.Remap(a, cur, next); ok && m != next.Addr() {
						cfg.Devices[d].IP = m.String()
					} else {
						cfg.Devices[d].IP = ""
					}
				}
			}
			changedCfg = true
		}
	}

	// Who is cut off at this moment: the devices that are paused, and the
	// members of the groups that are offline by their switch, a schedule
	// or a timer (see groups.go).
	if (!c.clockTrusted || c.heard.Load() != nil) && !c.virtualClock && system.NTPSynced() {
		c.clockSet("a time server")
	}
	groups, held := sched.Evaluate(cfg, c.now())
	c.groupEvents(cfg, groups)
	cutOff := heldMACs(held)

	// Captive portal: one device is let straight through to sign in.
	captive := active != nil && active.Internet == wan.StCaptive
	devList := c.devs.List()
	if captive {
		online := func(mac string) bool {
			for _, d := range devList {
				if d.MAC == mac {
					return d.Online
				}
			}
			return false
		}
		if c.portalDev == "" || (!c.portalManual && !online(c.portalDev)) {
			c.portalDev = ""
			var first int64
			for _, d := range devList {
				if _, cut := held[d.MAC]; cut {
					continue // it could not sign in anyway
				}
				if d.Online && (first == 0 || d.OnlineSince < first) {
					first, c.portalDev = d.OnlineSince, d.MAC
				}
			}
		}
		if !c.wasCaptive {
			c.addEvent("portal", "The network the router joined asks for a sign-in before it lets anything online", c.portalDev)
		}
	} else {
		if c.wasCaptive && active != nil && active.Internet == wan.StOnline {
			c.addEvent("portal", "Signed in. The router is online.", "")
		}
		c.portalDev, c.portalManual = "", false
	}
	c.wasCaptive = captive
	var portalDevs []string
	if c.portalDev != "" {
		portalDevs = []string{c.portalDev}
	}

	// A prefix an uplink's network has delegated belongs to that uplink:
	// only while it is the one in use, and has a way out for IPv6, are
	// its /64s given to the router's networks. Devices then hold
	// addresses that the provider routes here and that leave as they
	// are. When the router moves to another uplink they are taken back,
	// and the devices told (see lan) to stop using them.
	delegated := map[string]netip.Prefix{}
	for _, s := range states {
		if p, err := netip.ParsePrefix(s.Prefix); err == nil {
			delegated[s.If] = p
		}
	}
	global := map[string]netip.Prefix{}
	if cfg.LAN.IPv6 && fw.HaveIPv6() && active != nil && active.HasV6 {
		ids := make([]string, 0, len(cfg.Networks))
		for _, n := range cfg.Networks {
			ids = append(ids, n.ID)
		}
		global = lan.Carve(delegated[active.If], ids)
	}
	if fmt.Sprint(global) != fmt.Sprint(c.global) {
		c.log.Info("delegated prefix shared out among the networks", "now", global, "before", c.global)
	}
	c.global = global

	// LAN.
	routerAddr := netip.MustParsePrefix(cfg.Main().Address)
	d := lan.Desired{BridgeMAC: bridgeMAC(c.identity.Public), LeaseMinutes: cfg.LAN.LeaseMinutes, Domain: cfg.LAN.Domain}
	for _, n := range cfg.Networks {
		ln := lan.Net{Bridge: fw.Bridge(n.ID), Addr: netip.MustParsePrefix(n.Address), Ports: lanPorts[n.ID]}
		if cfg.LAN.IPv6 {
			ula, pfx := n.ULA()
			ln.ULA = netip.PrefixFrom(ula, pfx.Bits())
			ln.Global = global[n.ID]
		}
		d.Nets = append(d.Nets, ln)
	}
	for _, dev := range cfg.Devices {
		if dev.IP != "" {
			d.Reservations = append(d.Reservations, lan.Reservation{MAC: dev.MAC, IP: dev.IP})
		}
	}
	if captive && active.CaptiveAPI != "" {
		d.CaptiveURL = active.CaptiveAPI
	}
	renumbered, err := c.lan.Apply(d)
	if err != nil {
		c.log.Error("LAN setup", "err", err)
	}
	if renumbered && c.lanApplied {
		// Clients still hold leases for the old subnet; make wireless
		// ones reconnect so they ask again.
		for id := range c.apKeys {
			delete(c.apKeys, id)
		}
		c.Kick()
	}
	c.lanApplied = true

	// Tunnels.
	// From here on the VPN profiles are seen as they run: an MPQUIC
	// profile with the settings of its interface. The stored
	// configuration is left as it is.
	// An mpquic is stopped before its interface is taken away, and
	// started once it is there.
	c.mpq.Retire(cfg.VPNs)
	running := *cfg
	running.VPNs = mpquic.Effective(cfg.VPNs)
	c.vpn.Apply(running.VPNs)
	c.mpq.Apply(cfg.VPNs)
	c.applyInbound(cfg, active)
	c.shaped = shapeSources(cfg, uplinks, joined)
	c.applyShaping()

	// Firewall and routing.
	var wanIfs []string
	wanMTU := map[string]int{}
	for _, u := range uplinks {
		wanIfs = append(wanIfs, u.If)
		// An uplink on which packets have less room than on Ethernet.
		// A PPPoE session's interface is only there while the session
		// is, and has the same 1492 bytes every time: the rules for it
		// do not come and go with it.
		mtu := netx.MTU(u.If)
		if mtu == 0 && u.PPPoE.Enabled {
			mtu = pppoeMTU
		}
		if mtu >= 1280 && mtu < 1500 {
			wanMTU[u.If] = mtu
		}
	}
	plan := fw.BuildPlan(&running, fw.Runtime{
		WANIfs: wanIfs, Delegated: delegated, WANMTU: wanMTU, Global: global, Addrs6: forwardAddrs6(cfg, devList), Sources: src.fw,
		Held: cutOff, PortalDevs: portalDevs, Play: c.apps.Status().ID != "", Geo: c.geo.Ranges, GeoVersion: c.geo.Version(),
	})
	c.forwards = plan.Forwards
	flush := false
	if key := fw.Fingerprint(plan); key != c.planKey {
		if err := c.fwm.Apply(plan); err != nil {
			c.log.Error("firewall", "err", err)
		} else {
			// Connections are only made to start over when something that
			// decides their way has changed, not when, say, SSH is
			// switched on or an uplink is plugged in.
			class := fw.ClassKey(plan)
			flush = c.planKey != "" && class != c.classKey
			c.planKey, c.classKey = key, class
		}
	}
	if !c.forwarding && c.planKey != "" {
		// Nothing is forwarded until there are rules to forward by.
		if err := fw.EnableForwarding(); err != nil {
			c.log.Warn("enabling forwarding", "err", err)
		}
		c.forwarding = true
	}
	if !c.acctEnabled && c.planKey != "" {
		// Per-connection byte counters for the flow list. The setting
		// only exists once connection tracking is loaded, which the
		// ruleset above has just seen to.
		netx.Sysctl("net/netfilter/nf_conntrack_acct", "1")
		c.acctEnabled = true
	}
	routes := c.vpn.Routes(running.VPNs)
	// The uplink in use is named to the kernel outright (see
	// fw.UplinkOverride), whether or not it is the one the main table
	// would have picked.
	var override *fw.UplinkOverride
	inUseIf := ""
	switch {
	case active != nil:
		override, inUseIf = wayOut(active), active.If
	case len(spent) > 0:
		// Every uplink that could be used is out of data. The table then
		// refuses both families: left empty, it would leave everything to
		// the main table, whose default route still leads out by one of
		// them.
		override = &fw.UplinkOverride{}
	}
	if inUseIf != c.overrideIf {
		c.overrideIf = inUseIf
		if inUseIf != "" {
			c.log.Info("uplink in use", "if", inUseIf)
		}
	}
	if key := fmt.Sprintf("%+v|%+v|%v", routes, override, src.routes); key != c.routeKey {
		if err := fw.SyncRouting(routes, override, src.routes); err != nil {
			c.log.Error("policy routing", "err", err)
		} else {
			// Connections have to find their way anew when a tunnel, the
			// uplink in use or an uplink that a route names has changed;
			// not when some other uplink has come or gone, which only has
			// its own table made or emptied.
			moved := fmt.Sprintf("%+v|%+v|%v", routes, override, src.routed)
			flush = flush || (c.routeKey != "" && moved != c.movedKey)
			c.routeKey, c.movedKey = key, moved
		}
	}
	if flush {
		// Paths changed: existing flows must be classified again rather
		// than continue on a route that no longer applies to them.
		if err := fw.FlushConntrack(); err != nil {
			c.log.Debug("conntrack flush", "err", err)
		} else {
			c.log.Debug("connection tracking flushed: paths changed")
		}
	}

	c.applyDNS(&running, inOrder, active, src.dns, portalDevs, cutOff, routerAddr, routes, global)
	c.applySystem(cfg)
	c.applyControl(cfg)
	c.applyDiscovery(cfg)

	if changedCfg && !c.resetting {
		cfg.Rev++
		if err := cfg.Validate(); err != nil {
			// What the router changed by itself must be as sound as what
			// it accepts from the app; a file that does not load would
			// cost every setting at the next start.
			c.log.Error("the configuration as changed by the router is not valid; not saved", "err", err)
		} else if err := c.store.Save(cfg); err != nil {
			c.log.Error("saving configuration", "err", err)
		}
	}
	c.publishStatus()
}

func (c *Core) applyDNS(cfg *config.Config, states []wan.State, active *wan.State, sources map[string]dnsfwd.SourceDNS, portalDevs, cutOff []string, router netip.Prefix, routes []fw.VPNRoutes, global map[string]netip.Prefix) {
	pol := &dnsfwd.Policy{
		Hosts:      map[string][]netip.Addr{},
		Reverse:    map[netip.Addr]string{},
		Blocked:    dnsfwd.NewSuffixSet(cfg.DNS.Blocked),
		Rules:      dnsfwd.RulesFrom(cfg, global),
		Adblock:    cfg.DNS.Adblock.Enabled,
		AdAllow:    dnsfwd.NewSuffixSet(cfg.DNS.Adblock.Allow),
		Default:    cfg.Policy.Default,
		PortalDevs: map[string]bool{},
		VPN:        map[string]dnsfwd.VPNDNS{},
		Source:     sources,
		NetRoute:   dnsfwd.NetRoutesFrom(cfg, global),
	}
	pol.SetDevices(cfg, cutOff)
	// The forwarder answers on the router's address in every network;
	// the router's own name is its address in the main one. Devices are
	// told the private addresses, which stay the same whatever the
	// provider does. The forwarder answers on the router's addresses in a
	// delegated prefix all the same: a lookup that is redirected to the
	// router (dns.intercept) arrives at whichever of the bridge's
	// addresses the kernel picks, and it picks the newest.
	listen := []string{"127.0.0.1:53"}
	own := []netip.Addr{router.Addr()}
	for i, n := range cfg.Networks {
		a, _ := n.Prefix()
		listen = append(listen, net.JoinHostPort(a.String(), "53"))
		if cfg.LAN.IPv6 && fw.HaveIPv6() {
			ula, _ := n.ULA()
			listen = append(listen, net.JoinHostPort(ula.String(), "53"))
			if i == 0 {
				own = append(own, ula)
			}
			if g, ok := global[n.ID]; ok {
				listen = append(listen, net.JoinHostPort(g.Addr().String(), "53"))
			}
		}
	}
	// And on its address in the WireGuard server's range, which is the
	// one the devices that connect from outside are told.
	serverAddrs, _ := c.serverAddrs(cfg)
	for _, a := range serverAddrs {
		listen = append(listen, net.JoinHostPort(a.String(), "53"))
	}
	for _, n := range []string{"porter", "porter." + cfg.LAN.Domain} {
		pol.Hosts[n] = own
	}
	for _, a := range own {
		pol.Reverse[a] = "porter." + cfg.LAN.Domain
	}
	hosts := c.devs.Hosts()
	names := make([]string, 0, len(hosts))
	for name := range hosts {
		names = append(names, name)
	}
	sort.Strings(names) // names that differ only in case: always the same one wins
	for _, name := range names {
		addrs := hosts[name]
		name = strings.ToLower(name)
		if _, taken := pol.Hosts[name]; taken {
			continue
		}
		pol.Hosts[name] = addrs
		pol.Hosts[name+"."+cfg.LAN.Domain] = addrs
		for _, a := range addrs {
			pol.Reverse[a] = name + "." + cfg.LAN.Domain
		}
	}
	c.ads.Configure(cfg.DNS.Adblock.Enabled, cfg.DNS.Adblock.Lists)
	for _, m := range portalDevs {
		pol.PortalDevs[m] = true
	}
	var wanDNS []string
	if active != nil {
		wanDNS = active.DNS
	} else {
		for _, s := range states {
			wanDNS = append(wanDNS, s.DNS...)
		}
	}
	for _, s := range wanDNS {
		if u, err := config.ParseUpstream(s); err == nil {
			pol.WAN = append(pol.WAN, u)
		}
	}
	for _, s := range cfg.DNS.Upstreams {
		if u, err := config.ParseUpstream(s); err == nil {
			pol.Direct = append(pol.Direct, u)
			pol.DirectCustom = true
		}
	}
	if !pol.DirectCustom {
		pol.Direct = pol.WAN
	}
	for i, v := range cfg.VPNs {
		vd := dnsfwd.VPNDNS{Mark: fw.MarkVPN(i), KillSwitch: v.KillSwitch, Up: i < len(routes) && routes[i].Up}
		if vd.Up {
			for _, p := range routes[i].Allowed {
				vd.Public = vd.Public || p.Contains(dnsfwd.PublicProbe)
			}
		}
		for _, s := range v.WireGuard.DNS {
			if u, err := config.ParseUpstream(s); err == nil {
				vd.Servers = append(vd.Servers, u)
			}
		}
		pol.VPN[v.ID] = vd
	}
	keyBytes, _ := json.Marshal(struct {
		P *dnsfwd.Policy
		L []string
	}{pol, listen})
	if key := string(keyBytes); key != c.dnsKey {
		c.dns.SetPolicy(pol)
		if err := c.dns.Listen(listen); err != nil {
			c.log.Warn("DNS listener", "err", err)
			return // retry on the next pass
		}
		c.dnsKey = key
	}
}

func (c *Core) applySystem(cfg *config.Config) {
	key := fmt.Sprintf("%+v", cfg.System.SSH)
	if key == c.sysKey {
		return
	}
	c.sysKey = key
	if err := system.SetSSH(c.opt.DataDir, cfg.System.SSH.Enabled, cfg.System.SSH.AuthorizedKeys); err != nil {
		c.log.Warn("SSH setup", "err", err)
	}
}

// shapeSources lists the uplinks that are to be held to a speed, with
// what the configuration says of each: a wired port's own setting, a
// phone's, and for Wi-Fi that of the network the router has joined
// (joined, by interface).
func shapeSources(cfg *config.Config, uplinks []wan.Uplink, joined map[string]string) []shape.Source {
	var out []shape.Source
	for _, u := range uplinks {
		set := cfg.ShapingOf(u.Key, joined[u.If])
		if !set.Enabled {
			continue
		}
		// The uplink's interface is the one its traffic leaves by, a
		// session's or a VLAN's included: that is where the queue goes.
		src := shape.Source{Key: u.Key, If: u.If, UpKbps: set.UpKbps, DownKbps: set.DownKbps, PPPoE: u.PPPoE.Enabled}
		if port, wired := config.EthOfUplink(u.Key); wired {
			for _, e := range cfg.Ethernet {
				src.VLAN = src.VLAN || (e.Name == port && e.VLAN != 0)
			}
		}
		out = append(out, src)
	}
	return out
}

// applyShaping holds the uplinks to their speeds: all that are to be,
// except one whose speed is being measured.
func (c *Core) applyShaping() {
	list := make([]shape.Source, len(c.shaped))
	for i, s := range c.shaped {
		s.Bypass = s.Key == c.measuring
		list[i] = s
	}
	c.shape.Apply(list)
}

// applyDiscovery runs the relay for multicast DNS between the networks the
// configuration pairs up, on their bridges, which are there by now.
func (c *Core) applyDiscovery(cfg *config.Config) {
	peers := cfg.DiscoveryPeers()
	var nets []mdns.Net
	for _, n := range cfg.Networks {
		if len(peers[n.ID]) == 0 {
			continue
		}
		entry := mdns.Net{If: fw.Bridge(n.ID)}
		for _, id := range peers[n.ID] {
			entry.Peers = append(entry.Peers, fw.Bridge(id))
		}
		nets = append(nets, entry)
	}
	c.mdns.Apply(nets, cfg.LAN.IPv6 && fw.HaveIPv6())
}

func (c *Core) geoDataPath() string { return filepath.Join(c.opt.DataDir, "geoip.csv.gz") }

// online reports whether the active uplink reaches the internet. Safe
// from any goroutine.
func (c *Core) online() bool {
	a := c.active(c.wan.States())
	return a != nil && a.Internet == wan.StOnline
}

// runGeoUpdates keeps the country database current. DB-IP publishes one
// per month; the router looks for the current month's once it is online,
// checks that the download is a complete database, and swaps it in.
func (c *Core) runGeoUpdates(ctx context.Context) {
	urlTemplate := geoip.URLTemplate
	minRanges := geoip.MinRanges
	// Overridable so tests can serve a small database locally.
	if v := os.Getenv("PORTER_GEOIP_URL"); v != "" {
		urlTemplate = v
	}
	if v, err := strconv.Atoi(os.Getenv("PORTER_GEOIP_MIN")); err == nil {
		minRanges = v
	}
	client := &http.Client{}
	var lastTry time.Time
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		forced := false
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-c.geoCheck:
			forced = true
		}
		month := geoip.Month(time.Now())
		var have string
		c.do(func() { have = c.geo.Version() })
		// Not while the uplink in use has only so much data, unless
		// somebody asked: the database can wait for a better line.
		if have >= month || !c.online() || (!forced && (c.sparing() || time.Since(lastTry) < 12*time.Hour)) {
			continue
		}
		lastTry = time.Now()
		db, notFound, err := geoip.Download(ctx, client, urlTemplate, month, c.geoDataPath(), minRanges)
		switch {
		case notFound:
			c.log.Debug("this month's country database is not published yet", "month", month)
		case err != nil:
			c.log.Warn("country database update failed", "err", err)
		default:
			c.do(func() { c.geo = db })
			c.addEvent("update", "Country database updated to "+month, "")
			c.Kick() // country rules are re-applied with the new ranges
		}
	}
}

// resolveDirect looks a name up through the uplink (used for VPN
// endpoints, which by definition cannot be resolved through the VPN).
func (c *Core) resolveDirect(ctx context.Context, host string) ([]netip.Addr, error) {
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, "127.0.0.1:53")
	}}
	return r.LookupNetIP(ctx, "ip", host)
}

// bridgeMAC derives a stable locally administered address for the LAN
// bridge, so that clients' neighbour caches survive membership changes.
func bridgeMAC(seed []byte) string {
	if len(seed) < 5 {
		return ""
	}
	return fmt.Sprintf("02:%02x:%02x:%02x:%02x:%02x", seed[0], seed[1], seed[2], seed[3], seed[4])
}

// uplinkFreq returns the frequency a station on another radio than the
// given one is connected on, or 0.
func (c *Core) uplinkFreq(radio string) int {
	for id, sta := range c.stas {
		if id == radio {
			continue
		}
		if st := sta.Status(); st.State == "connected" && st.Freq != 0 {
			return st.Freq
		}
	}
	return 0
}

// pppoeMTU is what is left of an Ethernet frame for a packet inside a
// PPPoE session.
const pppoeMTU = 1492

// wiredPort is a physical non-wireless network interface.
type wiredPort struct {
	Name string
	// Phone: the interface is a phone sharing its connection over USB.
	Phone bool
	// Label is what a USB device calls itself.
	Label string
}

func wiredPorts() []wiredPort {
	entries, _ := os.ReadDir("/sys/class/net")
	var out []wiredPort
	for _, e := range entries {
		name := e.Name()
		base := filepath.Join("/sys/class/net", name)
		if _, err := os.Stat(filepath.Join(base, "device")); err != nil {
			// Virtual interface. Test rigs use veth pairs named like
			// real ports, which are accepted.
			if !(strings.HasPrefix(name, "eth") || strings.HasPrefix(name, "lan") || strings.HasPrefix(name, "usb")) || name == "lo" {
				continue
			}
		}
		// Nor the router's own interfaces, among them those it makes on
		// top of a port (a VLAN's, a PPPoE session's).
		if wifi.IsWireless(name) || strings.HasPrefix(name, "wg-") || strings.HasPrefix(name, "br-") || config.MadeIf(name) {
			continue
		}
		p := wiredPort{Name: name}
		driver := ""
		if l, err := os.Readlink(filepath.Join(base, "device", "driver")); err == nil {
			driver = filepath.Base(l)
		}
		// For USB the product string sits on the device above the
		// interface the driver bound to.
		if b, err := os.ReadFile(filepath.Join(base, "device", "..", "product")); err == nil {
			p.Label = strings.TrimSpace(string(b))
		}
		// The address the device came with, not one the router has given
		// it since: an Ethernet adapter told to use a private address is
		// still an Ethernet adapter.
		address := readTrim(filepath.Join(base, "address"))
		if _, perm, err := netx.HardwareAddr(name); err == nil && perm != "" && perm != "00:00:00:00:00:00" {
			address = perm
		}
		p.Phone = isPhone(name, driver, address)
		if p.Phone && p.Label == "" {
			p.Label = "Phone"
			if driver == "ipheth" {
				p.Label = "iPhone"
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func readTrim(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// isPhone decides whether a wired interface is a phone sharing its
// connection over USB rather than an Ethernet port, from the driver that
// runs it and its address.
func isPhone(name, driver, address string) bool {
	switch driver {
	case "ipheth":
		// An iPhone with Personal Hotspot.
		return true
	case "rndis_host":
		// The way older Android phones tether.
		return true
	case "cdc_ncm", "cdc_ether", "cdc_eem":
		// Newer Android phones, and also many real Ethernet adapters.
		// A phone makes its address up (the "locally administered" bit
		// is set); an adapter has one from its manufacturer.
		hw, err := net.ParseMAC(address)
		return err == nil && len(hw) == 6 && hw[0]&0x02 != 0
	case "":
		// How test rigs name a stand-in for a phone.
		return strings.HasPrefix(name, "usb")
	}
	return false
}

// radioPlan is what the configuration asks of the radios that are
// present, as far as they can do it.
type radioPlan struct {
	hw    map[string]*wifi.Radio   // radios present and usable, by id
	role  map[string]string        // the role each will actually have
	ssids map[string][]config.SSID // the Wi-Fi networks each carries
	// offAir lists the ids of the Wi-Fi networks that are switched on but
	// fit on no radio, and notes says, for people, what could not be done
	// as asked.
	offAir []string
	notes  []string
}

func radioName(r *wifi.Radio) string {
	if r.ID == "builtin" {
		return "The built-in radio"
	}
	if r.Product != "" {
		return r.Product
	}
	return "The USB adapter"
}

// planRadios works out which radio does what. It depends on nothing but
// its arguments, so it can also say what a configuration that is only
// being considered would lead to.
func planRadios(cfg *config.Config, radios []wifi.Radio) radioPlan {
	p := radioPlan{hw: map[string]*wifi.Radio{}, role: map[string]string{}, ssids: map[string][]config.SSID{}}
	var on []config.SSID
	for _, w := range cfg.Wifi {
		if w.Enabled && w.SSID != "" && w.Passphrase != "" {
			on = append(on, w)
		}
	}
	var aps []string
	var capacity []int
	for _, rc := range cfg.Radios {
		var hw *wifi.Radio
		for i := range radios {
			if radios[i].ID == rc.ID {
				hw = &radios[i]
			}
		}
		if hw == nil || hw.Iface == "" {
			continue
		}
		p.hw[rc.ID] = hw
		role := rc.Role
		if role == config.RoleAPWAN && !hw.APSTA {
			// Not possible on this radio; the uplink matters more.
			role = config.RoleWAN
			p.notes = append(p.notes, radioName(hw)+" cannot broadcast your Wi-Fi and join another network at the same time. It will only join.")
		}
		if (role == config.RoleWAN || role == config.RoleAPWAN) && !hw.STA {
			role = config.RoleOff
		}
		if (role == config.RoleAP || role == config.RoleAPWAN) && !hw.AP {
			p.notes = append(p.notes, radioName(hw)+" cannot broadcast Wi-Fi. It can only join a network.")
			role = map[string]string{config.RoleAP: config.RoleOff, config.RoleAPWAN: config.RoleWAN}[role]
		}
		p.role[rc.ID] = role
		switch role {
		case config.RoleAP:
			aps, capacity = append(aps, rc.ID), append(capacity, max(hw.MaxAP, 1))
		case config.RoleAPWAN:
			aps, capacity = append(aps, rc.ID), append(capacity, max(hw.MaxAPSTA, 1))
		}
	}
	carried := map[int]bool{}
	for r, picks := range wifi.Assign(capacity, len(on)) {
		for _, i := range picks {
			p.ssids[aps[r]] = append(p.ssids[aps[r]], on[i])
			carried[i] = true
		}
	}
	for i, w := range on {
		if carried[i] || len(aps) == 0 {
			continue
		}
		p.offAir = append(p.offAir, w.ID)
		most := 0
		for _, c := range capacity {
			most = max(most, c)
		}
		if most <= 1 {
			p.notes = append(p.notes, fmt.Sprintf("“%s” will not be broadcast: this radio can broadcast one Wi-Fi network at a time. A second radio, or a USB Wi-Fi adapter that can broadcast several, would carry it.", w.SSID))
		} else {
			p.notes = append(p.notes, fmt.Sprintf("“%s” will not be broadcast: the radios cannot broadcast this many Wi-Fi networks at once.", w.SSID))
		}
	}
	return p
}
