package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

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
	pageSettings  = "/settings"
)

// toastID is every toast's, so that a new one replaces the last instead of piling up.
const toastID = "status"

// freshFor is how long a check of the releases serves, over launches too.
const freshFor = 30 * time.Minute

// checkedReleases are the newest releases as read at a time.
type checkedReleases struct {
	At     time.Time
	Latest map[string]source.Release
}

// deps are what the app reaches outside itself, which tests replace.
type deps struct {
	catalog  catalog.Catalog
	source   setup.Source
	discover func() (*client.Client, error)
	cache    string
	every    time.Duration // How often to look for updates.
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
	running   *core.Signal[bool] // The game is open.
	checking  *core.Signal[bool]
	checked   *core.Signal[time.Time] // When latest was read.
	releases  *core.Persisted[checkedReleases]
	addon     *core.Signal[string] // The addon the details show, or empty.
	switching *core.Signal[string] // The pack to confirm switching to, or empty.
	query     *core.Signal[string] // What the installed addons are searched for.
	toaster   *ui.Toaster
	sizes     *core.Signal[sizes]
	// The language and appearance chosen in the settings, empty to follow the system.
	locale     *core.Persisted[string]
	appearance *core.Persisted[string]
	looking    bool          // look is at work.
	every      time.Duration // How old a check gets before the next.
	told       []string      // The updates refresh told of last.
	// The sidebar as the user left it, live and saved.
	sidebarOpen  *core.Signal[bool]
	sidebarWidth *core.Signal[core.Points]
	savedOpen    *core.Persisted[bool]
	savedWidth   *core.Persisted[core.Points]
	stop         context.CancelFunc
}

func newModel(cx *core.Scope, d deps) *model {
	m := &model{
		deps:       d,
		cx:         cx,
		dir:        core.NewPersisted(cx, "game.dir", "", core.PersistOptions{}),
		game:       core.NewSignal[*client.Client](cx, nil),
		state:      core.NewSignalFunc(cx, client.State{}, nil),
		others:     core.NewSignalFunc[[]client.Folder](cx, nil, nil),
		history:    core.NewSignalFunc[[]client.Entry](cx, nil, nil),
		page:       core.NewSignal(cx, d.catalog.Packs[0].ID),
		latest:     core.NewSignalFunc[map[string]source.Release](cx, nil, nil),
		job:        core.NewSignal(cx, job{}),
		err:        core.NewSignalFunc[error](cx, nil, nil),
		checkErr:   core.NewSignalFunc[error](cx, nil, nil),
		recovered:  core.NewSignal(cx, false),
		running:    core.NewSignal(cx, false),
		checking:   core.NewSignal(cx, false),
		checked:    core.NewSignalFunc(cx, time.Time{}, nil),
		releases:   core.NewPersisted(cx, "releases", checkedReleases{}, core.PersistOptions{}),
		addon:      core.NewSignal(cx, ""),
		switching:  core.NewSignal(cx, ""),
		query:      core.NewSignal(cx, ""),
		savedOpen:  core.NewPersisted(cx, "sidebar.open", true, core.PersistOptions{}),
		savedWidth: core.NewPersisted(cx, "sidebar.width", core.Points(0), core.PersistOptions{}),
	}
	m.every = d.every
	m.sizes = core.NewSignal(cx, sizes{})
	m.locale = core.NewPersisted(cx, "locale", "", core.PersistOptions{})
	m.appearance = core.NewPersisted(cx, "appearance", "", core.PersistOptions{})
	// Without a choice of its own the app leaves both to the system.
	if l := m.locale.GetUntracked(); l != "" {
		cx.SetLocale(l)
	}
	if a := m.appearance.GetUntracked(); a != "" {
		cx.SetAppearance(looks[a])
	}
	m.sidebarOpen = core.NewSignal(cx, m.savedOpen.GetUntracked())
	m.sidebarWidth = core.NewSignal(cx, m.savedWidth.GetUntracked())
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
	// Launching again soon after shows the releases read then, which also spares GitHub's hourly limit.
	if saved := m.releases.GetUntracked(); time.Since(saved.At) < m.every && m.covers(saved.Latest) {
		m.latest.Set(saved.Latest)
		m.checked.Set(saved.At)
	} else {
		m.check(false, nil)
	}
	m.keepFresh()
	return m
}

// covers reports whether latest has every addon of the catalog, which an update of the app may have changed.
func (m *model) covers(latest map[string]source.Release) bool {
	return !slices.ContainsFunc(m.catalog.Addons, func(a catalog.Addon) bool { _, ok := latest[a.ID]; return !ok })
}

