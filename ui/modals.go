package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/config"
	"raglex/internal/library"
	"raglex/internal/model"
	"raglex/internal/sources"
	"raglex/internal/watcher"
)

func (a *App) styledDialog(key string, open *bool, w, h float32, fn func(panel gui.Element)) {
	openSig := a.wireBool(open)
	gui.DialogBase(openSig, func(backdrop, panel gui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.56)))
		attrs := []style.Attr{
			style.Radius(radiusSurface),
			style.Overflow(style.Clip),
			style.Background(a.popoverSurface()),
			style.BorderWidth(1),
			style.BorderColor(a.chromeHairline()),
			style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 54, Color: a.pal.shadowFloating}),
		}
		if w > 0 {
			attrs = append(attrs, style.Width(w))
		}
		if h > 0 {
			attrs = append(attrs, style.Height(h))
		}
		panel.Style(attrs...)
		applyBlurReveal(panel, key, 0)
		fn(panel)
	})
}

// quickLookModal is the 1st-Space floating Quick Look pop-up overlay.
// Pressing Space a second time (or clicking Full View) promotes directly to
// the full-stage inline viewer without reloading media.
func (a *App) quickLookModal() {
	c := gui.Current()
	a.styledDialog("quicklook-modal", &a.quickLookOpen, 920, 660, func(panel gui.Element) {
		panel.OnShortcut(0, gui.KeyLeft, func() { a.stepPreview(-1); a.bumpModal() })
		panel.OnShortcut(0, gui.KeyRight, func() { a.stepPreview(1); a.bumpModal() })
		panel.OnShortcut(0, gui.KeySpace, func() {
			a.promoteQuickLookToFullPreview()
			a.bumpUI()
		})

		gui.Dynamic(func() {
			a.modalRev.Get()
			a.libRev.Get()
			asset, ok := a.assetByID[a.previewAssetID]
			if !ok {
				return
			}

			isVideo := model.MediaKind(asset.Mime) == model.MediaVideo
			isSVG := model.IsSVG(asset.Mime, asset.Path)
			isFont := model.IsFont(asset.Mime, asset.Path)
			isAudio := model.IsAudio(asset.Mime, asset.Path)
			isPDF := model.IsPDF(asset.Mime, asset.Path)
			isDoc := a.isPluginDocPreview(asset)

			gui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				// Header bar.
				gui.Row().
					Style(style.Height(52), style.Padding(0, 18), style.Gap(8), style.Align(style.Center)).
					Children(func() {
						gui.Text(a.assetName(asset)).Style(style.FontWeight(style.Bold), style.FontSize(14), style.Grow(1), style.SingleLine(true))
						if asset.Duration > 0 {
							a.pillBadge(formatDuration(asset.Duration), style.Palette.TextMuted, a.pal.surface)
						}
						if asset.Width > 0 && asset.Height > 0 {
							a.pillBadge(fmt.Sprintf("%d × %d", asset.Width, asset.Height), style.Palette.TextMuted, a.pal.surface)
						}
						a.pillBadge(a.assetExt(asset), style.Palette.Text, a.pal.surface)
						if len(a.assets) > 1 {
							a.iconButton("ql-prev-img", iconChevronLeft, a.t("preview.prev"), false).OnClick(func() {
								a.stepPreview(-1)
								a.bumpModal()
							})
							a.iconButton("ql-next-img", iconChevronRgt, a.t("preview.next"), false).OnClick(func() {
								a.stepPreview(1)
								a.bumpModal()
							})
						}
						a.toolButton("ql-full-view", iconMaximize, a.t("preview.fullView"), false).OnClick(func() {
							a.promoteQuickLookToFullPreview()
							a.bumpUI()
						})
						if !asset.Missing && asset.Path != "" {
							a.iconButton("ql-open", iconExternal, a.t("common.openFile"), false).OnClick(func() {
								_ = openLocalFile(asset.Path)
							})
						}
						a.iconButton("ql-copy", iconCopy, a.t("common.copyPath"), false).OnClick(func() {
							c.Clipboard().SetText(asset.Path)
							a.notify(a.t("common.copied"))
						})
						a.iconButton("ql-close", iconX, a.t("common.close"), false).OnClick(func() {
							a.closePreview()
							a.bumpModal()
						})
					})

				// Artwork / Native Format stage.
				stageBg := a.pal.canvas
				if a.dark {
					stageBg = style.Hex("#0B0B0D")
				}
				gui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Background(stageBg), style.Align(style.Center), style.Justify(style.Center), style.Padding(18), style.Gap(12)).Children(func() {
					switch {
					case isSVG:
						a.renderSVGStage(asset)
					case isFont:
						a.renderFontStage(asset)
					case isAudio:
						a.renderAudioStage(asset)
					case isPDF:
						a.renderPDFStage(asset)
					case isDoc:
						a.renderDocumentStage(asset)
					case a.previewVideo != nil:
						gui.Box().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							gui.Video(a.previewVideo).
								Fit(gui.Contain).Key("ql-video-"+asset.ID).
								Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(8))
						})
					case a.previewLoading:
						gui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							gui.Spinner()
							gui.Text(a.t("preview.loading")).Style(style.TextColor(style.Palette.TextMuted))
						})
					case isVideo:
						gui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
							if bm := a.bitmaps[asset.ID]; bm != nil {
								gui.Image(bm).Fit(gui.Contain).Style(style.MaxHeight(380), style.Radius(8))
							} else {
								gui.Icon(iconVideo).Style(style.Width(32), style.Height(32), style.TextColor(a.pal.inkMuted))
							}
							if a.previewVideoErr != "" {
								gui.Text(a.previewVideoErr).Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.TextAlign(style.Center))
								if !a.ffmpeg {
									dlLabel := a.t("settings.ffmpegDownload")
									if a.ffmpegInstalling {
										dlLabel = fmt.Sprintf(a.t("settings.ffmpegDownloading"), a.ffmpegInstallProgress)
									}
									a.arcButton("ql-install-ff", dlLabel, true).OnClick(func() {
										a.installFFmpegAsync()
									})
								}
							}
						})
					default:
						bm := a.previewBitmap
						if bm == nil {
							bm = a.bitmaps[asset.ID]
						}
						if bm != nil {
							gui.Image(bm).Fit(gui.Contain).Style(style.Grow(1), style.Radius(6))
						} else {
							gui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
								gui.Icon(iconFile).Style(style.Width(40), style.Height(40), style.TextColor(a.pal.inkFaint))
								gui.Text(a.assetExt(asset)).Style(style.FontSize(16), style.FontWeight(style.Bold), style.TextColor(a.pal.inkMuted))
							})
						}
					}
				})

				// Footer: rating + applied tinted tags + Space-to-promote hint.
				gui.Row().
					Style(style.Padding(12, 18), style.Gap(12), style.Align(style.Center)).
					Children(func() {
						a.syncInspectorSelection(false)
						if a.inspectorAssetID == asset.ID {
							ratingSig := a.wireInt(&a.inspectorRating)
							gui.Rating(ratingSig, 5).Key("ql-rating-" + asset.ID).OnChange(func() {
								if err := a.lib.SetRating(asset.ID, ratingSig.Peek()); err == nil {
									a.reload()
								}
							})
						}
						gui.Row().Style(style.Gap(6), style.Grow(1), style.Align(style.Center)).Children(func() {
							for _, tg := range a.assetTags[asset.ID] {
								a.tintedTagChip("ql-tag-"+tg.ID, tg, nil)
							}
						})
						gui.Text(a.t("preview.quickLookHint")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
					})
			})
		})
	})
}

