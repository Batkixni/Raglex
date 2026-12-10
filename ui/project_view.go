package ui

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/canvas"
	"raglex/internal/model"
)

// projectView renders a calm Arc UI editorial layout:
//  1. Minimal frameless top bar (back button, draggable strip, window controls)
//  2. Editorial Hero block (eyebrow metadata, large bold display title, spacious
//     description on its own line, interactive colored tag pills, and single actions)
//  3. Live visual Moodboard preview cards + Referenced Assets grid.
func (a *App) projectView() {
	projRootBg := a.pal.canvas
	if a.glassActive {
		projRootBg = s.Transparent
	}
	gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(projRootBg)).Children(func() {
		// Ultra-clean edge-to-edge top chrome: zero clutter, zero overflow.
		gui.Show(func() bool {
			a.uiRev.Get()
			return !a.focusMode
		}, func() {
			chrome := gui.Row().Key("proj-chrome").
				Style(s.Height(48), s.Width(s.Fill), s.Padding(0, 10, 0, 12), s.Gap(8), s.Overflow(s.Clip), s.Align(s.Center), s.Background(a.pal.surface), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0))

			chromeSize := chrome.Size()
			compactMemo := gui.NewMemo(func() bool {
				barW := chromeSize.Get().Width
				return barW > 0 && barW < 880
			})
			chrome.Children(func() {
				gui.Dynamic(func() {
					a.projRev.Get()
					compact := compactMemo.Get()
					if !a.sidebarOpen && a.macTrafficLightSpacer() {
						gui.Box().Style(s.Width(1), s.Height(18), s.Background(a.pal.surfaceMuted))
					}
					a.iconButton("proj-back-lib", iconArrowLeft, a.t("shell.library"), false).OnClick(func() {
						a.handleNav("tag-all")
					})
					gui.Row().Style(s.Gap(8), s.Height(s.Fill), s.Align(s.Center)).DragWindow().Children(func() {
						gui.Text(a.project.Name).Style(s.FontWeight(s.Bold), s.FontSize(13.5), s.SingleLine(true), s.MaxWidth(220))
						if a.showSidebarCounts && !compact {
							a.pillBadge(fmt.Sprintf(a.t("project.summary"), len(a.boards), len(a.projectAssets)), a.pal.inkSecondary, a.pal.surfaceMuted)
						}
					})

					gui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()

					a.arcButton("proj-from-lib", "+ "+a.t("project.fromLibrary"), true).
						Style(s.Padding(5, 11)).
						OnClick(func() {
							a.referenceMode = true
							a.multiSelectMode = true
							a.clearSelection()
							a.screen = screenLibrary
							a.bumpUI()
						})
					a.iconButton("proj-edit-btn", iconEdit, a.t("project.edit"), false).OnClick(func() {
						a.openEditProjectModal()
						a.bumpModal()
					})
					a.iconButton("proj-share-btn", iconShare, a.t("share.send"), false).OnClick(func() {
						a.openShareProject(a.projectID)
					})
					gui.PopoverMenuButton("⋯", func(m *gui.Menu) {
						a.styleMenu(m)
						a.menuRadio(m, a.t("library.kind.all"), a.projKindFilter == 0).OnClick(func() {
							a.projKindFilter = 0
							a.bumpProj()
						})
						a.menuRadio(m, a.t("library.kind.image"), a.projKindFilter == 1).OnClick(func() {
							a.projKindFilter = 1
							a.bumpProj()
						})
						a.menuRadio(m, a.t("library.kind.video"), a.projKindFilter == 2).OnClick(func() {
							a.projKindFilter = 2
							a.bumpProj()
						})
						m.Separator()
						a.menuRadio(m, a.t("view.showTitle"), a.showCardCaption).OnClick(func() {
							a.showCardCaption = !a.showCardCaption
							a.layoutGen++
							a.syncConfigFromState()
							a.bumpProj()
							a.bumpLib()
						})
						a.menuRadio(m, a.t("view.grayscale"), a.grayscalePreview).OnClick(func() {
							a.grayscalePreview = !a.grayscalePreview
							a.syncConfigFromState()
							a.bumpProj()
							a.bumpLib()
						})
						a.menuSub(m, iconChecker, a.t("view.thumbBg"), func(sm *gui.Menu) {
							a.menuRadio(sm, a.t("view.thumbBgNone"), a.thumbBg == "").OnClick(func() {
								a.setThumbBg("")
								a.bumpProj()
							})
							sm.Separator()
							a.menuRadio(sm, a.t("view.thumbBgBlack"), a.thumbBg == "black").OnClick(func() {
								a.setThumbBg("black")
								a.bumpProj()
							})
							a.menuRadio(sm, a.t("view.thumbBgGray"), a.thumbBg == "gray").OnClick(func() {
								a.setThumbBg("gray")
								a.bumpProj()
							})
							a.menuRadio(sm, a.t("view.thumbBgWhite"), a.thumbBg == "white").OnClick(func() {
								a.setThumbBg("white")
								a.bumpProj()
							})
							a.menuRadio(sm, a.t("view.thumbBgChecker"), a.thumbBg == "checker").OnClick(func() {
								a.setThumbBg("checker")
								a.bumpProj()
							})
						})
						m.Separator()
						a.menuItem(m, iconTrash, a.t("project.delete"), "Del", true).OnClick(func() {
							a.deleteProjectPrompt(a.projectID)
						})
					}, a.popoverMenuBtnOpts()).Key("proj-more-btn")

					a.topRightChrome()
				})
			})
		})

		// Scrollable minimalist project stage: calm editorial header -> sleek boards strip -> borderless waterfall assets.
		scroll := smoothScrollView(nil).Key("proj-scroll").Style(s.Grow(1), s.Width(s.Fill), s.Background(a.pal.canvas))
		scrollSize := scroll.Size()
		scroll.Children(func() {
			gui.Dynamic(func() {
				a.projRev.Get()
				availW := scrollSize.Get().Width
				if availW <= 0 {
					availW = 1040
				}
				filteredAssets := a.filteredProjectAssets()

				col := gui.Column().Key("proj-view-"+a.projectID).Style(s.Width(s.Fill), s.Padding(22, 28, 36, 28), s.Gap(20))
				if a.shouldAnimateKey("proj-view", a.projectID) {
					applyPanelSwitch(col, a.projectID, 0, 6)
				}
				col.Children(func() {
					// Calm, ultra-clean Editorial Header (only title, optional description & subtle tag chips).
					var appliedTags []model.Tag
					for _, tg := range a.tags {
						if a.projectTags[tg.ID] {
							appliedTags = append(appliedTags, tg)
						}
					}
					gui.Column().Key("proj-hero").
						Style(s.Width(s.Fill), s.Padding(0, 0, 16, 0), s.Gap(8), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0)).
						Children(func() {
							gui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
								gui.Text(a.project.Name).
									Style(s.FontSize(20), s.FontWeight(s.Bold), s.LetterSpacing(-0.4), s.SingleLine(true), s.MinWidth(0))
								gui.Spacer()
								if a.searchQuery != "" || a.projSearchQuery != "" || a.projKindFilter != 0 {
									a.toolButton("proj-filter-clear", iconX, a.t("common.clear"), false).
										Style(s.Padding(4, 8)).
										OnClick(func() {
											a.searchQuery = ""
											a.projSearchQuery = ""
											a.projKindFilter = 0
											a.applyFilters()
										})
								}
							})

							if a.project.Description != "" {
								gui.Text(a.project.Description).
									Style(s.MaxWidth(720), s.FontSize(12.5), s.TextColor(a.pal.inkSecondary), s.LineHeight(1.55))
							}

							if len(appliedTags) > 0 {
								gui.Row().Style(s.Width(s.Fill), s.Padding(2, 0, 0, 0), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
									for _, tag := range appliedTags {
										tg := tag
										a.tintedTagChip("ptag-"+tg.ID, tg, nil)
									}
								})
							}
						})

					// Section 1: Sleek Moodboards Strip.
					gui.Column().
						Style(s.Width(s.Fill), s.Padding(0, 0, 18, 0), s.Gap(12), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0)).
						Children(func() {
							gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								a.sectionLabel(a.t("project.boards"))
								if a.showSidebarCounts {
									gui.Textf("%d", len(a.boards)).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted))
								}
								gui.Spacer()
								a.toolButton("create-board-btn", nil, "+ "+a.t("project.newBoard"), false).
									Style(s.Padding(5, 10)).
									OnClick(func() {
										a.createBoard()
									})
							})

							if len(a.boards) == 0 {
								gui.Row().
									Style(s.Width(s.Fill), s.Padding(18, 12), s.Gap(10), s.Align(s.Center)).
									Children(func() {
										gui.Icon(iconBoard).Style(s.Width(16), s.Height(16), s.TextColor(a.pal.inkFaint))
										gui.Text(a.t("project.emptyBoardsHint")).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
									})
							} else {
								gui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
									for i, b := range a.boards {
										a.boardCard(i, b)
									}
								})
							}
						})

					// Section 2: Seamless Waterfall Masonry Assets.
					gui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							a.sectionLabel(a.t("project.assets"))
							if a.showSidebarCounts {
								gui.Textf("%d", len(filteredAssets)).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted))
							}
						})

						if len(a.projectAssets) == 0 {
							gui.Column().
								Style(s.Width(s.Fill), s.Padding(40, 20), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).
								Children(func() {
									gui.Icon(iconImage).Style(s.Width(22), s.Height(22), s.TextColor(a.pal.inkFaint))
									gui.Text(a.t("project.emptyAssets")).Style(s.FontSize(13), s.FontWeight(s.Bold))
									gui.Text(a.t("project.emptyAssetsHint")).Style(s.FontSize(12), s.TextColor(a.pal.inkMuted))
								})
						} else if len(filteredAssets) == 0 {
							gui.Box().Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								gui.Text(a.t("library.noMatch")).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary))
							})
						} else {
							a.projectAssetsWaterfall(filteredAssets, availW-56)
						}
					})
				})
			})
		})
	})
}

