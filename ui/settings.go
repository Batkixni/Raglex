package ui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/config"
	"raglex/internal/model"
	"raglex/internal/plugin"
	"raglex/internal/updater"
)

const (
	settingsTabGeneral = iota
	settingsTabShortcuts
	settingsTabAccount
	settingsTabSync
	settingsTabDatabase
	settingsTabImport
	settingsTabExtension
	settingsTabSharing
	settingsTabAI
	settingsTabPlugins
)

func (a *App) openSettings(tab int) {
	if tab >= settingsTabGeneral && tab <= settingsTabPlugins {
		a.settingsPrevTab = a.settingsTab
		a.settingsTab = tab
	}
	a.recordingShortcutID = ""
	a.settingsOpen = true
	if a.lib != nil {
		a.aiIndexedCount = a.lib.VectorCount()
	}
	a.refreshLayaStatus()
	a.refreshDBStats()
	if a.settingsTab == settingsTabAccount {
		a.refreshAccountProfile()
	}
	if a.settingsTab == settingsTabSync && a.hasSyncConnection() {
		a.refreshCollabSpaces()
	}
	a.bumpSettings()
}

func (a *App) setSettingsTab(tab int) {
	if tab == a.settingsTab {
		return
	}
	a.recordingShortcutID = ""
	a.settingsPrevTab = a.settingsTab
	a.settingsTab = tab
	if tab == settingsTabDatabase && !a.dbStatsLoaded {
		a.refreshDBStats()
	}
	if tab == settingsTabAccount {
		a.refreshAccountProfile()
	}
	if tab == settingsTabSync && a.hasSyncConnection() {
		a.refreshCollabSpaces()
	}
	a.bumpSettings()
}

func (a *App) refreshDBStats() {
	if a.lib == nil || a.dbStatsBusy {
		return
	}
	dbPath := a.lib.DB.Path()
	bakPath := a.lib.DB.BackupPath()
	filesDir := a.lib.DB.FilesDir()
	thumbsDir := a.lib.DB.ThumbsDir()
	totalBoards := 0
	if a.projects != nil {
		for _, p := range a.projectList {
			if boards, err := a.projects.Boards(p.ID); err == nil {
				totalBoards += len(boards)
			}
		}
	}
	compute := func() dbStatsInfo {
		var st dbStatsInfo
		st.TotalBoards = totalBoards
		if fi, err := os.Stat(dbPath); err == nil {
			st.DBBytes = fi.Size()
		}
		if fi, err := os.Stat(bakPath); err == nil {
			st.HasBackup = true
			st.BackupBytes = fi.Size()
			st.BackupTime = fi.ModTime()
		}
		st.FilesBytes, st.FilesCount = dirStats(filesDir)
		st.ThumbsBytes, st.ThumbsCount = dirStats(thumbsDir)
		return st
	}
	if a.win == nil {
		a.dbStats = compute()
		a.dbStatsLoaded = true
		return
	}
	a.dbStatsBusy = true
	win := a.win
	go func() {
		st := compute()
		win.Update(func() {
			a.dbStatsBusy = false
			if a.isClosed() {
				return
			}
			a.dbStats = st
			a.dbStatsLoaded = true
			a.bumpSettings()
		})
	}()
}

func dirStats(root string) (int64, int) {
	var total int64
	var count int
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
			count++
		}
		return nil
	})
	return total, count
}

func (a *App) backupDatabaseNow() {
	if a.lib == nil {
		return
	}
	if a.win == nil {
		if err := a.lib.DB.Backup(); err != nil {
			a.status = err.Error()
			return
		}
		a.notify(a.t("settings.backupDone"))
		a.refreshDBStats()
		return
	}
	lib := a.lib
	win := a.win
	go func() {
		err := lib.DB.Backup()
		win.Update(func() {
			if a.isClosed() {
				return
			}
			if err != nil {
				a.notify(err.Error())
				return
			}
			a.notify(a.t("settings.backupDone"))
			a.refreshDBStats()
		})
	}()
}

func (a *App) exportDatabaseBackup() {
	if a.lib == nil || a.win == nil {
		return
	}
	win := a.win
	lib := a.lib
	title := a.t("settings.exportBackup")
	defName := fmt.Sprintf("raglex-backup-%s.db", time.Now().Format("20060102-1504"))
	go func() {
		dst, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: defName,
		})
		if err != nil || dst == "" {
			return
		}
		err = lib.DB.BackupTo(dst)
		win.Update(func() {
			if a.isClosed() {
				return
			}
			if err != nil {
				a.status = err.Error()
				a.bumpSettings()
				return
			}
			a.status = fmt.Sprintf(a.t("settings.exportBackupDone"), filepath.Base(dst))
			a.bumpSettings()
		})
	}()
}

func (a *App) rebuildAllThumbnails() {
	if a.lib == nil {
		return
	}
	a.queued = map[string]bool{}
	a.bitmapFailed = map[string]bool{}
	if a.thumbs != nil {
		a.thumbs.Reset()
	}
	count := 0
	for _, asset := range a.allAssets {
		if asset.Missing {
			continue
		}
		kind := model.MediaKind(asset.Mime)
		if kind != model.MediaImage && kind != model.MediaVideo {
			continue
		}
		if a.thumbs != nil {
			a.thumbs.Enqueue(asset.ID)
			a.queued[asset.ID] = true
		}
		count++
	}
	a.notify(fmt.Sprintf(a.t("settings.rebuildThumbsDone"), count))
}

func (a *App) cleanOrphanThumbs() {
	if a.lib == nil {
		return
	}
	thumbsDir := a.lib.DB.ThumbsDir()
	valid := make(map[string]bool, len(a.allAssets))
	for _, asset := range a.allAssets {
		if asset.ThumbnailPath != "" {
			valid[filepath.Clean(asset.ThumbnailPath)] = true
		}
	}
	entries, err := os.ReadDir(thumbsDir)
	if err != nil {
		a.status = err.Error()
		return
	}
	var removed int
	var freed int64
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		full := filepath.Clean(filepath.Join(thumbsDir, ent.Name()))
		if valid[full] {
			continue
		}
		if info, err := ent.Info(); err == nil {
			freed += info.Size()
		}
		if os.Remove(full) == nil {
			removed++
		}
	}
	a.notify(fmt.Sprintf(a.t("settings.cleanThumbsDone"), removed, formatBytes(freed)))
	a.refreshDBStats()
}

func (a *App) settingsModal() {
	openSig := a.wireBool(&a.settingsOpen)
	gui.Watch(openSig.Get, func(open, _ bool) {
		if !open {
			a.recordingShortcutID = ""
		}
	})
	gui.DialogBase(openSig, func(backdrop, panel gui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.56)))
		panel.Style(
			s.Width(800),
			s.Height(620),
			s.Radius(radiusSurface),
			s.Overflow(s.Clip),
			s.Background(func() s.Color {
				a.themeRev.Get()
				return a.popoverSurface()
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				a.themeRev.Get()
				return a.chromeHairline()
			}),
			s.Shadow(func() s.BoxShadow {
				a.themeRev.Get()
				return s.BoxShadow{X: 0, Y: 22, Blur: 54, Spread: 0, Color: a.pal.shadowFloating}
			}),
		)
		applyBlurReveal(panel, "settings-modal", 0)

		gui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// Left category sidebar separated by a crisp 1px hairline.
			gui.Column().
				Style(
					s.Width(188),
					s.Height(s.Fill),
					s.Background(func() s.Color {
						a.themeRev.Get()
						if a.glassActive {
							if a.dark {
								return s.Hex("#141417")
							}
							return s.Hex("#F5F5F7")
						}
						return a.pal.surface
					}),
					s.BorderColor(func() s.Color {
						a.themeRev.Get()
						return a.chromeHairline()
					}),
					s.Padding(18, 10, 14, 10),
					s.Gap(12),
					s.BorderWidth(0, 1, 0, 0),
				).
				Children(func() {
					gui.Dynamic(func() {
						a.settingsRev.Get()
						a.themeRev.Get()
						tabs := a.settingsTabList()
						gui.Text(a.t("settings.title")).Style(s.FontSize(14), s.FontWeight(s.Bold), s.Padding(0, 10))

						navTrack := gui.Column().Key("settings-nav-track").Style(s.Width(s.Fill), s.Gap(2))
						var activeBtn gui.Element
						var hasActive bool
						navTrack.Children(func() {
							for _, tab := range tabs {
								tb := tab
								active := a.settingsTab == tb.id
								fg := a.pal.inkSecondary
								hoverBg := a.settingsRowHoverBg()
								if active {
									fg = a.pal.ink
									hoverBg = s.Transparent
								}
								btn := gui.ButtonBase().Key(fmt.Sprintf("stab-%d", tb.id)).
									Style(
										s.Width(s.Fill),
										s.Padding(8, 10),
										s.Gap(10),
										s.Radius(8),
										s.Align(s.Center),
										s.Background(s.Transparent),
										s.TextColor(fg),
										s.Hover(s.Background(hoverBg), s.TextColor(a.pal.ink)),
										gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
									).
									OnClick(func() {
										a.setSettingsTab(tb.id)
									})
								btn.Children(func() {
									if active {
										glidingPillBg("settings-nav", 8, a.pal.pillActive, a.pal.shadowResting)
									}
									gui.Icon(tb.icon).Style(s.Width(15), s.Height(15))
									gui.Text(tb.label).Style(s.FontSize(13), s.Grow(1), s.SingleLine(true))
								})
								if active {
									activeBtn = btn
									hasActive = true
								}
							}
						})
						attachGlidingPill(navTrack, activeBtn, hasActive, 8, a.pal.pillActive, a.pal.shadowResting)
					})

					gui.Spacer()

					gui.Dynamic(func() {
						a.settingsRev.Get()
						a.themeRev.Get()
						gui.Column().Style(s.Padding(0, 10), s.Gap(2)).Children(func() {
							gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								gui.Text("Raglex v"+updater.Version).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
								if a.updateAvailable || a.updateInstalled {
									gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(s.Hex("#10B981")))
								}
							})
							gui.Text(a.t("shell.localFirst")).Style(s.FontSize(10), s.TextColor(a.pal.inkFaint), s.SingleLine(true))
						})
					})
				})

			// Right content area: unified flat list layout matching our context menu aesthetic.
			gui.Column().Style(
				s.Grow(1),
				s.Height(s.Fill),
				s.Background(func() s.Color {
					a.themeRev.Get()
					return a.popoverSurface()
				}),
			).Children(func() {
				gui.Dynamic(func() {
					a.settingsRev.Get()
					a.themeRev.Get()
					tabs := a.settingsTabList()
					activeTitle := tabs[0].label
					activeSub := a.t("settings.sub.general")
					subKeys := map[int]string{
						settingsTabGeneral:   "settings.sub.general",
						settingsTabShortcuts: "settings.sub.shortcuts",
						settingsTabAccount:   "settings.sub.account",
						settingsTabSync:      "settings.sub.sync",
						settingsTabDatabase:  "settings.sub.database",
						settingsTabImport:    "settings.sub.import",
						settingsTabExtension: "settings.sub.extension",
						settingsTabSharing:   "settings.sub.sharing",
						settingsTabAI:        "settings.sub.ai",
						settingsTabPlugins:   "settings.sub.plugins",
					}
					for _, tb := range tabs {
						if tb.id == a.settingsTab {
							activeTitle = tb.label
							break
						}
					}
					if sk, ok := subKeys[a.settingsTab]; ok {
						activeSub = a.t(sk)
					}
					gui.Row().
						Style(s.Padding(16, 20, 12, 20), s.Gap(12), s.Align(s.Center), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0)).
						Children(func() {
							gui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								gui.Text(activeTitle).Style(s.FontSize(15), s.FontWeight(s.Bold))
								gui.Text(activeSub).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
							})
							a.iconButton("settings-close-x", iconX, a.t("common.close"), false).OnClick(func() {
								a.recordingShortcutID = ""
								a.settingsOpen = false
								a.syncFieldsToSignals()
							})
						})
				})

				// Scrollable flat divider-separated list (zero boxed module cards).
				smoothScrollView(nil).Key("settings-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					gui.Dynamic(func() {
						a.settingsRev.Get()
						a.themeRev.Get()
						dirY := float32(8)
						if a.settingsTab < a.settingsPrevTab {
							dirY = -8
						}
						body := gui.Column().Key(fmt.Sprintf("settings-body-%d", a.settingsTab)).
							Style(s.Width(s.Fill), s.Padding(10, 14, 18, 14), s.Gap(2))
						if a.shouldAnimateKey("settings-body", a.settingsTab) {
							applyPanelSwitch(body, a.settingsTab, 0, dirY)
						}
						body.Children(func() {
							switch a.settingsTab {
							case settingsTabGeneral:
								a.settingsGeneralTab()
							case settingsTabShortcuts:
								a.settingsShortcutsTab()
							case settingsTabAccount:
								a.settingsAccountTab()
							case settingsTabSync:
								a.settingsSyncTab()
							case settingsTabDatabase:
								a.settingsDatabaseTab()
							case settingsTabImport:
								a.settingsImportTab()
							case settingsTabExtension:
								a.settingsExtensionTab()
							case settingsTabSharing:
								a.settingsSharingTab()
							case settingsTabAI:
								a.settingsAITab()
							case settingsTabPlugins:
								a.settingsPluginsTab()
							}
						})
					})
				})

				// Footer bar.
				gui.Dynamic(func() {
					a.settingsRev.Get()
					a.themeRev.Get()
					a.toastRev.Get()
					gui.Row().
						Style(s.Padding(10, 20), s.Gap(10), s.Align(s.Center), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0)).
						Children(func() {
							if a.status != "" {
								gui.Text(a.status).Style(s.FontSize(11), s.TextColor(a.pal.inkSecondary), s.Grow(1), s.SingleLine(true))
							} else {
								gui.Spacer()
							}
							a.arcButton("settings-done", a.t("common.done"), true).OnClick(func() {
								a.recordingShortcutID = ""
								a.syncConfigFromState()
								a.settingsOpen = false
								a.syncFieldsToSignals()
							})
						})
				})
			})
		})
	})
}

