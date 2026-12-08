package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/library"
)

func (a *App) openRenameModal(ids []string) {
	if a.lib == nil || len(ids) == 0 {
		return
	}
	a.renameIDs = append([]string(nil), ids...)
	a.renameTemplate = ""
	a.renameFind = ""
	a.renameReplace = ""
	a.renameRegex = false
	a.renameIgnoreCase = true
	a.renamePrefix = ""
	a.renameSuffix = ""
	a.renameCaseMode = ""
	a.renameStartIdx = "1"
	a.renameDiskFile = true
	a.renameIncludeExt = false
	if len(ids) == 1 {
		if asset, err := a.lib.Get(ids[0]); err == nil {
			lbl := asset.Label()
			ext := filepath.Ext(lbl)
			a.renameTemplate = strings.TrimSuffix(lbl, ext)
		}
	}
	a.renameOpen = true
	a.bumpModal()
}

func (a *App) buildRenameSpec() library.RenameSpec {
	startIdx, err := strconv.Atoi(strings.TrimSpace(a.renameStartIdx))
	if err != nil || startIdx <= 0 {
		startIdx = 1
	}
	return library.RenameSpec{
		Template:        a.renameTemplate,
		Find:            a.renameFind,
		Replace:         a.renameReplace,
		UseRegex:        a.renameRegex,
		CaseInsensitive: a.renameIgnoreCase,
		Prefix:          a.renamePrefix,
		Suffix:          a.renameSuffix,
		CaseMode:        a.renameCaseMode,
		StartIndex:      startIdx,
		RenameDiskFile:  a.renameDiskFile,
		IncludeExternal: a.renameIncludeExt,
	}
}

func (a *App) applyBatchRename() {
	if a.lib == nil || len(a.renameIDs) == 0 {
		return
	}
	spec := a.buildRenameSpec()
	batch, err := a.lib.ApplyBatchRename(a.renameIDs, spec)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.renameOpen = false
	a.bumpModal()
	if len(batch.Entries) == 0 {
		a.notify(a.t("rename.noChange"))
		return
	}
	a.reload()
	a.notify(fmt.Sprintf(a.t("rename.done"), len(batch.Entries)))
}

func (a *App) undoLastBatchRename() {
	if a.lib == nil {
		return
	}
	n, err := a.lib.UndoLastBatchRename()
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.reload()
	a.notify(fmt.Sprintf(a.t("rename.undone"), n))
}

