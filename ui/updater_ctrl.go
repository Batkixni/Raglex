package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/updater"
)

func (a *App) updaterClient() *updater.Client {
	return updater.NewClient(a.updateBetaChannel)
}

// startQuietUpdateCheck checks GitHub Releases shortly after startup when
// automatic updates are enabled, opening a clean confirmation popup if newer.
func (a *App) startQuietUpdateCheck() {
	if a.win == nil || !a.autoCheckUpdates {
		return
	}
	client := a.updaterClient()
	win := a.win
	go func() {
		time.Sleep(3 * time.Second)
		if a.isClosed() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		rel, newer, err := client.Check(ctx)
		if err != nil || !newer || rel == nil || rel.DownloadURL == "" {
			return
		}
		win.Update(func() {
			if a.isClosed() {
				return
			}
			a.updateRelease = rel
			a.updateAvailable = true
			a.updateMsg = fmt.Sprintf(a.t("update.available"), rel.TagName)
			a.updatePromptOpen = true
			a.bumpModal()
			a.bumpSettings()
		})
	}()
}

// checkForUpdatesNow manually queries GitHub Releases and opens the update popup
// immediately when a newer release is found.
func (a *App) checkForUpdatesNow() {
	if a.updateChecking || a.updateApplying {
		return
	}
	a.updateChecking = true
	a.updateErr = ""
	a.updateMsg = a.t("update.checking")
	a.bumpSettings()
	client := a.updaterClient()
	win := a.win

	finish := func(rel *updater.Release, newer bool, err error) {
		a.updateChecking = false
		if err != nil {
			a.updateErr = err.Error()
			a.updateMsg = fmt.Sprintf(a.t("update.failed"), err.Error())
			a.bumpSettings()
			return
		}
		a.updateRelease = rel
		a.updateAvailable = newer
		if newer && rel != nil {
			a.updateMsg = fmt.Sprintf(a.t("update.available"), rel.TagName)
			if rel.DownloadURL != "" {
				a.updatePromptOpen = true
			}
		} else {
			tag := updater.Version
			if rel != nil && rel.TagName != "" {
				tag = rel.TagName
			}
			a.updateMsg = fmt.Sprintf(a.t("update.upToDate"), tag)
		}
		a.bumpModal()
		a.bumpSettings()
	}

	if win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		rel, newer, err := client.Check(ctx)
		finish(rel, newer, err)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rel, newer, err := client.Check(ctx)
		win.Update(func() {
			if a.isClosed() {
				return
			}
			finish(rel, newer, err)
		})
	}()
}

// applyUpdateNow downloads, verifies, and atomically installs a.updateRelease.
// When autoRestart is requested (from the update popup), Raglex relaunches
// automatically as soon as installation finishes.
func (a *App) applyUpdateNow() {
	if a.updateApplying || a.updateRelease == nil {
		return
	}
	rel := a.updateRelease
	if rel.DownloadURL == "" {
		a.updateMsg = a.t("update.noAsset")
		return
	}
	a.updateApplying = true
	a.updateErr = ""
	a.updatePct = 0
	a.updateMsg = fmt.Sprintf(a.t("update.downloading"), 0)

	client := a.updaterClient()
	win := a.win
	if win == nil {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := client.DownloadAndApply(ctx, rel, func(p updater.Progress) {
			win.Update(func() {
				if a.isClosed() {
					return
				}
				a.updatePct = p.Percent
				switch p.Stage {
				case "downloading":
					a.updateMsg = fmt.Sprintf(a.t("update.downloading"), int(p.Percent))
				case "verifying":
					a.updateMsg = a.t("update.verifying")
				case "extracting":
					a.updateMsg = a.t("update.extracting")
				case "installing":
					a.updateMsg = a.t("update.installing")
				case "done":
					a.updateMsg = a.t("update.ready")
				}
				a.bumpModal()
				a.bumpSettings()
			})
		})
		win.Update(func() {
			a.updateApplying = false
			if a.isClosed() {
				return
			}
			if err != nil {
				a.updateAutoRestart = false
				a.updateErr = err.Error()
				a.updateMsg = fmt.Sprintf(a.t("update.failed"), err.Error())
				a.notify(a.updateMsg)
				a.bumpModal()
				a.bumpSettings()
				return
			}
			a.updateInstalled = true
			a.updatePct = 100
			a.updateMsg = a.t("update.ready")
			if a.updateAutoRestart {
				a.updateAutoRestart = false
				a.restartToApplyUpdate()
				return
			}
			a.notify(a.t("update.ready"))
			a.bumpModal()
			a.bumpSettings()
		})
	}()
}