type settingsTabItem struct {
	id    int
	icon  *gui.SVG
	label string
}

func (a *App) settingsTabList() []settingsTabItem {
	return []settingsTabItem{
		{settingsTabGeneral, iconSliders, a.t("settings.tab.general")},
		{settingsTabShortcuts, iconCommand, a.t("settings.tab.shortcuts")},
		{settingsTabAccount, iconUser, a.t("settings.tab.account")},
		{settingsTabSync, iconCloud, a.t("settings.tab.sync")},
		{settingsTabDatabase, iconDatabase, a.t("settings.tab.database")},
		{settingsTabImport, iconImport, a.t("settings.tab.import")},
		{settingsTabExtension, iconGlobe, a.t("settings.tab.extension")},
		{settingsTabSharing, iconShare, a.t("settings.tab.sharing")},
		{settingsTabAI, iconSparkle, a.t("settings.tab.ai")},
		{settingsTabPlugins, iconPalette, a.t("settings.tab.plugins")},
	}
}

func (a *App) settingsRowHoverBg() s.Color {
	if a.dark {
		return s.RGBA(255, 255, 255, 0.045)
	}
	return s.RGBA(0, 0, 0, 0.035)
}

func (a *App) settingsDivider() {
	gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(8, 10), s.Background(a.chromeHairline()))
}

func (a *App) helpTip(tip string) {
	if strings.TrimSpace(tip) == "" {
		return
	}
	gui.Box().
		Style(s.Width(15), s.Height(15), s.Radius(radiusPill), s.Background(a.pal.surfaceMuted), s.Align(s.Center), s.Justify(s.Center)).
		Tooltip(tip).
		Children(func() {
			gui.Text("?").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
		})
}

// settingsSection renders a flat, borderless section separated by crisp 1px
// hairlines (matching the clean list grammar of our right-click context menu).
func (a *App) settingsSection(title, tip string, topDivider bool, content func()) {
	if topDivider {
		a.settingsDivider()
	}
	gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 4, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
		gui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
		a.helpTip(tip)
	})
	content()
}

// settingsItemRow renders a single flat, subtly hoverable setting row:
// [15px icon]  [<=8-char label] [?]        [right-aligned control / value]
func (a *App) settingsItemRow(key string, ic *gui.SVG, label, tip string, right func()) {
	gui.Row().Key("srow-"+key).
		Style(
			s.Width(s.Fill),
			s.Padding(7, 10),
			s.Gap(10),
			s.Radius(8),
			s.Align(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(a.settingsRowHoverBg())),
		).
		Children(func() {
			gui.Row().Style(s.Grow(1), s.Gap(10), s.Align(s.Center)).Children(func() {
				if ic != nil {
					gui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
				}
				gui.Text(label).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.SingleLine(true))
				a.helpTip(tip)
			})
			if right != nil {
				right()
			}
		})
}

func (a *App) settingsGroup(title string, content func()) {
	a.settingsSection(title, "", false, content)
}

func (a *App) settingsSwitchRow(key, label string, val *bool, onChange func()) {
	a.settingsSwitchRowTip(key, nil, label, "", val, onChange)
}

func (a *App) settingsIconSwitchRow(key string, ic *gui.SVG, label string, val *bool, onChange func()) {
	a.settingsSwitchRowTip(key, ic, label, "", val, onChange)
}

func (a *App) settingsSwitchRowTip(key string, ic *gui.SVG, label, tip string, val *bool, onChange func()) {
	a.settingsItemRow(key, ic, label, tip, func() {
		a.arcSwitch(key, val, onChange)
	})
}

