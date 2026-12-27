package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/game"
	"github.com/nsgo-dev/packsmith/internal/network"
	"github.com/nsgo-dev/packsmith/internal/packs"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// The pages beside the packs. Pack ids hold no slash, so these never meet one.
const (
	pageWelcome   = "/welcome"
	pagePacks     = "/packs"
	pageBrowse    = "/browse"
	pageInstalled = "/installed"
	pageBackups   = "/backups"
	pageCheckup   = "/checkup"
	pageHistory   = "/history"
	pageFonts     = "/fonts"
	pageSettings  = "/settings"
)

// toastID is every toast's, so that a new one replaces the last instead of piling up.
const toastID = "status"

// freshFor is how long a check of the releases serves, over launches too.
const freshFor = 30 * time.Minute

// cacheLimit is how much the downloads may take, beside those of the installed versions.
const cacheLimit = 1 << 30

// reasonQuit marks a settings backup taken as the game closed.
const reasonQuit = "quit"

// deps are what the app reaches outside itself, which tests replace.
type deps struct {
	catalog         catalog.Catalog
	connect         func(network.Config, string) setup.Source // Reaches GitHub over a proxy, with a prefix for downloads.
	test            func(context.Context, network.Config) []network.Result
	discover        func() []*client.Client
	detectBattleNet func() (client.BattleNet, bool)
	index           map[string]map[string]setup.Found // The releases known when the app was built, by the ids of the version of the game and the addon.
	cache           string
	packs           string                 // Where the player's own packs are kept.
	every           time.Duration          // How often to look for updates.
	installing      func(*core.Scope) bool // Whether a new version of the app is being put into place.
}

// task is an addon on its way into the game.
type task struct {
	share      float64
	installing bool // The files are moving, which must not stop halfway.
}

// pack is a set of addons on offer, built in or the player's own.
type pack struct {
	id, name, summary string
	members           []string // The ids of its addons on offer for the version of the game that shows.
	all               []string // The ids of all its addons.
	mine              bool
}

// connection is how the app reaches GitHub.
type connection struct {
	Config network.Config `json:"config"`
	Prefix string         `json:"prefix"`
}

// model is the main window's state. Its signals belong to the engine's goroutine, so workers post what they find.
type model struct {
	deps
	cx        *core.Scope
	source    setup.Source
	dir       *core.Persisted[string]            // The folder of the game that shows.
	dirs      *core.Persisted[map[string]string] // The folders the player chose, by the version of the game in them.
	games     *core.Signal[[]*client.Client]     // The versions of the game that are installed, one each.
	counts    *core.Signal[map[string]int]       // How many addons each of them has.
	game      *core.Signal[*client.Client]       // The one that shows. All the state below is its own.
	state     *core.Signal[client.State]
	others    *core.Signal[[]client.Found] // Addons this app does not manage.
	folders   *core.Signal[[]string]
	history   *core.Signal[[]client.Entry]
	snapshots *core.Signal[[]client.Snapshot]
	problems  *core.Signal[[]client.Problem]
	font      *core.Signal[client.Font] // The one the game was given.
	mine      *core.Signal[[]packs.Pack]
	page      *core.Signal[string]                            // A pack's id, or one of the pages above.
	found     *core.Signal[map[string]map[string]setup.Found] // The newest releases, by the ids of the version of the game and the addon.
	tasks     *core.Signal[map[string]task]
	failed    *core.Signal[map[string]error] // What stopped an addon's last install.
	versions  *core.Signal[map[string][]source.Release]
	working   *core.Signal[int] // Jobs besides installs, such as undoing.
	err       *core.Signal[error]
	recovered *core.Signal[bool]
	running   *core.Signal[bool] // The game is open.
	checking  *core.Signal[bool]
	checks    *core.Signal[map[string]time.Time]                 // When each version of the game was last checked for updates.
	releases  map[string]*core.Persisted[map[string]setup.Found] // What is kept of found.
	assets    *core.Persisted[map[string]string]                 // The file name pattern of addons whose file the player picked, by assetKey.
	addon     *core.Signal[string]                               // The addon the details show, or empty.
	query     *core.Signal[string]                               // What the library is searched for.
	category  *core.Signal[string]
	filter    *core.Signal[string] // Which installed addons show.
	question  *core.Signal[question]
	asking    *core.Signal[bool]
	sheet     *core.Signal[sheet]
	sheetOpen *core.Signal[bool]
	toaster   *ui.Toaster
	sizes     *core.Signal[sizes]
	link      *core.Persisted[connection]
	// The language and appearance chosen in the settings, empty to follow the system.
	locale       *core.Persisted[string]
	appearance   *core.Persisted[string]
	battleNet    *core.Signal[client.BattleNet]
	hasBattleNet *core.Signal[bool]
	noticed      *core.Signal[core.Points] // The height of the banners shown.
	examined     *core.Memo[[]finding]
	offers       *core.Memo[map[string]bool] // What supported finds. Most new releases leave it as it was.
	readAt       *core.Signal[time.Time]     // When the addons were last looked over.
	field        *core.Ref                   // The search field.
	from         *core.Ref                   // What had the keyboard's focus when the addon's page opened.
	watching     map[*client.Client]func()   // What stops the watch over each game that was opened.
	wasRunning   map[*client.Client]bool
	told         []string // The updates refresh told of last.
	cancels      map[string]context.CancelFunc
	changing     *sync.Mutex // Held while the game's files change.
}

