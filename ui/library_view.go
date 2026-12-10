package ui

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/model"
)

type masonryEntry struct {
	index int
	y     float32
	h     float32
}

const (
	libraryScrollTopPad    float32 = 8
	libraryScrollBottomPad float32 = 72
	libraryGridFitGap      float32 = 8
)

type masonryLayoutCache struct {
	gen        uint64
	count      int
	cols       int
	colW       float32
	capH       float32
	gap        float32
	buckets    [][]masonryEntry
	colHeights []float32
	itemY      []float32
	itemH      []float32
	maxH       float32
}

type bentoBlockKind uint8

const (
	bentoBlockHero bentoBlockKind = iota
	bentoBlockWide
	bentoBlockRow
)

type bentoBlock struct {
	kind     bentoBlockKind
	blockIdx int
	startIdx int
	count    int
	widePos  int
	heroLeft bool
	y        float32
	h        float32
}

type bentoLayoutCache struct {
	gen    uint64
	count  int
	cols   int
	unitH  float32
	gap    float32
	blocks []bentoBlock
	totalH float32
}

func (a *App) effectiveCardGap() float32 {
	if a.cardGap < 0 {
		return 0
	}
	if a.cardGap > 28 {
		return 28
	}
	return float32(a.cardGap)
}

func (a *App) effectiveCardRadius() float32 {
	if a.cardRadius < 0 {
		return 0
	}
	if a.cardRadius > 24 {
		return 24
	}
	return float32(a.cardRadius)
}

func (a *App) galleryEdgePad() (top, right, bottom, left float32) {
	g := a.effectiveCardGap()
	if g >= 10 {
		return 8, 12, 72, 8
	}
	t := g / 10
	return 8 * t, 12 * t, 48 + 24*t, 8 * t
}

type cardRevealKey struct {
	gen int
	id  string
}

func (a *App) libraryView() {
	a.withAnimatedInspector("library-insp-layout", func() {
		a.libraryMain()
	})
}

func (a *App) libraryMain() {
	fileDragOver := gui.NewSignal(false)
	dropZone := gui.Column().Key("library-dropzone").
		Style(
			style.Width(style.Fill), style.Height(style.Fill),
			style.Padding(func() style.Edges {
				a.libRev.Get()
				g := a.effectiveCardGap()
				if g >= 10 {
					return style.Edges{Top: 6, Right: 12, Bottom: 10, Left: 8}
				}
				t := g / 10
				return style.Edges{Top: 6 * t, Right: 12 * t, Bottom: 10 * t, Left: 8 * t}
			}),
			style.Gap(10),
			style.Background(func() style.Color {
				if fileDragOver.Get() {
					return a.pal.surface
				}
				return a.pal.canvas
			}),
		).
		OnFileDragOver(fileDragOver.Set).
		OnFileDrop(func(files []string) {
			fileDragOver.Set(false)
			if len(files) > 0 {
				a.importPaths(files)
			}
		})

	dropZone.Children(func() {
		// Drag-and-drop import indicator banner (monochrome).
		gui.Show(fileDragOver.Get, func() {
			modeLbl := a.modeLabel(storageModes[a.storageMode])
			gui.Row().Key("dnd-banner").
				Style(
					style.Padding(12, 16), style.Radius(radiusPanel), style.Gap(8), style.Align(style.Center), style.Background(a.pal.surfaceMuted),
					style.Enter(style.Y(-6), style.Opacity(0)),
					style.Exit(style.Y(-6), style.Opacity(0)),
					gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}),
				).
				Children(func() {
					gui.Icon(iconImport).Style(style.Width(16), style.Height(16), style.TextColor(a.pal.ink))
					gui.Textf(a.t("library.dropHint"), modeLbl).Style(style.FontWeight(style.Bold), style.FontSize(13), style.TextColor(a.pal.ink))
				})
		})

		gui.Dynamic(func() {
			a.libRev.Get()

			// Arc UI Sliding Pill Filter & Storage Bar.
			if a.filterBarOpen {
				a.filterBar()
			} else {
				a.shouldAnimateKey("lib-filter-bar", false)
			}

			// Active Visual Search (Reverse Image or Color Palette) banner.
			if a.similarQueryLabel != "" || a.colorFilter != "" {
				gui.Row().Key("visual-search-banner").
					Style(style.Padding(8, 14), style.Radius(radiusPanel), style.Gap(10), style.Align(style.Center), style.Background(a.pal.surface)).
					Children(func() {
						if a.colorFilter != "" {
							if col, ok := parseHexColor(a.colorFilter); ok {
								gui.Box().Style(style.Width(14), style.Height(14), style.Radius(radiusPill), style.Background(col))
							}
							gui.Textf(a.t("visual.colorBanner"), a.colorFilter, len(a.assets)).
								Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink))
						} else {
							gui.Icon(iconImage).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.controlOn))
							gui.Textf(a.t("visual.similarBanner"), a.similarQueryLabel, len(a.assets)).
								Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink))
						}
						gui.Spacer()
						a.toolButton("visual-search-clear", iconX, a.t("common.clear"), false).OnClick(func() {
							a.clearVisualSearch()
						})
					})
			}

			// Expanded Asset Stack header banner.
			if a.openStackID != "" {
				a.stackBanner()
			} else {
				a.shouldAnimateKey("stack-banner", "")
			}

			// Multi-select Batch Action Bar.
			if a.multiSelectMode || len(a.selectedIDs) > 1 {
				a.batchActionBar()
			} else {
				a.shouldAnimateKey("lib-batch-bar", false)
			}

			// Project reference mode banner (pure monochrome).
			if a.referenceMode && a.project.Name != "" {
				refAttrs := []style.Attr{style.Padding(10, 16), style.Radius(radiusPanel), style.Gap(10), style.Align(style.Center), style.Background(a.pal.surface)}
				if a.shouldAnimateKey("lib-ref-banner", true) {
					refAttrs = append(refAttrs, style.Enter(style.Y(-6), style.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
				}
				gui.Row().Key("ref-banner").
					Style(refAttrs...).
					Children(func() {
						gui.Icon(iconFolder).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.ink))
						gui.Textf(a.t("library.referencing"), a.project.Name).Style(style.FontWeight(style.Bold), style.FontSize(12), style.TextColor(a.pal.ink))
						gui.Spacer()
						selCount := len(a.selectedAssetIDs())
						refLbl := a.t("library.reference")
						if selCount > 0 {
							refLbl = fmt.Sprintf("%s (%d)", refLbl, selCount)
						}
						a.arcButton("ref-selected-btn", refLbl, true).
							Disabled(selCount == 0).
							OnClick(func() {
								a.referenceSelected()
							})
						a.arcButton("ref-done-btn", a.t("common.done"), false).OnClick(func() {
							a.referenceMode = false
							a.multiSelectMode = false
							a.clearSelection()
							if a.projectID != "" {
								a.screen = screenProject
								a.syncNavSelection()
							}
							a.bumpUI()
						})
					})
			}

			// Missing-assets quick relink banner.
			if a.navFilter == "missing" && len(a.assets) > 0 {
				gui.Row().Key("missing-banner").
					Style(style.Padding(10, 16), style.Radius(radiusPanel), style.Gap(8), style.Align(style.Center), style.Background(a.pal.surface)).
					Children(func() {
						gui.Icon(iconAlert).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.danger))
						gui.Textf("%s (%d)", a.t("shell.missing"), len(a.assets)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.danger))
						gui.Spacer()
						a.arcButton("relink-file-all", a.t("inspector.relinkFile"), false).OnClick(func() {
							a.relinkMissing(false)
						})
						a.arcButton("relink-dir-all", a.t("inspector.relink"), true).OnClick(func() {
							a.relinkMissing(true)
						})
					})
			}
		})

		a.libraryAssetStage()
	})
}

func (a *App) filterBar() {
	kinds := []string{
		a.t("library.kind.all"),
		a.t("library.kind.image"),
		a.t("library.kind.video"),
		a.t("library.kind.other"),
	}
	ratings := []string{"0", "★1+", "★2+", "★3+", "★4+", "★5"}
	modes := []string{
		a.t("library.mode.index"),
		a.t("library.mode.symlink"),
		a.t("library.mode.move"),
		a.t("library.mode.copy"),
	}

	fbAttrs := []style.Attr{style.Width(style.Fill), style.Padding(4, 6), style.Gap(8), style.Radius(radiusPanel), style.Align(style.Center)}
	if a.shouldAnimateKey("lib-filter-bar", true) {
		fbAttrs = append(fbAttrs, style.Enter(style.Y(-8), style.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
	}
	advOpenSig := a.wireBool(&a.advancedFilterOpen)
	gui.Row().Key("arc-filter-bar").
		Style(fbAttrs...).
		Children(func() {
			a.arcPillTabs("filter-kind", a.kindFilter, kinds, func(idx int) {
				a.kindFilter = idx
				a.revealGen++
				a.applyFilters()
			})

			gui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				for i, lbl := range ratings {
					idx := i
					if idx == 0 {
						continue
					}
					active := a.minRating == idx
					a.tagChip(fmt.Sprintf("frate-%d", idx), lbl, active).OnClick(func() {
						if a.minRating == idx {
							a.minRating = 0
						} else {
							a.minRating = idx
						}
						a.revealGen++
						a.applyFilters()
					})
				}
			})

			gui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
				gui.Text(a.t("visual.colorFilter")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
				for _, hex := range colorFilterSwatches {
					hx := hex
					col, ok := parseHexColor(hx)
					if !ok {
						continue
					}
					on := strings.EqualFold(a.colorFilter, hx)
					sz := float32(15)
					if on {
						sz = 18
					}
					attrs := []style.Attr{style.Width(sz), style.Height(sz), style.Radius(radiusPill), style.Background(col)}
					if on {
						attrs = append(attrs, style.BorderWidth(2), style.BorderColor(a.pal.ink))
					}
					gui.ButtonBase().Key("fcol-"+hx).
						Style(attrs...).
						Tooltip(hx).
						OnClick(func() { a.setColorFilter(hx) })
				}
				a.toolButton("fbar-sim-img", iconImage, a.t("visual.searchByImage"), a.similarQueryLabel != "").
					Style(style.Padding(4, 9)).
					OnClick(func() { a.searchSimilarByFileDialog() })
			})

			if a.hasActiveFilters() {
				a.toolButton("fbar-clear", iconX, a.t("common.clear"), false).OnClick(func() {
					a.revealGen++
					a.clearFilters()
				})
			}

			gui.Spacer()

			advBtn := gui.ButtonBase().Key("fbar-adv").
				Style(
					style.Padding(5, 10), style.Gap(5), style.Radius(radiusPill), style.Align(style.Center),
					style.Background(func() style.Color {
						if advOpenSig.Get() {
							return a.pal.surfaceActive
						}
						return a.pal.surface
					}),
					style.TextColor(func() style.Color {
						if advOpenSig.Get() {
							return a.pal.ink
						}
						return a.pal.inkSecondary
					}),
					style.BorderWidth(1), style.BorderColor(a.chromeHairline()),
					style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
					gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
				).
				OnClick(func() {
					a.advancedFilterOpen = !a.advancedFilterOpen
					advOpenSig.Set(a.advancedFilterOpen)
				})
			advBtn.Children(func() {
				gui.Icon(iconSliders).Style(style.Width(12), style.Height(12))
				gui.Text(a.t("view.advancedFilter")).Style(style.FontSize(11.5), style.FontWeight(style.Bold), style.SingleLine(true))
			})

			gui.PopoverBase(advBtn, advOpenSig, func(p gui.Element) {
				p.Style(
					style.Width(288), style.Padding(14), style.Radius(radiusPanel),
					style.Background(a.popoverSurface()),
					style.BorderWidth(1), style.BorderColor(a.chromeHairline()),
					style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Color: a.pal.shadowFloating}),
					style.Enter(style.Y(-6), style.Opacity(0)),
					style.Exit(style.Y(-6), style.Opacity(0)),
					gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
				).Children(func() {
					gui.Dynamic(func() {
						a.libRev.Get()
						a.modalRev.Get()
						gui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
							a.sectionLabel(a.t("library.mode"))
							a.arcPillTabs("storage-mode", a.storageMode, modes, func(idx int) {
								a.setStorageMode(idx)
								a.bumpLib()
								a.bumpModal()
							})
						})
					})
				})
			}, gui.Placement{Side: gui.SideBottom, Align: style.End, Offset: 6})
		})
}