func formatDuration(sec float64) string {
	total := int(sec + 0.5)
	if total < 0 {
		total = 0
	}
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func (a *App) newProjectModal() {
	a.styledDialog("new-proj-modal", &a.newProjOpen, 450, 0, func(_ gui.Element) {
		gui.Column().Style(style.Padding(22, 24), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Align(style.Center)).Children(func() {
				gui.Text(a.t("project.createTitle")).Style(style.FontSize(16), style.FontWeight(style.Bold), style.Grow(1))
				a.iconButton("np-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.newProjOpen = false
					a.bumpModal()
				})
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("project.new"))
				gui.TextInput(a.wireString(&a.newProjectName)).
					Placeholder(a.t("project.namePlaceholder")).
					OnSubmit(func() { a.createProjectFromModal() }).Key("np-name").
					AutoFocus().
					Style(style.Width(style.Fill))
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("project.description"))
				gui.TextInput(a.wireString(&a.newProjectDesc)).
					Placeholder(a.t("project.descPlaceholder")).Key("np-desc").
					Style(style.Width(style.Fill))
			})

			gui.Column().Style(style.Gap(8)).Children(func() {
				a.sectionLabel(a.t("project.pickTags"))
				gui.Dynamic(func() {
					a.modalRev.Get()
					a.navRev.Get()
					if len(a.tags) == 0 {
						gui.Text(a.t("project.needTag")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						gui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							gui.TextInput(a.wireString(&a.newTagName)).
								Placeholder(a.t("tag.new")).
								OnSubmit(func() {
									a.createTag()
									if a.tagID != "" {
										a.newProjTags[a.tagID] = true
									}
									a.bumpModal()
								}).Key("np-inline-tag").
								Style(style.Grow(1))

							gui.Button(a.t("tag.create")).Key("np-inline-tag-btn").OnClick(func() {
								a.createTag()
								if a.tagID != "" {
									a.newProjTags[a.tagID] = true
								}
								a.bumpModal()
							})
						})
					} else {
						gui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
							for _, tag := range a.tags {
								tg := tag
								active := a.newProjTags[tg.ID]
								a.tagChip("np-tag-"+tg.ID, tg.Name, active).OnClick(func() {
									a.newProjTags[tg.ID] = !active
									a.bumpModal()
								})
							}
						})
					}
				})
			})

			gui.Divider()
			gui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				gui.Button(a.t("common.cancel")).Key("np-cancel").OnClick(func() {
					a.newProjOpen = false
					a.bumpModal()
				})
				gui.PrimaryButton(a.t("project.create")).Key("np-submit").OnClick(func() {
					a.createProjectFromModal()
				})
			})
		})
	})
}