func newModel(cx *core.Scope, d deps) *model {
	m := &model{
		deps:         d,
		cx:           cx,
		dir:          core.NewPersisted(cx, "game.dir", "", core.PersistOptions{}),
		dirs:         core.NewPersisted(cx, "game.dirs", map[string]string{}, core.PersistOptions{}),
		games:        core.NewSignalFunc[[]*client.Client](cx, nil, slices.Equal),
		counts:       core.NewSignalFunc(cx, map[string]int{}, maps.Equal),
		game:         core.NewSignal[*client.Client](cx, nil),
		state:        core.NewSignalFunc(cx, client.State{}, same),
		others:       core.NewSignalFunc[[]client.Found](cx, nil, same),
		folders:      core.NewSignalFunc[[]string](cx, nil, same),
		history:      core.NewSignalFunc[[]client.Entry](cx, nil, same),
		snapshots:    core.NewSignalFunc[[]client.Snapshot](cx, nil, same),
		problems:     core.NewSignalFunc[[]client.Problem](cx, nil, same),
		font:         core.NewSignal(cx, client.Font{}),
		mine:         core.NewSignalFunc[[]packs.Pack](cx, nil, nil),
		page:         core.NewSignal(cx, pageWelcome),
		found:        core.NewSignalFunc(cx, map[string]map[string]setup.Found{}, nil),
		tasks:        core.NewSignalFunc(cx, map[string]task{}, nil),
		failed:       core.NewSignalFunc(cx, map[string]error{}, nil),
		versions:     core.NewSignalFunc(cx, map[string][]source.Release{}, nil),
		working:      core.NewSignal(cx, 0),
		err:          core.NewSignalFunc[error](cx, nil, nil),
		recovered:    core.NewSignal(cx, false),
		running:      core.NewSignal(cx, false),
		checking:     core.NewSignal(cx, false),
		checks:       core.NewSignalFunc(cx, map[string]time.Time{}, nil),
		releases:     map[string]*core.Persisted[map[string]setup.Found]{},
		assets:       core.NewPersisted(cx, "assets", map[string]string{}, core.PersistOptions{}),
		addon:        core.NewSignal(cx, ""),
		query:        core.NewSignal(cx, ""),
		category:     core.NewSignal(cx, ""),
		filter:       core.NewSignal(cx, ""),
		question:     core.NewSignalFunc(cx, question{}, nil),
		asking:       core.NewSignal(cx, false),
		sheet:        core.NewSignalFunc(cx, sheet{}, nil),
		sheetOpen:    core.NewSignal(cx, false),
		sizes:        core.NewSignal(cx, sizes{}),
		link:         core.NewPersisted(cx, "network", connection{}, core.PersistOptions{}),
		locale:       core.NewPersisted(cx, "locale", "", core.PersistOptions{}),
		appearance:   core.NewPersisted(cx, "appearance", "", core.PersistOptions{}),
		battleNet:    core.NewSignal(cx, client.BattleNet{}),
		hasBattleNet: core.NewSignal(cx, false),
		noticed:      core.NewSignal(cx, core.Points(0)),
		readAt:       core.NewSignalFunc(cx, time.Time{}, nil),
		watching:     map[*client.Client]func(){},
		wasRunning:   map[*client.Client]bool{},
		cancels:      map[string]context.CancelFunc{},
		changing:     &sync.Mutex{},
	}
	m.examined = core.NewMemoFunc(cx, m.examine, nil)
	m.offers = core.NewMemoFunc(cx, m.supported, maps.Equal)
	link := m.link.GetUntracked()
	m.source = d.connect(link.Config, link.Prefix)
	m.setMirror(link.Prefix)
	m.finishBeforeUpdate(d.installing)
	// Without a choice of its own the app leaves both to the system.
	if l := m.locale.GetUntracked(); l != "" {
		cx.SetLocale(l)
	}
	if a := m.appearance.GetUntracked(); a != "" {
		cx.SetAppearance(looks[a])
	}
	all := map[string]map[string]setup.Found{}
	for _, v := range game.All {
		key := "found"
		if v != game.Forever {
			key += "." + v.ID
		}
		m.releases[v.ID] = core.NewPersisted(cx, key, map[string]setup.Found{}, core.PersistOptions{})
		found := maps.Clone(d.index[v.ID])
		if found == nil {
			found = map[string]setup.Found{}
		}
		for id, f := range m.releases[v.ID].GetUntracked() {
			// A newer build of the app may know more than the last check did.
			if f.At.After(found[id].At) {
				found[id] = f
			}
		}
		all[v.ID] = found
	}
	m.found.Set(all)
	m.loadPacks()
	m.detectBattleNetNow()
	m.startUp()
	m.keepFresh()
	return m
}

