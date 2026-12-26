package app

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/internal/look"
	"github.com/nsgo-dev/packsmith/internal/setup"
	"github.com/nsgo-dev/packsmith/internal/source"
	"github.com/nsgo-dev/packsmith/locales"
)

// fontKey is what a font on offer goes by among the addons' releases and downloads.
func fontKey(id string) string { return "font:" + id }

func fontQuery(f catalog.Font) source.Query { return source.Query{Repo: f.GitHub, Asset: f.Asset} }

// checkFont looks for a newer release of the font in use.
func (m *model) checkFont() {
	i := slices.IndexFunc(catalog.Fonts, func(f catalog.Font) bool { return f.ID == m.font.GetUntracked().ID })
	if i < 0 {
		return
	}
	key, src, v := fontKey(catalog.Fonts[i].ID), m.source, m.versionNow()
	known := map[string]setup.Found{key: m.knownNow()[key]}
	m.spawn(func(ctx context.Context) {
		found := setup.Check(ctx, src, map[string]source.Query{key: fontQuery(catalog.Fonts[i])}, known)
		m.cx.Post(func() { m.learn(v, found) })
	})
}

// newerFont reports whether the font in use has a newer release.
func (m *model) newerFont() bool {
	in := m.font.Get()
	r := m.known()[fontKey(in.ID)].Release
	return in.ID != "" && r.URL != "" && r.Version != in.Version
}

// useFont downloads a font on offer and gives it to the game. It is the update of the one in use, too.
func (m *model) useFont(f catalog.Font) {
	c := m.game.GetUntracked()
	if c == nil {
		return
	}
	key, src, v := fontKey(f.ID), m.source, c.Game
	known := map[string]setup.Found{key: m.knownNow()[key]}
	name := f.Name.In(language(m.cx))
	ctx, cancel := context.WithCancel(context.Background())
	m.cancels[key] = cancel
	m.setTasks(func(t map[string]task) { t[key] = task{} })
	m.err.Set(nil)
	m.spawn(func(app context.Context) {
		defer cancel()
		stop := context.AfterFunc(app, cancel)
		defer stop()
		show := func(t task) {
			m.cx.Post(func() {
				m.setTasks(func(all map[string]task) {
					if _, ok := all[key]; ok {
						all[key] = t
					}
				})
			})
		}
		found := setup.Check(ctx, src, map[string]source.Query{key: fontQuery(f)}, known)
		r, err := found[key].Release, found[key].Err
		// The release known from before can still be downloaded.
		if r.URL != "" {
			var path string
			percent := -1
			path, err = src.Download(ctx, r, m.cache, func(n int64) {
				if p := int(100 * n / max(1, r.Size)); p != percent {
					percent = p
					show(task{share: float64(p) / 100})
				}
			})
			if err == nil {
				show(task{share: 1, installing: true})
				m.changing.Lock()
				err = c.SetFont(client.Font{ID: f.ID, Name: name, Version: r.Version}, path)
				m.changing.Unlock()
			}
		}
		reread, cancelled := m.read(c), ctx.Err() != nil
		m.cx.Post(func() {
			m.setTasks(func(t map[string]task) { delete(t, key) })
			delete(m.cancels, key)
			m.learn(v, found)
			reread()
			switch {
			case err == nil:
				m.toldFont(locales.FontSet(m.cx, name))
			case !cancelled:
				m.err.Set(err)
			}
		})
	})
}

// pickFont gives the game a font of the player's own.
func (m *model) pickFont() {
	c := m.game.GetUntracked()
	m.cx.PickFiles(core.PickFilesOptions{Types: []string{".ttf", ".otf"}}, func(files []core.File, err error) {
		if err != nil {
			m.err.Set(err)
		} else if len(files) > 0 {
			m.do(func(context.Context) error { return c.SetFont(client.Font{}, files[0].Path) }, func() { m.toldFont(locales.FontSet(m.cx, m.font.GetUntracked().Name)) })
		}
	})
}

func (m *model) resetFont() {
	c := m.game.GetUntracked()
	m.do(func(context.Context) error { return c.ResetFont() }, func() { m.toldFont(locales.FontReset(m.cx)) })
}

