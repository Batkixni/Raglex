package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

type gotoEntry struct {
	id       string
	icon     *gui.SVG
	tint     *style.Color
	label    string
	kindText string
	run      func()
}

func (a *App) openGotoModal() {
	a.gotoQuery = ""
	a.gotoIndex = 0
	a.gotoOpen = true
	a.bumpModal()
}

func (a *App) buildGotoEntries() []gotoEntry {
	q := strings.ToLower(strings.TrimSpace(a.gotoQuery))
	match := func(s string) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(s), q)
	}

	var out []gotoEntry

	// 1. Folders.
	for _, f := range a.folders {
		folder := f
		fullPath := a.folderFullPath(folder.ID)
		if !match(fullPath) {
			continue
		}
		var tint *style.Color
		if col, ok := a.effectiveFolderColor(folder.ID); ok {
			cCopy := col
			tint = &cCopy
		}
		out = append(out, gotoEntry{
			id:       "folder:" + folder.ID,
			icon:     folderIconSVG(folder.Icon),
			tint:     tint,
			label:    fullPath,
			kindText: a.t("shell.folders"),
			run: func() {
				a.closePreview()
				a.sidebarBrowseMode = "folders"
				a.handleNav("folder:" + folder.ID)
			},
		})
	}

	// 2. Tags.
	for _, tg := range a.tags {
		tag := tg
		if !match(tag.Name) {
			continue
		}
		var tint *style.Color
		if a.showTagColors && tag.Color != "" {
			if col, ok := parseHexColor(tag.Color); ok {
				cCopy := col
				tint = &cCopy
			}
		}
		out = append(out, gotoEntry{
			id:       "tag:" + tag.ID,
			icon:     iconTag,
			tint:     tint,
			label:    tag.Name,
			kindText: a.t("goto.kindTag"),
			run: func() {
				a.closePreview()
				a.sidebarBrowseMode = "tags"
				a.handleNav("tag:" + tag.ID)
			},
		})
	}

	// 2. Projects.
	for _, p := range a.projectList {
		proj := p
		if !match(proj.Name + " " + proj.Description) {
			continue
		}
		out = append(out, gotoEntry{
			id:       "proj:" + proj.ID,
			icon:     iconFolder,
			label:    proj.Name,
			kindText: a.t("goto.kindProject"),
			run: func() {
				a.closePreview()
				a.openProject(proj.ID)
			},
		})
	}

	// 3. Boards.
	for _, sb := range a.standaloneBoards {
		b := sb
		if !match(b.Name) {
			continue
		}
		out = append(out, gotoEntry{
			id:       "board:" + b.ID,
			icon:     iconBoard,
			label:    b.Name,
			kindText: a.t("goto.kindBoard"),
			run: func() {
				a.closePreview()
				a.openBoard(b)
			},
		})
	}

	// 4. Quick Actions.
	actions := []struct {
		id    string
		icon  *gui.SVG
		label string
		run   func()
	}{
		{"act-import", iconImport, a.t("goto.actImport"), func() { a.startImport(false) }},
		{"act-new-board", iconBoard, a.t("goto.actNewBoard"), func() { a.createStandaloneBoard() }},
		{"act-new-proj", iconFolder, a.t("goto.actNewProject"), func() { a.openNewProjectModal() }},
		{"act-rename", iconEdit, a.t("goto.actBatchRename"), func() {
			if ids := a.selectedAssetIDs(); len(ids) > 0 {
				a.openRenameModal(ids)
			} else if len(a.assets) > 0 {
				a.openRenameModal([]string{a.assets[0].ID})
			}
		}},
		{"act-sim-img", iconImage, a.t("goto.actSearchImage"), func() { a.searchSimilarByFileDialog() }},
		{"act-auto-stack", iconLayers, a.t("stack.autoGroup"), func() { a.autoStackVersions() }},
		{"act-theme", iconPalette, a.t("goto.actToggleTheme"), func() {
			if a.dark {
				a.setThemeMode("light")
			} else {
				a.setThemeMode("dark")
			}
		}},
		{"act-sidebar", iconPanelLeft, a.t("goto.actToggleSidebar"), func() { a.sidebarOpen = !a.sidebarOpen }},
		{"act-inspector", iconPanelRight, a.t("goto.actToggleInspector"), func() { a.inspectorOpen = !a.inspectorOpen }},
		{"act-server", iconShare, a.t("goto.actToggleServer"), func() {
			a.serverRunning = !a.serverRunning
			a.toggleBuiltInServer()
		}},
		{"act-settings", iconSettings, a.t("goto.actSettings"), func() { a.openSettings(a.settingsTab) }},
	}
	for _, act := range actions {
		item := act
		if !match(item.label) {
			continue
		}
		out = append(out, gotoEntry{
			id:       item.id,
			icon:     item.icon,
			label:    item.label,
			kindText: a.t("goto.kindAction"),
			run:      item.run,
		})
	}

	// 5. Matching Assets (shown when user types a query so palette stays crisp when empty).
	if q != "" {
		addedAssets := 0
		for _, item := range a.allAssets {
			asset := item
			name := a.assetName(asset)
			if !match(name + " " + asset.Notes) {
				continue
			}
			out = append(out, gotoEntry{
				id:       "asset:" + asset.ID,
				icon:     iconImage,
				label:    name,
				kindText: a.t("goto.kindAsset"),
				run: func() {
					a.screen = screenLibrary
					a.openPreview(asset)
				},
			})
			addedAssets++
			if addedAssets >= 10 {
				break
			}
		}
	}

	return out
}