func (m *model) isManage(page string) bool {
	return page == pageSettings || page == pageCheckup || page == pageBackups || page == pageFonts || page == pageHistory
}

func (m *model) detectBattleNetNow() {
	if m.detectBattleNet == nil {
		m.battleNet.Set(client.BattleNet{})
		m.hasBattleNet.Set(false)
		return
	}
	b, ok := m.detectBattleNet()
	m.battleNet.Set(b)
	m.hasBattleNet.Set(ok)
}

// detectEnvironment looks for Battle.net and the versions of the game again.
func (m *model) detectEnvironment() {
	m.detectBattleNetNow()
	m.setGames(find(m.dirs.GetUntracked(), m.dir.GetUntracked(), m.discover))
	list := m.games.GetUntracked()
	if c := m.game.GetUntracked(); c != nil {
		if slices.Contains(list, c) {
			m.reread()
			return
		}
		m.leave(c)
		m.game.Set(nil)
		m.running.Set(false)
	}
	if len(list) > 0 {
		m.open(list[0])
	}
}

// spawn runs f off the engine's goroutine for as long as the app is open.
func (m *model) spawn(f func(ctx context.Context)) {
	var ctx context.Context
	m.cx.Run(func() { ctx = m.cx.Context() })
	go f(ctx)
}

// watch keeps finding out whether the game is open, for as long as it is listed, also while another version shows. The player starts it while this app is behind other windows. The game writes its settings as it quits, so that is when they are backed up.
func (m *model) watch(c *client.Client) {
	if m.watching[c] != nil {
		return
	}
	stop := make(chan struct{})
	m.watching[c] = func() { close(stop) }
	m.spawn(func(ctx context.Context) {
		for {
			running, err := c.Running()
			m.cx.Post(func() { m.saw(c, running, err) })
			pause := 5 * time.Second
			if running {
				pause = 2 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-time.After(pause):
			}
		}
	})
}

// saw takes in whether the game is open, and backs its settings up once it no longer is.
func (m *model) saw(c *client.Client, running bool, err error) {
	// Not knowing changes nothing.
	if err != nil || !slices.Contains(m.games.GetUntracked(), c) {
		return
	}
	quit := m.wasRunning[c] && !running
	m.wasRunning[c] = running
	if m.game.GetUntracked() == c {
		m.running.Set(running)
	}
	if quit {
		m.backUpAfterGame(c)
	}
}

