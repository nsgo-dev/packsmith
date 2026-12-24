package main

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/packsmith/internal/catalog"
	"github.com/nsgo-dev/packsmith/internal/client"
	"github.com/nsgo-dev/packsmith/locales"
)

// standWidth is that of the cover at the start of a page.
func standWidth(cx *core.Scope) core.Points {
	if narrow(cx) {
		return 164
	}
	return 220
}

// columnTop is the space over the columns.
func columnTop(cx *core.Scope) core.Points {
	if narrow(cx) {
		return 18
	}
	return 24
}

// shade is the room a cover's shadow needs at its sides.
const shade = 24

// twoColumns puts stand at the start of a page, beside a body that scrolls.
func (m *model) twoColumns(cx *core.Scope, stand core.Node, body ...core.Node) core.Node {
	cells := []core.Node{core.Scroll{TestID: "page", Style: ui.FillRest, Children: []core.Node{core.View{StyleFunc: func() core.Style {
		return core.Style{Padding: core.Edges{Top: columnTop(cx), Right: margin(cx), Left: 2, Bottom: 32}}
	}, Children: body}}}}
	if stand != nil {
		cells = append([]core.Node{core.View{Style: core.Style{FlexShrink: core.NoShrink, Margin: core.Edges{Left: -shade, Right: -shade}}, StyleFunc: func() core.Style {
			w := standWidth(cx) + 2*shade
			return core.Style{Width: core.Pt(w), MinWidth: core.Pt(w)}
		}, Children: []core.Node{core.Scroll{HideIndicator: true, Style: ui.FillRest, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Padding: core.Edges{Top: columnTop(cx), Left: shade, Right: shade, Bottom: 40}}
			}, Children: []core.Node{stand}}}}}}}, cells...)
	}
	return core.View{Style: ui.FillRest.Merge(core.Style{Direction: core.Row}), StyleFunc: func() core.Style {
		s := core.Style{Padding: core.Edges{Top: m.room(), Left: margin(cx)}, Gap: 30}
		if narrow(cx) {
			s.Gap = 20
		}
		return s
	}, Children: cells}
}

// installedPage lists every addon in the game: those of the pack in use, the others managed here, then the ones that came another way.
func (m *model) installedPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	stand := core.Dynamic(func(cx *core.Scope) core.Node {
		var cells []core.Node
		if p, ok := m.pack(m.state.Get().ActivePack); ok {
			cells = append(cells, core.View{Style: core.Style{Margin: core.Edges{Bottom: 20}}, Children: []core.Node{m.bookButton(cx, p, standWidth(cx))}})
		}
		return vstack(core.Style{}, append(cells, ringed(cx, -2, core.View{TestID: "open-folder", Role: core.RoleButton, Label: locales.ShowFolder(cx), OnPress: func(core.PressEvent) { m.revealPath(cx, m.game.GetUntracked().Dir) },
			Style: core.Style{Padding: core.Symmetric(8, 10), Margin: core.Symmetric(0, -10), CornerRadius: 9, Gap: 2, Cursor: core.CursorPointer}, StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Hover()}} }, Children: []core.Node{
				hstack(core.Style{Gap: 8}, glyph(lucide.FolderOpen, 16, colors.Text), text(locales.Game(cx), buttonText, colors.Text)),
				core.Text{Content: m.game.Get().Dir, MaxLines: 2, Style: typeMeta, StyleFunc: ui.Colored(colors.Faint)},
			}}))...)
	})
	return m.twoColumns(cx, stand,
		header(pageTitle(func() string { return locales.InstalledAddons(cx) }), m.filters(cx), spacer(),
			more(cx, "installed-menu",
				ui.MenuItem{TestID: "add", Text: locales.AddAddon(cx), Icon: lucide.Plus, OnSelect: m.addSheet},
				ui.MenuItem{TestID: "new-pack", Text: locales.NewPack(cx), Icon: lucide.PackagePlus, Disabled: func() bool { return len(m.state.Get().Addons) == 0 }, OnSelect: m.newPackSheet},
				ui.MenuItem{TestID: "import-pack", Text: locales.ImportPack(cx), Icon: lucide.PackageOpen, OnSelect: m.importSheet}),
			core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(cx *core.Scope) core.Node {
				return big(ui.Button{TestID: "update-all", Text: locales.UpdateAll(cx), Disabled: m.busy, OnPress: func() { m.updateAddons(m.updates()) }})
			}}),
		core.Func(m.installedLists),
		core.Show{When: func() bool { return len(m.adoptable()) > 0 && m.filter.Get() == "" }, Then: m.adoptBanner})
}

