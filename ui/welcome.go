package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// View builds the window once in MyGo 1.0's retained signal-based engine.
func (a *App) View() {
	a.ensureSignals()
	c := gui.Current()
	a.viewFrameSeq++
	if th := c.Theme(); th != nil {
		a.sysDark = th.Dark
	}
	a.captureTheme()

	// Follow OS vibrancy changes reactively (skip initial mount run).
	firstVib := true
	vib := c.Vibrancy()
	gui.Watch(vib.Get, func(_, _ bool) {
		if firstVib {
			firstVib = false
			return
		}
		a.bumpTheme()
	})

	// Apply theme updates in an untracked Watch before the root Dynamic rebuilds.
	firstTheme := true
	gui.Watch(a.themeRev.Get, func(_, _ int) {
		if firstTheme {
			firstTheme = false
			return
		}
		a.captureTheme()
	})

	// Register window-wide shortcuts reactively so custom shortcut edits apply live.
	gui.Dynamic(func() {
		a.shortcutRev.Get()
		a.registerWindowShortcuts()
	})

	renderBody := func() {
		gui.DynamicOn(func() bool {
			a.uiRev.Get()
			return a.lib == nil || a.screen == screenWelcome
		}, func(isWelcome bool) {
			if isWelcome {
				gui.Dynamic(func() {
					a.uiRev.Get()
					a.welcome()
				})
			} else {
				a.shell()
			}
		})
		a.gotoModal()
		a.quickLookModal()
		a.settingsModal()
		a.onboardingModal()
		a.tagManagerModal()
		a.renameModal()
		a.exportModal()
		a.newProjectModal()
		a.editProjectModal()
		a.editTagModal()
		a.editFolderModal()
		a.folderIconModal()
		a.moveFolderModal()
		a.deleteFolderModal()
		a.batchDeleteFoldersModal()
		a.deleteAssetModal()
		a.webImportModal()
		a.watchFoldersModal()
		a.shareModal()
		a.receivePairModal()
		a.updatePromptModal()
		a.confirm()
		a.importProgressPopup()
		a.toastOverlay()
	}

	gui.Dynamic(func() {
		a.themeRev.Get()
		if a.glassActive && a.resolvedTheme != nil {
			solid := *a.resolvedTheme
			solid.Background = a.popoverSurface()
			solid.Border = a.chromeHairline()
			gui.Themed(&solid).Key("glass-theme-scope").
				Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent)).
				Children(renderBody)
		} else {
			gui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(renderBody)
		}
	})
}

// importProgressPopup shows a sleek floating progress card at the bottom-center
// while importing files or folders so users always see live progress and filename.
func (a *App) importProgressPopup() {
	gui.Dynamic(func() {
		a.toastRev.Get()
		if !a.importing {
			return
		}
		title := a.t("import.progressTitle")
		if a.importStage == "scanning" {
			title = a.t("import.scanning")
		} else if a.importStage == "canceling" {
			title = a.t("import.canceling")
		}

		var targetPct float32 = 12
		countText := ""
		if a.importTotal > 0 {
			pct := float32(a.importDone) * 100 / float32(a.importTotal)
			if pct < 2 {
				pct = 2
			} else if pct > 100 {
				pct = 100
			}
			targetPct = pct
			countText = fmt.Sprintf("%d / %d (%d%%)", a.importDone, a.importTotal, int(pct))
		}

		gui.Row().Key("import-progress-wrap").
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(24), s.Justify(s.Center)).
			PassThrough(true).
			Children(func() {
				card := gui.Column().Key("import-progress-card").
					Style(
						s.Width(420), s.Padding(14, 16), s.Gap(10),
						s.Radius(radiusPanel),
						s.Background(a.popoverSurface()),
						s.BorderWidth(1), s.BorderColor(a.chromeHairline()),
						s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 38, Color: a.pal.shadowFloating}),
						s.Enter(s.Y(16), s.Opacity(0)),
						s.Exit(s.Y(10), s.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
					)
				card.Children(func() {
					gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						gui.Spinner()
						gui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
						if countText != "" {
							gui.Text(countText).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
						}
						if a.importCancel != nil && a.importStage != "canceling" {
							a.toolButton("import-cancel-btn", iconX, a.t("common.cancel"), false).
								Style(s.Padding(3, 8)).
								OnClick(func() { a.cancelImport(); a.bumpToast() })
						}
					})

					gui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(radiusPill), s.Overflow(s.Clip), s.Background(a.pal.surfaceMuted)).Children(func() {
						gui.Box().Style(
							s.Width(s.Percent(targetPct)),
							s.Height(s.Fill),
							s.Radius(radiusPill),
							s.Background(a.pal.controlOn),
							gui.Animate(&gui.Transition{Animation: animFast, Width: true}),
						)
					})

					gui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						cur := a.importCurrent
						if cur == "" {
							cur = "…"
						}
						gui.Text(cur).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Grow(1), s.SingleLine(true))
						if a.importAdded > 0 || a.importExisting > 0 {
							gui.Text(fmt.Sprintf(a.t("import.liveStats"), a.importAdded, a.importExisting)).
								Style(s.FontSize(11), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
						}
					})
				})
			})
	})
}