func (a *App) batchActionBar() {
	ids := a.selectedAssetIDs()
	bbAttrs := []style.Attr{style.Padding(8, 14), style.Gap(8), style.Radius(radiusPanel), style.Background(a.pal.surface), style.Align(style.Center), style.Wrap(true)}
	if a.shouldAnimateKey("lib-batch-bar", true) {
		bbAttrs = append(bbAttrs, style.Enter(style.Y(-6), style.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
	}
	gui.Row().Key("batch-action-bar").
		Style(bbAttrs...).
		Children(func() {
			gui.Icon(iconCheckSquare).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.ink))
			gui.Textf(a.t("batch.selected"), len(ids)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink))
			gui.Text(a.t("batch.dragHint")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted))

			gui.Spacer()

			a.toolButton("batch-sel-all", nil, a.t("batch.selectAll"), false).OnClick(func() {
				a.selectAllVisible()
				a.bumpLib()
				a.bumpInsp()
			})

			if len(ids) > 0 && len(a.projectList) > 0 {
				gui.PopoverMenuButton(a.t("batch.addToProject"), func(m *gui.Menu) {
					a.styleMenu(m)
					for _, p := range a.projectList {
						proj := p
						a.menuItem(m, iconFolder, proj.Name, "", false).OnClick(func() {
							a.batchReferenceToProject(ids, proj.ID)
						})
					}
				}, a.popoverMenuBtnOpts()).Key("batch-add-proj")
			}

			if len(ids) > 0 && len(a.folders) > 0 {
				gui.PopoverMenuButton(a.t("folder.addTo"), func(m *gui.Menu) {
					a.styleMenu(m)
					for _, f := range a.folders {
						folder := f
						a.menuItem(m, iconFolder, a.folderFullPath(folder.ID), "", false).OnClick(func() {
							a.batchApplyFolder(ids, folder.ID)
						})
					}
				}, a.popoverMenuBtnOpts()).Key("batch-apply-folder")
			}

			if len(ids) > 0 && len(a.tags) > 0 {
				gui.PopoverMenuButton(a.t("batch.applyTag"), func(m *gui.Menu) {
					a.styleMenu(m)
					for _, tg := range a.tags {
						tag := tg
						a.menuItem(m, iconTag, tag.Name, "", false).OnClick(func() {
							a.batchApplyTag(ids, tag.ID)
						})
					}
				}, a.popoverMenuBtnOpts()).Key("batch-apply-tag")
			}

			if len(ids) > 0 {
				gui.PopoverMenuButton(a.t("board.sendTo"), func(m *gui.Menu) {
					a.styleMenu(m)
					a.menuItem(m, iconPlus, a.t("board.sendToNew"), "", false).OnClick(func() {
						a.sendAssetsToNewBoard(ids)
					})
					if len(a.standaloneBoards) > 0 {
						m.Separator()
						for _, sb := range a.standaloneBoards {
							b := sb
							a.menuItem(m, iconBoard, b.Name, "", false).OnClick(func() {
								a.sendAssetsToBoard(ids, b.ID)
							})
						}
					}
				}, a.popoverMenuBtnOpts()).Key("batch-send-board")

				if len(ids) >= 2 {
					a.toolButton("batch-stack-btn", iconLayers, a.t("stack.create"), false).OnClick(func() {
						a.stackSelectedAssets(ids)
					})
				}
				a.toolButton("batch-rename-btn", iconEdit, a.t("rename.batchAction"), false).OnClick(func() {
					a.openRenameModal(ids)
				})
				a.toolButton("batch-export-btn", iconExport, a.t("export.action"), false).OnClick(func() {
					a.openExportModal(ids)
				})
				a.toolButton("batch-copy-files-btn", iconCopy, a.t("clipboard.copyFiles"), false).OnClick(func() {
					a.copySelectedFilesToClipboard(ids)
				})
				a.arcButton("batch-del-btn", a.t("batch.delete"), false).
					Style(style.TextColor(a.pal.danger)).
					OnClick(func() {
						a.batchDeletePrompt(ids)
					})
			}

			a.toolButton("batch-clear", iconX, a.t("batch.clear"), false).OnClick(func() {
				a.clearSelection()
				a.bumpLib()
				a.bumpInsp()
			})
		})
}

func (a *App) libraryEmptyState() {
	empty := gui.Column().Key("lib-empty").Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14), style.Padding(32))
	applyBlurReveal(empty, a.revealGen, 0)
	empty.Children(func() {
		gui.Box().Style(style.Width(56), style.Height(56), style.Radius(radiusPanel), style.Background(a.pal.surface), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			gui.Icon(iconImage).Style(style.Width(24), style.Height(24), style.TextColor(a.pal.inkMuted))
		})
		if a.hasActiveFilters() {
			gui.Text(a.t("library.noMatch")).Style(style.FontSize(15), style.FontWeight(style.Bold))
			a.arcButton("empty-clear", a.t("common.clear"), false).OnClick(func() { a.clearFilters() })
		} else {
			gui.Text(a.t("library.empty")).Style(style.FontSize(16), style.FontWeight(style.Bold))
			gui.Text(a.t("library.emptyHint")).
				Style(style.Width(380), style.TextAlign(style.Center), style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.LineHeight(1.55))
			gui.Row().Style(style.Gap(10), style.Padding(6, 0)).Children(func() {
				a.arcButton("empty-import-files", a.t("library.files"), true).OnClick(func() {
					a.startImport(false)
				})
				a.arcButton("empty-import-folder", a.t("library.folder"), false).OnClick(func() {
					a.startImport(true)
				})
			})
		}
	})
}

func (a *App) syncCardBounds() {
	if a.stageEl.Valid() {
		if sb := a.stageEl.Bounds(); sb.W > 0 && sb.H > 0 {
			a.stageBounds = sb
		}
	}
	if a.cardBounds == nil {
		a.cardBounds = make(map[string]gui.Rect, len(a.cardEls))
	} else {
		for k := range a.cardBounds {
			delete(a.cardBounds, k)
		}
	}
	for id, el := range a.cardEls {
		if el.Valid() {
			b := el.Bounds()
			if b.W > 0 && b.H > 0 {
				a.cardBounds[id] = b
			}
		} else {
			delete(a.cardEls, id)
		}
	}
}

// libraryAssetStage wraps Bento, Waterfall Masonry, and Grid views with
// native rubber-band marquee box selection.
func (a *App) libraryAssetStage() {
	var stageEl gui.Element
	stage := gui.Box().Key("library-stage").
		Ref(&stageEl).
		Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Clip)).
		OnPointer(func(ev gui.PointerEvent) {
			a.libraryMarqueePointer(ev, stageEl)
		}).
		DrawOver(a.paintLibraryMarquee)
	a.stageEl = stageEl
	stageSize := stage.Size()
	gui.Watch(stageSize.Get, func(_, _ gui.Size) {
		if stageEl.Valid() {
			if sb := stageEl.Bounds(); sb.W > 0 && sb.H > 0 {
				a.stageBounds = sb
			}
		}
	})
	stage.Children(func() {
		type stageKey struct {
			empty   bool
			mode    string
			cardSz  int
			gridGap int
			caption bool
		}
		gui.DynamicOn(func() stageKey {
			a.libRev.Get()
			gridGap := 0
			if a.layoutMode == layoutGrid {
				gridGap = int(a.effectiveCardGap())
			}
			return stageKey{
				empty:   len(a.assets) == 0,
				mode:    a.layoutMode,
				cardSz:  int(a.cardSize),
				gridGap: gridGap,
				caption: a.showCardCaption,
			}
		}, func(k stageKey) {
			if k.empty {
				gui.Dynamic(func() {
					a.libRev.Get()
					a.libraryEmptyState()
				})
				return
			}
			switch k.mode {
			case layoutMasonry:
				a.assetMasonry(stageEl)
			case layoutGrid:
				a.assetGrid(stageEl)
			default:
				a.assetBento(stageEl)
			}
		})
	})
}

func (a *App) libraryMarqueePointer(ev gui.PointerEvent, stageEl gui.Element) {
	if stageEl.Valid() {
		a.stageBounds = stageEl.Bounds()
	}
	switch ev.Kind {
	case gui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.syncCardBounds()
		if ev.Mods&gui.Alt == 0 {
			wx := a.stageBounds.X + ev.X
			wy := a.stageBounds.Y + ev.Y
			for _, cb := range a.cardBounds {
				if cb.W > 0 && cb.H > 0 && wx >= cb.X && wx <= cb.X+cb.W && wy >= cb.Y && wy <= cb.Y+cb.H {
					return
				}
			}
		}
		a.marqueeActive = true
		a.marqueeDragging = false
		a.marqueeX0, a.marqueeY0 = ev.X, ev.Y
		a.marqueeX1, a.marqueeY1 = ev.X, ev.Y
		a.marqueeAdditive = ev.Mods&(gui.Shift|gui.Cmd|gui.Ctrl) != 0
		a.marqueeBase = make(map[string]bool, len(a.selectedIDs))
		if a.marqueeAdditive {
			for id := range a.selectedIDs {
				a.marqueeBase[id] = true
			}
		}
	case gui.PointerMove:
		if !a.marqueeActive {
			return
		}
		a.marqueeX1, a.marqueeY1 = ev.X, ev.Y
		dx := a.marqueeX1 - a.marqueeX0
		dy := a.marqueeY1 - a.marqueeY0
		if !a.marqueeDragging && (dx*dx+dy*dy) >= 16 {
			a.marqueeDragging = true
		}
		if a.marqueeDragging {
			a.syncCardBounds()
			a.applyLibraryMarquee()
			if stageEl.Valid() {
				stageEl.Repaint()
			}
			a.bumpLib()
			a.bumpInsp()
		}
	case gui.PointerRelease, gui.PointerCancel:
		if !a.marqueeActive {
			return
		}
		wasDragging := a.marqueeDragging
		a.marqueeActive = false
		a.marqueeDragging = false
		if !wasDragging && !a.marqueeAdditive {
			a.selectedIDs = map[string]bool{}
			a.assetIndex = -1
			a.syncInspectorSelection(false)
			a.bumpLib()
			a.bumpInsp()
		}
		if stageEl.Valid() {
			stageEl.Repaint()
		}
	}
}

func (a *App) applyLibraryMarquee() {
	x0, x1 := a.marqueeX0, a.marqueeX1
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	y0, y1 := a.marqueeY0, a.marqueeY1
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	winBox := gui.Rect{
		X: a.stageBounds.X + x0,
		Y: a.stageBounds.Y + y0,
		W: x1 - x0,
		H: y1 - y0,
	}
	next := make(map[string]bool, len(a.marqueeBase))
	if a.marqueeAdditive {
		for id := range a.marqueeBase {
			next[id] = true
		}
	}
	firstIdx := -1
	for i, asset := range a.assets {
		cb, ok := a.cardBounds[asset.ID]
		if !ok || cb.W <= 0 || cb.H <= 0 {
			continue
		}
		if rectsIntersect(winBox, cb) {
			next[asset.ID] = true
			if firstIdx < 0 {
				firstIdx = i
			}
		}
	}
	a.selectedIDs = next
	if firstIdx >= 0 {
		a.assetIndex = firstIdx
		a.anchorIndex = firstIdx
	} else if len(next) == 0 {
		a.assetIndex = -1
	}
	a.syncInspectorSelection(false)
}

func (a *App) paintLibraryMarquee(p *gui.Painter, r gui.Rect) {
	if !a.marqueeActive || !a.marqueeDragging {
		return
	}
	x0, x1 := a.marqueeX0, a.marqueeX1
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	y0, y1 := a.marqueeY0, a.marqueeY1
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	box := gui.Rect{
		X: r.X + x0,
		Y: r.Y + y0,
		W: x1 - x0,
		H: y1 - y0,
	}
	p.Clip(r, 0, func() {
		fill := style.RGBA(a.pal.controlOn.R, a.pal.controlOn.G, a.pal.controlOn.B, 0.12)
		stroke := style.RGBA(a.pal.controlOn.R, a.pal.controlOn.G, a.pal.controlOn.B, 0.72)
		p.Fill(box, fill, 4)
		p.Border(box, stroke, 1.25, 4)
	})
}