func (m *model) adoptBanner(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14, MinHeight: core.Pt(52), Padding: core.Edges{Left: 14, Right: 10}, Margin: core.Edges{Top: 14}, CornerRadius: 12, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			var pile []core.Node
			for i, f := range m.adoptable() {
				if i == 6 {
					break
				}
				pile = append(pile, m.plinth(plinth{addon: m.info(f.ID), height: 28, style: core.Style{Width: core.Pt(28), Height: core.Pt(28), CornerRadius: 7}}))
			}
			return hstack(core.Style{Gap: 4}, pile...)
		}),
		core.Text{TestID: "adoptable", ContentFunc: func() string { return locales.Adoptable(cx, len(m.adoptable())) }, Style: grow.Merge(buttonText)},
		little(ui.Button{TestID: "adopt", Text: locales.AdoptMore(cx), Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.adoptSheet}),
	}}
}

// filters choose which of the installed addons show. One with nothing in it is left out.
func (m *model) filters(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	count := func(which string) int {
		n := 0
		for id := range m.state.Get().Addons {
			if m.shows(which, id) {
				n++
			}
		}
		if which == "" {
			n += len(m.others.Get())
		}
		return n
	}
	item := func(id, value string, label func(*core.Scope) string) core.Node {
		selected := func() bool { return m.filter.Get() == value }
		return core.Show{When: func() bool { return value == "" || count(value) > 0 || selected() }, Then: func(cx *core.Scope) core.Node {
			return ringed(cx, -2, core.View{TestID: "filter-" + id, Role: core.RoleButton, LabelFunc: func() string { return label(cx) }, Selected: selected, OnPress: func(core.PressEvent) { m.filter.Set(value) },
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(32), Padding: core.Symmetric(0, 11), CornerRadius: 8, Cursor: core.CursorPointer, FlexShrink: core.NoShrink},
				StyleFunc: func() core.Style {
					if selected() {
						return core.Style{Background: colors.Pressed()}
					}
					return core.Style{Hover: &core.Style{Background: colors.Hover()}}
				}, Children: []core.Node{
					core.Text{ContentFunc: func() string { return label(cx) }, Style: buttonText, StyleFunc: func() core.Style {
						if selected() {
							return core.Style{Color: colors.Text()}
						}
						return core.Style{Color: colors.Muted()}
					}},
					textFunc(func() string { return strconv.Itoa(count(value)) }, typeMeta, colors.Faint),
				}})
		}}
	}
	return core.Show{When: func() bool { return len(m.state.Get().Addons) > 0 }, Then: func(cx *core.Scope) core.Node {
		return hstack(core.Style{Gap: 2, Margin: core.Edges{Left: 10}}, item("all", "", locales.FilterAll), item("updates", filterUpdates, locales.FilterUpdates), item("off", filterOff, locales.FilterOff), item("problems", filterProblems, locales.FilterProblems))
	}}
}

// shows reports whether an installed addon belongs under a filter.
func (m *model) shows(filter, id string) bool {
	switch filter {
	case filterUpdates:
		_, newer := m.update(id)
		return newer
	case filterOff:
		return m.state.Get().Addons[id].Disabled
	case filterProblems:
		return m.troubled(id)
	}
	return true
}