func (a *App) editProjectModal() {
	a.styledDialog("edit-proj-modal", &a.editProjOpen, 440, 0, func(_ gui.Element) {
		if a.projectID == "" {
			return
		}
		gui.Column().Style(style.Padding(22, 24), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Align(style.Center)).Children(func() {
				gui.Text(a.t("project.edit")).Style(style.FontSize(16), style.FontWeight(style.Bold), style.Grow(1))
				a.iconButton("ep-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.editProjOpen = false
					a.bumpModal()
				})
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("project.new"))
				gui.TextInput(a.wireString(&a.newProjectName)).
					OnSubmit(func() { a.saveProjectFromModal() }).Key("ep-name").
					AutoFocus().
					Style(style.Width(style.Fill))
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("project.description"))
				gui.TextInput(a.wireString(&a.newProjectDesc)).
					Placeholder(a.t("project.descPlaceholder")).
					OnSubmit(func() { a.saveProjectFromModal() }).Key("ep-desc").
					Style(style.Width(style.Fill))
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				if len(a.tags) > 0 {
					gui.Column().Style(style.Gap(8)).Children(func() {
						a.sectionLabel(a.t("project.pickTags"))
						gui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
							for _, tag := range a.tags {
								tg := tag
								active := a.newProjTags[tg.ID]
								a.coloredTagChip("ep-tag-"+tg.ID, tg, active).OnClick(func() {
									a.newProjTags[tg.ID] = !active
									a.bumpModal()
								})
							}
						})
					})
				}
			})

			gui.Divider()
			gui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				gui.Button(a.t("common.cancel")).Key("ep-cancel").OnClick(func() {
					a.editProjOpen = false
					a.bumpModal()
				})
				gui.PrimaryButton(a.t("common.save")).Key("ep-submit").OnClick(func() {
					a.saveProjectFromModal()
				})
			})
		})
	})
}