func rectsIntersect(a, b gui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

func (a *App) assetGrid(stageEl gui.Element) {
	if a.assetIndex >= len(a.assets) {
		a.assetIndex = -1
	}
	cellW := float32(a.cardSize)
	cellH := cellW + 38
	if !a.showCardCaption {
		cellH = cellW
	}

	gap := a.effectiveCardGap()
	gv := gui.GridView(func() []model.Asset {
		a.libRev.Get()
		return a.assets
	}, func(it model.Asset) string {
		return it.ID
	}, func(it model.Asset, r gui.ListRow) {
		idx := r.Index()
		gui.Dynamic(func() {
			a.libRev.Get()
			a.assetCard(idx, it, a.isCardSelected(idx, it.ID))
		})
	}).CellSize(cellW, cellH).
		ItemLabel(func(it model.Asset) string {
			return a.assetName(it)
		}).
		Style(style.Gap(gap), style.Grow(1), style.Width(style.Fill))
	gv.Key("asset-grid").TrackScroll(a.gridScroll)

	gui.Watch(gv.Size().Get, func(sz, _ gui.Size) {
		availW := sz.Width
		viewH := sz.Height
		if availW <= 0 && stageEl.Valid() {
			availW = stageEl.Bounds().W
		}
		if viewH <= 0 && stageEl.Valid() {
			viewH = stageEl.Bounds().H
		}
		if availW <= 0 {
			return
		}
		curCols := int((availW + libraryGridFitGap) / (cellW + libraryGridFitGap))
		if curCols < 1 {
			curCols = 1
		}
		if a.gridLastGen == a.layoutGen && a.gridLastCols > 0 && a.gridLastCols != curCols && a.reflowAnchorValid && a.reflowAnchorGen == a.layoutGen {
			if idx := a.findAssetIndex(a.reflowAnchorID); idx >= 0 {
				gv.ScrollTo(idx, gridAlignForOffset(a.reflowAnchorOffsetY, viewH))
				a.gridReflowGrace = 2
			}
		}
		a.gridLastCols = curCols
		a.gridLastGen = a.layoutGen
	})

	gv.OnShortcut(0, gui.KeySpace, func() {
		a.handleSpacePreview()
	})
	gv.OnShortcut(0, gui.KeyDelete, func() {
		ids := a.selectedAssetIDs()
		if len(ids) > 0 {
			a.batchDeletePrompt(ids)
		}
	})
}

func (a *App) findAssetIndex(id string) int {
	if id == "" {
		return -1
	}
	if a.assetIdx != nil {
		if idx, ok := a.assetIdx[id]; ok && idx >= 0 && idx < len(a.assets) && a.assets[idx].ID == id {
			return idx
		}
	}
	for i := range a.assets {
		if a.assets[i].ID == id {
			return i
		}
	}
	return -1
}

func gridAlignForOffset(offsetY, viewH float32) style.Alignment {
	if viewH <= 0 {
		return style.Center
	}
	ratio := offsetY / viewH
	switch {
	case ratio < 0.28:
		return style.Start
	case ratio > 0.68:
		return style.End
	default:
		return style.Center
	}
}

func bentoItemRect(cache *bentoLayoutCache, idx int, gap float32) (float32, float32, bool) {
	if cache == nil || idx < 0 || idx >= cache.count || len(cache.blocks) == 0 {
		return 0, 0, false
	}
	bIdx := sort.Search(len(cache.blocks), func(k int) bool {
		return cache.blocks[k].startIdx+cache.blocks[k].count > idx
	})
	if bIdx >= len(cache.blocks) {
		return 0, 0, false
	}
	blk := cache.blocks[bIdx]
	if idx < blk.startIdx || idx >= blk.startIdx+blk.count {
		return 0, 0, false
	}
	if blk.kind == bentoBlockHero {
		rel := idx - blk.startIdx
		if rel == 0 {
			return libraryScrollTopPad + blk.y, blk.h, true
		}
		sideCols := cache.cols - 2
		if rel <= sideCols {
			return libraryScrollTopPad + blk.y, cache.unitH, true
		}
		return libraryScrollTopPad + blk.y + cache.unitH + gap, cache.unitH, true
	}
	return libraryScrollTopPad + blk.y, blk.h, true
}

func bentoAnchorIndexAtY(cache *bentoLayoutCache, contentY float32) int {
	if cache == nil || len(cache.blocks) == 0 {
		return -1
	}
	localY := contentY - libraryScrollTopPad
	if localY < 0 {
		localY = 0
	}
	bIdx := sort.Search(len(cache.blocks), func(k int) bool {
		return cache.blocks[k].y+cache.blocks[k].h >= localY
	})
	if bIdx >= len(cache.blocks) {
		bIdx = len(cache.blocks) - 1
	}
	return cache.blocks[bIdx].startIdx
}

func masonryItemRect(cache *masonryLayoutCache, idx int) (float32, float32, bool) {
	if cache == nil || idx < 0 || idx >= len(cache.itemY) || idx >= len(cache.itemH) {
		return 0, 0, false
	}
	return libraryScrollTopPad + cache.itemY[idx], cache.itemH[idx], true
}

func masonryAnchorIndexAtY(cache *masonryLayoutCache, contentY float32) int {
	if cache == nil || len(cache.buckets) == 0 {
		return -1
	}
	localY := contentY - libraryScrollTopPad
	if localY < 0 {
		localY = 0
	}
	bestIdx := -1
	bestDist := float32(1e30)
	for _, entries := range cache.buckets {
		if len(entries) == 0 {
			continue
		}
		pos := sort.Search(len(entries), func(k int) bool {
			return entries[k].y+entries[k].h >= localY
		})
		if pos >= len(entries) {
			pos = len(entries) - 1
		}
		ent := entries[pos]
		mid := ent.y + ent.h*0.5
		d := mid - localY
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			bestIdx = ent.index
		}
	}
	return bestIdx
}

// captureScrollAnchor records the clicked asset's current vertical offset inside
// the library viewport so subsequent width reflows (e.g. opening or resizing the
// right Inspector panel) keep the clicked image anchored in place.
func (a *App) captureScrollAnchor(assetID string) {
	a.ensureSignals()
	a.syncCardBounds()
	idx := a.findAssetIndex(assetID)
	if idx < 0 {
		return
	}
	viewH := a.stageBounds.H
	if viewH < 240 {
		viewH = 820
	}
	var (
		offsetY float32
		cardH   float32
		scrollY float32
		found   bool
	)
	switch a.layoutMode {
	case layoutMasonry:
		scrollY = a.masonryScroll.Y()
		if a.masonryCache.gen == a.layoutGen && a.masonryCache.count == len(a.assets) {
			if y, h, ok := masonryItemRect(&a.masonryCache, idx); ok {
				offsetY = y - scrollY
				cardH = h
				found = true
			}
		}
	case layoutGrid:
		if cb, ok := a.cardBounds[assetID]; ok && cb.H > 0 && a.stageBounds.H > 0 {
			offsetY = cb.Y - a.stageBounds.Y
			cardH = cb.H
			found = true
		}
	default:
		scrollY = a.bentoScroll.Y()
		if a.bentoCache.gen == a.layoutGen && a.bentoCache.count == len(a.assets) {
			if y, h, ok := bentoItemRect(&a.bentoCache, idx, 14); ok {
				offsetY = y - scrollY
				cardH = h
				found = true
			}
		}
	}
	if !found {
		if cb, ok := a.cardBounds[assetID]; ok && cb.H > 0 && a.stageBounds.H > 0 {
			offsetY = cb.Y - a.stageBounds.Y
			cardH = cb.H
			found = true
		}
	}
	if !found || offsetY < -cardH || offsetY > viewH {
		offsetY = viewH * 0.32
	}
	a.reflowAnchorID = assetID
	a.reflowAnchorOffsetY = offsetY
	a.reflowAnchorViewH = viewH
	a.reflowAnchorValid = true
	a.reflowAnchorGen = a.layoutGen
	a.reflowLastScrollY = scrollY
}

func (a *App) syncReflowAnchorManualScroll(curScrollY, maxScrollY float32) {
	if !a.reflowAnchorValid {
		a.reflowPending = false
		return
	}
	if a.reflowAnchorGen != a.layoutGen {
		a.reflowAnchorValid = false
		a.reflowPending = false
		return
	}
	diff := curScrollY - a.reflowLastScrollY
	if diff < 0 {
		diff = -diff
	}
	if a.reflowPending {
		clampedAtEnd := maxScrollY >= 0 && curScrollY <= maxScrollY+1 && curScrollY >= maxScrollY-1 && a.reflowLastScrollY > maxScrollY
		if diff <= 2.0 || clampedAtEnd {
			a.reflowPending = false
			a.reflowLastScrollY = curScrollY
		}
		return
	}
	if diff > 2.0 {
		clampedAtEnd := maxScrollY >= 0 && curScrollY <= maxScrollY+1 && curScrollY >= maxScrollY-1 && a.reflowLastScrollY > maxScrollY
		if !clampedAtEnd {
			a.reflowAnchorValid = false
			return
		}
		a.reflowLastScrollY = curScrollY
	}
}

func (a *App) autoCaptureBentoAnchor(scrollY, viewH, gap float32) {
	if scrollY <= 1 && a.assetIndex < 0 {
		return
	}
	if a.assetIndex >= 0 && a.assetIndex < len(a.assets) {
		if y, h, ok := bentoItemRect(&a.bentoCache, a.assetIndex, gap); ok && y+h >= scrollY && y <= scrollY+viewH {
			a.reflowAnchorID = a.assets[a.assetIndex].ID
			a.reflowAnchorOffsetY = y - scrollY
			a.reflowAnchorViewH = viewH
			a.reflowAnchorValid = true
			a.reflowAnchorGen = a.layoutGen
			a.reflowLastScrollY = scrollY
			return
		}
	}
	if scrollY <= 1 {
		return
	}
	if idx := bentoAnchorIndexAtY(&a.bentoCache, scrollY+viewH*0.35); idx >= 0 && idx < len(a.assets) {
		if y, _, ok := bentoItemRect(&a.bentoCache, idx, gap); ok {
			a.reflowAnchorID = a.assets[idx].ID
			a.reflowAnchorOffsetY = y - scrollY
			a.reflowAnchorViewH = viewH
			a.reflowAnchorValid = true
			a.reflowAnchorGen = a.layoutGen
			a.reflowLastScrollY = scrollY
		}
	}
}

func (a *App) applyBentoReflowAnchor(viewH, gap float32) {
	idx := a.findAssetIndex(a.reflowAnchorID)
	if idx < 0 {
		a.reflowAnchorValid = false
		return
	}
	newY, _, ok := bentoItemRect(&a.bentoCache, idx, gap)
	if !ok {
		return
	}
	maxScroll := a.bentoCache.totalH + libraryScrollTopPad + libraryScrollBottomPad - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	targetY := newY - a.reflowAnchorOffsetY
	if targetY < 0 {
		targetY = 0
	} else if targetY > maxScroll {
		targetY = maxScroll
	}
	a.bentoScroll.ScrollTo(0, targetY)
	a.reflowLastScrollY = targetY
	a.reflowPending = true
}

func (a *App) autoCaptureMasonryAnchor(scrollY, viewH float32) {
	if scrollY <= 1 && a.assetIndex < 0 {
		return
	}
	if a.assetIndex >= 0 && a.assetIndex < len(a.assets) {
		if y, h, ok := masonryItemRect(&a.masonryCache, a.assetIndex); ok && y+h >= scrollY && y <= scrollY+viewH {
			a.reflowAnchorID = a.assets[a.assetIndex].ID
			a.reflowAnchorOffsetY = y - scrollY
			a.reflowAnchorViewH = viewH
			a.reflowAnchorValid = true
			a.reflowAnchorGen = a.layoutGen
			a.reflowLastScrollY = scrollY
			return
		}
	}
	if scrollY <= 1 {
		return
	}
	if idx := masonryAnchorIndexAtY(&a.masonryCache, scrollY+viewH*0.35); idx >= 0 && idx < len(a.assets) {
		if y, _, ok := masonryItemRect(&a.masonryCache, idx); ok {
			a.reflowAnchorID = a.assets[idx].ID
			a.reflowAnchorOffsetY = y - scrollY
			a.reflowAnchorViewH = viewH
			a.reflowAnchorValid = true
			a.reflowAnchorGen = a.layoutGen
			a.reflowLastScrollY = scrollY
		}
	}
}

func (a *App) applyMasonryReflowAnchor(viewH float32) {
	idx := a.findAssetIndex(a.reflowAnchorID)
	if idx < 0 {
		a.reflowAnchorValid = false
		return
	}
	newY, _, ok := masonryItemRect(&a.masonryCache, idx)
	if !ok {
		return
	}
	maxScroll := a.masonryCache.maxH + libraryScrollTopPad + libraryScrollBottomPad - viewH
	if maxScroll < 0 {
		maxScroll = 0
	}
	targetY := newY - a.reflowAnchorOffsetY
	if targetY < 0 {
		targetY = 0
	} else if targetY > maxScroll {
		targetY = maxScroll
	}
	a.masonryScroll.ScrollTo(0, targetY)
	a.reflowLastScrollY = targetY
	a.reflowPending = true
}

func (a *App) bindAssetShortcuts(el gui.Element) {
	el.OnShortcut(0, gui.KeySpace, func() {
		a.handleSpacePreview()
	})
	el.OnShortcut(0, gui.KeyDelete, func() {
		ids := a.selectedAssetIDs()
		if len(ids) > 0 {
			a.batchDeletePrompt(ids)
		}
	})
}

