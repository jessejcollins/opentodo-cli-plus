package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jessejcollins/opentodo-cli-plus/internal/api"
	"github.com/jessejcollins/opentodo-cli-plus/internal/assist"
	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
	"github.com/jessejcollins/opentodo-cli-plus/internal/pushsync"
	focus "github.com/jessejcollins/opentodo-cli-plus/internal/session"
	"github.com/jessejcollins/opentodo-cli-plus/internal/store"
	"github.com/jessejcollins/opentodo-cli-plus/internal/tui"
)

const demoUsage = `otclip demo: try otclip on a made-up account, or take pictures of it

Usage:
  otclip demo [--theme ID] [--date YYYY-MM-DD] [--encrypted]

  --theme ID          start in a theme, such as tokyo-night (press , to change it)
  --date YYYY-MM-DD   the day it is, so that pictures don't change with the date
  --encrypted         make the account end-to-end encrypted (the header shows 🔒)

The account lives inside otclip and is gone when you quit. The demo reads no
config file, contacts no server and saves nothing.
`

// demoOptions are the demo's flags.
type demoOptions struct {
	theme     string
	date      time.Time // zero: today
	encrypted bool
}

func parseDemoFlags(args []string) (demoOptions, error) {
	var o demoOptions
	fs := flag.NewFlagSet("otclip demo", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, demoUsage) }
	fs.StringVar(&o.theme, "theme", "", "")
	date := fs.String("date", "", "")
	fs.BoolVar(&o.encrypted, "encrypted", false, "")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("otclip demo takes no %q: see `otclip demo --help`", fs.Arg(0))
	}
	if *date != "" {
		day, err := time.ParseInLocation(time.DateOnly, *date, time.Local)
		if err != nil {
			return o, fmt.Errorf("--date wants a day such as 2026-12-06, not %q", *date)
		}
		o.date = day.Add(10 * time.Hour) // mid-morning
	}
	return o, nil
}

// demo is otclip on a made-up account inside this program.
type demo struct {
	opt   tui.Options
	close func()
}

// newDemo starts the account and connects otclip to it. Nothing outside
// this program is read or written, but a folder for the device's state,
// which close removes.
func newDemo(o demoOptions) (*demo, error) {
	fake := fakeserver.Options{Demo: true, Today: o.date}
	if o.encrypted {
		// The passphrase is never asked for: the demo holds the key.
		fake.Passphrase, fake.Iterations = "demo", 1000
	}
	srv, err := fakeserver.New(fake)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "otclip-demo-")
	if err != nil {
		srv.Close()
		return nil, err
	}
	d := &demo{close: func() { srv.Close(); _ = os.RemoveAll(dir) }}
	fail := func(err error) (*demo, error) { d.close(); return nil, err }

	c, err := api.New(srv.URL, fakeserver.Token, userAgent())
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	me, err := c.Me(ctx)
	if err != nil {
		return fail(err)
	}
	st, err := store.New(c, me, srv.Key())
	if err != nil {
		return fail(err)
	}
	device := pushsync.Path(dir, srv.URL)
	if st.Device, err = pushsync.Open(c, device, srv.URL); err != nil {
		return fail(err)
	}
	timer, err := focus.Open(c, st.Device, device, srv.URL, me.User.ID)
	if err != nil {
		return fail(err)
	}
	d.opt = tui.Options{
		Store:           st,
		Session:         timer,
		ServerHost:      "demo",
		UpcomingDays:    14,
		RefreshInterval: 2 * time.Minute,
		Version:         version,
		Theme:           o.theme,
		EffectTime:      effectTime,
		Assistant:       assist.Claude{},
		// No update check and nowhere to save a setting: the demo keeps to
		// itself.
	}
	if !o.date.IsZero() {
		d.opt.Now = func() time.Time { return o.date }
	}
	return d, nil
}

func runDemo(args []string) error {
	o, err := parseDemoFlags(args)
	if err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	d, err := newDemo(o)
	if err != nil {
		return err
	}
	defer d.close()
	if _, err := tea.NewProgram(tui.New(d.opt)).Run(); err != nil {
		return err
	}
	fmt.Println("That was the otclip demo: nothing was saved. `otclip init` connects it to your OpenTodo.")
	return nil
}