func (a *App) settingsGeneralTab() {
	// 1. 外觀風格
	c := gui.Current()
	a.settingsSection(a.t("pref.grpLook"), "", false, func() {
		a.settingsItemRow("theme", iconMoon, a.t("pref.theme"), "", func() {
			sel := 0
			switch a.themeMode {
			case "light":
				sel = 1
			case "dark":
				sel = 2
			}
			modes := []string{"auto", "light", "dark"}
			a.arcPillTabs("pref-theme", sel, []string{
				a.t("shell.themeAuto"),
				a.t("shell.themeLight"),
				a.t("shell.themeDark"),
			}, func(idx int) {
				a.setThemeMode(modes[idx])
			})
		})

		presetIDs := []string{"", "graphite", "warm", "midnight", "glass", "custom"}
		presetSel := 0
		for i, id := range presetIDs {
			if a.themePreset == id {
				presetSel = i
				break
			}
		}
		a.settingsItemRow("preset-head", iconPalette, a.t("pref.preset"), "", func() {
			a.toolButton("pref-theme-reset", iconRefresh, a.t("settings.resetTheme"), false).OnClick(func() {
				a.resetCustomTheme()
			})
		})
		gui.Row().Style(s.Width(s.Fill), s.Padding(0, 10, 4, 35)).Children(func() {
			a.arcPillTabs("pref-theme-preset", presetSel, []string{
				a.t("settings.preset.default"),
				a.t("settings.preset.graphite"),
				a.t("settings.preset.warm"),
				a.t("settings.preset.midnight"),
				a.t("settings.preset.glass"),
				a.t("settings.preset.custom"),
			}, func(idx int) {
				if presetIDs[idx] == "custom" {
					a.themePreset = "custom"
					if a.customCanvas == "" {
						a.customCanvas = colorHex(a.pal.canvas)
					}
					if a.customSurface == "" {
						a.customSurface = colorHex(a.pal.surface)
					}
					if a.customAccent == "" {
						a.customAccent = colorHex(a.pal.controlOn)
					}
					if a.customText == "" {
						a.customText = colorHex(a.pal.ink)
					}
					a.syncConfigFromState()
					a.bumpTheme()
				} else {
					a.applyThemePreset(presetIDs[idx])
					a.bumpTheme()
				}
			})
		})

		a.settingsSwitchRowTip("pref-glass-mode", iconLayers, a.t("pref.glass"), a.t("settings.glassDesc"), &a.glassMode, func() {
			a.syncWindowVibrancy()
			a.syncConfigFromState()
			a.bumpTheme()
		})
		if a.glassMode {
			a.settingsItemRow("glass-density", iconContrast, a.t("pref.glassDensity"), "", func() {
				glassSig := a.wireFloat64(&a.glassOpacity)
				gui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					gui.Text(func() string {
						return fmt.Sprintf("%d%%", int(glassSig.Get()*100+0.5))
					}).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
					gui.Slider(glassSig, 0.30, 0.96).Key("pref-glass-opacity").Style(s.Width(156)).OnChange(func() {
						a.glassOpacity = glassSig.Peek()
						a.syncConfigFromState()
					})
				})
			})
		}

		if a.themePreset == "custom" {
			gui.Column().Style(s.Width(s.Fill), s.Padding(4, 10, 4, 35), s.Gap(6)).Children(func() {
				a.themeColorRow("pref-col-canvas", a.t("settings.colorCanvas"), &a.customCanvas, a.pal.canvas, []string{"#111111", "#18191C", "#090A0D", "#FFFFFF", "#F6F3EE"})
				a.themeColorRow("pref-col-surface", a.t("settings.colorSurface"), &a.customSurface, a.pal.surface, []string{"#18181B", "#222428", "#12141A", "#F4F4F5", "#EDE8DF"})
				a.themeColorRow("pref-col-accent", a.t("settings.colorAccent"), &a.customAccent, a.pal.controlOn, []string{"#EDEDED", "#18181B", "#FF5C33", "#E11D48", "#10B981"})
				a.themeColorRow("pref-col-text", a.t("settings.colorText"), &a.customText, a.pal.ink, []string{"#FAFAFA", "#E4E4E7", "#18181B", "#1F1B17"})
			})
		}

		a.settingsItemRow("lang", iconGlobe, a.t("pref.lang"), "", func() {
			sel := 0
			switch a.lang {
			case i18nEn:
				sel = 1
			case i18nJa:
				sel = 2
			}
			a.arcPillTabs("pref-lang", sel, []string{"繁體中文", "English", "日本語"}, func(idx int) {
				switch idx {
				case 0:
					a.setLang(i18nZh)
				case 1:
					a.setLang(i18nEn)
				case 2:
					a.setLang(i18nJa)
				}
			})
		})
	})

	// 2. 畫廊顯示
	a.settingsSection(a.t("pref.grpGrid"), "", true, func() {
		a.settingsItemRow("layout", iconLibrary, a.t("pref.layout"), "", func() {
			sel := 0
			switch a.layoutMode {
			case layoutMasonry:
				sel = 1
			case layoutGrid:
				sel = 2
			}
			modes := []string{layoutBento, layoutMasonry, layoutGrid}
			a.arcPillTabs("pref-layout", sel, []string{
				a.t("library.layout.bento"),
				a.t("library.layout.masonry"),
				a.t("library.layout.grid"),
			}, func(idx int) {
				a.setLayoutMode(modes[idx])
			})
		})

		a.settingsItemRow("sort", iconSort, a.t("pref.sort"), "", func() {
			a.arcPillTabs("pref-sort", a.sortBy, []string{
				a.t("library.sortNewest"),
				a.t("library.sortOldest"),
				a.t("library.sortName"),
				a.t("library.sortRating"),
			}, func(idx int) {
				a.sortBy = idx
				a.applyFilters()
				a.syncConfigFromState()
				a.bumpSettings()
				a.bumpLib()
			})
		})

		a.settingsItemRow("card-size", iconMaximize, a.t("pref.cardSize"), "", func() {
			cardSig := a.wireFloat64(&a.cardSize)
			gui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				gui.Text(func() string {
					return fmt.Sprintf("%d px", int(cardSig.Get()))
				}).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
				gui.Slider(cardSig, 128, 300).Key("pref-card-size").Style(s.Width(156)).OnChange(func() {
					a.cardSize = cardSig.Peek()
					a.syncConfigFromState()
					a.bumpLib()
				})
			})
		})

		a.settingsSwitchRowTip("pref-sb-counts", iconPanelLeft, a.t("pref.sbCounts"), a.t("pref.sbCountsTip"), &a.showSidebarCounts, func() {
			a.syncConfigFromState()
			a.bumpNav()
		})
		a.settingsIconSwitchRow("pref-tag-colors", iconTag, a.t("pref.tagColors"), &a.showTagColors, func() {
			a.syncConfigFromState()
			a.bumpUI()
		})
		a.settingsIconSwitchRow("pref-card-caption", iconType, a.t("pref.cardTitle"), &a.showCardCaption, func() {
			a.syncConfigFromState()
			a.bumpLib()
		})
	})

	// 2.5 側邊欄頂部按鈕（全部素材固定顯示，其餘可個別開關）
	a.settingsSection(a.t("pref.grpSidebarBtns"), a.t("pref.grpSidebarBtnsTip"), true, func() {
		a.settingsItemRow("pref-sb-btn-all", iconLibrary, a.t("pref.sbBtnAllLocked"), "", func() {
			a.pillBadge("ON", a.pal.inkMuted, a.pal.surfaceMuted)
		})
		a.settingsIconSwitchRow("pref-sb-btn-untagged", iconInbox, a.t("shell.untagged"), &a.showSidebarUntagged, func() {
			if !a.showSidebarUntagged && a.navFilter == "untagged" {
				a.handleNav("tag-all")
			}
			a.syncConfigFromState()
			a.bumpNav()
		})
		a.settingsIconSwitchRow("pref-sb-btn-recent", iconClock, a.t("shell.recent"), &a.showSidebarRecent, func() {
			if !a.showSidebarRecent && a.navFilter == "recent" {
				a.handleNav("tag-all")
			}
			a.syncConfigFromState()
			a.bumpNav()
		})
		a.settingsIconSwitchRow("pref-sb-btn-random", iconShuffle, a.t("shell.random"), &a.showSidebarRandom, func() {
			if !a.showSidebarRandom && a.navFilter == "random" {
				a.handleNav("tag-all")
			}
			a.syncConfigFromState()
			a.bumpNav()
		})
		a.settingsIconSwitchRow("pref-sb-btn-missing", iconAlert, a.t("shell.missing"), &a.showSidebarMissing, func() {
			if !a.showSidebarMissing && a.navFilter == "missing" {
				a.handleNav("tag-all")
			}
			a.syncConfigFromState()
			a.bumpNav()
		})
		a.settingsIconSwitchRow("pref-sb-btn-tagmgr", iconTag, a.t("tags.manage"), &a.showSidebarTagMgr, func() {
			a.syncConfigFromState()
			a.bumpNav()
		})
	})

	// 3. 引導與更新
	a.settingsSection(a.t("pref.grpUpdate"), "", true, func() {
		a.settingsItemRow("tour", iconHelp, a.t("pref.tour"), "", func() {
			a.toolButton("pref-reopen-ob", iconExternal, a.t("onboarding.reopen"), false).OnClick(func() {
				a.settingsOpen = false
				a.openOnboarding()
			})
		})
		a.settingsItemRow("upd-ver", iconClock, a.t("update.current"), "", func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Text("v"+updater.Version).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
				if a.updateInstalled {
					a.arcButton("pref-upd-restart", a.t("update.restartBtn"), true).OnClick(func() {
						a.restartToApplyUpdate()
					})
				} else if a.updateAvailable && a.updateRelease != nil && a.updateRelease.DownloadURL != "" {
					a.arcButton("pref-upd-install", a.t("update.updateAndRestart"), true).
						Disabled(a.updateApplying).
						OnClick(func() {
							a.updateAutoRestart = true
							a.updatePromptOpen = true
							a.applyUpdateNow()
							a.bumpModal()
						})
				} else {
					a.toolButton("pref-upd-check", iconRefresh, a.t("update.checkBtn"), false).
						Disabled(a.updateChecking || a.updateApplying).
						OnClick(func() { a.checkForUpdatesNow() })
				}
				if a.updateRelease != nil && a.updateRelease.HTMLURL != "" {
					relURL := a.updateRelease.HTMLURL
					a.iconButton("pref-upd-notes", iconExternal, a.t("update.openRelease"), false).OnClick(func() {
						c.OpenURL(relURL)
					})
				}
			})
		})
		if a.updateMsg != "" {
			msgCol := a.pal.inkMuted
			if a.updateErr != "" {
				msgCol = a.pal.danger
			}
			gui.Text(a.updateMsg).Style(s.FontSize(11.5), s.TextColor(msgCol), s.Padding(0, 10, 4, 35))
		}
		a.settingsSwitchRowTip("pref-upd-auto", iconRefresh, a.t("pref.autoUpd"), a.t("pref.autoUpdTip"), &a.autoCheckUpdates, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-upd-beta", iconSparkle, a.t("pref.betaUpd"), a.t("pref.betaUpdTip"), &a.updateBetaChannel, func() {
			a.syncConfigFromState()
		})
	})
}

func (a *App) settingsAITab() {
	c := gui.Current()

	// 1. AI 助手連線 (MCP)
	a.settingsSection(a.t("pref.grpMCP"), a.t("pref.mcpTip"), false, func() {
		dotCol := a.pal.inkFaint
		statusText := a.t("pref.mcpOff")
		if a.localSrv != nil && a.localSrv.Running() {
			dotCol = s.Hex("#10B981")
			statusText = a.t("pref.mcpReady")
		}
		a.settingsItemRow("mcp-run", iconLink, statusText, "", func() {
			gui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(dotCol))
				a.arcSwitch("pref-mcp-srv-run", &a.serverRunning, func() {
					a.toggleBuiltInServer()
					a.bumpSettings()
				})
			})
		})
		a.settingsItemRow("mcp-cfg", iconCopy, a.t("pref.grpMCP"), "", func() {
			gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				a.arcButton("pref-ai-copy-mcp", a.t("pref.copyCfg"), true).OnClick(func() {
					c.Clipboard().SetText(a.buildMCPConfigJSON())
					a.notify(a.t("server.mcpCopied"))
				})
				a.toolButton("pref-ai-copy-tok", iconLock, a.t("pref.advToken"), false).OnClick(func() {
					c.Clipboard().SetText(a.ensureServerToken())
					a.notify(a.t("common.copied"))
				})
			})
		})
	})

	// 2. 以圖搜圖
	a.settingsSection(a.t("pref.grpSimilar"), a.t("ai.embedDesc"), true, func() {
		a.settingsIconSwitchRow("pref-ai-embed-en", iconEye, a.t("pref.simEnable"), &a.embedEnabled, func() {
			a.syncConfigFromState()
			a.bumpSettings()
		})
		a.settingsItemRow("embed-idx", iconRefresh, fmt.Sprintf(a.t("ai.embedStatus"), a.aiIndexedCount, a.allAssetsCount), "", func() {
			a.toolButton("pref-ai-reindex", iconRefresh, a.t("ai.reindex"), false).
				Disabled(a.aiIndexBusy || !a.embedEnabled).
				OnClick(func() { a.reindexVisualEmbeddings() })
		})
	})

	// 3. AI 自動標籤
	a.settingsSection(a.t("pref.grpAutoTag"), a.t("ai.layaBuiltInDesc"), true, func() {
		a.settingsIconSwitchRow("pref-ai-laya-en", iconSparkle, a.t("pref.layaEnable"), &a.layaEnabled, func() {
			a.syncConfigFromState()
			a.bumpSettings()
		})

		if a.layaEnabled {
			stateLbl := a.t("ai.layaStateNotInstalled")
			dotCol := a.pal.inkFaint
			if a.layaStatus.Running {
				stateLbl = a.t("ai.layaStateRunning")
				dotCol = s.Hex("#10B981")
			} else if a.layaStatus.BinaryInstalled {
				stateLbl = a.t("ai.layaStateInstalled")
				dotCol = a.pal.inkSecondary
			}
			a.settingsItemRow("laya-state", iconCheck, stateLbl, "", func() {
				gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(dotCol))
					a.arcButton("pref-laya-deploy", a.t("ai.layaDeploy"), true).
						Disabled(a.layaDeployBusy).
						OnClick(func() { a.deployLayaInApp() })
					if a.layaStatus.Running {
						a.toolButton("pref-laya-stop", nil, a.t("ai.layaStop"), false).
							OnClick(func() { a.stopLayaInApp() })
					} else if a.layaStatus.BinaryInstalled {
						a.toolButton("pref-laya-start", nil, a.t("ai.layaStart"), false).
							Disabled(a.layaDeployBusy).
							OnClick(func() { a.startLayaInApp() })
					}
					a.iconButton("pref-laya-refresh", iconRefresh, a.t("settings.recalc"), false).OnClick(func() {
						a.refreshLayaStatus()
					})
				})
			})

			if a.layaDeployBusy || a.layaDeployText != "" {
				gui.Column().Style(s.Width(s.Fill), s.Padding(4, 10, 6, 35), s.Gap(6)).Children(func() {
					gui.Text(a.layaDeployText).Style(s.FontSize(11.5), s.TextColor(a.pal.inkSecondary))
					if a.layaDeployBusy {
						pct := a.layaDeployPct
						if pct < 0.04 {
							pct = 0.04
						} else if pct > 1 {
							pct = 1
						}
						gui.Box().Style(s.Width(s.Fill), s.Height(3), s.Radius(radiusPill), s.Background(a.pal.surfaceActive)).Children(func() {
							gui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(pct*100))), s.Radius(radiusPill), s.Background(a.pal.controlOn))
						})
					}
				})
			}

			gui.ButtonBase().Key("pref-laya-adv").
				Style(
					s.Width(s.Fill),
					s.Padding(7, 10),
					s.Gap(10),
					s.Radius(8),
					s.Align(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(a.settingsRowHoverBg())),
				).
				OnClick(func() {
					a.settingsAdvAIOpen = !a.settingsAdvAIOpen
					a.bumpSettings()
				}).
				Children(func() {
					gui.Icon(iconSliders).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
					gui.Text(a.t("pref.advModel")).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
					chev := iconChevronRgt
					if a.settingsAdvAIOpen {
						chev = iconChevronDown
					}
					gui.Icon(chev).Style(s.Width(14), s.Height(14), s.TextColor(a.pal.inkMuted))
				})

			if a.settingsAdvAIOpen {
				models := []string{"laya:multilingual", "laya", "winnow:e4b"}
				selMod := 0
				for i, m := range models {
					if strings.EqualFold(a.layaModel, m) {
						selMod = i
						break
					}
				}
				gui.Row().Style(s.Width(s.Fill), s.Padding(2, 10, 4, 35)).Children(func() {
					a.arcPillTabs("pref-laya-preset", selMod, []string{a.t("ai.layaMultilingual"), "Laya EN", "Winnow 4B"}, func(idx int) {
						a.layaModel = models[idx]
						a.syncConfigFromState()
						a.bumpSettings()
					})
				})
				a.settingsItemRow("laya-url", iconGlobe, a.t("laya.url"), "", func() {
					gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						layaSig := a.wireString(&a.layaURL)
						gui.TextInput(layaSig).
							Placeholder("http://127.0.0.1:11435").
							OnSubmit(func() {
								a.layaURL = layaSig.Peek()
								a.syncConfigFromState()
							}).Key("pref-laya-url").
							Style(s.Width(220))

						a.toolButton("pref-laya-test", iconSparkle, a.t("laya.test"), false).OnClick(func() {
							a.syncConfigFromState()
							a.testLayaConnection()
						})
					})
				})
			}
		}
	})
}