// assetMasonry renders a multi-column waterfall masonry layout
// preserving each asset's natural aspect ratio in balanced shortest-column order,
// with cached prefix-sum geometry and O(log N) binary search viewport culling.
func (a *App) assetMasonry(stageEl gui.Element) {
	a.ensureSignals()
	if a.assetIndex >= len(a.assets) {
		a.assetIndex = -1
	}
	scroll := smoothScrollView(a.masonryScroll).Key("asset-masonry").Style(style.Grow(1), style.Width(style.Fill))
	a.bindAssetShortcuts(scroll)
	scrollSize := settledSize(scroll)
	var lastRenderedY float32
	scrollYSig := a.settledScrollY(a.masonryScroll, &lastRenderedY, 240)

	scroll.Children(func() {
		gui.Dynamic(func() {
			a.libRev.Get()
			sz := scrollSize.Get()
			availW := sz.Width
			if availW < 240 && a.stageBounds.W >= 240 {
				availW = a.stageBounds.W
			}
			if availW < 240 {
				availW = 780
			}
			viewH := sz.Height
			if viewH < 240 && a.stageBounds.H >= 240 {
				viewH = a.stageBounds.H
			}
			if viewH < 240 {
				viewH = 820
			}
			scrollY := scrollYSig.Get()
			if a.reflowPending {
				scrollY = a.reflowLastScrollY
			}

			gap := a.effectiveCardGap()
			cellW := float32(a.cardSize)
			cols := int((availW + gap) / (cellW + gap))
			if cols < 2 {
				if availW < 360 {
					cols = 1
				} else {
					cols = 2
				}
			}
			if cols > 6 {
				cols = 6
			}
			colW := (availW - float32(cols-1)*gap) / float32(cols)
			if colW < 120 {
				colW = 120
			}
			var capH float32 = 36
			if !a.showCardCaption {
				capH = 0
			}

			if a.masonryCache.gen != a.layoutGen ||
				a.masonryCache.count != len(a.assets) ||
				a.masonryCache.cols != cols ||
				a.masonryCache.colW != colW ||
				a.masonryCache.capH != capH ||
				a.masonryCache.gap != gap {
				isReflow := a.masonryCache.gen == a.layoutGen &&
					a.masonryCache.count == len(a.assets) &&
					a.masonryCache.cols > 0
				if isReflow && !a.reflowAnchorValid {
					a.autoCaptureMasonryAnchor(scrollY, viewH)
				}
				buckets := make([][]masonryEntry, cols)
				colHeights := make([]float32, cols)
				itemY := make([]float32, len(a.assets))
				itemH := make([]float32, len(a.assets))
				estPerCol := len(a.assets)/cols + 1
				for col := 0; col < cols; col++ {
					buckets[col] = make([]masonryEntry, 0, estPerCol)
				}
				for i, asset := range a.assets {
					ratio := float32(0.82)
					if asset.Width > 0 && asset.Height > 0 {
						ratio = float32(asset.Height) / float32(asset.Width)
					} else {
						presets := [...]float32{0.72, 1.15, 0.92, 1.28, 0.78}
						ratio = presets[i%len(presets)]
					}
					if ratio < 0.55 {
						ratio = 0.55
					} else if ratio > 1.85 {
						ratio = 1.85
					}
					h := colW*ratio + capH
					best := 0
					for k := 1; k < cols; k++ {
						if colHeights[k] < colHeights[best] {
							best = k
						}
					}
					y := colHeights[best]
					itemY[i] = y
					itemH[i] = h
					buckets[best] = append(buckets[best], masonryEntry{index: i, y: y, h: h})
					colHeights[best] = y + h + gap
				}
				var maxH float32
				for _, ch := range colHeights {
					h := ch
					if h > gap {
						h -= gap
					}
					if h > maxH {
						maxH = h
					}
				}
				a.masonryCache = masonryLayoutCache{
					gen:        a.layoutGen,
					count:      len(a.assets),
					cols:       cols,
					colW:       colW,
					capH:       capH,
					gap:        gap,
					buckets:    buckets,
					colHeights: colHeights,
					itemY:      itemY,
					itemH:      itemH,
					maxH:       maxH,
				}
				if isReflow && a.reflowAnchorValid {
					a.applyMasonryReflowAnchor(viewH)
					scrollY = a.reflowLastScrollY
				}
			}
			lastRenderedY = scrollY

			const overscan float32 = 720
			minY := scrollY - overscan
			maxY := scrollY + viewH + overscan

			buckets := a.masonryCache.buckets
			colHeights := a.masonryCache.colHeights

			pt, pr, pb, pl := a.galleryEdgePad()
			gui.Row().Style(style.Width(style.Fill), style.Padding(pt, pr, pb, pl), style.Gap(gap), style.Align(style.Start)).Children(func() {
				for col := 0; col < cols; col++ {
					entries := buckets[col]
					totalH := colHeights[col]
					if totalH > gap {
						totalH -= gap
					}
					gui.Column().Key(fmt.Sprintf("mcol-%d", col)).Style(style.Grow(1), style.Gap(gap)).Children(func() {
						if len(entries) == 0 {
							return
						}
						firstVis := sort.Search(len(entries), func(idx int) bool {
							return entries[idx].y+entries[idx].h >= minY
						})
						if firstVis >= len(entries) || entries[firstVis].y > maxY {
							gui.Box().Style(style.Width(style.Fill), style.Height(totalH))
							return
						}
						afterLast := sort.Search(len(entries)-firstVis, func(offset int) bool {
							return entries[firstVis+offset].y > maxY
						})
						lastVis := firstVis + afterLast - 1
						if lastVis < firstVis {
							lastVis = firstVis
						}

						if topPad := entries[firstVis].y - gap; topPad > 0 {
							gui.Box().Style(style.Width(style.Fill), style.Height(topPad))
						}
						for idx := firstVis; idx <= lastVis; idx++ {
							ent := entries[idx]
							asset := a.assets[ent.index]
							gui.Box().Key("mwrap-"+asset.ID).Style(style.Width(style.Fill), style.Height(ent.h)).Children(func() {
								a.assetCard(ent.index, asset, a.isCardSelected(ent.index, asset.ID))
							})
						}
						lastEnt := entries[lastVis]
						if botPad := totalH - (lastEnt.y + lastEnt.h) - gap; botPad > 0 {
							gui.Box().Style(style.Width(style.Fill), style.Height(botPad))
						}
					})
				}
			})
		})
	})
}

// assetBento renders an editorial Arc UI Bento grid with alternating 2x2 hero
// blocks and wide accent rows, using cached block geometry, O(log N) binary
// search, and a SINGLE topPad + SINGLE botPad spacer for 250k+ asset scale.
func (a *App) assetBento(stageEl gui.Element) {
	a.ensureSignals()
	if a.assetIndex >= len(a.assets) {
		a.assetIndex = -1
	}
	scroll := smoothScrollView(a.bentoScroll).Key("asset-bento").Style(style.Grow(1), style.Width(style.Fill))
	a.bindAssetShortcuts(scroll)
	scrollSize := settledSize(scroll)
	var lastRenderedY float32
	scrollYSig := a.settledScrollY(a.bentoScroll, &lastRenderedY, 240)

	scroll.Children(func() {
		gui.Dynamic(func() {
			a.libRev.Get()
			sz := scrollSize.Get()
			availW := sz.Width
			if availW < 240 && a.stageBounds.W >= 240 {
				availW = a.stageBounds.W
			}
			if availW < 240 {
				availW = 780
			}
			viewH := sz.Height
			if viewH < 240 && a.stageBounds.H >= 240 {
				viewH = a.stageBounds.H
			}
			if viewH < 240 {
				viewH = 820
			}
			scrollY := scrollYSig.Get()
			if a.reflowPending {
				scrollY = a.reflowLastScrollY
			}

			gap := a.effectiveCardGap()
			cellW := float32(a.cardSize)
			cols := int((availW + gap) / (cellW + gap))
			if cols < 2 {
				cols = 2
			}
			if cols > 5 {
				cols = 5
			}
			var capH float32 = 34
			if !a.showCardCaption {
				capH = 0
			}
			unitH := cellW*0.86 + capH
			if unitH < 150 {
				unitH = 150
			}
			if unitH > 290 {
				unitH = 290
			}

			if a.bentoCache.gen != a.layoutGen ||
				a.bentoCache.count != len(a.assets) ||
				a.bentoCache.cols != cols ||
				a.bentoCache.unitH != unitH ||
				a.bentoCache.gap != gap {
				isReflow := a.bentoCache.gen == a.layoutGen &&
					a.bentoCache.count == len(a.assets) &&
					a.bentoCache.cols > 0
				if isReflow && !a.reflowAnchorValid {
					a.autoCaptureBentoAnchor(scrollY, viewH, gap)
				}
				n := len(a.assets)
				blocks := make([]bentoBlock, 0, n/cols+2)
				i := 0
				blockIdx := 0
				var curY float32 = 0
				sideCols := cols - 2
				heroBlockSize := 1 + sideCols*2
				wideRowSize := cols - 1

				for i < n {
					rem := n - i
					if cols >= 3 && rem >= heroBlockSize && blockIdx%2 == 0 {
						heroH := unitH*2 + gap
						blocks = append(blocks, bentoBlock{
							kind:     bentoBlockHero,
							blockIdx: blockIdx,
							startIdx: i,
							count:    heroBlockSize,
							heroLeft: (blockIdx/2)%2 == 0,
							y:        curY,
							h:        heroH,
						})
						curY += heroH + gap
						i += heroBlockSize
						blockIdx++
						continue
					}
					if cols >= 3 && rem >= wideRowSize && rem != cols {
						widePos := 0
						if blockIdx%2 == 1 {
							widePos = wideRowSize - 1
						}
						blocks = append(blocks, bentoBlock{
							kind:     bentoBlockWide,
							blockIdx: blockIdx,
							startIdx: i,
							count:    wideRowSize,
							widePos:  widePos,
							y:        curY,
							h:        unitH,
						})
						curY += unitH + gap
						i += wideRowSize
						blockIdx++
						continue
					}
					take := min(rem, cols)
					blocks = append(blocks, bentoBlock{
						kind:     bentoBlockRow,
						blockIdx: blockIdx,
						startIdx: i,
						count:    take,
						y:        curY,
						h:        unitH,
					})
					curY += unitH + gap
					i += take
					blockIdx++
				}
				totalH := curY
				if totalH > gap {
					totalH -= gap
				}
				a.bentoCache = bentoLayoutCache{
					gen:    a.layoutGen,
					count:  n,
					cols:   cols,
					unitH:  unitH,
					gap:    gap,
					blocks: blocks,
					totalH: totalH,
				}
				if isReflow && a.reflowAnchorValid {
					a.applyBentoReflowAnchor(viewH, gap)
					scrollY = a.reflowLastScrollY
				}
			}
			lastRenderedY = scrollY

			const overscan float32 = 720
			minY := scrollY - overscan
			maxY := scrollY + viewH + overscan

			blocks := a.bentoCache.blocks
			totalH := a.bentoCache.totalH
			sideCols := cols - 2

			pt, pr, pb, pl := a.galleryEdgePad()
			gui.Column().Style(style.Width(style.Fill), style.Padding(pt, pr, pb, pl), style.Gap(gap)).Children(func() {
				if len(blocks) == 0 {
					return
				}
				firstVis := sort.Search(len(blocks), func(idx int) bool {
					return blocks[idx].y+blocks[idx].h >= minY
				})
				if firstVis >= len(blocks) || blocks[firstVis].y > maxY {
					gui.Box().Style(style.Width(style.Fill), style.Height(totalH))
					return
				}
				afterLast := sort.Search(len(blocks)-firstVis, func(offset int) bool {
					return blocks[firstVis+offset].y > maxY
				})
				lastVis := firstVis + afterLast - 1
				if lastVis < firstVis {
					lastVis = firstVis
				}

				if topPad := blocks[firstVis].y - gap; topPad > 0 {
					gui.Box().Key("bento-top-pad").Style(style.Width(style.Fill), style.Height(topPad))
				}

				for bIdx := firstVis; bIdx <= lastVis; bIdx++ {
					blk := blocks[bIdx]
					switch blk.kind {
					case bentoBlockHero:
						heroIdx := blk.startIdx
						heroH := blk.h
						renderHero := func() {
							gui.Box().Style(style.Grow(2), style.Height(heroH)).Children(func() {
								a.assetCard(heroIdx, a.assets[heroIdx], a.isCardSelected(heroIdx, a.assets[heroIdx].ID))
							})
						}
						renderSide := func() {
							gui.Column().Style(style.Grow(float32(sideCols)), style.Height(heroH), style.Gap(gap)).Children(func() {
								gui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Gap(gap)).Children(func() {
									for k := 0; k < sideCols; k++ {
										idx := heroIdx + 1 + k
										gui.Box().Style(style.Grow(1), style.Height(style.Fill)).Children(func() {
											a.assetCard(idx, a.assets[idx], a.isCardSelected(idx, a.assets[idx].ID))
										})
									}
								})
								gui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Gap(gap)).Children(func() {
									for k := 0; k < sideCols; k++ {
										idx := heroIdx + 1 + sideCols + k
										gui.Box().Style(style.Grow(1), style.Height(style.Fill)).Children(func() {
											a.assetCard(idx, a.assets[idx], a.isCardSelected(idx, a.assets[idx].ID))
										})
									}
								})
							})
						}
						gui.Row().Key(fmt.Sprintf("bento-blk-%d", blk.blockIdx)).Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
							if blk.heroLeft {
								renderHero()
								renderSide()
							} else {
								renderSide()
								renderHero()
							}
						})

					case bentoBlockWide:
						start := blk.startIdx
						gui.Row().Key(fmt.Sprintf("bento-wide-%d", blk.blockIdx)).Style(style.Width(style.Fill), style.Height(blk.h), style.Gap(gap)).Children(func() {
							for k := 0; k < blk.count; k++ {
								idx := start + k
								span := float32(1)
								if k == blk.widePos {
									span = 2
								}
								gui.Box().Style(style.Grow(span), style.Height(style.Fill)).Children(func() {
									a.assetCard(idx, a.assets[idx], a.isCardSelected(idx, a.assets[idx].ID))
								})
							}
						})

					case bentoBlockRow:
						start := blk.startIdx
						take := blk.count
						gui.Row().Key(fmt.Sprintf("bento-row-%d", blk.blockIdx)).Style(style.Width(style.Fill), style.Height(blk.h), style.Gap(gap)).Children(func() {
							usedSpan := 0
							for k := 0; k < take; k++ {
								idx := start + k
								span := 1
								if take == 1 && cols >= 3 {
									span = 2
								}
								usedSpan += span
								gui.Box().Style(style.Grow(float32(span)), style.Height(style.Fill)).Children(func() {
									a.assetCard(idx, a.assets[idx], a.isCardSelected(idx, a.assets[idx].ID))
								})
							}
							if usedSpan < cols {
								gui.Box().Style(style.Grow(float32(cols - usedSpan)))
							}
						})
					}
				}

				lastBlk := blocks[lastVis]
				if botPad := totalH - (lastBlk.y + lastBlk.h) - gap; botPad > 0 {
					gui.Box().Key("bento-bot-pad").Style(style.Width(style.Fill), style.Height(botPad))
				}
			})
		})
	})
}