// reread shows what became of the game's files while another app was in front.
func (m *model) reread() {
	c := m.game.GetUntracked()
	if c == nil || core.Untracked(m.cx, m.busy) {
		return
	}
	m.spawn(func(context.Context) {
		m.changing.Lock()
		show := m.read(c)
		m.changing.Unlock()
		m.cx.Post(func() {
			// A change that began meanwhile shows its own result.
			if m.game.GetUntracked() == c && !core.Untracked(m.cx, m.busy) {
				show()
			}
		})
	})
}

// open shows c, first undoing a change a crash interrupted.
func (m *model) open(c *client.Client) {
	if before := m.game.GetUntracked(); before != nil && before != c {
		m.leave(before)
	}
	m.game.Set(c)
	m.running.Set(m.wasRunning[c])
	// The pack that shows may have too little for this version of the game.
	if page := m.page.GetUntracked(); m.isPack(page) && !core.Untracked(m.cx, func() bool { _, ok := m.pack(page); return ok }) {
		m.show(pagePacks)
	}
	m.do(func(context.Context) error {
		recovered, err := c.Recover()
		if recovered {
			m.cx.Post(func() { m.recovered.Set(true) })
		}
		return errors.Join(err, c.RefreshFont())
	}, func() { m.watch(c); m.refresh() })
}

func (m *model) choose() {
	m.cx.PickDirectories(core.PickDirectoriesOptions{Write: true}, func(dirs []core.Directory, err error) {
		if err != nil {
			m.err.Set(err)
			return
		}
		if len(dirs) == 0 || m.busy() {
			return
		}
		m.chose(dirs[0].Path)
	})
}

// chose uses the versions of the game in a folder the player picked: that of one, which then shows, or the World of Warcraft folder, whose versions all count.
func (m *model) chose(dir string) {
	list := client.Versions(dir)
	if len(list) == 0 {
		m.err.Set(client.ErrNoGame)
		return
	}
	c, now := list[0], m.versionNow()
	one, err := client.Open(dir)
	chosen := maps.Clone(m.dirs.GetUntracked())
	if err == nil {
		chosen[one.Game.ID] = one.Dir
	} else {
		for _, each := range list {
			chosen[each.Game.ID] = each.Dir
			if each.Game == now {
				c = each
			}
		}
	}
	// Without the saved paths the app only looks for the game again at the next launch.
	_ = m.dirs.Set(chosen)
	_ = m.dir.Set(c.Dir)
	m.setGames(find(chosen, c.Dir, m.discover))
	m.open(m.listed(c))
}

// busy reports whether the game's files are changing or about to.
func (m *model) busy() bool { return m.working.Get() > 0 || len(m.tasks.Get()) > 0 }

// do does work off the engine's goroutine, one after another, then shows what the game holds and calls done if the work finished.
func (m *model) do(work func(context.Context) error, done func()) {
	m.err.Set(nil)
	m.working.Set(m.working.GetUntracked() + 1)
	c := m.game.GetUntracked()
	m.spawn(func(ctx context.Context) {
		m.changing.Lock()
		err := work(ctx)
		m.changing.Unlock()
		show := m.read(c)
		m.cx.Post(func() {
			m.working.Set(m.working.GetUntracked() - 1)
			show()
			if err != nil {
				m.err.Set(err)
			} else if done != nil {
				done()
			}
		})
	})
}

// same compares what was read with what is shown, so that reading the game again rebuilds nothing, and closes no open menu, unless something changed.
func same[T any](a, b T) bool { return reflect.DeepEqual(a, b) }