func (a *App) renameModal() {
	a.styledDialog("batch-rename-modal", &a.renameOpen, 840, 590, func(_ gui.Element) {
		if a.lib == nil {
			return
		}
		tmplSig := a.wireString(&a.renameTemplate)
		findSig := a.wireString(&a.renameFind)
		replSig := a.wireString(&a.renameReplace)
		preSig := a.wireString(&a.renamePrefix)
		sufSig := a.wireString(&a.renameSuffix)
		startSig := a.wireString(&a.renameStartIdx)

		computePreview := func() ([]library.RenamePreview, error, int, int) {
			a.modalRev.Get()
			_ = tmplSig.Get()
			_ = findSig.Get()
			_ = replSig.Get()
			_ = preSig.Get()
			_ = sufSig.Get()
			_ = startSig.Get()
			spec := a.buildRenameSpec()
			preview, previewErr := a.lib.PreviewBatchRename(a.renameIDs, spec)
			changedCount := 0
			conflictCount := 0
			for _, row := range preview {
				if row.Changed {
					changedCount++
				}
				if row.Conflict != "" {
					conflictCount++
				}
			}
			return preview, previewErr, changedCount, conflictCount
		}

		gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			title := a.t("rename.title")
			if len(a.renameIDs) == 1 {
				title = a.t("rename.singleTitle")
			}
			gui.Row().
				Style(s.Height(54), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.Background(a.pal.surface)).
				Children(func() {
					gui.Icon(iconEdit).Style(s.Width(16), s.Height(16), s.TextColor(a.pal.controlOn))
					gui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold))
					gui.Dynamic(func() {
						_, _, changedCount, _ := computePreview()
						gui.Textf(a.t("rename.summary"), len(a.renameIDs), changedCount).
							Style(s.FontSize(11), s.TextColor(a.pal.inkMuted))
					})
					gui.Spacer()
					if a.lib.HasRenameUndo() {
						a.toolButton("ren-undo-hdr", iconRefresh, a.t("rename.undo"), false).OnClick(func() {
							a.renameOpen = false
							a.bumpModal()
							a.undoLastBatchRename()
						})
					}
					a.iconButton("ren-close", iconX, a.t("common.close"), false).OnClick(func() {
						a.renameOpen = false
						a.bumpModal()
					})
				})

			gui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(16)).Children(func() {
				smoothScrollView(nil).Key("ren-rules-scroll").Style(s.Width(370), s.Height(s.Fill)).Children(func() {
					gui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						a.settingsGroup(a.t("rename.template"), func() {
							gui.TextInput(tmplSig).
								Placeholder(a.t("rename.templatePlaceholder")).
								OnSubmit(func() {
									spec := a.buildRenameSpec()
									if rows, err := a.lib.PreviewBatchRename(a.renameIDs, spec); err == nil {
										conflicts := 0
										for _, r := range rows {
											if r.Conflict != "" {
												conflicts++
											}
										}
										if conflicts == 0 {
											a.applyBatchRename()
										}
									}
								}).Key("ren-tmpl").
								Style(s.Width(s.Fill))

							gui.Text(a.t("rename.tokens")).Style(s.FontSize(10), s.TextColor(a.pal.inkMuted))
							tokens := []string{"{name}", "{index:03}", "{date}", "{w}x{h}", "{tag}", "{rating}"}
							gui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
								for _, tok := range tokens {
									tVal := tok
									a.toolButton("ren-tok-"+tVal, nil, tVal, false).
										Style(s.Padding(4, 8)).
										OnClick(func() {
											if a.renameTemplate == "" {
												a.renameTemplate = tVal
											} else {
												a.renameTemplate += "_" + tVal
											}
											tmplSig.Set(a.renameTemplate)
											a.bumpModal()
										})
								}
							})
						})

						a.settingsGroup(a.t("rename.find"), func() {
							gui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								gui.TextInput(findSig).Placeholder(a.t("rename.find")).Key("ren-find").Style(s.Grow(1))
								gui.TextInput(replSig).Placeholder(a.t("rename.replace")).Key("ren-repl").Style(s.Grow(1))
							})
							a.settingsSwitchRow("ren-regex", a.t("rename.regex"), &a.renameRegex, func() { a.bumpModal() })
							a.settingsSwitchRow("ren-icase", a.t("rename.ignoreCase"), &a.renameIgnoreCase, func() { a.bumpModal() })
						})

						a.settingsGroup(a.t("rename.case"), func() {
							gui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								gui.TextInput(preSig).Placeholder(a.t("rename.prefix")).Key("ren-pre").Style(s.Grow(1))
								gui.TextInput(sufSig).Placeholder(a.t("rename.suffix")).Key("ren-suf").Style(s.Grow(1))
							})
							gui.Dynamic(func() {
								a.modalRev.Get()
								caseModes := []string{"", "lower", "upper", "title"}
								sel := 0
								for i, m := range caseModes {
									if a.renameCaseMode == m {
										sel = i
										break
									}
								}
								a.arcPillTabs("ren-case", sel, []string{
									a.t("rename.caseKeep"),
									a.t("rename.caseLower"),
									a.t("rename.caseUpper"),
									a.t("rename.caseTitle"),
								}, func(idx int) {
									a.renameCaseMode = caseModes[idx]
									a.bumpModal()
								})
							})
							gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								gui.Text(a.t("rename.startIndex")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary))
								gui.Spacer()
								gui.TextInput(startSig).Key("ren-start").Style(s.Width(72))
							})
						})

						a.settingsGroup(a.t("settings.dbBackup"), func() {
							a.settingsSwitchRow("ren-disk", a.t("rename.diskSync"), &a.renameDiskFile, func() { a.bumpModal() })
							gui.Dynamic(func() {
								a.modalRev.Get()
								if a.renameDiskFile {
									a.settingsSwitchRow("ren-ext", a.t("rename.includeExt"), &a.renameIncludeExt, func() { a.bumpModal() })
								}
							})
						})
					})
				})

				gui.Column().
					Style(s.Grow(1), s.Height(s.Fill), s.Radius(radiusPanel), s.Background(a.pal.surface), s.Padding(14), s.Gap(10)).
					Children(func() {
						gui.Dynamic(func() {
							preview, previewErr, _, conflictCount := computePreview()
							gui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								a.sectionLabel(a.t("rename.preview"))
								gui.Spacer()
								if conflictCount > 0 {
									gui.Textf(a.t("rename.conflicts"), conflictCount).
										Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.danger))
								} else if previewErr != nil {
									gui.Text(previewErr.Error()).Style(s.FontSize(11), s.TextColor(a.pal.danger))
								}
							})

							smoothScrollView(nil).Key("ren-preview-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
								gui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									for i, row := range preview {
										rowBg := a.pal.surfaceRaised
										nameCol := a.pal.ink
										if row.Conflict != "" {
											rowBg = s.RGBA(224, 122, 122, 0.14)
											nameCol = a.pal.danger
										} else if row.Changed {
											nameCol = a.pal.controlOn
										}
										gui.Column().Key(fmt.Sprintf("ren-row-%d", i)).
											Style(s.Width(s.Fill), s.Padding(7, 10), s.Gap(3), s.Radius(10), s.Background(rowBg)).
											Children(func() {
												gui.Text(row.OldName).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
												gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
													gui.Text("→").Style(s.FontSize(11), s.TextColor(a.pal.inkFaint))
													gui.Text(row.NewName).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(nameCol), s.Grow(1), s.SingleLine(true))
													if row.Conflict != "" {
														gui.Text(row.Conflict).Style(s.FontSize(10), s.TextColor(a.pal.danger), s.SingleLine(true))
													}
												})
											})
									}
								})
							})
						})
					})
			})

			gui.Row().
				Style(s.Height(56), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.Background(a.pal.surface)).
				Children(func() {
					gui.Spacer()
					a.arcButton("ren-cancel", a.t("common.cancel"), false).OnClick(func() {
						a.renameOpen = false
						a.bumpModal()
					})
					gui.Dynamic(func() {
						_, previewErr, changedCount, conflictCount := computePreview()
						canApply := previewErr == nil && conflictCount == 0 && changedCount > 0
						applyBtn := a.arcButton("ren-apply", a.t("rename.apply"), true).Disabled(!canApply)
						applyBtn.OnClick(func() {
							if canApply {
								a.applyBatchRename()
							}
						})
					})
				})
		})
	})
}