// assetCard is a pure monochrome frameless Arc UI card:
// - Staggered blur-in reveal (4px -> 0px, 35ms stagger, easeArcEnter)
// - Hover lift (-3px, springGentle), image subtle scale (1.04x), shadow lift
// - Active press scale (0.985, springResponsive)
// - Full-bleed edge-to-edge rounded artwork, zero borders, zero blue
func (a *App) assetCard(index int, asset model.Asset, selected bool) {
	c := gui.Current()
	name := a.assetName(asset)
	ext := a.assetExt(asset)

	hovered := gui.NewSignal(false)
	dragging := gui.NewSignal(false)
	dragIDs := a.dragIDsFor(asset.ID)

	cardR := a.effectiveCardRadius()
	tightGap := a.effectiveCardGap() < 4
	baseBg := a.pal.surface
	baseShadow := a.pal.shadowResting
	raisedShadow := a.pal.shadowRaised
	shadowBlur := float32(14)
	shadowY := float32(4)
	hoverLiftY := float32(-3)
	if tightGap {
		baseShadow = style.Transparent
		raisedShadow = style.Transparent
		shadowBlur = 0
		shadowY = 0
		hoverLiftY = 0
	}
	if selected {
		baseBg = a.pal.surfaceMuted
		baseShadow = raisedShadow
		hoverLiftY = 0
	}

	var card gui.Element
	card = gui.ButtonBase().Key("card-"+asset.ID).
		Style(
			style.Direction(style.Vertical), style.Width(style.Fill), style.Height(style.Fill), style.Radius(cardR), style.Overflow(style.Clip),
			style.Background(baseBg),
			style.Shadow(style.BoxShadow{X: 0, Y: shadowY, Blur: shadowBlur, Color: baseShadow}),
			style.Opacity(func() float32 {
				if dragging.Get() {
					return 0.24
				}
				return 1
			}),
			style.Scale(func() float32 {
				if dragging.Get() {
					bounds := card.Bounds()
					maxDim := max(bounds.W, bounds.H)
					targetSize := float32(58.0)
					if len(dragIDs) > 1 {
						targetSize = 72.0
					}
					dragScale := float32(0.32)
					if maxDim > 0 {
						dragScale = targetSize / maxDim
						if dragScale < 0.16 {
							dragScale = 0.16
						} else if dragScale > 0.48 {
							dragScale = 0.48
						}
					}
					return dragScale
				}
				return 1
			}),
			style.Hover(
				style.Background(a.pal.surfaceMuted),
				style.Y(hoverLiftY),
				style.Shadow(style.BoxShadow{X: 0, Y: shadowY, Blur: shadowBlur, Color: raisedShadow}),
			),
			style.Pressed(
				style.Background(a.pal.surfaceActive),
				style.Scale(0.985),
			),
			gui.Animate(&gui.Transition{Animation: springGentle, Colors: true, Shadow: true, Pose: true, Opacity: true}),
		).
		Drag(assetBatchDrag{IDs: dragIDs}).
		OnHover(hovered.Set).
		OnDragging(func(on bool) {
			dragging.Set(on)
			if on {
				a.activeDragLeadID = asset.ID
				a.activeDragIDs = a.dragIDsFor(asset.ID)
			} else if a.activeDragLeadID == asset.ID {
				a.activeDragLeadID = ""
				a.activeDragIDs = nil
			}
		}).
		Label(name)
	a.cardEls[asset.ID] = card

	card.PopoverMenu(func(m *gui.Menu) {
		a.styleMenu(m)
		batchIDs := a.dragIDsFor(asset.ID)
		multi := len(batchIDs) > 1
		stackCount := 0
		if a.openStackID == "" && asset.StackID != "" {
			stackCount = a.stackVisibleCounts[asset.StackID]
		}
		if stackCount >= 2 {
			stID := asset.StackID
			a.menuItem(m, iconLayoutBento, fmt.Sprintf(a.t("stack.expand"), stackCount), "", false).OnClick(func() {
				a.openStackView(stID)
				a.bumpLib()
			})
			a.menuItem(m, iconX, a.t("stack.ungroup"), "", false).OnClick(func() {
				a.ungroupStack(stID)
			})
			m.Separator()
		} else if a.openStackID != "" && asset.StackID == a.openStackID {
			stID := asset.StackID
			if st, ok := a.stackByID[stID]; ok && st.CoverID != asset.ID {
				a.menuItem(m, iconImage, a.t("stack.setCover"), "", false).OnClick(func() {
					a.setStackCover(stID, asset.ID)
				})
			}
			a.menuItem(m, iconX, a.t("stack.removeAsset"), "", false).OnClick(func() {
				a.removeFromStack([]string{asset.ID})
			})
			a.menuItem(m, iconX, a.t("stack.ungroup"), "", false).OnClick(func() {
				a.ungroupStack(stID)
			})
			m.Separator()
		}
		if multi {
			a.menuItem(m, iconLayoutBento, fmt.Sprintf("%s (%d)", a.t("stack.create"), len(batchIDs)), a.shortcutLabel("stack_assets"), false).OnClick(func() {
				a.stackSelectedAssets(batchIDs)
			})
		}
		if !multi {
			if u := normalizeWebURL(asset.SourceURL); u != "" {
				a.menuItem(m, iconLink, a.t("webimport.openPage"), "", false).OnClick(func() {
					c.OpenURL(u)
				})
			}
			a.menuItem(m, iconMaximize, a.t("library.fullView"), "", false).OnClick(func() {
				a.openPreview(asset)
				a.bumpUI()
			})
			a.menuItem(m, iconEye, a.t("library.preview"), a.shortcutLabel("quick_look"), false).OnClick(func() {
				a.openQuickLook(asset)
				a.bumpModal()
			})
		}
		if len(a.projectList) > 0 {
			addProjTitle := a.t("library.addToProject")
			if multi {
				addProjTitle = fmt.Sprintf("%s (%d)", addProjTitle, len(batchIDs))
			}
			a.menuSub(m, iconFolder, addProjTitle, func(sm *gui.Menu) {
				for _, p := range a.projectList {
					proj := p
					a.menuItem(sm, iconFolder, proj.Name, "", false).OnClick(func() {
						if multi {
							a.batchReferenceToProject(batchIDs, proj.ID)
						} else {
							a.referenceAssetToProject(asset.ID, proj.ID)
						}
					})
				}
			})
		}
		if len(a.folders) > 0 {
			addFolderTitle := a.t("folder.addTo")
			if multi {
				addFolderTitle = fmt.Sprintf("%s (%d)", addFolderTitle, len(batchIDs))
			}
			a.menuSub(m, iconFolder, addFolderTitle, func(sm *gui.Menu) {
				for _, f := range a.folders {
					folder := f
					lbl := a.folderFullPath(folder.ID)
					if multi {
						a.menuItem(sm, iconFolder, lbl, "", false).OnClick(func() {
							a.batchApplyFolder(batchIDs, folder.ID)
						})
					} else {
						has := a.hasFolder(asset.ID, folder.ID)
						a.menuRadio(sm, lbl, has).OnClick(func() {
							a.setAssetFolderFast(asset.ID, folder.ID, !has)
						})
					}
				}
			})
		}
		if multi && len(a.tags) > 0 {
			a.menuSub(m, iconTag, fmt.Sprintf("%s (%d)", a.t("batch.applyTag"), len(batchIDs)), func(sm *gui.Menu) {
				for _, tg := range a.tags {
					tag := tg
					a.menuItem(sm, iconTag, tag.Name, "", false).OnClick(func() {
						a.batchApplyTag(batchIDs, tag.ID)
					})
				}
			})
		}
		targetIDs := []string{asset.ID}
		boardMenuTitle := a.t("board.sendTo")
		if multi {
			targetIDs = batchIDs
			boardMenuTitle = fmt.Sprintf("%s (%d)", a.t("board.sendTo"), len(batchIDs))
		}
		a.menuSub(m, iconBoard, boardMenuTitle, func(sm *gui.Menu) {
			a.menuItem(sm, iconPlus, a.t("board.sendToNew"), "", false).OnClick(func() {
				a.sendAssetsToNewBoard(targetIDs)
			})
			if len(a.standaloneBoards) > 0 {
				sm.Separator()
				for _, sb := range a.standaloneBoards {
					b := sb
					a.menuItem(sm, iconBoard, b.Name, "", false).OnClick(func() {
						a.sendAssetsToBoard(targetIDs, b.ID)
					})
				}
			}
		})
		if !multi {
			a.menuSub(m, iconSparkle, a.t("library.rating"), func(sm *gui.Menu) {
				for r := 0; r <= 5; r++ {
					rating := r
					lbl := "0"
					if rating > 0 {
						lbl = strings.Repeat("★", rating)
					}
					a.menuRadio(sm, lbl, asset.Rating == rating).OnClick(func() {
						a.setAssetRatingFast(asset.ID, rating)
						a.bumpLib()
						a.bumpInsp()
					})
				}
			})
			m.Separator()
			if !asset.Missing && asset.Path != "" {
				a.menuItem(m, iconExternal, a.t("common.openFile"), "", false).OnClick(func() {
					_ = openLocalFile(asset.Path)
				})
				a.menuItem(m, iconFolder, a.t("common.revealFile"), "", false).OnClick(func() {
					_ = revealLocalFile(asset.Path)
				})
			}
			a.menuItem(m, iconCopy, a.t("common.copyPath"), "", false).OnClick(func() {
				c.Clipboard().SetText(asset.Path)
				a.notify(a.t("common.copied"))
			})
			if asset.Missing {
				a.menuItem(m, iconLink, a.t("inspector.relinkFile"), "", false).OnClick(func() {
					a.relinkMissing(false)
				})
				a.menuItem(m, iconFolder, a.t("inspector.relink"), "", false).OnClick(func() {
					a.relinkMissing(true)
				})
			}
		}
		m.Separator()
		if !multi && model.MediaKind(asset.Mime) == model.MediaImage && !asset.Missing {
			a.menuItem(m, iconPalette, a.t("visual.findSimilar"), "", false).OnClick(func() {
				a.searchSimilarByAsset(asset)
			})
		}
		layaLabel := a.t("laya.classify")
		layaIDs := []string{asset.ID}
		if multi {
			layaLabel = fmt.Sprintf("%s (%d)", a.t("laya.classify"), len(batchIDs))
			layaIDs = batchIDs
		}
		a.menuItem(m, iconSparkle, layaLabel, "", false).OnClick(func() {
			a.classifyAssetsWithLaya(layaIDs)
		})
		if a.plugins != nil {
			hook := "context_menu"
			if multi {
				hook = "batch_action"
			}
			if plugs := a.plugins.ForHook(hook); len(plugs) > 0 {
				a.menuSub(m, iconSliders, a.t("plugins.menu"), func(sm *gui.Menu) {
					for _, inst := range plugs {
						pl := inst
						a.menuItem(sm, iconSparkle, pl.Manifest.Name, "", false).OnClick(func() {
							a.runPlugin(pl.Manifest.ID, hook, layaIDs)
						})
					}
				})
			}
		}
		m.Separator()
		a.menuSub(m, iconChecker, a.t("view.thumbBg"), func(sm *gui.Menu) {
			a.menuRadio(sm, a.t("view.thumbBgNone"), a.thumbBg == "").OnClick(func() {
				a.setThumbBg("")
				a.bumpLib()
			})
			sm.Separator()
			a.menuRadio(sm, a.t("view.thumbBgBlack"), a.thumbBg == "black").OnClick(func() {
				a.setThumbBg("black")
				a.bumpLib()
			})
			a.menuRadio(sm, a.t("view.thumbBgGray"), a.thumbBg == "gray").OnClick(func() {
				a.setThumbBg("gray")
				a.bumpLib()
			})
			a.menuRadio(sm, a.t("view.thumbBgWhite"), a.thumbBg == "white").OnClick(func() {
				a.setThumbBg("white")
				a.bumpLib()
			})
			a.menuRadio(sm, a.t("view.thumbBgChecker"), a.thumbBg == "checker").OnClick(func() {
				a.setThumbBg("checker")
				a.bumpLib()
			})
		})
		grayMark := ""
		if a.grayscalePreview {
			grayMark = "✓ "
		}
		a.menuItem(m, iconContrast, grayMark+a.t("view.grayscale"), a.shortcutLabel("grayscale"), false).OnClick(func() {
			a.grayscalePreview = !a.grayscalePreview
			a.syncConfigFromState()
			a.bumpLib()
		})
		m.Separator()
		if multi {
			a.menuItem(m, iconEdit, fmt.Sprintf("%s (%d)", a.t("rename.batchAction"), len(batchIDs)), a.shortcutLabel("batch_rename"), false).OnClick(func() {
				a.openRenameModal(batchIDs)
			})
			a.menuItem(m, iconExport, fmt.Sprintf("%s (%d)", a.t("export.action"), len(batchIDs)), "", false).OnClick(func() {
				a.openExportModal(batchIDs)
			})
			a.menuItem(m, iconCopy, fmt.Sprintf("%s (%d)", a.t("clipboard.copyFiles"), len(batchIDs)), a.shortcutLabel("copy_files"), false).OnClick(func() {
				a.copySelectedFilesToClipboard(batchIDs)
			})
			m.Separator()
			a.menuItem(m, iconTrash, fmt.Sprintf("%s (%d)", a.t("batch.delete"), len(batchIDs)), a.shortcutLabel("delete_asset"), true).OnClick(func() {
				a.batchDeletePrompt(batchIDs)
			})
		} else {
			a.menuItem(m, iconEdit, a.t("rename.action"), a.shortcutLabel("batch_rename"), false).OnClick(func() {
				a.openRenameModal([]string{asset.ID})
			})
			a.menuItem(m, iconExport, a.t("export.action"), "", false).OnClick(func() {
				a.openExportModal([]string{asset.ID})
			})
			if !asset.Missing && asset.Path != "" {
				a.menuItem(m, iconCopy, a.t("clipboard.copyFiles"), a.shortcutLabel("copy_files"), false).OnClick(func() {
					a.copySelectedFilesToClipboard([]string{asset.ID})
				})
			}
			m.Separator()
			a.menuItem(m, iconTrash, a.t("library.delete"), a.shortcutLabel("delete_asset"), true).OnClick(func() {
				a.deleteAssetPrompt(asset)
			})
		}
	})

	openCardAsset := func() {
		a.lastCardClickID = ""
		a.selectCard(index, 0)
		if u := normalizeWebURL(asset.SourceURL); asset.IsBookmark && u != "" {
			c.OpenURL(u)
		} else {
			a.openPreview(asset)
		}
		a.bumpUI()
	}
	card.OnClick(func() {
		mods := c.Modifiers()
		now := time.Now()
		alreadySoleSelected := !a.multiSelectMode && mods == 0 && a.assetIndex == index && len(a.selectedIDs) == 1 && a.selectedIDs[asset.ID]
		if alreadySoleSelected || (mods == 0 && !a.multiSelectMode && a.lastCardClickID == asset.ID && now.Sub(a.lastCardClickAt) <= 450*time.Millisecond) {
			openCardAsset()
			return
		}
		a.lastCardClickID = asset.ID
		a.lastCardClickAt = now
		a.selectCard(index, mods)
		a.bumpLib()
		a.bumpInsp()
	})
	card.OnPointer(func(ev gui.PointerEvent) {
		if ev.Kind == gui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
			openCardAsset()
		}
	})

	if len(a.assets) <= 250 && a.shouldRevealCard(a.revealGen, asset.ID) {
		stagger := time.Duration(min(index, 6)) * arcStaggerItem
		applyCardBlurFade(card, cardRevealKey{gen: a.revealGen, id: asset.ID}, stagger)
	}

	bmSig := a.cardBitmapSignal(asset)
	card.Children(func() {
		// Full-bleed edge-to-edge media slot with thumbnail background, optional grayscale & stack badge.
		mediaBox := gui.Box().Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Clip), style.Align(style.Center), style.Justify(style.Center))
		a.applyThumbBg(mediaBox, a.pal.surfaceMuted, 10)
		mediaBox.Children(func() {
			gui.Dynamic(func() {
				if bm := bmSig.Get(); bm != nil {
					gui.Image(bm).
						Fit(gui.Cover).
						Grayscale(a.grayscalePreview).
						Style(
							style.Width(style.Fill), style.Height(style.Fill),
							style.Scale(func() float32 {
								if hovered.Get() {
									if selected {
										return 1.03
									}
									return 1.04
								}
								return 1
							}),
							gui.Animate(&gui.Transition{Animation: springGentle, Pose: true}),
						)
				} else if isTextSnippetExt(ext) {
					snippet := a.cachedTextSnippet(asset.Path)
					gui.Column().
						Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 12, 10, 12), style.Gap(6), style.Background(a.pal.surface), style.BorderWidth(1), style.BorderColor(a.chromeHairline())).
						Children(func() {
							gui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Align(style.Center)).Children(func() {
								gui.Icon(iconFileText).Style(style.Width(12), style.Height(12), style.TextColor(style.Hex("#38BDF8")))
								gui.Text(ext).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(style.Hex("#38BDF8")), style.SingleLine(true))
							})
							gui.Text(a.assetName(asset)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink), style.SingleLine(true))
							if snippet != "" {
								gui.Text(snippet).
									Style(style.FontSize(10.5), style.TextColor(a.pal.inkMuted), style.LineHeight(1.45), style.Grow(1))
							}
						})
				} else {
					gui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
						ic := iconFile
						switch {
						case model.IsFont(asset.Mime, asset.Path):
							ic = iconType
						case model.IsAudio(asset.Mime, asset.Path):
							ic = iconMusic
						case model.IsPDF(asset.Mime, asset.Path):
							ic = iconFileText
						case model.MediaKind(asset.Mime) == model.MediaVideo:
							ic = iconVideo
						case model.MediaKind(asset.Mime) == model.MediaImage:
							ic = iconImage
						}
						gui.Icon(ic).Style(style.Width(24), style.Height(24), style.TextColor(a.pal.inkFaint))
						gui.Text(ext).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(a.pal.inkMuted))
					})
				}
			})

			// Multi-select stacked drag bundle indicator directly on the dragged miniature.
			gui.Show(func() bool { return dragging.Get() && len(dragIDs) > 1 }, func() {
				const invScale float32 = 2.2
				gui.Box().
					Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(cardR), style.BorderWidth(2.5*invScale), style.BorderColor(style.Hex("#FF5C33")))
				gui.Row().
					Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(4*invScale, 9*invScale), style.Radius(radiusPill), style.Background(style.Hex("#FF5C33")), style.Align(style.Center), style.Justify(style.Center)).
					Children(func() {
						gui.Textf("%d", len(dragIDs)).
							Style(style.FontSize(12*invScale), style.FontWeight(style.Bold), style.TextColor(style.Hex("#FFFFFF")), style.SingleLine(true))
					})
			})

			// Floating selection check badge when caption strip is hidden.
			if !a.showCardCaption && (selected || a.multiSelectMode) {
				chkBg := style.RGBA(24, 24, 27, 0.72)
				if selected {
					chkBg = a.pal.controlOn
				}
				gui.ButtonBase().Key("card-chk-"+asset.ID).
					Style(style.Position(style.Absolute), style.Top(8), style.Left(8), style.Width(18), style.Height(18), style.Radius(radiusPill), style.Background(chkBg), style.Align(style.Center), style.Justify(style.Center)).
					OnClick(func() {
						a.toggleCardSelection(index)
						a.bumpLib()
						a.bumpInsp()
					}).
					Children(func() {
						if selected {
							gui.Icon(iconCheck).Style(style.Width(10), style.Height(10), style.TextColor(a.pal.controlGlyph))
						}
					})
			}

			// Web Bookmark floating domain badge (bottom-left).
			if asset.IsBookmark && asset.SourceURL != "" {
				host := shortWebHost(asset.SourceURL)
				if host == "" {
					host = a.t("webimport.badge")
				}
				gui.Row().
					Style(style.Position(style.Absolute), style.Bottom(8), style.Left(8), style.Padding(3, 8), style.Gap(4), style.Radius(radiusPill), style.Background(style.RGBA(18, 18, 22, 0.84)), style.Align(style.Center)).
					Children(func() {
						gui.Icon(iconGlobe).Style(style.Width(11), style.Height(11), style.TextColor(style.Hex("#FAFAFA")))
						gui.Text(host).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(style.Hex("#FAFAFA")), style.SingleLine(true), style.MaxWidth(130))
					})
			}

			// Collapsed Asset Stack floating version-count pill.
			if a.openStackID == "" && asset.StackID != "" {
				if cnt := a.stackVisibleCounts[asset.StackID]; cnt >= 2 {
					stID := asset.StackID
					gui.ButtonBase().Key("stack-badge-"+asset.ID).
						Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(3, 8), style.Gap(4), style.Radius(radiusPill), style.Background(style.RGBA(18, 18, 22, 0.82)), style.Align(style.Center)).
						Tooltip(fmt.Sprintf(a.t("stack.expand"), cnt)).
						OnClick(func() {
							a.openStackView(stID)
							a.bumpLib()
						}).
						Children(func() {
							gui.Icon(iconLayers).Style(style.Width(11), style.Height(11), style.TextColor(style.Hex("#FAFAFA")))
							gui.Textf("%d", cnt).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Hex("#FAFAFA")), style.SingleLine(true))
						})
				}
			}
		})

		// Clean frameless caption strip.
		if a.showCardCaption {
			gui.Row().Style(style.Width(style.Fill), style.Padding(8, 11), style.Gap(6), style.Align(style.Center)).Children(func() {
				if selected || a.multiSelectMode {
					chkBg := a.pal.surfaceActive
					if selected {
						chkBg = a.pal.controlOn
					}
					gui.ButtonBase().Key("card-chk-"+asset.ID).
						Style(style.Width(16), style.Height(16), style.Radius(radiusPill), style.Background(chkBg), style.Align(style.Center), style.Justify(style.Center)).
						OnClick(func() {
							a.toggleCardSelection(index)
							a.bumpLib()
							a.bumpInsp()
						}).
						Children(func() {
							if selected {
								gui.Icon(iconCheck).Style(style.Width(10), style.Height(10), style.TextColor(a.pal.controlGlyph))
							}
						})
				}
				gui.Text(name).Style(style.Grow(1), style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink), style.SingleLine(true))
				if asset.Missing {
					gui.Text(a.t("library.missing")).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(a.pal.danger), style.SingleLine(true))
				} else if model.MediaKind(asset.Mime) == model.MediaVideo {
					vidLbl := "▶ " + ext
					if asset.Duration > 0 {
						vidLbl = "▶ " + formatDuration(asset.Duration)
					}
					gui.Text(vidLbl).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(a.pal.inkSecondary), style.SingleLine(true))
				} else if a.showCardRating && asset.Rating > 0 {
					gui.Textf("★%d", asset.Rating).Style(style.FontSize(11), style.TextColor(a.pal.inkSecondary), style.SingleLine(true))
				} else if a.showCardExt {
					gui.Text(ext).Style(style.FontSize(10), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
				}
			})
		}
	})
}

