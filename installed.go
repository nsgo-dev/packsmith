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

type gameVersion struct {
	id     string
	name   string
	client *client.Client
}

func (m *model) gameVersions(cx *core.Scope) []gameVersion {
	c := m.game.Get()
	if c == nil {
		return nil
	}
	return []gameVersion{{
		id:     "forever",
		name:   locales.Game(cx),
		client: c,
	}}
}

func versionColumnWidth(cx *core.Scope) core.Points {
	if narrow(cx) {
		return 164
	}
	return 216
}

// installedPage has a top toolbar for checking updates across all games, a game-version selector on the left,
// and the selected game version's dedicated addon list and actions on the right.
func (m *model) installedPage(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	selectedVersion := core.NewSignal(cx, "forever")

	toolbar := header(
		pageTitle(func() string { return locales.InstalledAddons(cx) }),
		spacer(),
		textFunc(func() string {
			if at := m.checked.Get(); !at.IsZero() {
				return locales.CheckedAt(cx, at.Local())
			}
			return ""
		}, typeMeta.Merge(core.Style{FlexShrink: core.NoShrink, Margin: core.Edges{Right: 4}}), colors.Faint),
		big(ui.Button{
			TestID:   "check-updates",
			Text:     locales.CheckUpdates(cx),
			Icon:     lucide.RefreshCw,
			Variant:  ui.ButtonSecondary,
			Busy:     m.checking.Get,
			Disabled: func() bool { return m.busy() || m.checking.Get() },
			OnPress:  m.checkNow,
		}),
		core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(cx *core.Scope) core.Node {
			return big(ui.Button{TestID: "update-all", Text: locales.UpdateAll(cx), Disabled: m.busy, OnPress: func() { m.updateAddons(m.updates()) }})
		}},
	)

	versionList := core.View{
		Style: core.Style{FlexShrink: core.NoShrink},
		StyleFunc: func() core.Style {
			w := versionColumnWidth(cx)
			return core.Style{Width: core.Pt(w), MinWidth: core.Pt(w)}
		},
		Children: []core.Node{
			core.Scroll{
				TestID:        "game-versions",
				HideIndicator: true,
				Style:         ui.FillRest,
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						versions := m.gameVersions(cx)
						var rows []core.Node
						for _, v := range versions {
							ver := v
							selected := func() bool { return selectedVersion.Get() == ver.id }
							total := func() int { return len(m.state.Get().Addons) + len(m.others.Get()) }
							iconColor := func() core.Color {
								if selected() {
									return accentMark(cx)
								}
								return colors.Muted()
							}
							rows = append(rows, ringed(cx, -2, core.View{
								TestID:   "game-version-" + ver.id,
								Role:     core.RoleButton,
								Label:    ver.name,
								Selected: selected,
								OnPress:  func(core.PressEvent) { selectedVersion.Set(ver.id) },
								Style: core.Style{
									Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
									Padding: core.Symmetric(10, 12), CornerRadius: 10,
									BorderCurve: core.BorderCurveContinuous, Cursor: core.CursorPointer,
									FlexShrink: core.NoShrink,
								},
								StyleFunc: func() core.Style {
									if selected() {
										return core.Style{Background: colors.Pressed()}
									}
									return core.Style{Hover: &core.Style{Background: colors.Hover()}}
								},
								Children: []core.Node{
									core.Show{When: selected, Then: func(*core.Scope) core.Node {
										return core.View{
											Style:     core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(10), Bottom: core.Pt(10), Width: core.Pt(3), CornerRadius: 2, PointerEvents: core.PointerEventsNone},
											StyleFunc: ui.Filled(func() core.Color { return accentMark(cx) }),
										}
									}},
									glyph(lucide.Gamepad2, 17, iconColor),
									vstack(grow,
										core.Text{
											Content:  ver.name,
											MaxLines: 1,
											Style:    typeName,
											StyleFunc: func() core.Style {
												if selected() {
													return core.Style{Color: colors.Text()}
												}
												return core.Style{Color: colors.Muted()}
											},
										},
										textFunc(func() string { return locales.CountAddons(cx, total()) }, typeMeta, colors.Faint),
									),
									core.Show{When: func() bool { return len(m.updates()) > 0 }, Then: func(*core.Scope) core.Node {
										return pill("version-updates-"+ver.id, func() int { return len(m.updates()) }, false)
									}},
								},
							}))
						}
						return vstack(core.Style{Gap: 4, Padding: core.Edges{Bottom: 24}}, rows...)
					}),
				},
			},
		},
	}

	versionPane := core.Scroll{
		TestID: "page",
		Style:  ui.FillRest,
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				versions := m.gameVersions(cx)
				if len(versions) == 0 {
					return core.View{}
				}
				cur := versions[0]
				for _, v := range versions {
					if v.id == selectedVersion.Get() {
						cur = v
						break
					}
				}
				return vstack(core.Style{Padding: core.Edges{Left: 2, Right: 2, Bottom: 32}},
					m.versionHeader(cx, cur),
					m.filters(cx),
					core.Func(m.installedLists),
					core.Show{When: func() bool { return len(m.adoptable()) > 0 && m.filter.Get() == "" }, Then: m.adoptBanner},
				)
			}),
		},
	}

	return core.View{
		Style: ui.FillRest,
		StyleFunc: func() core.Style {
			top := core.Points(22) + m.room()
			if narrow(cx) {
				top = 16 + m.room()
			}
			return core.Style{Padding: core.Edges{Top: top, Left: leftMargin(cx), Right: margin(cx)}}
		},
		Children: []core.Node{
			toolbar,
			core.View{
				Style: ui.FillRest.Merge(core.Style{Direction: core.Row}),
				StyleFunc: func() core.Style {
					gap := core.Points(20)
					if narrow(cx) {
						gap = 14
					}
					return core.Style{Gap: gap}
				},
				Children: []core.Node{versionList, versionPane},
			},
		},
	}
}