func (a *App) filteredProjectAssets() []model.Asset {
	q := strings.ToLower(strings.TrimSpace(a.searchQuery))
	if q == "" {
		q = strings.ToLower(strings.TrimSpace(a.projSearchQuery))
	}
	if q == "" && a.projKindFilter == 0 {
		return a.projectAssets
	}
	out := make([]model.Asset, 0, len(a.projectAssets))
	for _, it := range a.projectAssets {
		switch a.projKindFilter {
		case 1:
			if model.MediaKind(it.Mime) != model.MediaImage {
				continue
			}
		case 2:
			if model.MediaKind(it.Mime) != model.MediaVideo {
				continue
			}
		}
		if q != "" {
			name := strings.ToLower(a.assetName(it))
			notes := strings.ToLower(it.Notes)
			if !strings.Contains(name, q) && !strings.Contains(notes, q) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

// projectAssetsWaterfall lays out referenced project assets in a true
// aspect-ratio-preserving multi-column waterfall masonry grid respecting global
// caption/extension/rating/thumbBg/grayscale settings.
func (a *App) projectAssetsWaterfall(list []model.Asset, innerW float32) {
	if innerW < 320 {
		innerW = 320
	}
	gap := a.effectiveCardGap()
	targetW := float32(a.cardSize)
	if targetW < 140 {
		targetW = 184
	}
	cols := int((innerW + gap) / (targetW + gap))
	if cols < 2 {
		cols = 2
	}
	if cols > 6 {
		cols = 6
	}
	colW := (innerW - gap*float32(cols-1)) / float32(cols)
	colHeights := make([]float32, cols)
	type colEntry struct {
		idx   int
		asset model.Asset
		imgH  float32
	}
	buckets := make([][]colEntry, cols)
	capH := float32(0)
	if a.showCardCaption {
		capH = 32
	}
	for i, item := range list {
		best := 0
		for j := 1; j < cols; j++ {
			if colHeights[j] < colHeights[best] {
				best = j
			}
		}
		aspect := float32(0.78)
		if item.Width > 0 && item.Height > 0 {
			aspect = float32(item.Height) / float32(item.Width)
			if aspect < 0.45 {
				aspect = 0.45
			} else if aspect > 2.1 {
				aspect = 2.1
			}
		}
		imgH := colW * aspect
		buckets[best] = append(buckets[best], colEntry{idx: i, asset: item, imgH: imgH})
		colHeights[best] += imgH + capH + gap
	}

	gui.Row().Key("proj-waterfall").Style(s.Width(s.Fill), s.Gap(gap), s.Align(s.Start)).Children(func() {
		for ci := 0; ci < cols; ci++ {
			gui.Column().Key(fmt.Sprintf("proj-wf-col-%d", ci)).Style(s.Grow(1), s.Gap(gap)).Children(func() {
				for _, entry := range buckets[ci] {
					a.projectAssetWaterfallCard(entry.idx, entry.asset, entry.imgH)
				}
			})
		}
	})
}

func (a *App) coloredTagChip(key string, tg model.Tag, active bool) gui.Element {
	bg := a.pal.surfaceMuted
	fg := a.pal.inkSecondary
	hoverBg := a.pal.surfaceActive
	hoverFg := a.pal.ink
	if active {
		bg = a.pal.controlOn
		fg = a.pal.controlGlyph
		hoverBg = bg
		hoverFg = fg
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			s.Padding(5, 11), s.Gap(6), s.Radius(radiusPill), s.Align(s.Center),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
			s.Pressed(s.Scale(0.96)),
			gui.Animate(&gui.Transition{Animation: springResponsive, Colors: true, Pose: true}),
		)
	btn.Children(func() {
		if col, ok := a.effectiveTagColor(tg.ID); ok {
			gui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(col))
		} else if active {
			gui.Icon(iconCheck).Style(s.Width(11), s.Height(11))
		}
		gui.Text(tg.Name).Style(s.FontSize(12), s.SingleLine(true))
	})
	return btn
}

// tintedTagChip renders a sleek translucent tinted tag badge with a delicate
// matching border and an optional inline remove ("×") button.
func (a *App) tintedTagChip(key string, tg model.Tag, onRemove func()) {
	bg := a.pal.surfaceMuted
	border := s.RGBA(255, 255, 255, 0.14)
	if !a.dark {
		border = s.RGBA(24, 24, 27, 0.16)
	}
	if col, ok := a.effectiveTagColor(tg.ID); ok {
		alphaBg := float32(0.17)
		if !a.dark {
			alphaBg = 0.12
		}
		bg = s.RGBA(col.R, col.G, col.B, alphaBg)
		border = s.RGBA(col.R, col.G, col.B, 0.45)
	}
	gui.Row().Key(key).
		Style(s.Padding(4, 9), s.Gap(6), s.Radius(8), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center)).
		Children(func() {
			gui.Text(tg.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.SingleLine(true))
			if onRemove != nil {
				gui.ButtonBase().Key(key+"-rm").
					Style(
						s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(a.pal.inkSecondary),
						s.Hover(s.TextColor(a.pal.ink)),
						s.Pressed(s.TextColor(a.pal.ink)),
					).
					Tooltip(a.t("common.delete")).
					OnClick(onRemove).
					Children(func() {
						gui.Icon(iconX).Style(s.Width(10), s.Height(10))
					})
			}
		})
}

// boardCard renders a live miniature preview of the board's actual canvas
// placements (images, rotations, text blocks, and dot grid) instead of a generic box.
func (a *App) boardCard(index int, board model.Board) {
	items := a.boardPlacements[board.ID]
	count := len(items)
	if count == 0 {
		count = a.boardCounts[board.ID]
	}

	hovered := gui.NewSignal(false)
	card := gui.Column().Key("board-card-"+board.ID).
		Style(
			s.Width(236), s.Radius(radiusControl),
			s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Overflow(s.Clip),
			s.Background(a.pal.surface),
			s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: a.pal.shadowResting}),
			s.Hover(
				s.Background(a.pal.surfaceMuted),
				s.Y(-2),
				s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Color: a.pal.shadowRaised}),
			),
			gui.Animate(&gui.Transition{Animation: springGentle, Colors: true, Shadow: true, Pose: true}),
		).
		OnHover(hovered.Set)

	card.PopoverMenu(func(m *gui.Menu) {
		a.styleMenu(m)
		a.menuItem(m, iconBoard, a.t("project.openBoard"), "", false).OnClick(func() {
			a.openBoard(board)
		})
		m.Separator()
		a.menuItem(m, iconTrash, a.t("project.deleteBoard"), "Del", true).OnClick(func() {
			a.deleteBoardPrompt(board)
		})
	})

	if a.shouldRevealCard(a.revealGen, "pboard-"+board.ID) {
		applyCardBlurFade(card, board.ID, time.Duration(min(index, 6))*arcStaggerItem)
	}

	card.Children(func() {
		// Live miniature moodboard preview canvas (click anywhere to open board).
		preview := gui.ButtonBase().Key("open-b-"+board.ID).
			Style(s.Width(s.Fill), s.Height(134), s.Overflow(s.Clip), s.Background(a.pal.paper)).
			Label(board.Name).
			OnClick(func() {
				a.openBoard(board)
			})

		preview.Draw(func(p *gui.Painter, r gui.Rect) {
			a.paintBoardMiniPreview(p, r, items)
		})

		preview.Children(func() {
			if len(items) == 0 {
				gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(5)).Children(func() {
					gui.Icon(iconBoard).Style(s.Width(18), s.Height(18), s.TextColor(a.pal.inkFaint))
					gui.Text(a.t("project.boardBlank")).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted))
				})
			}
		})

		// Sleek single-line footer with hover-revealed delete icon.
		gui.Row().
			Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Align(s.Center), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0)).
			Children(func() {
				gui.Text(board.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true), s.MinWidth(0))
				if a.showSidebarCounts {
					gui.Textf("%d", count).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				}
				gui.Show(hovered.Get, func() {
					a.miniHeaderButton("del-b-"+board.ID, iconTrash, a.t("project.deleteBoard"), false).OnClick(func() {
						a.deleteBoardPrompt(board)
					})
				})
			})
	})
}

