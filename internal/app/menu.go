package app

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/updater"

	"github.com/nsgo-dev/packsmith/locales"
)

func (m *model) menu(cx *core.Scope) []desktop.MenuItem {
	var view []desktop.MenuItem
	n := 0
	page := func(label, id string) {
		n++
		view = append(view, desktop.MenuItem{Label: label, Shortcut: "mod+" + strconv.Itoa(n), Checkable: true, Checked: m.page.Get() == id, OnSelect: func() { m.show(id) }})
	}
	page(locales.Welcome(cx), pageWelcome)
	page(locales.Packs(cx), pagePacks)
	page(locales.Library(cx), pageBrowse)
	page(locales.InstalledAddons(cx), pageInstalled)
	view = append(view, desktop.MenuItem{Separator: true})
	page(locales.Settings(cx), pageSettings)
	page(locales.Checkup(cx), pageCheckup)
	page(locales.SettingsBackups(cx), pageBackups)
	page(locales.Fonts(cx), pageFonts)
	page(locales.History(cx), pageHistory)
	view = append(view, desktop.MenuItem{Separator: true},
		desktop.MenuItem{Label: locales.Back(cx), Shortcut: "mod+[", Disabled: !m.canGoBack(), OnSelect: m.back})
	return []desktop.MenuItem{
		{Label: "Packsmith", Items: []desktop.MenuItem{
			{Role: desktop.MenuAbout},
			{Label: locales.CheckAppUpdates(cx), OnSelect: func() { updater.Check(m.cx) }}, {Separator: true},
			{Label: locales.SettingsMenu(cx), Shortcut: "mod+,", OnSelect: func() { m.show(pageSettings) }}, {Separator: true},
			{Role: desktop.MenuHide}, {Role: desktop.MenuHideOthers}, {Role: desktop.MenuShowAll}, {Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: locales.File(cx), Items: []desktop.MenuItem{
			{Label: locales.AddAddon(cx), Shortcut: "mod+n", OnSelect: m.addSheet},
			{Label: locales.ImportPack(cx), OnSelect: m.importSheet}, {Separator: true},
			{Label: locales.CheckUpdates(cx), Shortcut: "mod+r", OnSelect: m.checkNow},
			{Label: locales.ChooseFolder(cx), Shortcut: "mod+o", OnSelect: m.choose},
			{Separator: true}, {Role: desktop.MenuClose},
		}},
		{Label: locales.Edit(cx), Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true},
			{Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll}, {Separator: true},
			{Label: locales.Search(cx), Shortcut: "mod+f", OnSelect: func() { m.field.Focus() }},
		}},
		{Label: locales.View(cx), Items: view},
		{Label: locales.Window(cx), Items: []desktop.MenuItem{{Role: desktop.MenuMinimize}, {Role: desktop.MenuZoom}}},
	}
}