// listing is what the page of installed addons shows, by id: two groups with their titles, the second ending with the addons not managed here.
type listing struct {
	first, second string
	a, b, found   []string
}

func (m *model) listing() listing {
	state, filter := m.state.Get(), m.filter.Get()
	ids := slices.SortedFunc(maps.Keys(state.Addons), func(a, b string) int {
		return strings.Compare(strings.ToLower(state.Addons[a].Name), strings.ToLower(state.Addons[b].Name))
	})
	active, _ := m.pack(state.ActivePack)
	var l listing
	var rest []string
	for _, id := range ids {
		switch {
		case !m.shows(filter, id):
		case slices.Contains(active.members, id):
			l.a = append(l.a, id)
		default:
			rest = append(rest, id)
		}
	}
	if filter == "" {
		for _, f := range m.others.Get() {
			l.found = append(l.found, f.Name)
		}
	}
	if active.id != "" {
		l.first, l.second, l.b = active.name, locales.Others(m.cx), rest
	} else if l.a = rest; len(rest) > 0 {
		l.second = locales.Others(m.cx)
	}
	return l
}

func (m *model) installedLists(cx *core.Scope) core.Node {
	// A row stays while its addon does, so that turning one off keeps the place of the keyboard.
	shown := core.NewMemoFunc(cx, m.listing, func(a, b listing) bool { return reflect.DeepEqual(a, b) })
	total := func() int { l := shown.Get(); return len(l.a) + len(l.b) + len(l.found) }
	itself := func(id string) string { return id }
	managed := func(ids func() []string) core.Node {
		return core.Each(ids, itself, func(cx *core.Scope, id func() string, _ func() int) core.Node {
			return m.installedRow(cx, core.Untracked(cx, id))
		})
	}
	group := func(title func() string, top core.Points, any func() bool, rows ...core.Node) core.Node {
		return core.Show{When: any, Then: func(cx *core.Scope) core.Node {
			return core.Group{
				core.Show{When: func() bool { return title() != "" }, Then: func(cx *core.Scope) core.Node {
					return core.Text{ContentFunc: title, Role: core.RoleHeader, Style: buttonText.Merge(core.Style{LineHeight: 20}), StyleFunc: func() core.Style {
						s := core.Style{Color: ui.ColorsOf(cx).Muted(), Margin: core.Edges{Top: 14, Bottom: 8}}
						if narrow(cx) {
							s.Margin.Top = top
						}
						return s
					}}
				}},
				grid(func() core.GridTracks {
					if narrow(cx) {
						return columns(1)
					}
					return columns(2)
				}, 10, rows...),
			}
		}}
	}
	return core.Show{When: func() bool { return total() > 0 }, Then: func(cx *core.Scope) core.Node {
		return vstack(core.Style{},
			group(func() string { return shown.Get().first }, 0, func() bool { return len(shown.Get().a) > 0 }, managed(func() []string { return shown.Get().a })),
			group(func() string { return shown.Get().second }, 14, func() bool { return len(shown.Get().b)+len(shown.Get().found) > 0 }, managed(func() []string { return shown.Get().b }),
				core.Each(func() []string { return shown.Get().found }, itself, func(cx *core.Scope, name func() string, _ func() int) core.Node {
					row := core.NewMemoFunc(cx, func() []client.Found {
						return slices.DeleteFunc(slices.Clone(m.others.Get()), func(f client.Found) bool { return f.Name != name() })
					}, same)
					return core.Dynamic(func(cx *core.Scope) core.Node {
						f := row.Get()
						if len(f) == 0 {
							return nil
						}
						return m.foundRow(cx, f[0])
					})
				})))
	}, Else: func(cx *core.Scope) core.Node {
		return core.Show{When: func() bool { return len(m.state.Get().Addons)+len(m.others.Get()) == 0 }, Then: func(cx *core.Scope) core.Node {
			return empty(cx, locales.NoAddons(cx), big(ui.Button{TestID: "go-browse", Text: locales.OpenLibrary(cx), OnPress: func() { m.show(pageBrowse) }}))
		}, Else: func(cx *core.Scope) core.Node { return empty(cx, locales.NothingHere(cx)) }}
	}}
}

