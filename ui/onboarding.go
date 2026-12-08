package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

const onboardingTotalSteps = 5

func (a *App) openOnboarding() {
	a.onboardingPrevStep = 0
	a.onboardingStep = 0
	a.onboardingTried = [onboardingTotalSteps]bool{}
	a.onboardingOpen = true
	a.bumpModal()
}

func (a *App) setOnboardingStep(step int) {
	if step < 0 {
		step = 0
	}
	if step >= onboardingTotalSteps {
		step = onboardingTotalSteps - 1
	}
	if step == a.onboardingStep {
		return
	}
	a.onboardingPrevStep = a.onboardingStep
	a.onboardingStep = step
	a.bumpModal()
}

func (a *App) finishOnboarding() {
	a.onboardingOpen = false
	a.onboardingDone = true
	a.syncConfigFromState()
	a.bumpModal()
}

// onboardingModal renders a sleek, non-blocking Interactive Guided Tour coach
// card floating cleanly at the bottom-center of the live workspace so users can
// see the real Raglex interface and hands-on try every feature step-by-step.
func (a *App) onboardingModal() {
	gui.Dynamic(func() {
		a.modalRev.Get()
		a.uiRev.Get()
		if !a.onboardingOpen {
			a.shouldAnimateKey("onboarding-card", false)
			return
		}
		if a.settingsOpen || a.gotoOpen || a.tagManagerOpen || a.webImportOpen || a.watchFoldersOpen {
			return
		}

		step := a.onboardingStep
		if step < 0 || step >= onboardingTotalSteps {
			step = 0
		}

		gui.Row().Key("onboarding-tour-wrap").
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(24), s.Justify(s.Center)).
			PassThrough(true).
			Children(func() {
				cardAttrs := []s.Attr{
					s.Width(560), s.Radius(16), s.Overflow(s.Clip),
					s.Background(a.popoverSurface()),
					s.BorderWidth(1), s.BorderColor(a.chromeHairline()),
					s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 52, Color: a.pal.shadowFloating}),
				}
				if a.shouldAnimateKey("onboarding-card", true) {
					cardAttrs = append(cardAttrs, s.Enter(s.Y(20), s.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
				}
				card := gui.Column().Key("onboarding-modal").Style(cardAttrs...)

				card.Children(func() {
					headerBg := a.pal.surface
					if a.glassActive {
						if a.dark {
							headerBg = s.Hex("#131317")
						} else {
							headerBg = s.Hex("#F4F4F6")
						}
					}
					gui.Row().
						Style(s.Width(s.Fill), s.Padding(10, 14, 10, 16), s.Gap(8), s.Align(s.Center), s.Background(headerBg), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0)).
						Children(func() {
							if bm := a.brandLogo(); bm != nil {
								gui.Image(bm).Fit(gui.Contain).Style(s.Width(18), s.Height(18))
							}
							gui.Text("Raglex").Style(s.FontSize(12.5), s.FontWeight(s.Bold))
							a.pillBadge(a.t("tour.badge"), a.pal.inkSecondary, a.pal.surfaceMuted)
							if a.onboardingTried[step] {
								a.pillBadge("✓ "+a.t("tour.tried"), s.Hex("#10B981"), s.RGBA(16, 185, 129, 0.14))
							}
							gui.Spacer()

							sel := 0
							switch a.lang {
							case i18nEn:
								sel = 1
							case i18nJa:
								sel = 2
							}
							a.arcPillTabs("ob-lang", sel, []string{"中文", "EN", "日本語"}, func(idx int) {
								switch idx {
								case 0:
									a.setLang(i18nZh)
								case 1:
									a.setLang(i18nEn)
								case 2:
									a.setLang(i18nJa)
								}
							})

							a.iconButton("ob-close", iconX, a.t("tour.skip"), false).
								Style(s.Width(26), s.Height(26)).
								OnClick(func() {
									a.finishOnboarding()
									a.bumpModal()
								})
						})

					dirX := float32(14)
					if a.onboardingStep < a.onboardingPrevStep {
						dirX = -14
					}
					body := gui.Column().Key(fmt.Sprintf("ob-step-%d", step)).
						Style(s.Width(s.Fill), s.Padding(16, 20, 14, 20), s.Gap(12))
					if a.shouldAnimateKey("onboarding-step", step) {
						applyPanelSwitch(body, step, dirX, 0)
					}
					body.Children(func() {
						titleKey := fmt.Sprintf("tour.s%d.title", step+1)
						descKey := fmt.Sprintf("tour.s%d.desc", step+1)
						gui.Text(a.t(titleKey)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.LetterSpacing(-0.2))
						gui.Text(a.t(descKey)).
							Style(s.FontSize(12.5), s.TextColor(a.pal.inkSecondary), s.LineHeight(1.55))

						gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
							switch step {
							case 0:
								a.arcButton("ob-try-import", a.t("tour.s1.act1"), true).OnClick(func() {
									a.onboardingTried[0] = true
									a.startImport(false)
									a.bumpModal()
								})
								a.toolButton("ob-try-web", iconLink, a.t("tour.s1.act2"), false).OnClick(func() {
									a.onboardingTried[0] = true
									a.webImportOpen = true
									a.webImportURL = ""
									a.bumpModal()
								})
							case 1:
								a.arcButton("ob-try-select", a.t("tour.s2.act1"), true).OnClick(func() {
									a.onboardingTried[1] = true
									a.closePreview()
									a.screen = screenLibrary
									if len(a.assets) > 0 {
										a.selectCard(0, 0)
									}
									a.bumpUI()
								})
								if len(a.assets) > 0 {
									a.toolButton("ob-try-preview", iconImage, a.t("tour.s2.act2"), false).OnClick(func() {
										a.onboardingTried[1] = true
										a.openPreview(a.assets[0])
										a.bumpUI()
									})
								}
							case 2:
								a.arcButton("ob-try-goto", a.t("tour.s3.act1"), true).OnClick(func() {
									a.onboardingTried[2] = true
									a.openGotoModal()
									a.bumpModal()
								})
								a.toolButton("ob-try-tags", iconTag, a.t("tour.s3.act2"), false).OnClick(func() {
									a.onboardingTried[2] = true
									a.tagManagerOpen = true
									a.bumpModal()
								})
							case 3:
								a.arcButton("ob-try-board", a.t("tour.s4.act1"), true).OnClick(func() {
									a.onboardingTried[3] = true
									a.closePreview()
									if len(a.standaloneBoards) > 0 {
										a.openBoard(a.standaloneBoards[0])
										a.bumpUI()
										return
									}
									if a.projects != nil {
										if b, err := a.projects.CreateStandaloneBoard("靈感白板"); err == nil {
											a.reload()
											a.openBoard(b)
											a.bumpUI()
										}
									}
								})
							case 4:
								a.toolButton("ob-theme-dark", iconMoon, a.t("tour.s5.themeDark"), a.dark && !a.glassMode).OnClick(func() {
									a.onboardingTried[4] = true
									a.glassMode = false
									a.themePreset = ""
									a.setThemeMode("dark")
									a.syncWindowVibrancy()
									a.syncConfigFromState()
								})
								a.toolButton("ob-theme-light", iconSun, a.t("tour.s5.themeLight"), !a.dark && !a.glassMode).OnClick(func() {
									a.onboardingTried[4] = true
									a.glassMode = false
									a.themePreset = ""
									a.setThemeMode("light")
									a.syncWindowVibrancy()
									a.syncConfigFromState()
								})
								a.toolButton("ob-theme-glass", iconSparkle, a.t("tour.s5.themeGlass"), a.glassMode).OnClick(func() {
									a.onboardingTried[4] = true
									a.applyThemePreset("glass")
								})
								a.toolButton("ob-open-mcp", iconSliders, a.t("tour.s5.openMCP"), false).OnClick(func() {
									a.onboardingTried[4] = true
									a.finishOnboarding()
									a.openSettings(settingsTabAI)
									a.bumpUI()
								})
							}
						})
					})

					gui.Row().
						Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Align(s.Center), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0)).
						Children(func() {
							gui.Text(fmt.Sprintf(a.t("tour.stepOf"), step+1, onboardingTotalSteps)).
								Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted), s.SingleLine(true))

							gui.Row().Style(s.Gap(5), s.Padding(0, 6), s.Align(s.Center)).Children(func() {
								for i := 0; i < onboardingTotalSteps; i++ {
									idx := i
									active := step == idx
									w := float32(7)
									bg := a.pal.surfaceActive
									if active {
										w = 20
										bg = a.pal.controlOn
									} else if a.onboardingTried[idx] {
										bg = s.Hex("#10B981")
									}
									gui.ButtonBase().Key(fmt.Sprintf("ob-dot-%d", idx)).
										Style(
											s.Width(w), s.Height(7), s.Radius(radiusPill), s.Background(bg),
											gui.Animate(&gui.Transition{Animation: springSnappy, Width: true, Colors: true}),
										).
										Label(fmt.Sprintf("%d", idx+1)).
										OnClick(func() {
											a.setOnboardingStep(idx)
											a.bumpModal()
										})
								}
							})

							gui.Spacer()

							if step > 0 {
								a.arcButton("ob-prev", a.t("tour.prev"), false).OnClick(func() {
									a.setOnboardingStep(step - 1)
									a.bumpModal()
								})
							} else {
								a.toolButton("ob-skip", nil, a.t("tour.skip"), false).OnClick(func() {
									a.finishOnboarding()
									a.bumpModal()
								})
							}

							if step < onboardingTotalSteps-1 {
								a.arcButton("ob-next", a.t("tour.next"), true).OnClick(func() {
									a.setOnboardingStep(step + 1)
									a.bumpModal()
								})
							} else {
								a.arcButton("ob-start", a.t("tour.done"), true).OnClick(func() {
									a.finishOnboarding()
									a.bumpModal()
								})
							}
						})
				})
			})
	})
}