// paintBoardMiniPreview renders a scaled, auto-centered live thumbnail of all
// placements on a moodboard directly inside r.
func (a *App) paintBoardMiniPreview(p *gui.Painter, r gui.Rect, items []model.Placement) {
	p.Clip(r, 0, func() {
		// Subtle studio dot grid.
		dotCol := a.pal.paperGrid
		if dotCol.A > 0 {
			for y := float32(12); y < r.H; y += 16 {
				for x := float32(12); x < r.W; x += 16 {
					p.Fill(gui.Rect{X: r.X + x, Y: r.Y + y, W: 1.5, H: 1.5}, dotCol, 0.75)
				}
			}
		}
		if len(items) == 0 {
			return
		}

		byID := make(map[string]model.Placement, len(items))
		ordered := make([]model.Placement, 0, len(items))
		for _, it := range items {
			byID[it.ID] = it
			if it.Kind != model.KindGroup {
				ordered = append(ordered, it)
			}
		}
		if len(ordered) == 0 {
			return
		}
		sort.Slice(ordered, func(i, j int) bool {
			if ordered[i].ZIndex != ordered[j].ZIndex {
				return ordered[i].ZIndex < ordered[j].ZIndex
			}
			return ordered[i].ID < ordered[j].ID
		})

		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, it := range ordered {
			b := canvas.Bounds(byID, it.ID)
			if b.MinX < minX {
				minX = b.MinX
			}
			if b.MinY < minY {
				minY = b.MinY
			}
			if b.MaxX > maxX {
				maxX = b.MaxX
			}
			if b.MaxY > maxY {
				maxY = b.MaxY
			}
		}
		bw := maxX - minX
		bh := maxY - minY
		if bw < 1 {
			bw = 100
		}
		if bh < 1 {
			bh = 100
		}

		const pad float64 = 16
		availW := math.Max(10, float64(r.W)-pad*2)
		availH := math.Max(10, float64(r.H)-pad*2)
		fit := math.Min(availW/bw, availH/bh)
		if fit > 0.55 {
			fit = 0.55
		}
		midX := (minX + maxX) / 2
		midY := (minY + maxY) / 2
		rcx := float64(r.X) + float64(r.W)/2
		rcy := float64(r.Y) + float64(r.H)/2

		for _, it := range ordered {
			w := canvas.World(byID, it.ID)
			sc := w.Scale
			if sc == 0 {
				sc = 1
			}
			cx := float32(rcx + (w.X-midX)*fit)
			cy := float32(rcy + (w.Y-midY)*fit)
			dw := float32(it.Width * sc * fit)
			dh := float32(it.Height * sc * fit)
			if dw < 6 {
				dw = 6
			}
			if dh < 6 {
				dh = 6
			}
			p.Transform(gui.Rotation(float32(w.Rot)).Around(cx, cy), func() {
				rect := gui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}
				switch it.Kind {
				case model.KindText:
					p.Fill(rect, s.RGBA(a.ink.R, a.ink.G, a.ink.B, 0.14), 3)
					barW := rect.W * 0.65
					if barW > 4 {
						p.Fill(gui.Rect{X: rect.X + 4, Y: rect.Y + rect.H/2 - 1.5, W: barW, H: 3}, s.RGBA(a.ink.R, a.ink.G, a.ink.B, 0.45), 1.5)
					}
				default:
					if bm := a.requestCardBitmap(a.assetByID[it.AssetID]); bm != nil {
						p.Image(bm, rect, gui.Contain)
					} else {
						p.Fill(rect, a.pal.surfaceMuted, 3)
					}
				}
			})
		}
	})
}

