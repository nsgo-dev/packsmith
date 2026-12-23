package main

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/houko/packsmith/internal/catalog"
	"github.com/houko/packsmith/internal/client"
	"github.com/houko/packsmith/internal/setup"
	"github.com/houko/packsmith/internal/source"
	"github.com/houko/packsmith/locales"
)

// The pages beside the packs. Pack ids hold no slash, so these never meet one.
const (
	pageInstalled = "/installed"
	pageHistory   = "/history"
)

// deps are what the app reaches outside itself, which tests replace.
type deps struct {
	catalog  catalog.Catalog
	source   setup.Source
	discover func() (*client.Client, error)
	cache    string
}

// job is the work under way. The app does one at a time.
type job struct {
	pack   string // The pack being installed, or empty for an undo.
	share  float64
	active bool
}

// model is the main window's state. Its signals belong to the engine's goroutine, so workers post what they find.
type model struct {
	deps
	cx        *core.Scope
	dir       *core.Persisted[string]
	game      *core.Signal[*client.Client]
	state     *core.Signal[client.State]
	others    *core.Signal[[]client.Folder]
	history   *core.Signal[[]client.Entry]
	page      *core.Signal[string] // A pack's id, or one of the pages below.
	latest    *core.Signal[map[string]source.Release]
	job       *core.Signal[job]
	err       *core.Signal[error] // What stopped the last job.
	checkErr  *core.Signal[error] // What kept the releases from being read.
	recovered *core.Signal[bool]
	stop      context.CancelFunc
}

func newModel(cx *core.Scope, d deps) *model {
	m := &model{
		deps:      d,
		cx:        cx,
		dir:       core.NewPersisted(cx, "game.dir", "", core.PersistOptions{}),
		game:      core.NewSignal[*client.Client](cx, nil),
		state:     core.NewSignalFunc(cx, client.State{}, nil),
		others:    core.NewSignalFunc[[]client.Folder](cx, nil, nil),
		history:   core.NewSignalFunc[[]client.Entry](cx, nil, nil),
		page:      core.NewSignal(cx, d.catalog.Packs[0].ID),
		latest:    core.NewSignalFunc[map[string]source.Release](cx, nil, nil),
		job:       core.NewSignal(cx, job{}),
		err:       core.NewSignalFunc[error](cx, nil, nil),
		checkErr:  core.NewSignalFunc[error](cx, nil, nil),
		recovered: core.NewSignal(cx, false),
	}
	c, err := client.Open(m.dir.GetUntracked())
	if err != nil {
		c, err = d.discover()
	}
	if err == nil {
		m.open(c)
		// Start on the pack in use.
		if s, err := c.State(); err == nil && s.Pack != "" {
			m.page.Set(s.Pack)
		}
	}
	m.check()
	return m
}

// open shows c, first undoing an install a crash interrupted.
func (m *model) open(c *client.Client) {
	m.game.Set(c)
	m.run(job{active: true}, func(context.Context) error {
		recovered, err := c.Recover()
		if recovered {
			m.cx.Post(func() { m.recovered.Set(true) })
		}
		return err
	})
}

func (m *model) choose() {
	m.cx.PickDirectories(core.PickDirectoriesOptions{Write: true}, func(dirs []core.Directory, err error) {
		if err != nil {
			m.err.Set(err)
			return
		}
		if len(dirs) == 0 || m.job.GetUntracked().active {
			return
		}
		c, err := client.Open(dirs[0].Path)
		if err != nil {
			m.err.Set(err)
			return
		}
		// Without the saved path the app only looks for the game again at the next launch.
		_ = m.dir.Set(c.Dir)
		m.open(c)
	})
}

// check asks GitHub for the newest releases of every addon.
func (m *model) check() {
	m.checkErr.Set(nil)
	var ctx context.Context
	m.cx.Run(func() { ctx = m.cx.Context() })
	go func() {
		latest, err := setup.Latest(ctx, m.source, m.catalog.Addons)
		m.cx.Post(func() {
			if err != nil {
				m.checkErr.Set(err)
				return
			}
			m.latest.Set(latest)
		})
	}()
}

func (m *model) install(p catalog.Pack) {
	c, latest := m.game.GetUntracked(), m.latest.GetUntracked()
	if c == nil || latest == nil {
		return
	}
	m.run(job{active: true, pack: p.ID}, func(ctx context.Context) error {
		return setup.Install(ctx, m.source, c, p.ID, m.catalog.AddonsOf(p), latest, m.cache, func(share float64) {
			m.cx.Post(func() {
				if m.job.GetUntracked().pack == p.ID {
					m.job.Set(job{active: true, pack: p.ID, share: share})
				}
			})
		})
	})
}

func (m *model) undo(settings bool) {
	c := m.game.GetUntracked()
	m.run(job{active: true}, func(context.Context) error { return c.Undo(settings) })
}

// run does work off the engine's goroutine, then shows what the game holds.
func (m *model) run(j job, work func(context.Context) error) {
	if m.job.GetUntracked().active {
		return
	}
	c := m.game.GetUntracked()
	var ctx context.Context
	m.cx.Run(func() { ctx, m.stop = context.WithCancel(m.cx.Context()) })
	stop := m.stop
	m.err.Set(nil)
	m.recovered.Set(false)
	m.job.Set(j)
	go func() {
		defer stop()
		err := work(ctx)
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		state, stateErr := c.State()
		others, othersErr := c.Others()
		history, historyErr := c.History()
		err = errors.Join(err, stateErr, othersErr, historyErr)
		m.cx.Post(func() {
			m.job.Set(job{})
			m.state.Set(state)
			m.others.Set(others)
			m.history.Set(history)
			m.err.Set(err)
		})
	}()
}

type packStatus uint8

const (
	available packStatus = iota
	outdated
	current
	other // Another pack is installed.
)

func (m *model) status(p catalog.Pack) packStatus {
	state, latest := m.state.Get(), m.latest.Get()
	switch state.Pack {
	case "":
		return available
	case p.ID:
	default:
		return other
	}
	if len(state.Addons) != len(p.Addons) {
		return outdated
	}
	for _, id := range p.Addons {
		if r, ok := latest[id]; ok && state.Addons[id].Version != r.Version {
			return outdated
		}
	}
	return current
}

func message(cx *core.Scope, err error) string {
	switch {
	case errors.Is(err, client.ErrGameRunning):
		return locales.ErrGameRunning(cx)
	case errors.Is(err, client.ErrNotForever):
		return locales.ErrNotForever(cx)
	case errors.Is(err, source.ErrRateLimited):
		return locales.ErrRateLimited(cx)
	case errors.Is(err, source.ErrNoRelease):
		return locales.ErrNoRelease(cx)
	case errors.Is(err, source.ErrChecksum):
		return locales.ErrChecksum(cx)
	}
	return locales.ErrOther(cx, err.Error())
}