func (a *App) inspector() {
	c := gui.Current()
	asset, ok := a.selectedAsset()
	if a.previewOpen {
		if pv, exists := a.assetByID[a.previewAssetID]; exists {
			asset = pv
			ok = true
		}
	}
	a.syncInspectorSelection(false)

	gui.Column().Key("arc-inspector").
		Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip), style.Background(a.pal.surface)).
		Children(func() {
			if !ok {
				gui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(24), style.Gap(12)).Children(func() {
					gui.Box().Style(style.Width(46), style.Height(46), style.Radius(radiusControl), style.Background(a.pal.surfaceMuted), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						gui.Icon(iconPanelRight).Style(style.Width(20), style.Height(20), style.TextColor(a.pal.inkMuted))
					})
					gui.Text(a.t("inspector.none")).
						Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.TextAlign(style.Center), style.LineHeight(1.55))
				})
			} else {
				// Top Info / Similar segmented tab switcher + dismiss X button.
				gui.Row().Style(style.Width(style.Fill), style.Padding(10, 12, 6, 14), style.Align(style.Center)).Children(func() {
					gui.Box().Style(style.Width(28), style.Height(28))
					gui.Spacer()
					a.arcPillTabs("insp-mode-tabs", a.inspectorTab, []string{
						a.t("inspector.tabInfo"),
						a.t("inspector.tabSimilar"),
					}, func(idx int) {
						a.inspectorTab = idx
						if idx == 1 {
							a.ensureInspectorSimilar(asset)
						}
						a.bumpInsp()
					})
					gui.Spacer()
					a.iconButton("insp-close-x", iconX, a.t("common.close"), false).
						Style(style.Width(28), style.Height(28)).
						OnClick(func() {
							if a.previewOpen {
								a.inspectorOpen = false
								a.bumpUI()
							} else {
								a.clearSelection()
								a.assetIndex = -1
								a.syncInspectorSelection(false)
								a.bumpLib()
								a.bumpInsp()
							}
						})
				})

				if a.inspectorTab == 1 {
					a.ensureInspectorSimilar(asset)
					smoothScrollView(nil).Key("insp-sim-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
						gui.Column().Style(style.Width(style.Fill), style.Padding(10, 14, 16, 14), style.Gap(12)).Children(func() {
							gui.Textf(a.t("inspector.similarLike"), a.assetName(asset)).
								Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.SingleLine(true))
							if len(a.inspectorSimilar) == 0 {
								gui.Box().Style(style.Width(style.Fill), style.Padding(24, 12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									gui.Text(a.t("inspector.similarNone")).Style(style.FontSize(12), style.TextColor(a.pal.inkMuted), style.TextAlign(style.Center))
								})
							} else {
								for rowStart := 0; rowStart < len(a.inspectorSimilar); rowStart += 2 {
									gui.Row().Key(fmt.Sprintf("sim-row-%d", rowStart)).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
										for col := 0; col < 2; col++ {
											idx := rowStart + col
											if idx >= len(a.inspectorSimilar) {
												gui.Box().Style(style.Grow(1))
												continue
											}
											m := a.inspectorSimilar[idx]
											hit := m.Asset
											hitSig := a.cardBitmapSignal(hit)
											btn := gui.ButtonBase().Key("sim-hit-"+hit.ID).
												Style(style.Grow(1), style.Height(124), style.Radius(radiusControl), style.Overflow(style.Clip), style.Background(a.pal.surfaceRaised)).
												Tooltip(fmt.Sprintf("%s (%.0f%%)", a.assetName(hit), m.Similarity*100)).
												OnClick(func() {
													a.openPreview(hit)
													a.bumpUI()
												})
											btn.Children(func() {
												gui.Dynamic(func() {
													if bm := hitSig.Get(); bm != nil {
														gui.Image(bm).Fit(gui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
													} else {
														gui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
															gui.Text(a.assetExt(hit)).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted))
														})
													}
												})
											})
										}
									})
								}
							}
						})
					})
				} else {
					hairline := style.RGBA(255, 255, 255, 0.06)
					swatchBorder := style.RGBA(255, 255, 255, 0.16)
					dangerHover := style.RGBA(224, 122, 122, 0.14)
					if !a.dark {
						hairline = style.RGBA(0, 0, 0, 0.07)
						swatchBorder = style.RGBA(0, 0, 0, 0.12)
						dangerHover = style.RGBA(185, 28, 28, 0.10)
					}
					inspectorCard := func(key string, gap float32, fn func()) {
						gui.Column().Key(key).
							Style(style.Width(style.Fill), style.Padding(12), style.Gap(gap), style.Radius(radiusControl), style.Background(a.pal.surfaceRaised), style.BorderWidth(1), style.BorderColor(hairline)).
							Children(fn)
					}
					detailRow := func(label, value string) {
						gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							gui.Text(label).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
							gui.Spacer()
							gui.Text(value).Style(style.FontSize(11), style.TextColor(a.pal.ink), style.SingleLine(true), style.MinWidth(0))
						})
					}

					fileMenuOpenSig := a.wireBool(&a.inspFileMenuOpen)
					ratingSig := a.wireInt(&a.inspectorRating)
					quickTagSig := a.wireString(&a.quickTagName)
					if a.inspectorMetaID != asset.ID {
						a.inspectorMetaID = asset.ID
						a.inspectorNotes = asset.Notes
						a.inspectorSrcURL = asset.SourceURL
						a.inspectorSrcTitle = asset.SourceTitle
						a.syncFieldsToSignals()
					}
					notesSig := a.wireString(&a.inspectorNotes)
					srcTitleSig := a.wireString(&a.inspectorSrcTitle)
					srcURLSig := a.wireString(&a.inspectorSrcURL)

					smoothScrollView(nil).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
						body := gui.Column().Key("insp-body-"+asset.ID).Style(style.Padding(8, 14, 16, 14), style.Gap(10))
						if a.shouldAnimateKey("insp-body", asset.ID) {
							applyBlurReveal(body, asset.ID, 0)
						}
						body.Children(func() {
							if !a.previewOpen {
								heroTip := a.t("library.fullView")
								if asset.IsBookmark && normalizeWebURL(asset.SourceURL) != "" {
									heroTip = a.t("webimport.openPage")
								}
								maxW := a.inspectorWidth - 28
								if maxW < 180 {
									maxW = 240
								}
								const maxH float32 = 250
								bm := a.requestCardBitmap(asset)
								var natW, natH float32
								if bm != nil {
									if bw, bh := bm.Size(); bw > 0 && bh > 0 {
										natW, natH = float32(bw), float32(bh)
									}
								}
								if (natW <= 0 || natH <= 0) && asset.Width > 0 && asset.Height > 0 {
									natW, natH = float32(asset.Width), float32(asset.Height)
								}
								dispW, dispH := maxW, float32(168)
								if natW > 0 && natH > 0 {
									scale := min(maxW/natW, maxH/natH)
									dispW = natW * scale
									dispH = natH * scale
									if dispW < 72 {
										dispW = 72
									}
									if dispH < 72 {
										dispH = 72
									}
								}
								gui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(2, 0, 2, 0)).Children(func() {
									hero := gui.ButtonBase().Key("insp-hero-"+asset.ID).
										Style(
											style.Width(dispW), style.Height(dispH),
											style.Radius(10), style.Overflow(style.Clip),
											style.BorderWidth(1), style.BorderColor(hairline),
											style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: a.pal.shadowResting}),
											style.Align(style.Center), style.Justify(style.Center),
											style.Hover(style.Scale(1.02)),
											style.Pressed(style.Scale(0.985)),
											gui.Animate(&gui.Transition{Animation: springGentle, Pose: true}),
										).
										Label(a.t("library.fullView")).
										Tooltip(heroTip).
										OnClick(func() {
											if u := normalizeWebURL(asset.SourceURL); asset.IsBookmark && u != "" {
												c.OpenURL(u)
											} else {
												a.openPreview(asset)
												a.bumpUI()
											}
										})
									a.applyThumbBg(hero, a.pal.surfaceRaised, 10)
									hero.Children(func() {
										if bm != nil {
											gui.Image(bm).Fit(gui.Cover).Grayscale(a.grayscalePreview).Style(style.Width(style.Fill), style.Height(style.Fill))
										} else {
											gui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
												ic := iconFile
												switch model.MediaKind(asset.Mime) {
												case model.MediaVideo:
													ic = iconVideo
												case model.MediaImage:
													ic = iconImage
												}
												gui.Icon(ic).Style(style.Width(28), style.Height(28), style.TextColor(a.pal.inkFaint))
												gui.Text(a.assetExt(asset)).Style(style.FontWeight(style.Bold), style.TextColor(a.pal.inkMuted))
											})
										}
									})
								})
							}

							// Title + compact Rename/Export actions + quiet metadata chain.
							gui.Column().Style(style.Width(style.Fill), style.Gap(3), style.Padding(2, 2, 0, 2)).Children(func() {
								gui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
									gui.Text(a.assetName(asset)).
										Style(style.FontSize(14), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0), style.Grow(1)).
										Tooltip(a.assetName(asset))
									a.iconButton("insp-rename-btn", iconEdit, a.t("rename.action")+" (F2)", false).
										Style(style.Width(28), style.Height(28)).
										OnClick(func() {
											a.openRenameModal([]string{asset.ID})
										})
									a.iconButton("insp-export-btn", iconExport, a.t("export.action"), false).
										Style(style.Width(28), style.Height(28)).
										OnClick(func() {
											a.openExportModal([]string{asset.ID})
										})
								})
								parts := []string{a.assetExt(asset), a.modeLabel(asset.StorageMode)}
								if asset.Width > 0 && asset.Height > 0 {
									parts = append(parts, fmt.Sprintf("%d × %d", asset.Width, asset.Height))
								}
								gui.Text(strings.Join(parts, "  ·  ")).
									Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true), style.MinWidth(0))
							})

							// Consolidated click-to-toggle file actions button.
							trigger := gui.ButtonBase().Key("insp-file-act-btn-"+asset.ID).
								Style(
									style.Width(style.Fill), style.Height(34), style.Padding(0, 12), style.Gap(8),
									style.Radius(radiusControl), style.Align(style.Center),
									style.BorderWidth(1), style.BorderColor(hairline),
									style.Background(func() style.Color {
										if fileMenuOpenSig.Get() {
											return a.pal.surfaceMuted
										}
										return a.pal.surfaceRaised
									}),
									style.TextColor(a.pal.ink),
									style.Hover(style.Background(a.pal.surfaceMuted)),
									style.Pressed(style.Background(a.pal.surfaceActive)),
									gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
								).
								Label(a.t("inspector.fileActions")).
								OnClick(func() {
									a.inspFileMenuOpen = !a.inspFileMenuOpen
									fileMenuOpenSig.Set(a.inspFileMenuOpen)
								})
							trigger.Children(func() {
								gui.Icon(iconExternal).Style(style.Width(14), style.Height(14), style.TextColor(a.pal.inkSecondary))
								gui.Text(a.t("inspector.fileActions")).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
								gui.Spacer()
								gui.Icon(iconChevronDown).Style(
									style.Width(13), style.Height(13), style.TextColor(a.pal.inkMuted),
									style.Rotate(func() float32 {
										if fileMenuOpenSig.Get() {
											return 180
										}
										return 0
									}),
									gui.Animate(&gui.Transition{Animation: springSnappy, Pose: true}),
								)
							})

							gui.PopoverBase(trigger, fileMenuOpenSig, func(p gui.Element) {
								p.Style(
									style.Padding(4), style.Radius(radiusControl),
									style.Background(a.popoverSurface()),
									style.BorderWidth(1), style.BorderColor(swatchBorder),
									style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: 0, Color: a.pal.shadowFloating}),
									style.Enter(style.Y(-4), style.Opacity(0)),
									style.Exit(style.Y(-4), style.Opacity(0)),
									gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
								).Children(func() {
									gui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
										menuRow := func(key string, ic *gui.SVG, label string, onClick func()) {
											gui.ButtonBase().Key(key).
												Style(
													style.Width(style.Fill), style.Height(30), style.Padding(0, 10), style.Gap(8),
													style.Radius(radiusControl-3), style.Align(style.Center),
													style.Background(style.Transparent), style.TextColor(a.pal.inkSecondary),
													style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
													style.Pressed(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink)),
													gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
												).
												Label(label).
												OnClick(func() {
													a.inspFileMenuOpen = false
													fileMenuOpenSig.Set(false)
													onClick()
												}).
												Children(func() {
													gui.Icon(ic).Style(style.Width(14), style.Height(14))
													gui.Text(label).Style(style.FontSize(12), style.SingleLine(true))
												})
										}
										if u := normalizeWebURL(asset.SourceURL); u != "" {
											menuRow("insp-open-web", iconGlobe, a.t("webimport.openPage"), func() {
												c.OpenURL(u)
											})
											menuRow("insp-copy-web", iconLink, a.t("webimport.copyURL"), func() {
												c.Clipboard().SetText(u)
												a.notify(a.t("common.copied"))
											})
										}
										if !asset.Missing && asset.Path != "" {
											menuRow("insp-open-btn", iconExternal, a.t("common.openFile"), func() {
												_ = openLocalFile(asset.Path)
											})
											menuRow("insp-reveal-btn", iconFolder, a.t("common.revealFile"), func() {
												_ = revealLocalFile(asset.Path)
											})
										}
										menuRow("insp-copy-path", iconCopy, a.t("common.copyPath"), func() {
											c.Clipboard().SetText(asset.Path)
											a.notify(a.t("common.copied"))
										})
										if !asset.Missing && asset.Path != "" {
											menuRow("insp-copy-file", iconFile, a.t("clipboard.copyFiles"), func() {
												a.copySelectedFilesToClipboard([]string{asset.ID})
											})
										}
									})
								})
							}, gui.Placement{Side: gui.SideBottom, Align: style.Start, Offset: 4, MatchWidth: true})

							// Extracted 5-color OKLab dominant palette bar.
							if len(asset.Palette) > 0 {
								gui.Row().Key("insp-pal-bar-"+asset.ID).
									Style(style.Width(style.Fill), style.Padding(7, 10), style.Gap(6), style.Radius(radiusControl), style.Background(a.pal.surfaceRaised), style.BorderWidth(1), style.BorderColor(hairline), style.Align(style.Center)).
									Children(func() {
										gui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
											for i, pc := range asset.Palette {
												hex := pc.Hex
												col, ok := parseHexColor(hex)
												if !ok {
													continue
												}
												gui.ButtonBase().Key(fmt.Sprintf("insp-pal-%s-%d", asset.ID, i)).
													Style(style.Width(18), style.Height(18), style.Radius(radiusPill), style.Background(col), style.BorderWidth(1), style.BorderColor(swatchBorder)).
													Tooltip(fmt.Sprintf(a.t("visual.copyHex"), hex)).
													OnClick(func() {
														c.Clipboard().SetText(hex)
														a.notify(fmt.Sprintf("%s %s", a.t("common.copied"), hex))
													}).
													ContextMenu(func(m *gui.Menu) {
														a.styleMenu(m)
														m.Item(a.t("visual.searchColor")).OnClick(func() {
															a.setColorFilter(hex)
														})
													})
											}
										})
										gui.Spacer()
										a.iconButton("insp-pal-search", iconPalette, a.t("visual.searchColor"), strings.EqualFold(a.colorFilter, asset.Palette[0].Hex)).
											Style(style.Width(26), style.Height(26)).
											OnClick(func() { a.setColorFilter(asset.Palette[0].Hex) })
										if model.MediaKind(asset.Mime) == model.MediaImage && !asset.Missing {
											a.iconButton("insp-sim-btn", iconImage, a.t("visual.findSimilar"), false).
												Style(style.Width(26), style.Height(26)).
												OnClick(func() { a.searchSimilarByAsset(asset) })
										}
									})
							}

							// Missing file alert & relink CTAs.
							if asset.Missing {
								gui.Column().Style(style.Width(style.Fill), style.Padding(12), style.Gap(8), style.Radius(radiusControl), style.Background(a.pal.surfaceRaised), style.BorderWidth(1), style.BorderColor(dangerHover)).Children(func() {
									gui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
										gui.Icon(iconAlert).Style(style.Width(14), style.Height(14), style.TextColor(a.pal.danger))
										gui.Text(a.t("library.missing")).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.danger))
									})
									gui.Row().Style(style.Gap(6)).Children(func() {
										a.arcButton("insp-relink-file", a.t("inspector.relinkFile"), false).Style(style.Grow(1)).OnClick(func() {
											a.relinkMissing(false)
										})
										a.arcButton("insp-relink-dir", a.t("inspector.relink"), true).Style(style.Grow(1)).OnClick(func() {
											a.relinkMissing(true)
										})
									})
								})
							}

							// Card 1: Rating, Folders & Tags grouped cleanly.
							inspectorCard("insp-card-org-"+asset.ID, 10, func() {
								gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
									a.sectionLabel(a.t("library.rating"))
									gui.Spacer()
									gui.Rating(ratingSig, 5).Key("rating-" + asset.ID).OnChange(func() {
										a.setAssetRatingFast(asset.ID, ratingSig.Peek())
										a.bumpLib()
										a.bumpInsp()
									})
								})
								if len(a.folders) > 0 || len(a.assetFolders[asset.ID]) > 0 {
									gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))
									gui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
										ownedFolders := map[string]bool{}
										appliedFolders := a.assetFolders[asset.ID]
										for _, f := range appliedFolders {
											ownedFolders[f.ID] = true
										}
										var availFolders []model.Folder
										for _, f := range a.folders {
											if !ownedFolders[f.ID] {
												availFolders = append(availFolders, f)
											}
										}
										gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
											a.sectionLabel(a.t("inspector.folders"))
											gui.Spacer()
											if len(availFolders) > 0 {
												gui.ButtonBase().Key("insp-add-folder-pop-"+asset.ID).
													Style(
														style.Width(24), style.Height(24),
														style.Radius(7), style.Align(style.Center), style.Justify(style.Center),
														style.Background(style.Transparent), style.TextColor(a.pal.inkMuted),
														style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
														style.Pressed(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
														gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
													).
													Label(a.t("inspector.addFolder")).
													Tooltip(a.t("inspector.addFolder")).
													PopoverMenuButton(func(m *gui.Menu) {
														a.styleMenu(m)
														for _, cand := range availFolders {
															f := cand
															m.Item(a.folderFullPath(f.ID)).OnClick(func() {
																a.setAssetFolderFast(asset.ID, f.ID, true)
															})
														}
													}).
													Children(func() {
														gui.Icon(iconPlus).Style(style.Width(13), style.Height(13))
													})
											}
										})
										if len(appliedFolders) > 0 {
											gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
												for _, folder := range appliedFolders {
													f := folder
													a.tintedFolderChip("insp-folder-"+asset.ID+"-"+f.ID, f, func() {
														a.setAssetFolderFast(asset.ID, f.ID, false)
													})
												}
											})
										} else {
											gui.Text(a.t("inspector.noFolders")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted))
										}
									})
								}
								gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(hairline))
								gui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
									owned := map[string]bool{}
									applied := a.assetTags[asset.ID]
									for _, tg := range applied {
										owned[tg.ID] = true
									}
									var available []model.Tag
									for _, tg := range a.tags {
										if !owned[tg.ID] {
											available = append(available, tg)
										}
									}
									gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
										a.sectionLabel(a.t("library.tags"))
										gui.Spacer()
										if len(available) > 0 {
											gui.ButtonBase().Key("insp-add-tag-pop-"+asset.ID).
												Style(
													style.Width(24), style.Height(24),
													style.Radius(7), style.Align(style.Center), style.Justify(style.Center),
													style.Background(style.Transparent), style.TextColor(a.pal.inkMuted),
													style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
													style.Pressed(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
													gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
												).
												Label(a.t("inspector.addTag")).
												Tooltip(a.t("inspector.addTag")).
												PopoverMenuButton(func(m *gui.Menu) {
													a.styleMenu(m)
													for _, cand := range available {
														tg := cand
														m.Item(tg.Name).OnClick(func() {
															a.setAssetTagFast(asset.ID, tg.ID, true)
															a.bumpNav()
															a.bumpInsp()
														})
													}
												}).
												Children(func() {
													gui.Icon(iconPlus).Style(style.Width(13), style.Height(13))
												})
										}
									})
									if len(applied) > 0 {
										gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
											for _, tag := range applied {
												tg := tag
												a.tintedTagChip("insp-tag-"+asset.ID+"-"+tg.ID, tg, func() {
													a.setAssetTagFast(asset.ID, tg.ID, false)
													a.bumpNav()
													a.bumpInsp()
												})
											}
										})
									}
									gui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
										gui.TextInput(quickTagSig).
											Placeholder(a.t("inspector.quickTag")).
											OnSubmit(func() {
												a.quickAddAssetTag(asset.ID)
												quickTagSig.Set(a.quickTagName)
												a.bumpNav()
												a.bumpInsp()
											}).Key("insp-quick-tag").
											Style(style.Background(a.pal.surface), style.Grow(1))

										a.iconButton("insp-quick-tag-add", iconPlus, a.t("tag.create"), false).
											Style(style.Width(28), style.Height(28)).
											OnClick(func() {
												a.quickAddAssetTag(asset.ID)
												quickTagSig.Set(a.quickTagName)
												a.bumpNav()
												a.bumpInsp()
											})
										a.iconButton("insp-laya-btn", iconSparkle, a.t("laya.classify"), false).
											Style(style.Width(28), style.Height(28)).
											OnClick(func() {
												a.classifyAssetsWithLaya([]string{asset.ID})
											})
									})
									if sugs := a.layaSuggestions[asset.ID]; len(sugs) > 0 {
										gui.Column().Style(style.Width(style.Fill), style.Gap(5), style.Padding(2, 0, 0, 0)).Children(func() {
											gui.Text(a.t("laya.suggestions")).Style(style.FontSize(10), style.TextColor(a.pal.inkMuted))
											gui.Row().Style(style.Gap(5), style.Wrap(true)).Children(func() {
												for _, sg := range sugs {
													sug := sg
													lbl := fmt.Sprintf("+ %s %.0f%%", sug.Tag.Name, sug.Probability*100)
													a.toolButton("laya-sug-"+asset.ID+"-"+sug.Tag.ID, nil, lbl, false).
														Style(style.Padding(3, 8), style.BorderWidth(1), style.BorderColor(a.pal.controlOn)).
														OnClick(func() {
															a.applyLayaSuggestion(asset.ID, sug.Tag.ID)
															a.bumpNav()
															a.bumpInsp()
														})
												}
											})
										})
									}
								})
							})

							// Card 2: Editable notes, source title & full source URL.
							saveInspectorMeta := func() {
								if _, err := a.lib.UpdateAssetMeta(asset.ID, a.inspectorNotes, a.inspectorSrcURL, a.inspectorSrcTitle); err == nil {
									a.reload()
									a.notify(a.t("inspector.metaSaved"))
								}
							}
							inspectorCard("insp-card-meta-"+asset.ID, 8, func() {
								gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
									a.sectionLabel(a.t("inspector.notes"))
									gui.Spacer()
									gui.Show(func() bool {
										return notesSig.Get() != asset.Notes || srcURLSig.Get() != asset.SourceURL || srcTitleSig.Get() != asset.SourceTitle
									}, func() {
										a.toolButton("insp-save-meta", iconCheck, a.t("inspector.saveMeta"), true).
											Style(style.Padding(3, 8)).
											OnClick(saveInspectorMeta)
									})
								})
								gui.TextInput(notesSig).
									Placeholder(a.t("inspector.notesPlaceholder")).
									OnSubmit(saveInspectorMeta).Key("insp-notes-"+asset.ID).
									Style(style.Background(a.pal.surface), style.Width(style.Fill))

								gui.TextInput(srcTitleSig).
									Placeholder(a.t("inspector.sourceTitle")).
									OnSubmit(saveInspectorMeta).Key("insp-srctitle-"+asset.ID).
									Style(style.Background(a.pal.surface), style.Width(style.Fill))

								gui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
									gui.TextInput(srcURLSig).
										Placeholder(a.t("inspector.source")).
										OnSubmit(saveInspectorMeta).Key("insp-srcurl-"+asset.ID).
										Style(style.Background(a.pal.surface), style.Grow(1))

									gui.Dynamic(func() {
										uStr := strings.TrimSpace(srcURLSig.Get())
										if uStr != "" {
											a.iconButton("insp-copy-url", iconCopy, a.t("common.copy"), false).
												Style(style.Width(28), style.Height(28)).
												OnClick(func() {
													c.Clipboard().SetText(uStr)
													a.notify(a.t("common.copied"))
												})
										}
										if openURL := normalizeWebURL(uStr); openURL != "" {
											a.iconButton("insp-open-url", iconExternal, a.t("webimport.openPage"), false).
												Style(style.Width(28), style.Height(28)).
												OnClick(func() {
													c.OpenURL(openURL)
												})
										}
									})
								})
							})

							// Card 3: Used in Projects.
							inspectorCard("insp-card-proj-"+asset.ID, 8, func() {
								gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
									a.sectionLabel(a.t("inspector.usedIn"))
									if a.inspectorPlaces > 0 {
										gui.Textf("· %d", a.inspectorPlaces).
											Style(style.FontSize(10), style.TextColor(a.pal.inkMuted)).
											Tooltip(fmt.Sprintf(a.t("inspector.placements"), a.inspectorPlaces))
									}
									gui.Spacer()
									if len(a.projectList) > 0 {
										gui.PopoverMenuButton("+ "+a.t("library.addToProject"), func(m *gui.Menu) {
											a.styleMenu(m)
											for _, p := range a.projectList {
												proj := p
												a.menuItem(m, iconFolder, proj.Name, "", false).OnClick(func() {
													a.referenceAssetToProject(asset.ID, proj.ID)
												})
											}
										}, a.popoverMenuBtnOpts()).Key("insp-add-proj").
											Style(style.Padding(3, 8), style.FontSize(11))
									}
								})
								if len(a.inspectorProjects) == 0 {
									gui.Text(a.t("inspector.usedNone")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted))
								} else {
									gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Wrap(true)).Children(func() {
										for _, p := range a.inspectorProjects {
											proj := p
											a.tagChip("insp-used-"+proj.ID, proj.Name, true).OnClick(func() {
												a.openProject(proj.ID)
											})
										}
									})
								}
							})

							// Card 4: Compact key-value file details + single-line clickable path.
							inspectorCard("insp-card-details-"+asset.ID, 6, func() {
								a.sectionLabel(a.t("inspector.details"))
								if asset.Width > 0 && asset.Height > 0 {
									detailRow(a.t("inspector.dimensions"), fmt.Sprintf("%d × %d px", asset.Width, asset.Height))
									detailRow(a.t("inspector.aspect"), aspectRatioLabel(asset.Width, asset.Height))
								}
								if a.inspectorFileSize > 0 {
									detailRow(a.t("inspector.size"), formatBytes(a.inspectorFileSize))
								}
								if asset.Mime != "" {
									detailRow(a.t("library.mime"), asset.Mime)
								}
								if len(asset.Hash) >= 12 {
									detailRow(a.t("inspector.hash"), asset.Hash[:12]+"…")
								}
								if !asset.CreatedAt.IsZero() {
									detailRow(a.t("inspector.added"), asset.CreatedAt.Local().Format("2006-01-02 15:04"))
								}
								if asset.Path != "" {
									gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(2, 0, 2, 0), style.Background(hairline))
									gui.ButtonBase().Key("insp-path-copy-"+asset.ID).
										Style(
											style.Width(style.Fill), style.Padding(4, 6), style.Gap(6), style.Radius(radiusControl-4), style.Align(style.Center),
											style.Background(style.Transparent),
											style.Hover(style.Background(a.pal.surfaceMuted)),
											gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
										).
										Tooltip(asset.Path + " — " + a.t("common.copyPath")).
										OnClick(func() {
											c.Clipboard().SetText(asset.Path)
											a.notify(a.t("common.copied"))
										}).
										Children(func() {
											gui.Icon(iconFolder).Style(style.Width(12), style.Height(12), style.TextColor(a.pal.inkMuted))
											gui.Text(asset.Path).Style(style.FontSize(10), style.TextColor(a.pal.inkMuted), style.SingleLine(true), style.MinWidth(0), style.Grow(1))
										})
								}
							})

							// Quiet destructive delete button.
							gui.ButtonBase().Key("insp-delete").
								Style(
									style.Width(style.Fill), style.Height(34), style.Gap(6), style.Radius(radiusControl),
									style.Align(style.Center), style.Justify(style.Center),
									style.BorderWidth(1), style.BorderColor(hairline),
									style.Background(a.pal.surfaceRaised), style.TextColor(a.pal.danger),
									style.Hover(style.Background(dangerHover)),
									style.Pressed(style.Background(dangerHover)),
									gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
								).
								Label(a.t("library.delete")).
								OnClick(func() { a.deleteAssetPrompt(asset) }).
								Children(func() {
									gui.Icon(iconTrash).Style(style.Width(13), style.Height(13))
									gui.Text(a.t("library.delete")).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
								})
						})
					})
				}
			}

			// Bottom footer bar inside the Inspector panel with collapse button.
			gui.Row().
				Style(style.Height(42), style.Padding(0, 10), style.Align(style.Center)).
				Children(func() {
					gui.Spacer()
					if a.inspectorOpen {
						a.iconButton("insp-collapse-btn", iconPanelRight, a.t("inspector.toggle"), false).OnClick(func() {
							a.inspectorOpen = false
							a.bumpUI()
						})
					}
				})
		})
}

func isTextSnippetExt(ext string) bool {
	switch strings.ToUpper(strings.TrimSpace(ext)) {
	case "MD", "MARKDOWN", "TXT":
		return true
	}
	return false
}

func (a *App) cachedTextSnippet(path string) string {
	if path == "" {
		return ""
	}
	if a.mdSnippets == nil {
		a.mdSnippets = map[string]string{}
	}
	if s, ok := a.mdSnippets[path]; ok {
		return s
	}
	var snippet string
	if f, err := os.Open(path); err == nil {
		raw, _ := io.ReadAll(io.LimitReader(f, 512))
		_ = f.Close()
		var lines []string
		for _, ln := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			ln = strings.TrimSpace(strings.TrimLeft(ln, "#>-*` "))
			if ln != "" {
				lines = append(lines, ln)
				if len(lines) >= 4 {
					break
				}
			}
		}
		snippet = strings.Join(lines, "\n")
		if len(snippet) > 180 {
			snippet = snippet[:180] + "…"
		}
	}
	a.mdSnippets[path] = snippet
	return snippet
}