func (a *App) editTagModal() {
	a.styledDialog("edit-tag-modal", &a.editTagOpen, 440, 0, func(_ gui.Element) {
		if a.editTagID == "" {
			return
		}
		gui.Column().Style(style.Padding(22, 24), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Align(style.Center)).Children(func() {
				gui.Text(a.t("tags.edit")).Style(style.FontSize(16), style.FontWeight(style.Bold), style.Grow(1))
				a.iconButton("et-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.editTagOpen = false
					a.bumpModal()
				})
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("tag.new"))
				gui.TextInput(a.wireString(&a.editTagName)).
					OnSubmit(func() { a.saveEditTag() }).Key("et-name").
					AutoFocus().
					Style(style.Width(style.Fill))
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				forbidden := a.tagDescendantSet(a.editTagID)
				parentLabel := a.t("tags.noParent")
				if a.editTagParentID != "" {
					if p, ok := a.tagByID[a.editTagParentID]; ok {
						parentLabel = p.Name
					}
				}
				gui.Column().Style(style.Gap(6)).Children(func() {
					a.sectionLabel(a.t("tags.parent"))
					gui.PopoverMenuButton(parentLabel, func(m *gui.Menu) {
						a.styleMenu(m)
						a.menuRadio(m, a.t("tags.noParent"), a.editTagParentID == "").OnClick(func() {
							a.editTagParentID = ""
							a.bumpModal()
						})
						m.Separator()
						for _, tg := range a.tags {
							cand := tg
							if forbidden[cand.ID] {
								continue
							}
							a.menuRadio(m, cand.Name, a.editTagParentID == cand.ID).OnClick(func() {
								a.editTagParentID = cand.ID
								a.bumpModal()
							})
						}
					}, a.popoverMenuBtnOpts()).Key("et-parent").
						Style(style.Width(style.Fill))
				})

				gui.Column().Style(style.Gap(8)).Children(func() {
					a.sectionLabel(a.t("tags.color"))
					a.tagColorDots("et-col", a.editTagColor, func(hex string) {
						a.editTagColor = hex
						a.bumpModal()
					})
				})
			})

			gui.Divider()
			gui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				a.arcButton("et-cancel", a.t("common.cancel"), false).OnClick(func() {
					a.editTagOpen = false
					a.bumpModal()
				})
				a.arcButton("et-submit", a.t("common.save"), true).OnClick(func() {
					a.saveEditTag()
				})
			})
		})
	})
}