func (a *App) deleteBoardPrompt(board model.Board) {
	a.ask(a.t("project.deleteBoard"), a.t("project.deleteBoardNote"), a.t("common.delete"), func() {
		if a.boardID == board.ID {
			a.session = nil
			a.boardID = ""
		}
		if err := a.projects.DeleteBoard(board.ID); err != nil {
			a.status = err.Error()
			return
		}
		a.reload()
	})
}

func (a *App) projectAssetWaterfallCard(index int, item model.Asset, imgH float32) {
	c := gui.Current()
	name := a.assetName(item)
	ext := a.assetExt(item)

	hovered := gui.NewSignal(false)
	cardR := a.effectiveCardRadius()
	tightGap := a.effectiveCardGap() < 4
	shadowBlur := float32(14)
	shadowY := float32(4)
	hoverLiftY := float32(-3)
	restShadow := a.pal.shadowResting
	raiseShadow := a.pal.shadowRaised
	if tightGap {
		shadowBlur = 0
		shadowY = 0
		hoverLiftY = 0
		restShadow = s.Transparent
		raiseShadow = s.Transparent
	}
	card := gui.Column().Key("pref-"+item.ID).
		Style(
			s.Width(s.Fill), s.Radius(cardR), s.Overflow(s.Clip),
			s.Background(a.pal.surface),
			s.Shadow(s.BoxShadow{X: 0, Y: shadowY, Blur: shadowBlur, Color: restShadow}),
			s.Hover(
				s.Background(a.pal.surfaceMuted),
				s.Y(hoverLiftY),
				s.Shadow(s.BoxShadow{X: 0, Y: shadowY, Blur: shadowBlur, Color: raiseShadow}),
			),
			gui.Animate(&gui.Transition{Animation: springGentle, Colors: true, Shadow: true, Pose: true}),
		).
		OnHover(hovered.Set)

	card.PopoverMenu(func(m *gui.Menu) {
		a.styleMenu(m)
		if u := normalizeWebURL(item.SourceURL); u != "" {
			a.menuItem(m, iconLink, a.t("webimport.openPage"), "", false).OnClick(func() {
				c.OpenURL(u)
			})
		}
		a.menuItem(m, iconMaximize, a.t("library.fullView"), "", false).OnClick(func() {
			a.openPreview(item)
		})
		a.menuItem(m, iconEye, a.t("library.preview"), a.shortcutLabel("quick_look"), false).OnClick(func() {
			a.openQuickLook(item)
			a.bumpModal()
		})
		if !item.Missing && item.Path != "" {
			a.menuItem(m, iconExternal, a.t("common.openFile"), "", false).OnClick(func() {
				_ = openLocalFile(item.Path)
			})
			a.menuItem(m, iconFolder, a.t("common.revealFile"), "", false).OnClick(func() {
				_ = revealLocalFile(item.Path)
			})
		}
		a.menuItem(m, iconCopy, a.t("common.copyPath"), "", false).OnClick(func() {
			c.Clipboard().SetText(item.Path)
			a.notify(a.t("common.copied"))
		})
		m.Separator()
		a.menuSub(m, iconChecker, a.t("view.thumbBg"), func(sm *gui.Menu) {
			a.menuRadio(sm, a.t("view.thumbBgNone"), a.thumbBg == "").OnClick(func() {
				a.setThumbBg("")
				a.bumpProj()
			})
			sm.Separator()
			a.menuRadio(sm, a.t("view.thumbBgBlack"), a.thumbBg == "black").OnClick(func() {
				a.setThumbBg("black")
				a.bumpProj()
			})
			a.menuRadio(sm, a.t("view.thumbBgGray"), a.thumbBg == "gray").OnClick(func() {
				a.setThumbBg("gray")
				a.bumpProj()
			})
			a.menuRadio(sm, a.t("view.thumbBgWhite"), a.thumbBg == "white").OnClick(func() {
				a.setThumbBg("white")
				a.bumpProj()
			})
			a.menuRadio(sm, a.t("view.thumbBgChecker"), a.thumbBg == "checker").OnClick(func() {
				a.setThumbBg("checker")
				a.bumpProj()
			})
		})
		grayMark := ""
		if a.grayscalePreview {
			grayMark = "✓ "
		}
		a.menuItem(m, iconContrast, grayMark+a.t("view.grayscale"), a.shortcutLabel("grayscale"), false).OnClick(func() {
			a.grayscalePreview = !a.grayscalePreview
			a.syncConfigFromState()
			a.bumpProj()
			a.bumpLib()
		})
		m.Separator()
		a.menuItem(m, iconTrash, a.t("project.unreference"), a.shortcutLabel("delete_asset"), true).OnClick(func() {
			a.unreferencePrompt(item)
		})
	})

	if a.shouldRevealCard(a.revealGen, "proj-"+item.ID) {
		applyCardBlurFade(card, item.ID, time.Duration(min(index, 6))*arcStaggerItem)
	}

	bmSig := a.cardBitmapSignal(item)
	card.Children(func() {
		thumb := gui.ButtonBase().Key("pref-open-"+item.ID).
			Style(s.Width(s.Fill), s.Height(imgH), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center)).
			OnClick(func() {
				if u := normalizeWebURL(item.SourceURL); item.IsBookmark && u != "" {
					c.OpenURL(u)
				} else {
					a.openPreview(item)
				}
			})
		a.applyThumbBg(thumb, a.pal.surfaceMuted, 10)
		thumb.Children(func() {
			gui.Dynamic(func() {
				if bm := bmSig.Get(); bm != nil {
					gui.Image(bm).Fit(gui.Cover).Grayscale(a.grayscalePreview).
						Style(
							s.Width(s.Fill), s.Height(s.Fill),
							s.Scale(func() float32 {
								if hovered.Get() {
									return 1.035
								}
								return 1
							}),
							gui.Animate(&gui.Transition{Animation: springGentle, Pose: true}),
						)
				} else {
					gui.Text(ext).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted))
				}
			})
			if item.IsBookmark && item.SourceURL != "" {
				host := shortWebHost(item.SourceURL)
				if host == "" {
					host = a.t("webimport.badge")
				}
				gui.Row().
					Style(s.Position(s.Absolute), s.Bottom(8), s.Left(8), s.Padding(3, 8), s.Gap(4), s.Radius(radiusPill), s.Background(s.RGBA(18, 18, 22, 0.84)), s.Align(s.Center)).
					Children(func() {
						gui.Icon(iconGlobe).Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#FAFAFA")))
						gui.Text(host).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#FAFAFA")), s.SingleLine(true), s.MaxWidth(130))
					})
			}
			gui.Show(hovered.Get, func() {
				gui.ButtonBase().Key("unref-"+item.ID).
					Style(
						s.Position(s.Absolute), s.Top(8), s.Right(8),
						s.Width(24), s.Height(24), s.Radius(radiusPill),
						s.Background(s.RGBA(18, 18, 22, 0.78)), s.TextColor(s.Hex("#FAFAFA")),
						s.Align(s.Center), s.Justify(s.Center),
					).
					Tooltip(a.t("project.unreference")).
					OnClick(func() {
						a.unreferencePrompt(item)
					}).
					Children(func() {
						gui.Icon(iconX).Style(s.Width(12), s.Height(12))
					})
			})
		})

		if a.showCardCaption {
			gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(7, 10)).Children(func() {
				gui.Text(name).Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.SingleLine(true), s.MinWidth(0))
				if a.showCardRating && item.Rating > 0 {
					gui.Textf("★%d", item.Rating).Style(s.FontSize(10), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
				} else if a.showCardExt {
					gui.Text(ext).Style(s.FontSize(10), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				}
			})
		}
	})
}

func (a *App) unreferencePrompt(item model.Asset) {
	a.ask(a.t("project.unreference"), a.t("project.unreferenceNote"), a.t("common.remove"), func() {
		a.dropAssetFromSession(item.ID)
		if err := a.projects.Unreference(a.projectID, item.ID); err != nil {
			a.status = err.Error()
			return
		}
		a.reload()
	})
}

func (a *App) createBoard() {
	name := trim(a.newBoardName)
	if name == "" {
		name = a.t("project.newBoard")
	}
	b, err := a.projects.CreateBoard(a.projectID, name)
	if err != nil {
		a.status = err.Error()
		return
	}
	a.newBoardName = ""
	a.openBoard(b)
}

func (a *App) dropAssetFromSession(assetID string) {
	if a.session == nil || a.boardProject != a.projectID {
		return
	}
	var drop []string
	for _, item := range a.session.Items {
		if item.Kind == model.KindImage && item.AssetID == assetID {
			drop = append(drop, item.ID)
		}
	}
	if len(drop) == 0 {
		return
	}
	a.session.Delete(drop)
	a.flushBoard(true)
}