// read reads what the game holds, away from the engine's goroutine, and returns what shows it there.
func (m *model) read(c *client.Client) func() {
	if c == nil {
		return func() {}
	}
	state, err1 := c.State()
	others, err2 := c.Scan()
	folders, err3 := c.Folders()
	history, err4 := c.History()
	snapshots, err5 := c.Snapshots()
	problems, err6 := c.Health()
	font, err7 := c.Font()
	// What to do next depends on whether the game is open now.
	running, unknown := c.Running()
	err := errors.Join(err1, err2, err3, err4, err5, err6, err7)
	return func() {
		m.state.Set(state)
		m.others.Set(others)
		m.folders.Set(folders)
		m.history.Set(history)
		m.snapshots.Set(snapshots)
		m.problems.Set(problems)
		m.font.Set(font)
		m.readAt.Set(time.Now())
		m.saw(c, running, unknown)
		if err != nil {
			m.err.Set(err)
		}
		if m.page.GetUntracked() == pageSettings {
			m.measure()
		}
	}
}

// info describes an addon by id: from the catalog, or from what is known of one that came another way.
func (m *model) info(id string) catalog.Addon {
	if a, ok := m.catalog.Addon(id); ok {
		return a
	}
	a := catalog.Addon{ID: id, Name: id, Summary: catalog.Text{}}
	if repo, ok := strings.CutPrefix(id, "gh:"); ok {
		_, a.Name, _ = strings.Cut(repo, "/")
		a.GitHub = repo
		a.Asset = m.assets.Get()[assetKey(m.version(), id)]
	}
	if in, ok := m.state.Get().Addons[id]; ok {
		a.Name = in.Name
		a.Folders = in.Folders
	}
	return a
}

// about is info for what is built once: it does not follow what changes.
func (m *model) about(id string) catalog.Addon {
	return core.Untracked(m.cx, func() catalog.Addon { return m.info(id) })
}

// update returns the newer release of an installed addon, if there is one to offer.
func (m *model) update(id string) (source.Release, bool) {
	in, ok := m.state.Get().Addons[id]
	r := m.known()[id].Release
	if !ok || r.URL == "" || in.Pin != "" || in.Version == r.Version {
		return source.Release{}, false
	}
	// A release the author withdrew leaves an older one as the newest.
	return r, in.Published.IsZero() || r.Published.After(in.Published)
}

// updates are the installed addons with a newer release.
func (m *model) updates() []string {
	var out []string
	for id := range m.state.Get().Addons {
		if _, ok := m.update(id); ok {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// check looks for newer releases of the addons, then calls done if it is set.
func (m *model) check(ids []string, done func()) {
	queries := map[string]source.Query{}
	for _, id := range ids {
		if q := m.queryOf(id); q.Repo != "" {
			queries[id] = q
		}
	}
	if len(queries) == 0 {
		if done != nil {
			done()
		}
		return
	}
	m.checking.Set(true)
	known, src, v := maps.Clone(m.knownNow()), m.source, m.versionNow()
	m.spawn(func(ctx context.Context) {
		found := setup.Check(ctx, src, queries, known)
		m.cx.Post(func() {
			m.checking.Set(false)
			m.learn(v, found)
			if done != nil {
				done()
			}
		})
	})
}

// checkedAt is when the game that shows was last checked for updates.
func (m *model) checkedAt() time.Time { return m.checks.Get()[m.version().ID] }

func (m *model) checkInstalled(done func()) {
	v := m.versionNow()
	m.check(slices.Collect(maps.Keys(m.state.GetUntracked().Addons)), func() {
		checks := maps.Clone(m.checks.GetUntracked())
		checks[v.ID] = time.Now().Round(0)
		m.checks.Set(checks)
		if m.versionNow() != v {
			// Another version shows by now, which could not be checked meanwhile.
			m.refresh()
			return
		}
		if done != nil {
			done()
		}
	})
}

// checkNow checks as the user asks, and says what it found.
func (m *model) checkNow() {
	m.checkInstalled(func() {
		title, kind := locales.AllCurrent(m.cx), ui.ToastSuccess
		if n := len(m.updates()); n > 0 {
			title, kind = locales.Updates(m.cx, n), ui.ToastInfo
		}
		for id := range m.state.GetUntracked().Addons {
			if err := m.knownNow()[id].Err; err != nil {
				title, kind = message(m.cx, err), ui.ToastError
			}
		}
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: kind, Title: title})
	})
}

// refresh checks on its own once the last check is old, and tells of updates it has not told of before.
func (m *model) refresh() {
	// Until the game is read there is nothing to check, which must not count as a check.
	if len(m.state.GetUntracked().Addons) == 0 || m.checking.GetUntracked() || len(m.tasks.GetUntracked()) > 0 || time.Since(core.Untracked(m.cx, m.checkedAt)) < m.every {
		return
	}
	m.checkInstalled(func() {
		found := m.updates()
		if len(found) == 0 || slices.Equal(found, m.told) {
			return
		}
		m.told = found
		// These pages already show them.
		if page := m.page.GetUntracked(); (page == pageInstalled || page == pagePacks || page == pageWelcome) && m.addon.GetUntracked() == "" {
			return
		}
		m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastInfo, Title: locales.Updates(m.cx, len(found)), Duration: -1,
			Action: locales.ShowUpdates(m.cx), OnAction: func() { m.filter.Set(filterUpdates); m.show(pageInstalled) }})
	})
}