func (a *App) webImportModal() {
	a.styledDialog("web-import", &a.webImportOpen, 540, 0, func(panel gui.Element) {
		urlSig := a.wireString(&a.webImportURL)
		panel.Style(style.Padding(18, 20)).Children(func() {
			gui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				// Clean single-purpose header for Web Sources.
				gui.Row().Style(style.Width(style.Fill), style.Padding(0, 4, 6, 4), style.Gap(10), style.Align(style.Center)).Children(func() {
					gui.Icon(iconGlobe).Style(style.Width(17), style.Height(17), style.TextColor(a.pal.ink))
					gui.Text(a.t("webimport.title")).Style(style.FontSize(15), style.FontWeight(style.Bold), style.SingleLine(true))
					gui.Spacer()
					a.iconButton("web-imp-close", iconX, a.t("common.close"), false).OnClick(func() {
						if !a.webImportBusy {
							a.webImportOpen = false
							a.bumpModal()
						}
					})
				})

				gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

				// Multi-Platform Web Sources (YouTube, oEmbed/JSON-LD, RSS/Atom, Direct Images).
				gui.Column().Style(style.Width(style.Fill), style.Padding(6, 4, 2, 4), style.Gap(10)).Children(func() {
					gui.Text(a.t("webimport.hint")).
						Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.LineHeight(1.45))

					// Supported source badges strip.
					gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
						a.pillBadge("YouTube", a.pal.inkSecondary, a.pal.surfaceMuted)
						a.pillBadge("oEmbed / JSON-LD", a.pal.inkSecondary, a.pal.surfaceMuted)
						a.pillBadge("RSS / Atom / JSON Feed", a.pal.inkSecondary, a.pal.surfaceMuted)
						a.pillBadge(a.t("webimport.badge"), a.pal.inkSecondary, a.pal.surfaceMuted)
					})

					gui.TextArea(urlSig).
						Placeholder(a.t("webimport.placeholder")).Key("web-imp-url").
						Style(style.Width(style.Fill), style.Height(108))

					// Live zero-network source detection summary as user pastes links.
					gui.Dynamic(func() {
						urls := sources.ParseURLList(urlSig.Get())
						if len(urls) == 0 {
							return
						}
						counts := map[string]int{}
						for _, u := range urls {
							counts[sources.DetectSourceKind(u)]++
						}
						gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
							gui.Textf(a.t("webimport.detected"), len(urls)).
								Style(style.FontSize(11.5), style.FontWeight(style.Bold), style.TextColor(a.pal.ink))
							if n := counts["youtube"]; n > 0 {
								a.pillBadge(fmt.Sprintf("YouTube ×%d", n), style.Hex("#FF5C33"), style.RGBA(255, 92, 51, 0.14))
							}
							if n := counts["feed"]; n > 0 {
								a.pillBadge(fmt.Sprintf("RSS/Feed ×%d", n), style.Hex("#38BDF8"), style.RGBA(56, 189, 248, 0.14))
							}
							if n := counts["image"]; n > 0 {
								a.pillBadge(fmt.Sprintf("Image ×%d", n), style.Hex("#10B981"), style.RGBA(16, 185, 129, 0.14))
							}
							if n := counts["web"]; n > 0 {
								a.pillBadge(fmt.Sprintf("Media/Web ×%d", n), a.pal.inkSecondary, a.pal.surfaceMuted)
							}
						})
					})
				})

				gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

				// Flat toggle options (matching Preferences style).
				a.settingsSwitchRowTip("web-imp-autotag", iconTag, a.t("webimport.autoTag"), a.t("webimport.autoTagTip"), &a.webImportAutoTag, nil)
				a.settingsSwitchRowTip("web-imp-autostack", iconLayers, a.t("webimport.autoStack"), a.t("webimport.autoStackTip"), &a.webImportAutoStack, nil)

				gui.Dynamic(func() {
					a.modalRev.Get()
					if a.webImportBusy {
						prog := a.webImportProgress
						if prog == "" {
							prog = a.t("webimport.fetching")
						}
						gui.Row().Style(style.Padding(2, 10), style.Gap(8), style.Align(style.Center)).Children(func() {
							gui.Text(prog).Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.SingleLine(true))
						})
					}
				})

				gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

				gui.Row().Style(style.Width(style.Fill), style.Padding(6, 4, 0, 4), style.Gap(8), style.Justify(style.End)).Children(func() {
					a.arcButton("web-imp-cancel", a.t("common.cancel"), false).OnClick(func() {
						if !a.webImportBusy {
							a.webImportOpen = false
							a.bumpModal()
						}
					})
					gui.Dynamic(func() {
						a.modalRev.Get()
						uText := urlSig.Get()
						lbl := a.t("webimport.action")
						if a.webImportBusy {
							lbl = a.t("webimport.fetching")
						}
						a.arcButton("web-imp-go", lbl, true).
							Disabled(a.webImportBusy || len(sources.ParseURLList(uText)) == 0).
							OnClick(func() {
								a.startWebImport()
							})
					})
				})
			})
		})
	})
}