func (a *App) settingsDatabaseTab() {
	c := gui.Current()
	rootPath := a.cfg.LibraryPath
	if a.lib != nil {
		rootPath = a.lib.DB.Root()
	}

	st := a.dbStats
	totalBoards := st.TotalBoards + len(a.standaloneBoards)

	// Flat inline overview strip (zero boxy tiles).
	gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 6, 10), s.Gap(16), s.Align(s.Center)).Children(func() {
		statItem := func(ic *gui.SVG, label string, count int) {
			gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				gui.Icon(ic).Style(s.Width(13), s.Height(13), s.TextColor(a.pal.inkMuted))
				gui.Textf("%d", count).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				gui.Text(label).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
			})
		}
		statItem(iconLibrary, a.t("settings.kpiAssets"), a.allAssetsCount)
		statItem(iconTag, a.t("settings.kpiTags"), len(a.tags))
		statItem(iconFolder, a.t("settings.kpiProjects"), len(a.projectList))
		statItem(iconBoard, a.t("settings.kpiBoards"), totalBoards)
	})

	// 1. 資料庫位置
	a.settingsSection(a.t("pref.grpDbLoc"), "", true, func() {
		a.settingsItemRow("db-loc", iconFolder, rootPath, "", func() {
			gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if rootPath != "" {
					a.iconButton("pref-db-open", iconExternal, a.t("settings.openFolder"), false).OnClick(func() {
						_ = openLocalFile(rootPath)
					})
					a.iconButton("pref-db-copy", iconCopy, a.t("common.copyPath"), false).OnClick(func() {
						c.Clipboard().SetText(rootPath)
						a.status = a.t("common.copied")
						a.bumpSettings()
					})
				}
				a.toolButton("pref-db-switch", iconFolder, a.t("shell.switchLib"), false).OnClick(func() {
					a.settingsOpen = false
					a.syncFieldsToSignals()
					a.chooseLibrary()
				})
			})
		})
	})

	// 2. 備份與還原
	a.settingsSection(a.t("pref.grpBackup"), "", true, func() {
		bakLabel := a.t("settings.backupNone")
		if a.dbStats.HasBackup {
			bakLabel = fmt.Sprintf("%s · %s", formatBytes(a.dbStats.BackupBytes), a.dbStats.BackupTime.Local().Format("2006-01-02 15:04"))
		}
		a.settingsKVRow("bak-status", iconClock, a.t("settings.backupStatus"), bakLabel)
		a.settingsSwitchRowTip("pref-bak-del", iconLock, a.t("pref.bakDel"), a.t("pref.bakDelTip"), &a.backupBeforeDelete, func() {
			a.syncConfigFromState()
		})
		a.settingsItemRow("bak-actions", iconDatabase, a.t("pref.grpBackup"), "", func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				a.arcButton("pref-db-bak-now", a.t("settings.backupNow"), true).OnClick(func() {
					a.backupDatabaseNow()
				})
				a.toolButton("pref-db-export-bak", iconExport, a.t("settings.exportBackup"), false).OnClick(func() {
					a.exportDatabaseBackup()
				})
			})
		})
	})

	// 3. 容量與維護
	a.settingsSection(a.t("pref.grpMaint"), "", true, func() {
		a.settingsKVRow("db-file", iconDatabase, a.t("pref.dbFile"), fmt.Sprintf("%s  (v%s)", formatBytes(st.DBBytes), model.SchemaVersion))
		a.settingsKVRow("db-files", iconFolder, a.t("pref.dbFiles"), fmt.Sprintf("%s  (%d)", formatBytes(st.FilesBytes), st.FilesCount))
		a.settingsKVRow("db-thumbs", iconLibrary, a.t("pref.dbThumbs"), fmt.Sprintf("%s  (%d)", formatBytes(st.ThumbsBytes), st.ThumbsCount))
		ffText := a.ffmpegStatusLabel()
		a.settingsItemRow("db-ff", iconSliders, a.t("pref.ffmpeg"), "", func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Text(ffText).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
				if !a.ffmpeg {
					dlLabel := a.t("settings.ffmpegDownload")
					if a.ffmpegInstalling {
						dlLabel = fmt.Sprintf(a.t("settings.ffmpegDownloading"), a.ffmpegInstallProgress)
					}
					a.arcButton("pref-db-install-ff", dlLabel, true).OnClick(func() {
						a.installFFmpegAsync()
					})
				}
			})
		})
		gui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Wrap(true)).Children(func() {
			relinkLbl := a.t("settings.relinkMissing")
			if a.missingCount > 0 {
				relinkLbl = fmt.Sprintf("%s (%d)", relinkLbl, a.missingCount)
			}
			a.toolButton("pref-db-relink", iconLink, relinkLbl, false).OnClick(func() {
				a.relinkMissing(true)
			})
			a.toolButton("pref-db-thumbs", iconRefresh, a.t("settings.rebuildThumbs"), false).OnClick(func() {
				a.rebuildAllThumbnails()
			})
			a.toolButton("pref-db-clean-thumbs", iconTrash, a.t("settings.cleanThumbs"), false).OnClick(func() {
				a.cleanOrphanThumbs()
			})
			a.toolButton("pref-db-recalc", iconRefresh, a.t("settings.recalc"), false).OnClick(func() {
				a.refreshDBStats()
			})
		})
	})
}

func (a *App) settingsImportTab() {
	modes := []string{
		a.t("library.mode.index"),
		a.t("library.mode.symlink"),
		a.t("library.mode.move"),
		a.t("library.mode.copy"),
	}
	modeDescs := []string{
		a.t("settings.modeDesc.index"),
		a.t("settings.modeDesc.symlink"),
		a.t("settings.modeDesc.move"),
		a.t("settings.modeDesc.copy"),
	}

	// 1. 檔案存放方式
	a.settingsSection(a.t("pref.grpImpMode"), a.t("pref.impModeTip"), false, func() {
		a.settingsItemRow("imp-mode", iconImport, a.t("pref.grpImpMode"), "", func() {
			a.arcPillTabs("pref-storage-mode", a.storageMode, modes, func(idx int) {
				a.setStorageMode(idx)
				a.bumpSettings()
			})
		})
		desc := modeDescs[0]
		if a.storageMode >= 0 && a.storageMode < len(modeDescs) {
			desc = modeDescs[a.storageMode]
		}
		gui.Text(desc).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.45), s.Padding(0, 10, 4, 35))
	})

	// 2. 匯入行為
	a.settingsSection(a.t("pref.grpImpRules"), "", true, func() {
		a.settingsSwitchRowTip("pref-imp-autoselect", iconCheck, a.t("pref.impSel"), a.t("settings.impAutoSelectDesc"), &a.autoSelectImported, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-imp-autotag", iconTag, a.t("pref.impTag"), a.t("settings.impAutoTagDesc"), &a.autoTagOnImport, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-imp-hidden", iconEye, a.t("pref.impHidden"), a.t("settings.impHiddenDesc"), &a.ignoreHiddenOnImport, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-imp-recursive", iconFolder, a.t("pref.impSub"), a.t("settings.impRecursiveDesc"), &a.importRecursive, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-imp-dup", iconCopy, a.t("pref.impDup"), a.t("settings.impDupDesc"), &a.notifyDuplicates, func() {
			a.syncConfigFromState()
		})
	})

	// 3. 監控資料夾 (Watch Folders)
	a.settingsSection(a.t("watch.section"), a.t("watch.tip"), true, func() {
		a.watchFoldersPanel("pref-wf")
	})
}

func (a *App) settingsExtensionTab() {
	c := gui.Current()
	tok := a.ensureServerToken()
	addr := fmt.Sprintf("http://127.0.0.1:%d", a.serverPortValue())
	if a.localSrv != nil && a.localSrv.Running() {
		addr = a.localSrv.LocalURL()
	}

	// 1. 擴充連線 + 獨立置頂存取金鑰
	a.settingsSection(a.t("ext.grpConn"), a.t("ext.connTip"), false, func() {
		dotCol := a.pal.inkFaint
		statusText := a.t("ext.statusOff")
		if a.localSrv != nil && a.localSrv.Running() {
			dotCol = s.Hex("#10B981")
			statusText = a.t("ext.statusOn")
		}
		a.settingsItemRow("ext-run", iconGlobe, a.t("ext.grpConn"), "", func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(dotCol))
				gui.Text(statusText).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				a.arcSwitch("pref-ext-srv-run", &a.serverRunning, func() {
					a.toggleBuiltInServer()
					a.bumpSettings()
				})
			})
		})

		a.settingsItemRow("ext-key", iconLock, a.t("pref.advToken"), a.t("ext.keyTip"), func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Text(tok).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.MaxWidth(210), s.SingleLine(true))
				a.arcButton("pref-ext-copy-key", a.t("ext.copyKey"), true).OnClick(func() {
					c.Clipboard().SetText(tok)
					a.notify(a.t("common.copied"))
				})
			})
		})

		a.settingsItemRow("ext-addr", iconLink, a.t("ext.addr"), a.t("ext.addrTip"), func() {
			gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				gui.Text(addr).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				a.iconButton("pref-ext-copy-addr", iconCopy, a.t("common.copyPath"), false).OnClick(func() {
					c.Clipboard().SetText(addr)
					a.notify(a.t("common.copied"))
				})
			})
		})

		a.settingsIconSwitchRow("pref-ext-auto", iconClock, a.t("pref.advAuto"), &a.serverAutoStart, func() {
			a.syncConfigFromState()
		})
	})

	// 1.5 離線收件資料夾（不開軟體也能存圖）
	a.settingsSection(a.t("ext.grpOffline"), a.t("ext.offlineTip"), true, func() {
		inbox := a.effectiveClipperInboxDir()
		a.settingsItemRow("ext-offline-dir", iconInbox, filepath.Base(inbox), "", func() {
			gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				a.toolButton("pref-ext-inbox-pick", iconFolder, a.t("ext.offlineChange"), false).OnClick(func() {
					a.pickClipperInboxDir()
				})
				a.iconButton("pref-ext-inbox-open", iconExternal, a.t("settings.openFolder"), false).OnClick(func() {
					_ = os.MkdirAll(inbox, 0o755)
					_ = openLocalFile(inbox)
				})
				a.iconButton("pref-ext-inbox-sync", iconRefresh, a.t("ext.offlineSync"), false).
					Disabled(a.watchScanning).
					OnClick(func() { a.scanWatchFoldersNow() })
			})
		})
		gui.Text(inbox).
			Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Padding(0, 10, 4, 35), s.SingleLine(true))
	})

	// 2. 安裝與步驟
	a.settingsSection(a.t("ext.grpInstall"), "", true, func() {
		a.settingsItemRow("ext-chrome", iconExternal, a.t("ext.chrome"), a.t("ext.chromeTip"), func() {
			a.toolButton("pref-ext-dl-chrome", iconExternal, a.t("ext.download"), false).OnClick(func() {
				c.OpenURL("https://github.com/Batkixni/Raglex/releases/latest")
			})
		})
		a.settingsItemRow("ext-firefox", iconExternal, a.t("ext.firefox"), a.t("ext.firefoxTip"), func() {
			a.toolButton("pref-ext-dl-ff", iconExternal, a.t("ext.download"), false).OnClick(func() {
				c.OpenURL("https://github.com/Batkixni/Raglex/releases/latest")
			})
		})
		gui.Text(a.t("ext.steps")).
			Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.5), s.Padding(6, 10, 2, 10))
	})
}