// keepFresh refreshes for as long as the app is open.
func (m *model) keepFresh() {
	m.spawn(func(ctx context.Context) {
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
	})
}

// show goes to a page, leaving the details of the one before.
func (m *model) show(page string) {
	m.page.Set(page)
	m.addon.Set("")
	if page != pageBrowse {
		m.query.Set("")
	}
	switch page {
	case pageSettings:
		m.measure()
	case pageFonts:
		m.checkFont()
	case pageWelcome, pagePacks, pageBrowse, pageInstalled, pageBackups, pageCheckup, pageHistory:
	default:
		m.learnPack(page)
	}
}

// learnPack reads the releases of a pack's addons that were never read, to show their versions and size.
func (m *model) learnPack(id string) {
	p, ok := m.pack(id)
	if !ok {
		return
	}
	var unknown []string
	for _, id := range p.members {
		if m.knownNow()[id].Release.URL == "" {
			unknown = append(unknown, id)
		}
	}
	m.check(unknown, nil)
}

// showAddon opens the details of an addon and reads its versions.
func (m *model) showAddon(id string) {
	if m.addon.GetUntracked() == id {
		m.addon.Set("")
		return
	}
	if m.addon.GetUntracked() == "" {
		m.from = core.FocusedRef(m.cx)
	}
	m.addon.Set(id)
	q := m.queryOf(id)
	// A list read before the last release came out is read again.
	if list, ok := m.versions.GetUntracked()[id]; q.Repo == "" || ok && (len(list) == 0 || !m.knownNow()[id].Release.Published.After(list[0].Published)) {
		return
	}
	src, v := m.source, m.versionNow()
	m.spawn(func(ctx context.Context) {
		list, err := src.Releases(ctx, q)
		m.cx.Post(func() {
			if m.versionNow() != v {
				return
			}
			if err != nil {
				// Without the older versions the newest one known can still be installed.
				if m.knownNow()[id].Release.URL == "" {
					m.learn(v, map[string]setup.Found{id: withErr(m.knownNow()[id], err)})
				}
				return
			}
			all := maps.Clone(m.versions.GetUntracked())
			all[id] = list
			m.versions.Set(all)
			if len(list) > 0 && m.knownNow()[id].Release.URL == "" {
				m.learn(v, map[string]setup.Found{id: {Release: list[0]}})
			}
		})
	})
}

func withErr(f setup.Found, err error) setup.Found {
	f.Err = err
	return f
}

// allPacks are the built-in packs, then the player's own. A built-in one with less than half of its addons on offer for the version of the game would not be what it says, so it is left out.
func (m *model) allPacks() []pack {
	lang := language(m.cx)
	var out []pack
	for _, p := range m.catalog.Packs {
		all := p.For(m.version())
		members := slices.DeleteFunc(slices.Clone(all), func(id string) bool { return !m.offered(id) })
		if 2*len(members) >= len(all) {
			out = append(out, pack{id: p.ID, name: p.Name.In(lang), summary: p.Summary.In(lang), members: members, all: all})
		}
	}
	for _, p := range m.mine.Get() {
		mine := pack{id: p.ID, name: p.Name, summary: p.Notes, mine: true}
		for _, e := range p.Entries {
			id := entryID(e)
			mine.all = append(mine.all, id)
			// Whether an addon outside the catalog has a release shows once it is asked for.
			if _, listed := m.catalog.Addon(id); !listed || m.offered(id) {
				mine.members = append(mine.members, id)
			}
		}
		out = append(out, mine)
	}
	return out
}