func (m *model) toldFont(title string) {
	hint := ""
	if m.running.GetUntracked() {
		hint = locales.FontRestart(m.cx)
	}
	m.toaster.Show(ui.ToastContent{ID: toastID, Type: ui.ToastSuccess, Title: title, Description: hint, Duration: 10 * time.Second})
}

// fontsPage offers fonts for the game, each written in itself.
func (m *model) fontsPage(cx *core.Scope) []core.Node {
	colors := ui.ColorsOf(cx)
	blocked := func() bool { return m.game.Get() == nil || m.busy() }
	inUse := func(id string) core.Node {
		return core.View{TestID: "font-current-" + id, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(28), Padding: core.Symmetric(0, 6)}, Children: []core.Node{
			glyph(lucide.Check, 14, colors.Text), text(locales.InUse(cx), buttonText, colors.Text)}}
	}
	use := func(id, label string, press func()) core.Node {
		return little(ui.Button{TestID: "font-use-" + id, Text: label, Variant: ui.ButtonSecondary, Disabled: blocked, OnPress: press})
	}
	line := func(title string, sample core.Node, end func(*core.Scope) core.Node) core.Node {
		return row(76, vstack(grow.Merge(core.Style{Gap: 4}), text(title, typeSmall, colors.Muted), sample), core.Dynamic(end))
	}
	// Its own font is inside the game's archives, so there is nothing to show it with.
	rows := []core.Node{row(56, name(cx, locales.GameFont(cx)), core.Dynamic(func(cx *core.Scope) core.Node {
		if m.font.Get() == (client.Font{}) {
			return inUse("default")
		}
		return use("default", locales.UseFont(cx), m.resetFont)
	}))}
	for _, f := range catalog.Fonts {
		key := fontKey(f.ID)
		loading := core.NewMemo(cx, func() bool { _, ok := m.tasks.Get()[key]; return ok })
		preview := core.Dynamic(func(cx *core.Scope) core.Node {
			return core.Image{Source: core.ImageSource{Data: look.Font(f.ID, cx.Dark())}, ElementsHidden: true, Style: core.Style{Width: core.Pt(330), Height: core.Pt(32)}}
		})
		rows = append(rows, line(f.Name.In(language(cx)), core.Show{When: loading.Get, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Height: core.Pt(32), MaxWidth: core.Pt(330), JustifyContent: core.JustifyCenter}, Children: []core.Node{m.progress(cx, key)}}
		}, Else: func(*core.Scope) core.Node { return preview }}, func(cx *core.Scope) core.Node {
			switch {
			case loading.Get():
				return little(ui.Button{TestID: "cancel-" + key, Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, Disabled: func() bool { return m.tasks.Get()[key].installing }, OnPress: func() { m.cancel(key) }})
			case m.font.Get().ID != f.ID:
				return use(f.ID, locales.UseFont(cx), func() { m.useFont(f) })
			case m.newerFont():
				return little(ui.Button{TestID: "font-update", Text: locales.Update(cx), Icon: lucide.ArrowUp, Disabled: blocked, OnPress: func() { m.useFont(f) }})
			}
			return inUse(f.ID)
		}))
	}
	own := core.Dynamic(func(cx *core.Scope) core.Node {
		f := m.font.Get()
		if f == (client.Font{}) || f.ID != "" {
			return nil
		}
		style := core.Style{FontSize: 22, LineHeight: 32}
		// Without the font itself the line is still true, only plain.
		if data, err := os.ReadFile(m.game.GetUntracked().FontFile()); err == nil {
			if families, err := cx.RegisterFont(data); err == nil && len(families) > 0 {
				style.FontFamily = families[0]
			}
		}
		return core.View{Style: core.Style{Margin: core.Edges{Bottom: 12}}, Children: []core.Node{list(cx, row(76, vstack(grow.Merge(core.Style{Gap: 4}), text(f.Name, typeSmall, colors.Muted), core.Text{Content: "艾泽拉斯的冒险 Azeroth 0123", MaxLines: 1, Style: style}), inUse("own")))}}
	})
	return []core.Node{
		header(spacer(), big(ui.Button{TestID: "pick-font", Text: locales.PickFont(cx), Icon: lucide.FolderOpen, Variant: ui.ButtonSecondary, Disabled: blocked, OnPress: m.pickFont})),
		own, list(cx, rows...),
	}
}