func (m *model) installedRow(cx *core.Scope, id string) core.Node {
	a, colors := m.about(id), ui.ColorsOf(cx)
	off := func() bool { return m.state.Get().Addons[id].Disabled }
	return m.pressCard(cx, a, core.Style{Padding: core.Edges{Right: 14}, Gap: 12},
		m.plinth(plinth{addon: a, height: cardHeight, off: off, style: core.Style{Width: core.Pt(cardHeight), Height: core.Pt(cardHeight), CornerRadii: cardCorners}}),
		vstack(grow, core.Text{Content: a.Name, MaxLines: 1, Style: typeName, StyleFunc: func() core.Style {
			if off() {
				return core.Style{Color: colors.Faint()}
			}
			return core.Style{Color: colors.Text()}
		}}, m.line(cx, id, func(cx *core.Scope) core.Node {
			return core.Show{When: func() bool { return m.broken(id) }, Then: func(cx *core.Scope) core.Node {
				return trouble(cx, func() string { return locales.FilesChanged(cx) })
			}, Else: func(cx *core.Scope) core.Node { return m.versionLine(cx, id) }}
		})),
		core.Show{When: func() bool { _, ok := m.tasks.Get()[id]; return ok }, Then: func(cx *core.Scope) core.Node {
			return textFunc(func() string { return strconv.Itoa(int(m.tasks.Get()[id].share*100)) + "%" }, typeMeta.Merge(core.Style{FontWeight: ui.Semibold}), colors.Text)
		}},
		core.Show{When: func() bool { return m.next(id) != actionInstalled }, Then: func(cx *core.Scope) core.Node { return m.action(cx, id) }},
		m.switchOf(cx, id))
}

// stranger stands for an addon the catalog does not know, wherever one shows.
func stranger(title string) catalog.Addon {
	return catalog.Addon{ID: "local:" + title, Name: title, Category: "utility"}
}

// foundRow is an addon this app does not manage.
func (m *model) foundRow(cx *core.Scope, f client.Found) core.Node {
	a, colors := stranger(f.Title), ui.ColorsOf(cx)
	if known := m.adoption(f); known.Repo != "" {
		a.ID, a.Category = known.ID, m.about(known.ID).Category
	}
	return core.View{TestID: "found-" + f.Name, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(cardHeight), MinWidth: core.Pt(0), Gap: 12, Padding: core.Edges{Right: 14}}, StyleFunc: surface(cx), Children: []core.Node{
		m.plinth(plinth{addon: a, height: cardHeight, style: core.Style{Width: core.Pt(cardHeight), Height: core.Pt(cardHeight), CornerRadii: cardCorners}}),
		name(cx, f.Title, text(version(f.Version), typeSmall, colors.Faint)),
		more(cx, "found-menu-"+f.Name,
			ui.MenuItem{Text: locales.ShowFolder(cx), Icon: lucide.FolderOpen, OnSelect: func() { m.revealPath(cx, m.game.GetUntracked().AddonDir(f.Name)) }},
			ui.MenuItem{TestID: "found-off", Text: locales.TurnOff(cx), Icon: lucide.PowerOff, Disabled: m.busy, OnSelect: func() { m.turnOffFound(f) }},
			ui.MenuSeparator{},
			ui.MenuItem{TestID: "found-remove", Text: locales.Uninstall(cx), Icon: lucide.Trash, Variant: ui.MenuItemDanger, Disabled: m.busy, OnSelect: func() { m.removeFound(f) }}),
		toggle(cx, "found-switch-"+f.Name, f.Title, m.busy, func() bool { return true }, func(bool) { m.turnOffFound(f) }),
	}}
}