func (a *App) startWebImport() {
	if a.webImportBusy || a.lib == nil {
		return
	}
	urls := sources.ParseURLList(a.webImportURL)
	if len(urls) == 0 {
		return
	}
	a.webImportBusy = true
	a.webImportProgress = a.t("webimport.fetching")
	a.bumpModal()
	win := a.win
	lib := a.lib
	autoTag := a.webImportAutoTag
	autoStack := a.webImportAutoStack
	var activeTagIDs []string
	if a.autoTagOnImport && a.tagID != "" && a.tagID != "untagged" {
		activeTagIDs = []string{a.tagID}
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := lib.ImportSourcesFromURLs(ctx, urls, library.SourceImportOptions{
			TagIDs:              activeTagIDs,
			AutoPlatformTag:     autoTag,
			AutoStackMultiImage: autoStack,
			OnProgress: func(done, total int, label string) {
				if win == nil {
					return
				}
				win.Update(func() {
					if !a.isClosed() && total > 1 {
						a.webImportProgress = fmt.Sprintf(a.t("webimport.progress"), done+1, total)
						a.bumpModal()
					}
				})
			},
		})
		finish := func() {
			a.webImportBusy = false
			a.webImportProgress = ""
			if err != nil && len(res.Assets) == 0 {
				a.bumpModal()
				a.notify(fmt.Sprintf(a.t("webimport.failed"), err.Error()))
				return
			}
			a.webImportOpen = false
			a.webImportURL = ""
			a.bumpModal()
			if a.thumbs != nil {
				for i, ast := range res.Assets {
					if i < 6 {
						a.thumbs.Prioritize(ast.ID)
					}
				}
			}
			a.reload()
			if a.autoSelectImported && len(res.Assets) > 0 {
				firstID := res.Assets[0].ID
				for i, it := range a.assets {
					if it.ID == firstID {
						a.assetIndex = i
						a.selectedIDs = map[string]bool{firstID: true}
						break
					}
				}
			}
			switch {
			case len(res.Assets) == 1 && res.StackCount == 0:
				a.notify(fmt.Sprintf(a.t("webimport.done"), a.assetName(res.Assets[0])))
			case res.StackCount > 0:
				a.notify(fmt.Sprintf(a.t("webimport.batchDone"), len(res.Assets), res.StackCount))
			default:
				a.notify(fmt.Sprintf(a.t("webimport.batchDoneSimple"), len(res.Assets)))
			}
		}
		if win != nil && !a.isClosed() {
			win.Update(finish)
		} else {
			finish()
		}
	}()
}

// watchFoldersModal renders a dedicated, clean Watch Folders manager opened
// directly from the "+ Import" menu right next to "Import Folder".
func (a *App) watchFoldersModal() {
	a.styledDialog("watch-folders-modal", &a.watchFoldersOpen, 520, 0, func(panel gui.Element) {
		panel.Style(style.Padding(18, 20)).Children(func() {
			gui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				gui.Row().Style(style.Width(style.Fill), style.Padding(0, 4, 6, 4), style.Gap(8), style.Align(style.Center)).Children(func() {
					gui.Icon(iconRefresh).Style(style.Width(16), style.Height(16), style.TextColor(a.pal.ink))
					gui.Text(a.t("watch.section")).Style(style.FontSize(15), style.FontWeight(style.Bold), style.SingleLine(true))
					a.helpTip(a.t("watch.tip"))
					gui.Spacer()
					a.iconButton("wf-modal-close", iconX, a.t("common.close"), false).OnClick(func() {
						a.watchFoldersOpen = false
						a.bumpModal()
					})
				})

				gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))
				a.watchFoldersPanel("modal-wf")
				gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

				gui.Row().Style(style.Width(style.Fill), style.Padding(6, 4, 0, 4), style.Gap(8), style.Align(style.Center)).Children(func() {
					a.toolButton("wf-open-imp-pref", iconSettings, a.t("settings.tab.import"), false).OnClick(func() {
						a.watchFoldersOpen = false
						a.openSettings(settingsTabImport)
						a.bumpModal()
					})
					gui.Spacer()
					a.arcButton("wf-modal-done", a.t("common.done"), true).OnClick(func() {
						a.watchFoldersOpen = false
						a.bumpModal()
					})
				})
			})
		})
	})
}