// toastOverlay renders a sleek auto-dismissing floating toast pill at the
// bottom-center of the window so import/backup/batch notices never shift layout.
func (a *App) toastOverlay() {
	gui.Dynamic(func() {
		a.toastRev.Get()
		if a.importing || !a.toastVisible || a.toastMsg == "" {
			return
		}
		gui.Row().Key("floating-toast-wrap").
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(24), s.Justify(s.Center)).
			PassThrough(true).
			Children(func() {
				gui.Row().Key("floating-toast").
					Style(
						s.Padding(10, 14, 10, 16), s.Gap(10),
						s.Radius(radiusPill),
						s.Background(a.popoverSurface()),
						s.BorderWidth(1), s.BorderColor(a.chromeHairline()),
						s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: a.pal.shadowFloating}),
						s.Align(s.Center),
						s.Enter(s.Y(16), s.Opacity(0)),
						s.Exit(s.Y(10), s.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}),
					).
					Children(func() {
						gui.Box().Style(s.Width(8), s.Height(8), s.Radius(radiusPill), s.Background(a.pal.controlOn))
						gui.Text(a.toastMsg).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.MaxWidth(440), s.SingleLine(true))
						a.iconButton("toast-dismiss", iconX, a.t("common.close"), false).OnClick(func() {
							a.toastVisible = false
							a.status = ""
							a.bumpToast()
						})
					})
			})
	})
}

func (a *App) captureTheme() {
	c := gui.Current()
	dark := a.sysDark
	switch a.themeMode {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	glassActive := a.glassMode && c != nil && c.Vibrancy().Peek()
	a.glassActive = glassActive
	theme, pal, resolvedDark := makeThemeWithOverrides(dark, themeOverrides{
		preset:     a.themePreset,
		canvas:     a.customCanvas,
		surface:    a.customSurface,
		accent:     a.customAccent,
		text:       a.customText,
		glass:      glassActive,
		glassAlpha: float32(a.glassOpacity),
	})
	a.resolvedTheme = theme
	if c != nil {
		c.SetTheme(theme)
	}
	a.dark = resolvedDark
	a.pal = pal
	a.paper = pal.paper
	a.ink = pal.paperInk
	a.accent = pal.controlOn
	a.muted = pal.inkMuted
	a.line = pal.surfaceMuted
}

func (a *App) welcome() {
	gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(a.pal.canvas)).Children(func() {
		gui.Row().Key("welcome-titlebar").
			Style(s.Height(42), s.Padding(0, 12, 0, 16), s.Align(s.Center)).
			Children(func() {
				if useMacChrome {
					a.macTrafficLightSpacer()
					gui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
				} else {
					gui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Gap(8)).DragWindow().Children(func() {
						if bm := a.brandLogo(); bm != nil {
							gui.Image(bm).Fit(gui.Contain).Style(s.Width(15), s.Height(15))
						}
						gui.Text("Raglex").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted))
					})
					a.windowControls()
				}
			})

		gui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 32, 32, 32)).Children(func() {
			card := gui.Column().Key("welcome-card").
				Style(
					s.Width(468), s.Padding(40, 40), s.Gap(22),
					s.Radius(radiusSurface),
					s.Background(a.pal.surface),
					s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 36, Color: a.pal.shadowRaised}),
					s.Align(s.Center),
				)
			applyBlurReveal(card, "welcome", 0)
			card.Children(func() {
				if bm := a.appIcon(); bm != nil {
					gui.Image(bm).Fit(gui.Contain).Style(s.Width(68), s.Height(68))
				}
				gui.Column().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.Text("Raglex").Style(s.FontSize(28), s.FontWeight(s.Bold), s.LetterSpacing(-0.5))
					gui.Text(a.t("shell.localFirst")).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
				})
				gui.Text(a.t("welcome.lead")).
					Style(s.Width(380), s.TextAlign(s.Center), s.TextColor(a.pal.inkSecondary), s.LineHeight(1.6))

				gui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
					a.arcButton("welcome-default-dir", a.t("welcome.defaultDir"), true).
						Style(s.Width(s.Fill), s.Padding(11, 18)).
						OnClick(func() { a.useDefaultLibrary(); a.bumpUI() })
					a.arcButton("welcome-choose", a.t("welcome.choose"), false).
						Style(s.Width(s.Fill), s.Padding(11, 18)).
						OnClick(func() { a.chooseLibrary() })
					if a.canRestore {
						a.arcButton("welcome-restore", a.t("welcome.restore"), false).
							Style(s.Width(s.Fill)).
							OnClick(func() { a.restoreLibrary(); a.bumpUI() })
					}
				})

				if a.status != "" {
					gui.Box().Style(s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusControl), s.Background(a.pal.surfaceMuted)).Children(func() {
						gui.Text(a.status).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.TextAlign(s.Center))
					})
				}

				gui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(6, 0, 0, 0)).Children(func() {
					a.langButtons()
					gui.Spacer()
					a.themeQuickToggle()
				})
			})
		})
	})
}

func (a *App) langButtons() {
	sel := 0
	switch a.lang {
	case i18nEn:
		sel = 1
	case i18nJa:
		sel = 2
	}
	a.arcPillTabs("welcome-lang", sel, []string{"中文", "EN", "日本語"}, func(idx int) {
		switch idx {
		case 0:
			a.setLang(i18nZh)
		case 1:
			a.setLang(i18nEn)
		case 2:
			a.setLang(i18nJa)
		}
	})
}

func (a *App) themeQuickToggle() {
	sel := 0
	switch a.themeMode {
	case "light":
		sel = 1
	case "dark":
		sel = 2
	}
	modes := []string{"auto", "light", "dark"}
	a.arcPillTabs("welcome-theme", sel, []string{
		a.t("shell.themeAuto"),
		a.t("shell.themeLight"),
		a.t("shell.themeDark"),
	}, func(idx int) {
		a.setThemeMode(modes[idx])
	})
}