// look finds out whether the game is open and, while it is, keeps looking until it quits.
func (m *model) look() {
	c := m.game.GetUntracked()
	if c == nil || m.looking {
		return
	}
	m.looking = true
	var ctx context.Context
	m.cx.Run(func() { ctx = m.cx.Context() })
	go func() {
		for {
			// Installing looks again and reports a failure, so here one only leaves the notice out.
			running, _ := c.Running()
			m.cx.Post(func() {
				m.running.Set(running)
				if !running {
					m.looking = false
				}
			})
			if !running {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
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
	}, nil)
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

// check asks GitHub for the newest releases of every addon, then calls done if it is set. A quiet one does not show a failure.
func (m *model) check(quiet bool, done func()) {
	if m.checking.GetUntracked() {
		return
	}
	m.checkErr.Set(nil)
	m.checking.Set(true)
	var ctx context.Context
	m.cx.Run(func() { ctx = m.cx.Context() })
	go func() {
		latest, err := setup.Latest(ctx, m.source, m.catalog.Addons)
		m.cx.Post(func() {
			m.checking.Set(false)
			if err != nil {
				if !quiet {
					m.checkErr.Set(err)
				}
				return
			}
			// The wall clock alone, since the other stops while the computer sleeps.
			now := time.Now().Round(0)
			m.latest.Set(latest)
			m.checked.Set(now)
			// Without the saved copy the next launch only asks again.
			_ = m.releases.Set(checkedReleases{At: now, Latest: latest})
			if done != nil {
				done()
			}
		})
	}()
}

// request installs p, first asking when that takes another pack's addons away.
func (m *model) request(p catalog.Pack) {
	if m.status(p) == other {
		m.switching.Set(p.ID)
		return
	}
	m.install(p)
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
	}, func() {
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: locales.InstalledPack(m.cx, p.Name.In(language(m.cx))), Description: m.reloadHint(), Duration: 10 * time.Second})
	})
}

func (m *model) undo(settings bool) {
	c := m.game.GetUntracked()
	m.run(job{active: true}, func(context.Context) error { return c.Undo(settings) }, func() {
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: locales.UndoneToast(m.cx), Description: m.reloadHint(), Duration: 10 * time.Second})
	})
}

// reloadHint says how an open game takes up changed addons.
func (m *model) reloadHint() string {
	if m.running.GetUntracked() {
		return locales.ReloadHint(m.cx)
	}
	return ""
}

// openBattleNet opens Blizzard's launcher, which starts the game signed in.
func (m *model) openBattleNet() {
	m.cx.OpenURL("battlenet://", func(opened bool) {
		if !opened {
			m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastError, Title: locales.NoBattleNet(m.cx)})
		}
	})
}

// checkNow checks as the user asks, and says what it found.
func (m *model) checkNow() {
	m.check(false, func() {
		title := locales.AllCurrent(m.cx)
		if n := len(m.updates()); n > 0 {
			title = locales.Updates(m.cx, n)
		}
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastInfo, Title: title})
	})
}

// updates are the installed addons with a newer release, as id and version.
func (m *model) updates() []string {
	state, latest := m.state.GetUntracked(), m.latest.GetUntracked()
	var out []string
	for _, a := range m.catalog.Addons {
		in, ok := state.Addons[a.ID]
		if r, known := latest[a.ID]; ok && known && r.Version != in.Version {
			out = append(out, a.ID+" "+r.Version)
		}
	}
	return out
}

// refresh checks on its own once the last check is old, and tells of updates it has not told of before. A failure stays quiet, as nobody asked.
func (m *model) refresh() {
	if m.job.GetUntracked().active || time.Since(m.checked.GetUntracked()) < m.every {
		return
	}
	m.check(true, func() {
		found := m.updates()
		if len(found) == 0 || slices.Equal(found, m.told) {
			return
		}
		m.told = found
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastInfo, Title: locales.Updates(m.cx, len(found)), Duration: -1,
			Action: locales.Details(m.cx), OnAction: func() { m.show(m.state.GetUntracked().Pack) }})
	})
}

// keepFresh refreshes for as long as the app is open.
func (m *model) keepFresh() {
	var ctx context.Context
	m.cx.Run(func() { ctx = m.cx.Context() })
	go func() {
		tick := time.NewTicker(m.every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				m.cx.Post(m.refresh)
			}
		}
	}()
}

// show goes to a page, leaving the details of the one before.
func (m *model) show(page string) {
	m.page.Set(page)
	m.addon.Set("")
	if page == pageSettings {
		m.measure()
	}
}

// setSidebar shows or hides the sidebar and setSidebarWidth sizes it. A save that fails loses the change only at the next launch.
func (m *model) setSidebar(open bool) {
	m.sidebarOpen.Set(open)
	_ = m.savedOpen.Set(open)
}

func (m *model) setSidebarWidth(width core.Points) {
	m.sidebarWidth.Set(width)
	_ = m.savedWidth.Set(width)
}

// pack returns the pack with id.
func (m *model) pack(id string) (catalog.Pack, bool) {
	i := slices.IndexFunc(m.catalog.Packs, func(p catalog.Pack) bool { return p.ID == id })
	if i < 0 {
		return catalog.Pack{}, false
	}
	return m.catalog.Packs[i], true
}

// run does work off the engine's goroutine, then shows what the game holds and calls done if the work finished.
func (m *model) run(j job, work func(context.Context) error, done func()) {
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
		finished := err == nil
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		state, stateErr := c.State()
		others, othersErr := c.Others()
		history, historyErr := c.History()
		// What to do next depends on whether the game is open now. Not knowing only leaves the hint out.
		running := false
		if done != nil {
			running, _ = c.Running()
		}
		err = errors.Join(err, stateErr, othersErr, historyErr)
		m.cx.Post(func() {
			m.job.Set(job{})
			if done != nil {
				m.running.Set(running)
			}
			m.look()
			m.state.Set(state)
			m.others.Set(others)
			m.history.Set(history)
			m.err.Set(err)
			if finished && done != nil {
				done()
			}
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