// settingsAccountTab provides Raglex Cloud Account Sign-In (using the default
// placeholder endpoint https://cloud.raglex.app) and a clean 1-click toggle to
// switch between Raglex Cloud and Self-Host sync servers.
func (a *App) settingsShortcutsTab() {
	hintKey := "shortcuts.hintWin"
	if useMacChrome {
		hintKey = "shortcuts.hintMac"
	}
	gui.Row().
		Style(s.Width(s.Fill), s.Padding(6, 10, 10, 10), s.Gap(10), s.Align(s.Center)).
		Children(func() {
			gui.Text(a.t(hintKey)).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.Grow(1))
			a.toolButton("sc-reset-all", iconRefresh, a.t("shortcuts.resetAll"), false).OnClick(func() {
				a.resetAllShortcuts()
				a.bumpSettings()
				a.bumpShortcuts()
			})
		})

	categories := []struct {
		id       string
		titleKey string
	}{
		{"nav", "shortcuts.cat.nav"},
		{"edit", "shortcuts.cat.edit"},
		{"view", "shortcuts.cat.view"},
	}

	for _, cat := range categories {
		ct := cat
		a.settingsSection(a.t(ct.titleKey), "", true, func() {
			for _, def := range shortcutDefs {
				if def.Category != ct.id {
					continue
				}
				d := def
				recording := a.recordingShortcutID == d.ID
				isCustom := a.shortcutIsCustom(d.ID)
				lbl := a.shortcutLabel(d.ID)
				if lbl == "" {
					lbl = a.t("shortcuts.unbound")
				}

				rbg := s.Transparent
				if recording {
					rbg = a.settingsRowHoverBg()
				}
				gui.Row().Key("sc-row-"+d.ID).
					Style(
						s.Width(s.Fill),
						s.Padding(7, 10),
						s.Gap(10),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(rbg),
						s.Hover(s.Background(a.settingsRowHoverBg())),
						gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
					).
					Children(func() {
						gui.Row().Style(s.Gap(6), s.Align(s.Center), s.Grow(1)).Children(func() {
							gui.Text(a.t(d.LabelKey)).Style(s.FontSize(12.5), s.TextColor(a.pal.ink), s.SingleLine(true))
							if isCustom {
								gui.Box().Style(s.Width(5), s.Height(5), s.Radius(radiusPill), s.Background(a.pal.controlOn))
							}
						})

						if isCustom && !recording {
							a.miniHeaderButton("sc-rst-"+d.ID, iconRefresh, a.t("shortcuts.resetOne"), false).OnClick(func() {
								a.resetShortcut(d.ID)
								a.bumpSettings()
								a.bumpShortcuts()
							})
						}

						if recording {
							gui.ButtonBase().Key("sc-rec-"+d.ID).
								Style(s.Padding(5, 11), s.Radius(8), s.Background(a.pal.controlOn), s.TextColor(a.pal.controlGlyph), s.BorderWidth(1), s.BorderColor(a.pal.controlOn)).
								Focusable().
								AutoFocus().
								Label(a.t("shortcuts.recording")).
								OnKey(func(ev gui.KeyEvent) bool {
									if ev.Repeat {
										return false
									}
									if ev.Key == gui.KeyEscape {
										a.recordingShortcutID = ""
										a.bumpSettings()
										return true
									}
									k := ev.Key
									if k == gui.KeyUnknown {
										k = ev.Physical
									}
									if k == gui.KeyUnknown {
										return true
									}
									if a.setShortcut(d.ID, ev.Mods, k) {
										a.recordingShortcutID = ""
										a.bumpSettings()
										a.bumpShortcuts()
									}
									return true
								}).
								OnClick(func() {
									a.recordingShortcutID = ""
									a.bumpSettings()
								}).
								Children(func() {
									gui.Text(a.t("shortcuts.recording")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true))
								})
						} else {
							kfg := a.pal.ink
							if lbl == a.t("shortcuts.unbound") {
								kfg = a.pal.inkMuted
							}
							gui.ButtonBase().Key("sc-key-"+d.ID).
								Style(
									s.Padding(5, 11),
									s.Radius(8),
									s.Background(a.pal.surfaceMuted),
									s.Hover(s.Background(a.pal.surfaceActive)),
									s.TextColor(kfg),
									s.BorderWidth(1),
									s.BorderColor(a.chromeHairline()),
									gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
								).
								Label(a.t(d.LabelKey) + " " + lbl).
								Tooltip(a.t("shortcuts.clickToBind")).
								OnClick(func() {
									a.recordingShortcutID = d.ID
									a.bumpSettings()
								}).
								Children(func() {
									gui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true))
								})
						}
					})
			}
		})
	}
}