// versionHeader shows the selected game version's title, folder path, and per-version actions.
func (m *model) versionHeader(cx *core.Scope, v gameVersion) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID:    "version-header-" + v.id,
		Style:     core.Style{Padding: core.Symmetric(14, 16), Gap: 12, Margin: core.Edges{Bottom: 14}},
		StyleFunc: surface(cx),
		Children: []core.Node{
			hstack(core.Style{Gap: 10},
				vstack(grow,
					core.Text{Content: v.name, Role: core.RoleHeader, MaxLines: 1, Style: typeSection, StyleFunc: ui.Colored(colors.Text)},
					core.Text{Content: v.client.Dir, MaxLines: 1, Style: typeMeta, StyleFunc: ui.Colored(colors.Faint)},
				),
				more(cx, "installed-menu",
					ui.MenuItem{TestID: "new-pack", Text: locales.NewPack(cx), Icon: lucide.PackagePlus, Disabled: func() bool { return len(m.state.Get().Addons) == 0 }, OnSelect: m.newPackSheet},
					ui.MenuItem{TestID: "import-pack", Text: locales.ImportPack(cx), Icon: lucide.PackageOpen, OnSelect: m.importSheet}),
			),
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 8},
				Children: []core.Node{
					little(ui.Button{TestID: "open-folder", Text: locales.OpenGameFolder(cx), Icon: lucide.FolderOpen, IconSize: 15, Variant: ui.ButtonSecondary, OnPress: func() { m.revealPath(cx, v.client.Dir) }}),
					little(ui.Button{TestID: "add", Text: locales.AddAddon(cx), Icon: lucide.Plus, IconSize: 15, Variant: ui.ButtonSecondary, OnPress: m.addSheet}),
					little(ui.Button{TestID: "sync-character-settings", Text: locales.SyncCharacterSettings(cx), Icon: lucide.Users, IconSize: 15, Variant: ui.ButtonSecondary, Disabled: m.busy, OnPress: m.copySheet}),
				},
			},
		},
	}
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
		return hstack(core.Style{Gap: 4, Margin: core.Edges{Bottom: 6}}, item("all", "", locales.FilterAll), item("updates", filterUpdates, locales.FilterUpdates), item("off", filterOff, locales.FilterOff), item("problems", filterProblems, locales.FilterProblems))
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
	listCols := func() core.GridTracks {
		available := paneWidth(cx) - versionColumnWidth(cx) - 2*margin(cx) - 20
		if available < 600 {
			return columns(1)
		}
		return columns(2)
	}
	group := func(title func() string, top core.Points, any func() bool, rows ...core.Node) core.Node {
		return core.Show{When: any, Then: func(cx *core.Scope) core.Node {
			return core.Group{
				core.Show{When: func() bool { return title() != "" }, Then: func(cx *core.Scope) core.Node {
					return core.Text{ContentFunc: title, Role: core.RoleHeader, Style: buttonText.Merge(core.Style{LineHeight: 20}), StyleFunc: func() core.Style {
						s := core.Style{Color: ui.ColorsOf(cx).Muted(), Margin: core.Edges{Top: 12, Bottom: 8}}
						if narrow(cx) {
							s.Margin.Top = top
						}
						return s
					}}
				}},
				grid(listCols, 10, rows...),
			}
		}}
	}
	return core.Show{When: func() bool { return total() > 0 }, Then: func(cx *core.Scope) core.Node {
		return vstack(core.Style{},
			group(func() string { return shown.Get().first }, 0, func() bool { return len(shown.Get().a) > 0 }, managed(func() []string { return shown.Get().a })),
			group(func() string { return shown.Get().second }, 12, func() bool { return len(shown.Get().b)+len(shown.Get().found) > 0 }, managed(func() []string { return shown.Get().b }),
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
	return m.pressCard(cx, a, core.Style{Padding: core.Edges{Right: 12}, Gap: 10},
		m.plinth(plinth{addon: a, height: cardHeight, off: off, style: core.Style{Width: core.Pt(62), Height: core.Pt(cardHeight), CornerRadii: cardCorners}}),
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