func (a *App) openExportModal(ids []string) {
	if a.lib == nil || len(ids) == 0 {
		return
	}
	a.exportIDs = append([]string(nil), ids...)
	if a.exportFormat == "" {
		a.exportFormat = "original"
	}
	if a.exportQuality <= 0 {
		a.exportQuality = 90
	}
	a.exportOpen = true
	a.bumpModal()
}

func (a *App) runBatchExport() {
	if a.lib == nil || len(a.exportIDs) == 0 || a.win == nil {
		return
	}
	ids := append([]string(nil), a.exportIDs...)
	opts := library.ExportOptions{
		Format:  a.exportFormat,
		Quality: a.exportQuality,
		MaxEdge: a.exportMaxEdge,
	}
	a.exportOpen = false
	a.bumpModal()
	win := a.win
	lib := a.lib
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     a.t("export.title"),
			Directory: true,
		})
		if err != nil || len(dirs) == 0 || dirs[0] == "" {
			return
		}
		opts.DestDir = dirs[0]
		res, err := lib.ExportBatch(ids, opts)
		win.Update(func() {
			if a.isClosed() {
				return
			}
			if err != nil {
				a.notify(err.Error())
				return
			}
			a.notify(fmt.Sprintf(a.t("export.done"), res.Exported, res.Failed))
		})
	}()
}

