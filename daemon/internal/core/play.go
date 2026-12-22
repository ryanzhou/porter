package core

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ryanzhou/porter/daemon/internal/fw"
	"github.com/ryanzhou/porter/daemon/internal/play"
	"github.com/ryanzhou/porter/daemon/internal/proto"
)

// playIdle is how long nobody has to have played for the display to show
// the status again.
const playIdle = 10 * time.Minute

// newPlay makes the host of the apps on the display; c.disp is there.
func (c *Core) newPlay() *play.Host {
	return &play.Host{Log: c.log, Show: c.disp.Play, Ended: c.Kick, Idle: playIdle,
		Dir:   filepath.Join(c.opt.DataDir, "games"),
		Alive: func() bool { return c.disp.Status().Present }}
}

// startApp starts an app on the display. Its page is reached at the
// router's address in the main network, from every network: the code on
// the display is scanned by devices on any of them. The address and not
// the router's name, which a device that uses a DNS server of its own
// would not find.
func (c *Core) startApp(id string) *proto.Error {
	if c.disp == nil || !c.disp.Status().Present {
		return proto.Errf(proto.ErrNotFound, "There is no display connected to the router.")
	}
	var url string
	c.do(func() {
		addr, _ := c.cfg.Main().Prefix()
		url = "http://" + addr.String() + "/"
	})
	err := c.apps.Start(id, fmt.Sprintf(":%d", fw.PlayPort), url)
	if errors.Is(err, play.ErrUnknown) {
		return proto.Errf(proto.ErrNotFound, "The router does not have this app.")
	}
	if err != nil {
		return proto.Errf(proto.ErrInternal, "The app could not be started: "+err.Error())
	}
	// The next pass opens the firewall for its page and tells the phones.
	c.Kick()
	return nil
}