func (m *model) pack(id string) (pack, bool) {
	all := m.allPacks()
	i := slices.IndexFunc(all, func(p pack) bool { return p.id == id })
	if i < 0 {
		return pack{}, false
	}
	return all[i], true
}

// entryID is the addon id a pack's entry stands for.
func entryID(e packs.Entry) string { return cmp.Or(e.ID, "gh:"+e.Repo) }

type packStatus uint8

const (
	available packStatus = iota
	outdated
	current
)

// status says whether every addon of a pack is in the game, on and up to date.
func (m *model) status(p pack) packStatus {
	state := m.state.Get()
	if state.ActivePack != p.id {
		return available
	}
	for _, id := range p.members {
		if in, ok := state.Addons[id]; in.Disabled || !ok && !m.covered(p, id) {
			return available
		}
	}
	for _, id := range p.members {
		if _, ok := m.update(id); ok {
			return outdated
		}
	}
	return current
}

// numbers are the parts of a file name that change from version to version.
var numbers = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)*`)

// patternOf matches the file name in later versions too.
func patternOf(name string) string {
	var b strings.Builder
	b.WriteString("^")
	at := 0
	for _, span := range numbers.FindAllStringIndex(name, -1) {
		b.WriteString(regexp.QuoteMeta(name[at:span[0]]) + `[0-9.]+`)
		at = span[1]
	}
	b.WriteString(regexp.QuoteMeta(name[at:]) + "$")
	return b.String()
}

func message(cx *core.Scope, err error) string {
	switch {
	case errors.Is(err, client.ErrGameRunning):
		return locales.ErrGameRunning(cx)
	case errors.Is(err, client.ErrNoGame):
		return locales.ErrNoGame(cx)
	case errors.Is(err, client.ErrVersion), errors.Is(err, source.ErrNoRelease):
		return locales.ErrNoRelease(cx)
	case errors.Is(err, errGone):
		return locales.ErrGone(cx)
	case errors.Is(err, client.ErrNoAddon):
		return locales.ErrNoAddon(cx)
	case errors.Is(err, client.ErrNotFont):
		return locales.ErrNotFont(cx)
	case errors.Is(err, client.ErrFontLacks):
		return locales.ErrFontLacks(cx)
	case errors.Is(err, client.ErrFolderTaken):
		return locales.ErrFolderTaken(cx, err.Error())
	case errors.Is(err, client.ErrBusy):
		return locales.ErrBusy(cx)
	case errors.Is(err, setup.ErrBanned):
		return locales.ErrBanned(cx)
	case errors.Is(err, source.ErrRateLimited):
		return locales.ErrRateLimited(cx)
	case errors.Is(err, source.ErrChecksum):
		return locales.ErrChecksum(cx)
	case errors.Is(err, source.ErrNoChecksum):
		return locales.ErrNoChecksum(cx)
	case errors.Is(err, source.ErrNotFound):
		return locales.ErrNoRepo(cx)
	case errors.Is(err, source.ErrNotRepo):
		return locales.ErrNotRepo(cx)
	case errors.Is(err, source.ErrPrefix), errors.Is(err, network.ErrProxyAddress):
		return locales.ErrAddress(cx)
	case errors.Is(err, network.ErrProxy):
		return locales.ErrProxy(cx)
	case errors.Is(err, source.ErrNetwork), errors.Is(err, network.ErrTimeout):
		return locales.ErrNetwork(cx)
	case errors.Is(err, packs.ErrNewerVersion):
		return locales.ErrNewerPack(cx)
	case errors.Is(err, packs.ErrDamaged), errors.Is(err, packs.ErrTooLarge):
		return locales.ErrPack(cx)
	}
	return locales.ErrOther(cx, err.Error())
}