func (a *App) exportModal() {
	a.styledDialog("batch-export-modal", &a.exportOpen, 480, 0, func(_ gui.Element) {
		if a.lib == nil {
			return
		}
		gui.Column().Style(s.Width(s.Fill)).Children(func() {
			gui.Row().
				Style(s.Height(54), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.Background(a.pal.surface)).
				Children(func() {
					gui.Icon(iconExport).Style(s.Width(16), s.Height(16), s.TextColor(a.pal.controlOn))
					gui.Textf("%s (%d)", a.t("export.title"), len(a.exportIDs)).Style(s.FontSize(15), s.FontWeight(s.Bold))
					gui.Spacer()
					a.iconButton("exp-close", iconX, a.t("common.close"), false).OnClick(func() {
						a.exportOpen = false
						a.bumpModal()
					})
				})

			gui.Dynamic(func() {
				a.modalRev.Get()
				gui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Gap(14)).Children(func() {
					a.settingsGroup(a.t("export.format"), func() {
						formats := []string{"original", "png", "jpg"}
						sel := 0
						for i, f := range formats {
							if a.exportFormat == f {
								sel = i
								break
							}
						}
						a.arcPillTabs("exp-fmt", sel, []string{
							a.t("export.fmtOriginal"),
							"PNG",
							"JPEG",
						}, func(idx int) {
							a.exportFormat = formats[idx]
							a.bumpModal()
						})
					})

					a.settingsGroup(a.t("export.maxEdge"), func() {
						edges := []int{0, 2048, 1280, 800}
						sel := 0
						for i, e := range edges {
							if a.exportMaxEdge == e {
								sel = i
								break
							}
						}
						a.arcPillTabs("exp-edge", sel, []string{
							a.t("export.edgeOriginal"),
							"2048px",
							"1280px",
							"800px",
						}, func(idx int) {
							a.exportMaxEdge = edges[idx]
							a.bumpModal()
						})
					})

					if a.exportFormat == "jpg" {
						a.settingsGroup(a.t("export.quality"), func() {
							quals := []int{75, 85, 92, 98}
							sel := 1
							for i, q := range quals {
								if a.exportQuality == q {
									sel = i
									break
								}
							}
							a.arcPillTabs("exp-qual", sel, []string{"75%", "85%", "92%", "98%"}, func(idx int) {
								a.exportQuality = quals[idx]
								a.bumpModal()
							})
						})
					}
				})
			})

			gui.Row().
				Style(s.Height(56), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.Background(a.pal.surface)).
				Children(func() {
					gui.Spacer()
					a.arcButton("exp-cancel", a.t("common.cancel"), false).OnClick(func() {
						a.exportOpen = false
						a.bumpModal()
					})
					a.arcButton("exp-run", a.t("export.chooseAndRun"), true).OnClick(func() {
						a.runBatchExport()
					})
				})
		})
	})
}

// copySelectedFilesToClipboard writes real OS file paths for the selected
// assets so users can paste them directly into external creative apps.
func (a *App) copySelectedFilesToClipboard(ids []string) {
	if a.lib == nil || len(ids) == 0 {
		return
	}
	paths := make([]string, 0, len(ids))
	for _, id := range ids {
		if asset, err := a.lib.Get(id); err == nil && !asset.Missing && asset.Path != "" {
			paths = append(paths, asset.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	if a.win == nil {
		a.notify(fmt.Sprintf(a.t("clipboard.copiedFiles"), len(paths)))
		return
	}
	go func() {
		err := mygo.Clipboard.WriteFiles(paths...)
		a.win.Update(func() {
			if a.isClosed() {
				return
			}
			if err != nil {
				a.notify(err.Error())
				return
			}
			a.notify(fmt.Sprintf(a.t("clipboard.copiedFiles"), len(paths)))
		})
	}()
}

// pasteFromClipboard imports local files or a PNG image from the OS clipboard
// directly into the library (auto-tagging the active tag if enabled).
func (a *App) pasteFromClipboard() {
	if a.lib == nil || a.win == nil {
		return
	}
	var tags []string
	if a.autoTagOnImport && a.tagID != "" {
		tags = []string{a.tagID}
	}
	mode := storageModes[0]
	if a.storageMode >= 0 && a.storageMode < len(storageModes) {
		mode = storageModes[a.storageMode]
	}
	win := a.win
	lib := a.lib

	go func() {
		if files, err := mygo.Clipboard.ReadFiles(); err == nil && len(files) > 0 {
			res, err := lib.Import(context.Background(), files, mode, tags, nil)
			win.Update(func() {
				if a.isClosed() {
					return
				}
				if err != nil {
					a.notify(err.Error())
					return
				}
				a.reload()
				a.notify(fmt.Sprintf(a.t("clipboard.pastedFiles"), res.Added+res.Existing))
			})
			return
		}
		if pngData, err := mygo.Clipboard.ReadFormat(transfer.PNG); err == nil && len(pngData) > 0 {
			fname := "clip_" + time.Now().Format("20060102_150405") + ".png"
			asset, _, err := lib.ImportBytes(fname, pngData, tags, "", "")
			win.Update(func() {
				if a.isClosed() {
					return
				}
				if err != nil {
					a.notify(err.Error())
					return
				}
				a.reload()
				a.notify(fmt.Sprintf(a.t("clipboard.pastedImg"), asset.Label()))
			})
			return
		}
		win.Update(func() {
			if a.isClosed() {
				return
			}
			a.notify(a.t("clipboard.empty"))
		})
	}()
}