// watchFoldersPanel renders the flat divider-separated Watch Folders manager
// shared between the dedicated Watch Folders modal and Preferences -> Import.
func (a *App) watchFoldersPanel(prefix string) {
	gui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		gui.Row().Style(style.Width(style.Fill), style.Padding(4, 10), style.Gap(8), style.Align(style.Center)).Children(func() {
			gui.TextInput(a.wireString(&a.watchNewTag)).
				Placeholder(a.t("watch.tagPlaceholder")).Key(prefix + "-tag").
				Style(style.Grow(1))
			a.arcButton(prefix+"-add", a.t("watch.add"), true).OnClick(func() {
				a.addWatchFolder()
			})
			gui.Dynamic(func() {
				a.modalRev.Get()
				a.settingsRev.Get()
				if len(a.watchFolders) > 0 {
					a.toolButton(prefix+"-scan", iconRefresh, a.t("watch.scan"), false).
						Disabled(a.watchScanning).
						OnClick(func() { a.scanWatchFoldersNow() })
				}
			})
		})

		gui.Dynamic(func() {
			a.modalRev.Get()
			a.settingsRev.Get()
			if len(a.watchFolders) == 0 {
				gui.Text(a.t("watch.empty")).
					Style(style.FontSize(12), style.TextColor(a.pal.inkMuted), style.LineHeight(1.45), style.Padding(6, 10))
				return
			}

			for i := range a.watchFolders {
				idx := i
				wf := a.watchFolders[idx]
				if i > 0 {
					gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(2, 10), style.Background(a.chromeHairline()))
				}
				en := wf.Enabled
				name := filepath.Base(wf.Path)
				if name == "" || name == "." {
					name = wf.Path
				}
				row := gui.Row().Key(fmt.Sprintf("%s-row-%d", prefix, idx)).
					Style(
						style.Width(style.Fill), style.Padding(7, 10), style.Gap(10), style.Radius(8), style.Align(style.Center),
						style.Hover(style.Background(a.settingsRowHoverBg())),
					)
				row.Children(func() {
					gui.Icon(iconFolder).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.inkSecondary))
					gui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
						gui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
							gui.Text(name).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(a.pal.ink), style.SingleLine(true))
							if wf.TagName != "" {
								a.pillBadge("#"+wf.TagName, a.pal.inkSecondary, a.pal.surfaceMuted)
							}
						})
						gui.Text(wf.Path).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
					})
					a.arcSwitch(fmt.Sprintf("%s-en-%d", prefix, idx), &en, func() {
						a.toggleWatchFolder(idx, en)
					})
					a.iconButton(fmt.Sprintf("%s-del-%d", prefix, idx), iconTrash, a.t("watch.remove"), false).OnClick(func() {
						a.removeWatchFolder(idx)
					})
				})
			}
		})
	})
}

func (a *App) effectiveClipperInboxDir() string {
	dir := strings.TrimSpace(a.clipperInboxDir)
	if dir == "" {
		dir = config.DefaultClipperInboxDir()
	}
	return filepath.Clean(dir)
}

func (a *App) pickClipperInboxDir() {
	if a.win == nil {
		return
	}
	win := a.win
	title := a.t("ext.grpOffline")
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     title,
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || strings.TrimSpace(dirs[0]) == "" {
			return
		}
		clean := filepath.Clean(dirs[0])
		win.Update(func() {
			if a.isClosed() {
				return
			}
			a.clipperInboxDir = clean
			a.syncConfigFromState()
			a.syncWatcherRules()
			a.notify(fmt.Sprintf(a.t("ext.offlineSet"), clean))
			a.scanWatchFoldersNow()
		})
	}()
}