func (a *App) gotoModal() {
	openSig := a.wireBool(&a.gotoOpen)
	querySig := a.wireString(&a.gotoQuery)

	gui.DialogBase(openSig, func(backdrop, panel gui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.52)))
		panel.Style(
			style.Width(540),
			style.MaxHeight(520),
			style.Radius(radiusSurface),
			style.Overflow(style.Clip),
			style.Background(a.popoverSurface()),
			style.BorderWidth(1),
			style.BorderColor(a.chromeHairline()),
			style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 64, Color: a.pal.shadowFloating}),
		)
		applyBlurReveal(panel, "goto-modal", 0)

		executeIdx := func(idx int) {
			list := a.buildGotoEntries()
			if idx >= 0 && idx < len(list) {
				fn := list[idx].run
				a.gotoOpen = false
				openSig.Set(false)
				if fn != nil {
					fn()
				}
				a.bumpUI()
			}
		}

		panel.OnShortcut(0, gui.KeyDown, func() {
			list := a.buildGotoEntries()
			if len(list) > 0 {
				a.gotoIndex = (a.gotoIndex + 1) % len(list)
				a.bumpModal()
			}
		})
		panel.OnShortcut(0, gui.KeyUp, func() {
			list := a.buildGotoEntries()
			if len(list) > 0 {
				a.gotoIndex = (a.gotoIndex - 1 + len(list)) % len(list)
				a.bumpModal()
			}
		})
		panel.OnShortcut(0, gui.KeyEnter, func() {
			executeIdx(a.gotoIndex)
		})
		if mods, key, ok := a.shortcutBinding("quick_goto"); ok {
			panel.OnShortcut(mods, key, func() {
				a.gotoOpen = false
				openSig.Set(false)
				a.bumpModal()
			})
		}

		gui.Column().Style(style.Width(style.Fill), style.Padding(16), style.Gap(12)).Children(func() {
			gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				gui.Text(a.t("goto.title")).Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextColor(a.pal.ink), style.Grow(1))
				a.iconButton("goto-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.gotoOpen = false
					openSig.Set(false)
					a.bumpModal()
				})
			})

			gui.Box().
				Style(style.Width(style.Fill), style.Radius(radiusControl), style.BorderWidth(1.5), style.BorderColor(a.pal.controlOn), style.Background(a.pal.canvas), style.Padding(2)).
				Children(func() {
					gui.TextInput(querySig).
						Placeholder(a.t("goto.placeholder")).
						OnSubmit(func() { executeIdx(a.gotoIndex) }).
						Key("goto-query").
						AutoFocus().
						Style(style.Width(style.Fill)).
						OnChange(func() {
							a.gotoQuery = querySig.Peek()
							a.gotoIndex = 0
							a.bumpModal()
						})
				})

			gui.Dynamic(func() {
				querySig.Get()
				a.modalRev.Get()
				entries := a.buildGotoEntries()
				if a.gotoIndex >= len(entries) {
					a.gotoIndex = 0
				}
				if len(entries) == 0 {
					gui.Box().Style(style.Width(style.Fill), style.Padding(24), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						gui.Text(a.t("goto.empty")).Style(style.FontSize(12), style.TextColor(a.pal.inkMuted))
					})
					return
				}
				smoothScrollView(nil).Key("goto-results-scroll").Style(style.MaxHeight(360), style.Width(style.Fill)).Children(func() {
					gui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
						for i, ent := range entries {
							idx := i
							item := ent
							active := idx == a.gotoIndex
							bg := style.Transparent
							fg := a.pal.inkSecondary
							hoverBg := a.pal.surfaceRaised
							if active {
								bg = a.pal.surfaceMuted
								fg = a.pal.ink
								hoverBg = a.pal.surfaceMuted
							}
							btn := gui.ButtonBase().Key(fmt.Sprintf("goto-row-%s", item.id)).
								Style(
									style.Width(style.Fill), style.Padding(9, 12), style.Gap(10), style.Radius(10), style.Align(style.Center),
									style.Background(bg),
									style.TextColor(fg),
									style.Hover(style.Background(hoverBg), style.TextColor(a.pal.ink)),
								).
								OnClick(func() { executeIdx(idx) })
							btn.Children(func() {
								icCol := fg
								if item.tint != nil {
									icCol = *item.tint
								}
								gui.Icon(item.icon).Style(style.Width(15), style.Height(15), style.TextColor(icCol))
								gui.Text(item.label).Style(style.FontSize(13), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
								gui.Text(item.kindText).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
							})
						}
					})
				})
			})
		})
	})
}