func (a *App) settingsAccountTab() {
	providerIdx := 0
	if a.syncProvider == "selfhost" {
		providerIdx = 1
	}

	// 1. 同步服務模式切換（Raglex Cloud 預設 / Self-Host）
	a.settingsSection(a.t("account.provider"), a.t("account.providerTip"), false, func() {
		a.settingsItemRow("sync-provider", iconCloud, a.t("account.provider"), "", func() {
			a.arcPillTabs("pref-sync-provider", providerIdx, []string{
				a.t("account.cloud"),
				a.t("account.selfHost"),
			}, func(idx int) {
				if idx == 1 {
					a.syncProvider = "selfhost"
				} else {
					a.syncProvider = "cloud"
				}
				a.syncConfigFromState()
				a.bumpSettings()
			})
		})

		if a.syncProvider != "selfhost" {
			a.settingsKVRow("cloud-endpoint", iconLink, a.t("account.endpoint"), config.DefaultCloudEndpoint)
		}
	})

	// 2A. Raglex Cloud 帳號登入 / 狀態
	if a.syncProvider != "selfhost" {
		a.settingsSection(a.t("account.grpSignIn"), "", true, func() {
			if a.accountToken != "" && a.accountEmail != "" {
				initial := strings.ToUpper(a.accountEmail[:1])
				emailLbl := a.accountEmail
				if a.accountVerified {
					emailLbl += "  ·  " + a.t("account.verified")
				}
				a.settingsItemRow("acct-signed", nil, emailLbl, "", func() {
					gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						gui.Box().Style(s.Width(24), s.Height(24), s.Radius(radiusPill), s.Background(s.Hex("#FF5C33")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							gui.Text(initial).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FFFFFF")))
						})
						btnLbl := a.t("sync.now")
						if a.syncBusy {
							btnLbl = a.t("sync.syncing")
						}
						a.arcButton("acct-sync-now", btnLbl, true).
							Disabled(a.syncBusy).
							OnClick(func() { a.runCloudSyncNow() })
						a.toolButton("acct-signout", iconX, a.t("account.signOut"), false).OnClick(func() {
							a.signOutAccount()
						})
					})
				})

				// 20 GB Cloud Storage Quota Meter
				quota := a.accountQuotaBytes
				if quota == 0 {
					quota = 20 << 30
				}
				used := a.accountUsedBytes
				pct := float64(used) / float64(quota) * 100
				barPct := pct
				if barPct < 0 {
					barPct = 0
				}
				if barPct > 100 {
					barPct = 100
				}
				barCol := a.pal.controlOn
				if pct >= 90 {
					barCol = s.Hex("#FF5C33")
				} else if pct >= 75 {
					barCol = s.Hex("#F59E0B")
				}
				gui.Column().Key("acct-quota-meter").Style(s.Width(s.Fill), s.Padding(6, 10, 8, 10), s.Gap(6)).Children(func() {
					gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						gui.Icon(iconDatabase).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
						gui.Text(a.t("account.storage")).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.SingleLine(true))
						gui.Spacer()
						gui.Textf(a.t("account.storageUsed"), formatBytes(int64(used)), formatBytes(int64(quota)), pct).
							Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
					})
					gui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(radiusPill), s.Background(a.pal.surfaceMuted)).Children(func() {
						if barPct > 0 {
							wPct := float32(barPct)
							if wPct < 1.5 {
								wPct = 1.5
							}
							gui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(wPct)), s.Radius(radiusPill), s.Background(barCol))
						}
					})
				})

				if !a.accountVerified {
					a.settingsItemRow("acct-verify-row", iconCheck, a.t("account.verifyEmail"), "", func() {
						gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							verifySig := a.wireString(&a.authVerifyCodeBuf)
							gui.TextInput(verifySig).
								Placeholder(a.t("account.verifyCodePh")).
								OnSubmit(func() { a.submitVerifyEmail() }).Key("pref-auth-verify").
								Style(s.Width(156))

							a.arcButton("pref-verify-ok", a.t("account.verifyBtn"), true).
								Disabled(a.authBusy).
								Style(s.Padding(5, 10)).
								OnClick(func() { a.submitVerifyEmail() })
							a.toolButton("pref-verify-resend", iconRefresh, a.t("account.resendVerify"), false).
								Disabled(a.authBusy).
								OnClick(func() { a.resendVerifyEmail() })
						})
					})
				}
			} else if a.authResetMode {
				a.settingsItemRow("acct-reset-email", iconUser, a.t("account.email"), "", func() {
					gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						gui.TextInput(a.wireString(&a.authEmailBuf)).
							Placeholder("you@example.com").
							OnSubmit(func() { a.sendPasswordResetCode() }).Key("pref-reset-email").
							Style(s.Width(180))

						a.toolButton("pref-reset-send", nil, a.t("account.sendReset"), false).
							Disabled(a.authBusy).
							OnClick(func() { a.sendPasswordResetCode() })
					})
				})
				a.settingsItemRow("acct-reset-code", iconTag, a.t("account.resetCode"), "", func() {
					gui.TextInput(a.wireString(&a.authResetCodeBuf)).
						Placeholder(a.t("account.verifyCodePh")).Key("pref-reset-code").
						Style(s.Width(240))
				})
				a.settingsItemRow("acct-reset-pass", iconLock, a.t("account.newPassword"), "", func() {
					gui.TextInput(a.wireString(&a.authResetNewPassBuf)).
						Placeholder("••••••••").
						Password(true).
						OnSubmit(func() { a.submitPasswordReset() }).Key("pref-reset-pass").
						Style(s.Width(240))
				})
				gui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 4, 10), s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					a.toolButton("pref-reset-back", nil, a.t("account.backToLogin"), false).OnClick(func() {
						a.authResetMode = false
						a.authStatusMsg = ""
						a.bumpSettings()
					})
					a.arcButton("pref-reset-submit", a.t("account.resetSubmit"), true).
						Disabled(a.authBusy).
						OnClick(func() { a.submitPasswordReset() })
				})
			} else {
				a.settingsItemRow("acct-email", iconUser, a.t("account.email"), "", func() {
					gui.TextInput(a.wireString(&a.authEmailBuf)).
						Placeholder("you@example.com").
						OnSubmit(func() { a.submitCloudAuth(false) }).Key("pref-auth-email").
						Style(s.Width(240))
				})
				a.settingsItemRow("acct-pass", iconLock, a.t("account.password"), "", func() {
					gui.TextInput(a.wireString(&a.authPassBuf)).
						Placeholder("••••••••").
						Password(true).
						OnSubmit(func() { a.submitCloudAuth(false) }).Key("pref-auth-pass").
						Style(s.Width(240))
				})
				a.settingsItemRow("acct-invite", iconTag, a.t("account.inviteCode"), "", func() {
					gui.TextInput(a.wireString(&a.authInviteBuf)).
						Placeholder(a.t("account.invitePlaceholder")).
						OnSubmit(func() { a.submitCloudAuth(true) }).Key("pref-auth-invite").
						Style(s.Width(240))
				})
				gui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 4, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
					a.toolButton("pref-auth-forgot", nil, a.t("account.forgotPass"), false).OnClick(func() {
						a.authResetMode = true
						a.authStatusMsg = ""
						a.bumpSettings()
					})
					gui.Spacer()
					a.toolButton("pref-auth-reg", nil, a.t("account.register"), false).
						Disabled(a.authBusy).
						OnClick(func() { a.submitCloudAuth(true) })
					signLbl := a.t("account.signIn")
					if a.authBusy {
						signLbl = a.t("account.signingIn")
					}
					a.arcButton("pref-auth-login", signLbl, true).
						Disabled(a.authBusy).
						OnClick(func() { a.submitCloudAuth(false) })
				})
			}
			if a.authStatusMsg != "" {
				gui.Text(a.authStatusMsg).
					Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.45), s.Padding(4, 10, 2, 10))
			}
			if a.syncStatusMsg != "" {
				gui.Text(a.syncStatusMsg).
					Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.Padding(2, 10, 4, 10))
			}
		})
		return
	}

	// 2B. Self-Host 自架同步伺服器
	a.settingsSection(a.t("pref.grpSync"), a.t("pref.syncTip"), true, func() {
		syncURLSig := a.wireString(&a.syncServerURL)
		a.settingsItemRow("sh-url", iconGlobe, a.t("ext.addr"), "", func() {
			gui.TextInput(syncURLSig).
				Placeholder("https://sync.your-domain.com").Key("pref-sync-url").
				Style(s.Width(240)).
				OnChange(func() {
					a.syncServerURL = syncURLSig.Peek()
					a.syncConfigFromState()
				})
		})
		syncTokSig := a.wireString(&a.syncToken)
		a.settingsItemRow("sh-tok", iconLock, a.t("pref.advToken"), "", func() {
			gui.TextInput(syncTokSig).
				Placeholder(a.t("pref.advToken")).Key("pref-sync-tok").
				Style(s.Width(240)).
				OnChange(func() {
					a.syncToken = syncTokSig.Peek()
					a.syncConfigFromState()
				})
		})
		sigURLSig := a.wireString(&a.signalURL)
		a.settingsItemRow("sh-relay", iconLink, a.t("pref.advRelay"), a.t("pref.advRelayTip"), func() {
			gui.TextInput(sigURLSig).
				Placeholder("https://relay.your-domain.com").Key("pref-signal-url").
				Style(s.Width(240)).
				OnChange(func() {
					a.signalURL = strings.TrimSpace(sigURLSig.Peek())
					a.syncConfigFromState()
				})
		})
		gui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 4, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
			if a.syncStatusMsg != "" {
				gui.Text(a.syncStatusMsg).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.Grow(1), s.SingleLine(true))
			} else {
				gui.Spacer()
			}
			btnLbl := a.t("sync.now")
			if a.syncBusy {
				btnLbl = a.t("sync.syncing")
			}
			a.arcButton("pref-sync-now", btnLbl, true).
				Disabled(func() bool {
					return a.syncBusy || strings.TrimSpace(syncURLSig.Get()) == ""
				}).
				OnClick(func() { a.runCloudSyncNow() })
		})
	})
}