// updatePromptModal shows a clean popup asking whether to update now.
// Clicking "Update & Restart" runs the download/verify/install progress bar
// right inside the popup and relaunches automatically once done.
func (a *App) updatePromptModal() {
	c := gui.Current()
	a.styledDialog("update-prompt-modal", &a.updatePromptOpen, 440, 0, func(_ gui.Element) {
		gui.Dynamic(func() {
			a.modalRev.Get()
			rel := a.updateRelease
			if rel == nil {
				return
			}
			gui.Column().Style(s.Padding(22, 24), s.Gap(14)).Children(func() {
				gui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					if bm := a.brandLogo(); bm != nil {
						gui.Image(bm).Fit(gui.Contain).Style(s.Width(24), s.Height(24))
					}
					gui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						gui.Text(fmt.Sprintf(a.t("update.popupTitle"), rel.TagName)).Style(s.FontSize(16), s.FontWeight(s.Bold))
						gui.Text(fmt.Sprintf("v%s  →  %s", updater.Version, rel.TagName)).Style(s.FontSize(11.5), s.TextColor(a.pal.inkMuted))
					})
					if !a.updateApplying {
						a.iconButton("upd-pop-x", iconX, a.t("common.close"), false).OnClick(func() {
							a.updatePromptOpen = false
							a.bumpModal()
						})
					}
				})

				if snippet := summarizeReleaseNotes(rel.Body, 5); snippet != "" {
					gui.Box().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusControl), s.Background(a.pal.surfaceMuted)).Children(func() {
						gui.Text(snippet).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.LineHeight(1.5))
					})
				}

				if a.updateApplying || a.updateErr != "" || a.updateInstalled {
					msgCol := a.pal.ink
					if a.updateErr != "" {
						msgCol = a.pal.danger
					}
					gui.Text(a.updateMsg).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(msgCol), s.LineHeight(1.4))
				}

				if a.updateApplying {
					pct := float32(a.updatePct)
					if pct < 4 {
						pct = 4
					} else if pct > 100 {
						pct = 100
					}
					gui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(radiusPill), s.Overflow(s.Clip), s.Background(a.pal.surfaceMuted)).Children(func() {
						gui.Box().Style(s.Width(s.Percent(pct)), s.Height(s.Fill), s.Radius(radiusPill), s.Background(a.pal.controlOn))
					})
				}

				gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					if rel.HTMLURL != "" {
						relURL := rel.HTMLURL
						a.toolButton("upd-pop-notes", iconExternal, a.t("update.openRelease"), false).OnClick(func() {
							c.OpenURL(relURL)
						})
					}
					gui.Spacer()
					if !a.updateApplying {
						a.arcButton("upd-pop-later", a.t("update.later"), false).OnClick(func() {
							a.updatePromptOpen = false
							a.bumpModal()
						})
						if a.updateInstalled {
							a.arcButton("upd-pop-restart", a.t("update.restartBtn"), true).OnClick(func() {
								a.restartToApplyUpdate()
							})
						} else {
							a.arcButton("upd-pop-go", a.t("update.updateAndRestart"), true).OnClick(func() {
								a.updateAutoRestart = true
								a.applyUpdateNow()
								a.bumpModal()
							})
						}
					}
				})
			})
		})
	})
}

func summarizeReleaseNotes(body string, maxLines int) string {
	var kept []string
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "**Full Changelog**") {
			continue
		}
		line = strings.TrimLeft(line, "# ")
		line = strings.ReplaceAll(line, "**", "")
		kept = append(kept, line)
		if len(kept) >= maxLines {
			break
		}
	}
	return strings.Join(kept, "\n")
}

// restartToApplyUpdate relaunches the freshly installed Raglex binary and exits.
// Using mygo.App.Relaunch ensures windows and the bbolt database lock are closed
// cleanly on the main thread before the new process starts.
func (a *App) restartToApplyUpdate() {
	if a.win != nil {
		mygo.App.Relaunch()
		return
	}
	a.shutdown()
	if err := updater.Relaunch(); err != nil {
		a.notify(fmt.Sprintf(a.t("update.failed"), err.Error()))
		return
	}
	os.Exit(0)
}