func (a *App) syncWatcherRules() {
	if a.watch == nil {
		return
	}
	rules := make([]watcher.WatchRule, 0, len(a.watchFolders)+1)
	for _, wf := range a.watchFolders {
		mode := wf.StorageMode
		if mode == "" {
			mode = model.StorageIndex
		}
		rules = append(rules, watcher.WatchRule{
			Path:        wf.Path,
			TagName:     wf.TagName,
			StorageMode: mode,
			Recursive:   wf.Recursive,
			Enabled:     wf.Enabled,
		})
	}
	// Always watch the Offline Browser Clipper Drop Folder so images/sources
	// saved while Raglex was closed auto-import seamlessly!
	if inbox := a.effectiveClipperInboxDir(); inbox != "" {
		_ = os.MkdirAll(inbox, 0o755)
		mode := model.StorageIndex
		if a.storageMode >= 0 && a.storageMode < len(storageModes) {
			mode = storageModes[a.storageMode]
		}
		rules = append(rules, watcher.WatchRule{
			Path:           inbox,
			StorageMode:    mode,
			Recursive:      false,
			Enabled:        true,
			IsClipperInbox: true,
		})
	}
	a.watch.SetWatchRules(rules)
}

func (a *App) addWatchFolder() {
	if a.win == nil {
		return
	}
	win := a.win
	title := a.t("watch.add")
	tagName := strings.TrimSpace(a.watchNewTag)
	rec := a.importRecursive
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     title,
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || strings.TrimSpace(dirs[0]) == "" {
			return
		}
		clean := filepath.Clean(dirs[0])
		win.Update(func() {
			if a.isClosed() {
				return
			}
			for i, existing := range a.watchFolders {
				if strings.EqualFold(filepath.Clean(existing.Path), clean) {
					a.watchFolders[i].Enabled = true
					if tagName != "" {
						a.watchFolders[i].TagName = tagName
					}
					a.syncConfigFromState()
					a.syncWatcherRules()
					a.scanWatchFoldersNow()
					return
				}
			}
			a.watchFolders = append(a.watchFolders, config.WatchFolder{
				Path:        clean,
				TagName:     tagName,
				StorageMode: model.StorageIndex,
				Recursive:   rec,
				Enabled:     true,
			})
			a.watchNewTag = ""
			a.syncConfigFromState()
			a.syncWatcherRules()
			a.bumpModal()
			a.bumpSettings()
			a.notify(fmt.Sprintf(a.t("watch.added"), filepath.Base(clean)))
			a.scanWatchFoldersNow()
		})
	}()
}

func (a *App) toggleWatchFolder(idx int, on bool) {
	if idx < 0 || idx >= len(a.watchFolders) {
		return
	}
	a.watchFolders[idx].Enabled = on
	a.syncConfigFromState()
	a.syncWatcherRules()
	a.bumpModal()
	a.bumpSettings()
}

func (a *App) removeWatchFolder(idx int) {
	if idx < 0 || idx >= len(a.watchFolders) {
		return
	}
	a.watchFolders = append(a.watchFolders[:idx], a.watchFolders[idx+1:]...)
	a.syncConfigFromState()
	a.syncWatcherRules()
	a.bumpModal()
	a.bumpSettings()
}

func (a *App) scanWatchFoldersNow() {
	if a.watch == nil || a.watchScanning {
		return
	}
	a.watchScanning = true
	a.bumpModal()
	a.bumpSettings()
	w := a.watch
	win := a.win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		added, _ := w.ScanWatchRules(ctx)
		finish := func() {
			a.watchScanning = false
			a.bumpModal()
			a.bumpSettings()
			if a.isClosed() {
				return
			}
			if added > 0 {
				a.reload()
			}
			a.notify(fmt.Sprintf(a.t("watch.scanned"), added))
		}
		if win != nil && !a.isClosed() {
			win.Update(finish)
		} else {
			finish()
		}
	}()
}