func (a *App) settingsSyncTab() {
	c := gui.Current()

	if !a.hasSyncConnection() {
		gui.Column().Key("sync-locked-state").Style(s.Width(s.Fill), s.Padding(24, 16), s.Gap(14), s.Align(s.Center)).Children(func() {
			gui.Box().Style(s.Width(42), s.Height(42), s.Radius(radiusPill), s.Background(a.pal.surfaceMuted), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				gui.Icon(iconLock).Style(s.Width(19), s.Height(19), s.TextColor(a.pal.inkSecondary))
			})
			gui.Text(a.t("sync.needAuth")).
				Style(s.FontSize(12.5), s.TextColor(a.pal.inkSecondary), s.LineHeight(1.5), s.MaxWidth(420))
			a.arcButton("sync-go-account", a.t("sync.goAccount"), true).OnClick(func() {
				a.setSettingsTab(settingsTabAccount)
			})
		})
		return
	}

	// 0. 智慧自動同步（預設開啟，編輯防抖＋背景定期靜默同步）
	a.settingsSwitchRowTip("sync-auto-bg", iconRefresh, a.t("sync.autoTitle"), a.t("sync.autoTip"), &a.autoSync, func() {
		a.syncConfigFromState()
		if a.autoSync {
			a.scheduleAutoSync(1 * time.Second)
		}
	})
	if !a.lastSyncAt.IsZero() {
		gui.Textf(a.t("sync.lastSynced"), a.lastSyncAt.Format("15:04:05")).
			Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Padding(0, 10, 4, 35))
	}
	if a.syncE2EEEnabled && strings.TrimSpace(a.syncE2EEPassphrase) == "" {
		a.ensureSyncE2EEKey()
	}
	a.settingsSwitchRowTip("sync-e2ee-on", iconLock, a.t("sync.e2eeTitle"), a.t("sync.e2eeTip"), &a.syncE2EEEnabled, func() {
		if a.syncE2EEEnabled {
			a.ensureSyncE2EEKey()
		}
		a.syncConfigFromState()
		a.bumpSettings()
	})
	if a.syncE2EEEnabled {
		e2eeSig := a.wireString(&a.syncE2EEPassphrase)
		revealSig := a.wireBool(&a.syncE2EEReveal)
		gui.Column().
			Style(s.Width(s.Fill), s.Padding(10, 12), s.Margin(2, 10, 8, 10), s.Gap(8), s.Radius(radiusControl), s.Background(a.pal.surfaceMuted), s.BorderWidth(1), s.BorderColor(a.chromeHairline())).
			Children(func() {
				gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(s.Hex("#10B981")))
					gui.Text(a.t("sync.e2eeActive")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#10B981")), s.SingleLine(true))
				})
				gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.TextInput(e2eeSig).
						Placeholder(a.t("sync.e2eePh")).
						Password(func() bool { return !revealSig.Get() }).
						Key("pref-sync-e2ee").
						Style(s.Grow(1)).
						OnChange(func() {
							a.syncE2EEPassphrase = e2eeSig.Peek()
							a.syncConfigFromState()
						})
					gui.Dynamic(func() {
						rev := revealSig.Get()
						revealTip := a.t("sync.e2eeReveal")
						if rev {
							revealTip = a.t("sync.e2eeHide")
						}
						a.iconButton("sync-e2ee-eye", iconEye, revealTip, rev).OnClick(func() {
							a.syncE2EEReveal = !a.syncE2EEReveal
							revealSig.Set(a.syncE2EEReveal)
						})
					})
					a.iconButton("sync-e2ee-copy", iconCopy, a.t("common.copy"), false).OnClick(func() {
						c.Clipboard().SetText(a.ensureSyncE2EEKey())
						a.notify(a.t("common.copied"))
					})
				})
				gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.toolButton("sync-e2ee-save", iconExport, a.t("sync.e2eeSaveFile"), false).OnClick(func() {
						a.exportSyncE2EEKeyFile()
					})
					a.toolButton("sync-e2ee-load", iconImport, a.t("sync.e2eeLoadFile"), false).OnClick(func() {
						a.importSyncE2EEKeyFile()
					})
					a.toolButton("sync-e2ee-regen", iconRefresh, a.t("sync.e2eeRegen"), false).OnClick(func() {
						a.regenerateSyncE2EEKeyPrompt()
					})
					a.toolButton("sync-reset-remote", iconTrash, a.t("sync.resetBtn"), false).
						Disabled(a.syncBusy).
						OnClick(func() { a.resetRemoteSyncPrompt() })
				})
				gui.Text(a.t("sync.e2eeBackupHint")).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.LineHeight(1.4))
			})
	}

	// 1. 選擇性資料夾同步（節省 20 GB 雲端配額）
	a.settingsSection(a.t("sync.foldersTitle"), a.t("sync.foldersSub"), true, func() {
		gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 6, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
			a.toolButton("sync-folders-all-on", iconCheck, a.t("sync.allOn"), false).OnClick(func() {
				a.syncExcludeFolders = map[string]bool{}
				a.syncIncludeUncat = true
				a.syncConfigFromState()
				a.scheduleAutoSync(3 * time.Second)
				a.bumpSettings()
			})
			a.toolButton("sync-folders-all-off", iconX, a.t("sync.allOff"), false).OnClick(func() {
				if a.syncExcludeFolders == nil {
					a.syncExcludeFolders = map[string]bool{}
				}
				for _, f := range a.folders {
					a.syncExcludeFolders[f.ID] = true
				}
				a.syncIncludeUncat = false
				a.syncConfigFromState()
				a.bumpSettings()
			})
			gui.Spacer()
			btnLbl := a.t("sync.now")
			if a.syncBusy {
				btnLbl = a.t("sync.syncing")
			}
			a.arcButton("sync-tab-run-now", btnLbl, true).
				Disabled(a.syncBusy).
				OnClick(func() { a.runCloudSyncNow() })
		})

		a.settingsIconSwitchRow("sync-inc-uncat", iconInbox, a.t("sync.includeUncat"), &a.syncIncludeUncat, func() {
			a.syncConfigFromState()
			if a.syncIncludeUncat {
				a.scheduleAutoSync(3 * time.Second)
			}
		})

		if len(a.folders) == 0 {
			gui.Text(a.t("sync.noFolders")).
				Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.LineHeight(1.45), s.Padding(6, 10))
		} else {
			a.ensureFolderTree()
			var renderFolderSyncRows func(list []model.Folder, depth int, parentExcluded bool)
			renderFolderSyncRows = func(list []model.Folder, depth int, parentExcluded bool) {
				for _, f := range list {
					folder := f
					fid := folder.ID
					excluded := parentExcluded || a.syncExcludeFolders[fid]
					included := !excluded
					leftPad := float32(10 + depth*18)
					gui.Row().Key("sync-folder-row-"+fid).
						Style(
							s.Width(s.Fill),
							s.Padding(6, 10, 6, leftPad),
							s.Gap(8),
							s.Radius(8),
							s.Align(s.Center),
							s.Background(s.Transparent),
							s.Hover(s.Background(a.settingsRowHoverBg())),
						).
						Children(func() {
							icCol := a.pal.inkSecondary
							if col, ok := parseHexColor(folder.Color); ok {
								icCol = col
							}
							gui.Icon(iconFolder).Style(s.Width(15), s.Height(15), s.TextColor(icCol))
							gui.Text(folder.Name).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.SingleLine(true), s.Grow(1))
							if cnt := a.folderCounts[fid]; cnt > 0 {
								gui.Textf("%d", cnt).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
							}
							a.arcSwitch("sync-folder-sw-"+fid, &included, func() {
								if a.syncExcludeFolders == nil {
									a.syncExcludeFolders = map[string]bool{}
								}
								if !included {
									// Turning OFF: exclude this folder and all its descendants.
									for descID := range a.folderDescendantSet(fid) {
										a.syncExcludeFolders[descID] = true
									}
								} else {
									// Turning ON: un-exclude this folder and its ancestors so it actually syncs.
									cur := fid
									for cur != "" {
										delete(a.syncExcludeFolders, cur)
										if parent, ok := a.folderByID[cur]; ok {
											cur = parent.ParentID
										} else {
											break
										}
									}
								}
								a.syncConfigFromState()
								if included {
									a.scheduleAutoSync(3 * time.Second)
								}
								a.bumpSettings()
							})
						})
					if ch := a.folderChildren[fid]; len(ch) > 0 {
						renderFolderSyncRows(ch, depth+1, excluded)
					}
				}
			}
			renderFolderSyncRows(a.folderChildren[""], 0, false)
		}
	})

	// 2. 好友協作空間（共同維護參考資料夾與專案；白板採個人擁有制，不可修改他人白板）
	a.settingsSection(a.t("collab.title"), a.t("collab.sub"), true, func() {
		gui.Text(a.t("collab.sub")).
			Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.45), s.Padding(2, 10, 6, 10))

		_, tok := a.effectiveSyncEndpoint()
		if tok == "" {
			gui.Text(a.t("collab.needCloud")).
				Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.Padding(6, 10))
			return
		}

		joinSig := a.wireString(&a.collabJoinCode)
		gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 8, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
			gui.TextInput(joinSig).
				Placeholder(a.t("collab.joinPh")).
				OnSubmit(func() {
					a.joinCollabByCode(joinSig.Peek())
				}).Key("collab-join-input").
				Style(s.Grow(1))

			a.arcButton("collab-join-btn", a.t("collab.joinBtn"), true).
				Disabled(func() bool {
					return a.collabBusy || strings.TrimSpace(joinSig.Get()) == ""
				}).
				OnClick(func() {
					a.joinCollabByCode(joinSig.Peek())
				})
			gui.PopoverMenuButton(a.t("collab.createBtn"), func(m *gui.Menu) {
				a.styleMenu(m)
				if len(a.projectList) == 0 && len(a.folders) == 0 {
					m.Item(a.t("sync.noFolders"))
					return
				}
				for _, p := range a.projectList {
					proj := p
					a.menuItem(m, iconLayers, fmt.Sprintf(a.t("collab.createProj"), proj.Name), "", false).OnClick(func() {
						a.createCollabFromTarget("project", proj.ID)
					})
				}
				if len(a.projectList) > 0 && len(a.folders) > 0 {
					m.Separator()
				}
				for _, f := range a.folders {
					folder := f
					a.menuItem(m, iconFolder, fmt.Sprintf(a.t("collab.createFolder"), folder.Name), "", false).OnClick(func() {
						a.createCollabFromTarget("folder", folder.ID)
					})
				}
			}).Key("collab-create-menu")

			a.iconButton("collab-refresh-btn", iconRefresh, a.t("settings.recalc"), false).
				Disabled(a.collabBusy).
				OnClick(func() {
					a.refreshCollabSpaces()
				})
		})

		if len(a.collabList) == 0 {
			gui.Text(a.t("collab.empty")).
				Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.LineHeight(1.45), s.Padding(6, 10))
			return
		}

		for i, item := range a.collabList {
			cs := item
			if i > 0 {
				gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(2, 10), s.Background(a.chromeHairline()))
			}
			isOwner := false
			for _, m := range cs.Members {
				if strings.EqualFold(m.Email, a.accountEmail) && m.Role == "owner" {
					isOwner = true
					break
				}
			}
			rowIcon := iconLayers
			if cs.Kind == "folder" {
				rowIcon = iconFolder
			}
			gui.Row().Key("collab-row-"+cs.ID).
				Style(
					s.Width(s.Fill),
					s.Padding(8, 10),
					s.Gap(10),
					s.Radius(8),
					s.Align(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(a.settingsRowHoverBg())),
				).
				Children(func() {
					gui.Icon(rowIcon).Style(s.Width(16), s.Height(16), s.TextColor(a.pal.inkSecondary))
					gui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							gui.Text(cs.Title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.SingleLine(true))
							a.pillBadge(cs.Code, a.pal.inkSecondary, a.pal.surfaceMuted)
						})
						gui.Textf(a.t("collab.meta"), len(cs.Members), cs.Revision, cs.AssetCount).
							Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
					})
					a.iconButton("collab-copy-"+cs.ID, iconCopy, a.t("collab.copyCode"), false).OnClick(func() {
						c.Clipboard().SetText(cs.Code)
						a.notify(a.t("share.codeCopied"))
					})
					a.toolButton("collab-sync-"+cs.ID, iconRefresh, a.t("collab.syncBtn"), false).
						Disabled(a.collabBusy).
						OnClick(func() {
							a.syncCollabSpaceByID(cs.ID, cs.Kind)
						})
					leaveLbl := a.t("collab.leave")
					if isOwner {
						leaveLbl = a.t("collab.delete")
					}
					a.toolButton("collab-leave-"+cs.ID, iconTrash, leaveLbl, false).
						Disabled(a.collabBusy).
						OnClick(func() {
							a.leaveOrDeleteCollabSpace(cs.ID)
						})
				})
		}
	})
}

func (a *App) settingsSharingTab() {
	c := gui.Current()

	// 1. 本機與區網分享（已把接收專案與雲端同步獨立拆出，這裡只留純淨的本機設定）
	a.settingsSection(a.t("pref.grpShareLocal"), "", false, func() {
		lanText := a.t("settings.lanOff")
		if node := a.shareNode(); node != nil && node.DiscoveryOK() {
			lanText = a.t("settings.lanOK")
		}
		a.settingsKVRow("lan-state", iconGlobe, a.t("pref.lanState"), lanText)
		a.settingsItemRow("dev-name", iconType, a.t("pref.devName"), a.t("pref.devNameTip"), func() {
			devSig := a.wireString(&a.deviceName)
			gui.TextInput(devSig).
				Placeholder("My Studio PC").Key("pref-device-name").
				Style(s.Width(210)).
				OnChange(func() {
					a.deviceName = devSig.Peek()
					a.syncConfigFromState()
				})
		})
		a.settingsSwitchRowTip("pref-share-files", iconFolder, a.t("pref.sendFiles"), a.t("pref.sendFilesTip"), &a.shareFiles, func() {
			a.syncConfigFromState()
		})
		a.settingsSwitchRowTip("pref-srv-run", iconGlobe, a.t("pref.webSrv"), a.t("pref.webSrvTip"), &a.serverRunning, func() {
			a.toggleBuiltInServer()
			a.bumpSettings()
		})
		if a.localSrv != nil && a.localSrv.Running() {
			localURL := a.localSrv.LocalURL()
			lanURL := a.localSrv.LANURL()
			gui.Row().Style(s.Width(s.Fill), s.Padding(2, 10, 4, 35), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				tok := a.ensureServerToken()
				a.toolButton("pref-srv-open", iconExternal, a.t("server.openWeb"), false).OnClick(func() {
					c.OpenURL(localURL + "/?token=" + tok)
				})
				a.toolButton("pref-srv-mobile", iconExternal, a.t("sync.openMobile"), false).OnClick(func() {
					c.OpenURL(localURL + "/mobile?token=" + tok)
				})
				if lanURL != "" && a.serverBindAll {
					a.toolButton("pref-srv-lan-copy", iconLink, a.t("server.copyLAN"), false).OnClick(func() {
						c.Clipboard().SetText(lanURL)
						a.notify(a.t("common.copied"))
					})
				}
			})
		}

		// Collapsible Advanced Network settings (menu-style chevron row).
		gui.ButtonBase().Key("pref-adv-conn-toggle").
			Style(
				s.Width(s.Fill),
				s.Padding(7, 10),
				s.Gap(10),
				s.Radius(8),
				s.Align(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(a.settingsRowHoverBg())),
			).
			OnClick(func() {
				a.settingsAdvShareOpen = !a.settingsAdvShareOpen
				a.bumpSettings()
			}).
			Children(func() {
				gui.Icon(iconSliders).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.inkSecondary))
				gui.Text(a.t("pref.advConn")).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
				chev := iconChevronRgt
				if a.settingsAdvShareOpen {
					chev = iconChevronDown
				}
				gui.Icon(chev).Style(s.Width(14), s.Height(14), s.TextColor(a.pal.inkMuted))
			})
		if a.settingsAdvShareOpen {
			a.settingsItemRow("adv-port", iconSliders, a.t("pref.advPort"), "", func() {
				portSig := a.wireString(&a.serverPortStr)
				gui.TextInput(portSig).
					Placeholder("47595").
					OnSubmit(func() {
						a.serverPortStr = portSig.Peek()
						a.syncConfigFromState()
					}).Key("pref-srv-port").
					Style(s.Width(96))
			})
			a.settingsIconSwitchRow("pref-srv-lan", iconGlobe, a.t("pref.advLAN"), &a.serverBindAll, func() {
				a.syncConfigFromState()
				if a.localSrv != nil && a.localSrv.Running() {
					a.stopBuiltInServer()
					a.startBuiltInServer()
				}
				a.bumpSettings()
			})
			a.settingsIconSwitchRow("pref-srv-auto", iconClock, a.t("pref.advAuto"), &a.serverAutoStart, func() {
				a.syncConfigFromState()
			})
			a.settingsItemRow("adv-token", iconLock, a.t("pref.advToken"), "", func() {
				gui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					gui.Text(a.ensureServerToken()).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.MaxWidth(180), s.SingleLine(true))
					a.toolButton("pref-srv-tok", iconCopy, a.t("server.copyToken"), false).OnClick(func() {
						c.Clipboard().SetText(a.ensureServerToken())
						a.notify(a.t("common.copied"))
					})
				})
			})
		}
	})
}

func (a *App) settingsPluginsTab() {
	c := gui.Current()
	if !a.pluginMarketLoaded && !a.pluginMarketLoading {
		a.pluginMarket = plugin.BuiltinStarterCatalog()
		a.refreshPluginMarketplace()
	}

	installedList := []plugin.Installed(nil)
	if a.plugins != nil {
		installedList = a.plugins.List()
	}

	// Top flat switcher bar.
	gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 6, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
		a.arcPillTabs("plug-subtabs", a.pluginSubTab, []string{
			fmt.Sprintf("%s (%d)", a.t("plugins.tabInstalled"), len(installedList)),
			fmt.Sprintf("%s (%d)", a.t("plugins.tabMarket"), len(a.pluginMarket)),
		}, func(idx int) {
			a.pluginSubTab = idx
			a.bumpSettings()
		})
		gui.Spacer()
		a.toolButton("plug-sdk-guide", iconExternal, a.t("plugins.marketGuide"), false).OnClick(func() {
			c.OpenURL("https://github.com/Batkixni/Raglex/blob/main/docs/PLUGIN_SDK.md")
		})
	})

	if a.pluginSubTab == 0 {
		a.settingsSection(a.t("plugins.section"), "", true, func() {
			if a.plugins != nil {
				a.settingsItemRow("plug-dir", iconFolder, a.plugins.Dir(), "", func() {
					gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						a.iconButton("plug-open-dir", iconExternal, a.t("plugins.openDir"), false).OnClick(func() {
							_ = openLocalFile(a.plugins.Dir())
						})
						a.iconButton("plug-reload", iconRefresh, a.t("plugins.reload"), false).OnClick(func() {
							_ = a.plugins.Reload()
							a.notify(fmt.Sprintf(a.t("plugins.reloaded"), len(a.plugins.List())))
							a.bumpSettings()
						})
					})
				})
			}
			if len(installedList) == 0 {
				gui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(10)).Children(func() {
					gui.Text(a.t("plugins.empty")).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.LineHeight(1.5))
					gui.Row().Children(func() {
						a.arcButton("plug-go-market", a.t("plugins.tabMarket"), true).OnClick(func() {
							a.pluginSubTab = 1
							a.bumpSettings()
						})
					})
				})
				return
			}
			for i, inst := range installedList {
				p := inst
				enabled := p.Enabled
				if i > 0 {
					gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(2, 10), s.Background(a.chromeHairline()))
				}
				gui.Row().Key("plug-row-"+p.Manifest.ID).
					Style(
						s.Width(s.Fill),
						s.Padding(8, 10),
						s.Gap(10),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(s.Transparent),
						s.Hover(s.Background(a.settingsRowHoverBg())),
					).
					Children(func() {
						a.pluginIconBadge("inst-"+p.Manifest.ID, p.Manifest.Icon, p.Manifest.Accent, p.Dir)
						gui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								gui.Text(p.Manifest.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
								if p.Manifest.Version != "" {
									gui.Text("v"+p.Manifest.Version).Style(s.FontSize(10.5), s.TextColor(a.pal.inkMuted))
								}
							})
							if p.Manifest.Description != "" {
								gui.Text(p.Manifest.Description).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.4))
							}
						})
						if enabled && (pluginHasHook(p.Manifest.Hooks, "importer") || pluginHasHook(p.Manifest.Hooks, "library_action")) {
							a.toolButton("plug-run-"+p.Manifest.ID, iconPlay, a.t("plugins.run"), false).
								Style(s.Padding(5, 10)).
								OnClick(func() {
									a.runLibraryPlugin(p.Manifest.ID)
								})
						}
						a.arcSwitch("plug-en-"+p.Manifest.ID, &enabled, func() {
							a.plugins.SetEnabled(p.Manifest.ID, enabled)
							a.bumpSettings()
						})
						a.iconButton("plug-del-"+p.Manifest.ID, iconTrash, a.t("plugins.uninstall"), false).OnClick(func() {
							a.uninstallPlugin(p.Manifest.ID, p.Manifest.Name)
						})
					})
			}
		})
		return
	}

	// Community & Official Plugin Marketplace (flat divider-separated list).
	a.settingsSection(a.t("plugins.tabMarket"), a.t("plugins.submitHint"), true, func() {
		searchSig := a.wireString(&a.pluginMarketSearch)
		gui.Row().Style(s.Width(s.Fill), s.Padding(4, 10, 8, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
			gui.SearchField(searchSig).
				Placeholder(a.t("plugins.marketSearch")).Key("plug-market-search").
				Style(s.Grow(1))
			a.toolButton("plug-market-sync", iconRefresh, a.t("plugins.marketRefresh"), false).
				Disabled(a.pluginMarketLoading).
				OnClick(func() { a.refreshPluginMarketplace() })
		})

		if a.pluginMarketErr != "" {
			gui.Text(a.t("plugins.marketOfflineHint")).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Padding(0, 10, 6, 10))
		}

		gui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(searchSig.Get()))
			shown := 0
			for _, item := range a.pluginMarket {
				entry := item
				if q != "" && !strings.Contains(strings.ToLower(entry.Name+" "+entry.Description+" "+entry.Author+" "+entry.ID+" "+entry.Category), q) {
					continue
				}
				if shown > 0 {
					gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(2, 10), s.Background(a.chromeHairline()))
				}
				shown++
				instVer, installed := a.plugins.IsInstalled(entry.ID)
				needsUpdate := installed && entry.Version != "" && instVer != entry.Version
				busy := a.pluginMarketBusyID == entry.ID

				gui.Row().Key("mkt-row-"+entry.ID).
					Style(
						s.Width(s.Fill),
						s.Padding(9, 10),
						s.Gap(10),
						s.Radius(8),
						s.Align(s.Center),
						s.Background(s.Transparent),
						s.Hover(s.Background(a.settingsRowHoverBg())),
					).
					Children(func() {
						a.pluginIconBadge("mkt-"+entry.ID, entry.Icon, entry.Accent, "")
						gui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							gui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
								gui.Text(entry.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
								if entry.Official {
									a.pillBadge(a.t("plugins.officialBadge"), s.Hex("#10B981"), s.RGBA(16, 185, 129, 0.14))
								}
								gui.Text("v"+entry.Version).Style(s.FontSize(10.5), s.TextColor(a.pal.inkMuted))
							})
							gui.Text(entry.Description).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted), s.LineHeight(1.4))
						})

						if busy {
							a.pillBadge(a.t("plugins.installing"), a.pal.inkSecondary, a.pal.surfaceRaised)
						} else if installed && !needsUpdate {
							gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								if pluginHasHook(entry.Hooks, "importer") || pluginHasHook(entry.Hooks, "library_action") {
									a.toolButton("mkt-run-"+entry.ID, iconPlay, a.t("plugins.run"), false).
										Style(s.Padding(5, 10)).
										OnClick(func() {
											a.runLibraryPlugin(entry.ID)
										})
								} else {
									a.pillBadge("✓ "+a.t("plugins.installedBadge"), s.Hex("#10B981"), s.RGBA(16, 185, 129, 0.14))
								}
								a.iconButton("mkt-del-"+entry.ID, iconTrash, a.t("plugins.uninstall"), false).OnClick(func() {
									a.uninstallPlugin(entry.ID, entry.Name)
								})
							})
						} else {
							btnLbl := a.t("plugins.install")
							if needsUpdate {
								btnLbl = a.t("plugins.update")
							}
							a.arcButton("mkt-inst-"+entry.ID, btnLbl, true).
								Disabled(a.pluginMarketBusyID != "").
								OnClick(func() { a.installMarketplacePlugin(entry) })
						}
					})
			}
			if shown == 0 {
				gui.Text(a.t("plugins.marketEmpty")).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.Padding(8, 10))
			}
		})
	})
}

func (a *App) pluginIconBadge(key, iconSpec, accentHex, pluginDir string) {
	accent := a.pal.inkSecondary
	bg := a.pal.surfaceMuted
	if col, ok := parseHexColor(accentHex); ok {
		accent = col
		bg = s.RGBA(col.R, col.G, col.B, 0.14)
	}

	// Support custom PNG/JPG icon files inside plugin directories.
	if pluginDir != "" && strings.Contains(iconSpec, ".") {
		iconPath := filepath.Join(pluginDir, filepath.Clean(iconSpec))
		if a.pluginIcons == nil {
			a.pluginIcons = map[string]*gui.Bitmap{}
		}
		bm, cached := a.pluginIcons[iconPath]
		if !cached {
			if raw, err := os.ReadFile(iconPath); err == nil {
				bm, _ = gui.DecodeBitmap(raw)
			}
			a.pluginIcons[iconPath] = bm
		}
		if bm != nil {
			gui.Box().Key("picon-"+key).
				Style(s.Width(34), s.Height(34), s.Radius(9), s.Overflow(s.Clip), s.Background(bg), s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Align(s.Center), s.Justify(s.Center)).
				Children(func() {
					gui.Image(bm).Fit(gui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			return
		}
	}

	ic := iconSparkle
	switch strings.ToLower(strings.TrimSpace(iconSpec)) {
	case "import", "migrate":
		ic = iconImport
	case "duplicate", "copy":
		ic = iconCopy
	case "markdown", "doc", "text":
		ic = iconFileText
	case "palette", "color":
		ic = iconPalette
	case "crop", "aspect", "tag":
		ic = iconMaximize
	case "layers":
		ic = iconLayers
	case "folder":
		ic = iconFolder
	}

	gui.Box().Key("picon-"+key).
		Style(s.Width(34), s.Height(34), s.Radius(9), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() {
			gui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(accent))
		})
}

func (a *App) settingsKVRow(key string, ic *gui.SVG, label, value string) {
	a.settingsItemRow(key, ic, label, "", func() {
		gui.Text(value).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
	})
}

func (a *App) themeColorRow(key, label string, val *string, preview s.Color, swatches []string) {
	valSig := a.wireString(val)
	gui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		gui.Text(label).Style(s.Width(112), s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
		gui.Box().Style(s.Width(22), s.Height(22), s.Radius(6), s.Background(preview), s.BorderWidth(1), s.BorderColor(a.pal.surfaceActive))
		gui.TextInput(valSig).
			Placeholder(colorHex(preview)).Key(key).
			Style(s.Width(96)).
			OnChange(func() {
				*val = valSig.Peek()
				a.themePreset = "custom"
				a.syncConfigFromState()
			})
		gui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			for i, sw := range swatches {
				hex := sw
				if col, ok := parseHexColor(hex); ok {
					gui.ButtonBase().Key(fmt.Sprintf("%s-sw-%d", key, i)).
						Style(s.Width(18), s.Height(18), s.Radius(radiusPill), s.Background(col), s.BorderWidth(1), s.BorderColor(a.pal.surfaceActive)).
						Tooltip(hex).
						OnClick(func() {
							*val = hex
							a.themePreset = "custom"
							a.syncConfigFromState()
							a.bumpTheme()
						})
				}
			}
		})
	})
}

func colorHex(c s.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}
