package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/canvas"
	"raglex/internal/model"
)

const (
	boardToolSelect    = 0
	boardToolPan       = 1
	boardToolText      = 2
	boardToolPen       = 3
	boardToolHighlight = 4
	boardToolEraser    = 5
	boardToolRect      = 6
	boardToolArrow     = 7
	boardToolFrame     = 8
)

var boardStudioColors = []string{
	"#FF5C33", // Raglex Orange
	"#FACC15", // Amber Yellow
	"#22C55E", // Emerald
	"#38BDF8", // Sky Cyan
	"#A855F7", // Violet
	"#FAFAFA", // Crisp White
	"#18181B", // Ink Charcoal
}

type gesture struct {
	kind       string
	ids        []string
	start      map[string]model.Placement
	x0, y0     float64
	wx0, wy0   float64
	mx1, my1   float64
	panX, panY float64
	cx, cy     float64
	startScale float64
	startRot   float64
	startAngle float64
	startDist  float64
	startWidth float64
	startLocal float64
	sign       float64
	pts        []float64 // live world-space x,y pairs while drawing pen/highlighter
}

func (a *App) boardView() {
	a.ensureSignals()
	a.syncSelectionBuffers()
	gui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(func() style.Color {
			a.themeRev.Get()
			return a.paper
		}),
	).Children(func() {
		gui.Dynamic(func() {
			a.boardRev.Get()
			a.themeRev.Get()
			a.uiRev.Get()
			a.boardToolbar()
		})
		gui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
			a.boardSurface()
			gui.Show(func() bool {
				a.boardRev.Get()
				return a.boardInspectorOpen
			}, func() {
				a.boardInspector()
			})
		})
		gui.Show(func() bool {
			a.boardRev.Get()
			return a.boardDrawerOpen
		}, func() {
			a.boardTray()
		})
	})
}

func (a *App) boardToolbar() {
	if a.focusMode {
		return
	}

	zoomPct := 100
	itemCount := 0
	if a.session != nil {
		if a.session.Zoom > 0 {
			zoomPct = int(math.Round(a.session.Zoom * 100))
		}
		itemCount = len(a.session.Items)
	}
	gui.Row().Key("board-floating-bar").
		Style(style.Height(48), style.Width(style.Fill), style.Padding(0, 10, 0, 12), style.Gap(8), style.Align(style.Center), style.Background(a.pal.surface), style.BorderColor(a.chromeHairline()), style.BorderWidth(0, 0, 1, 0)).
		Children(func() {
			if a.macTrafficLightSpacer() {
				gui.Box().Style(style.Width(1), style.Height(18), style.Background(a.pal.surfaceMuted))
			}

			// Back & breadcrumb.
			leaveLbl := a.t("board.leave")
			if a.boardProject == "" {
				leaveLbl = a.t("board.leaveToLib")
			}
			a.toolButton("board-leave", iconArrowLeft, leaveLbl, false).OnClick(func() {
				a.flushBoard(true)
				a.closeRefWindow()
				if a.boardAlwaysOnTop {
					a.toggleMainAlwaysOnTop()
				}
				a.session = nil
				a.boardID = ""
				if a.boardProject == "" {
					a.screen = screenLibrary
				} else {
					a.screen = screenProject
				}
				a.syncNavSelection()
				a.bumpUI()
			})
			gui.Row().Style(style.Gap(8), style.Height(style.Fill), style.Align(style.Center)).DragWindow().Children(func() {
				gui.Text("/").Style(style.TextColor(a.pal.inkFaint))
				gui.Text(a.boardName).Style(style.FontWeight(style.Bold), style.FontSize(13), style.SingleLine(true), style.MaxWidth(160))
				a.pillBadge(fmt.Sprintf(a.t("board.placementCount"), itemCount), style.Palette.TextMuted, a.pal.surfaceMuted)
			})
			if a.boardProject == "" && len(a.projectList) > 0 {
				gui.PopoverMenuButton(a.t("board.moveToProject"), func(m *gui.Menu) {
					a.styleMenu(m)
					for _, p := range a.projectList {
						proj := p
						a.menuItem(m, iconFolder, proj.Name, "", false).OnClick(func() {
							a.moveBoardToProject(a.boardID, proj.ID)
							a.bumpUI()
						})
					}
				}, a.popoverMenuBtnOpts()).Key("board-move-proj")
			}

			gui.Box().Style(style.Grow(1), style.Height(style.Fill)).DragWindow()

			gui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
				canUndo := a.session != nil && a.session.CanUndo()
				canRedo := a.session != nil && a.session.CanRedo()
				uBtn := a.iconButton("board-undo", iconUndo, a.t("board.undo"), false).OnClick(func() {
					a.boardUndo()
					a.bumpBoard()
				})
				if !canUndo {
					uBtn.Style(style.Opacity(0.35))
				}
				rBtn := a.iconButton("board-redo", iconRedo, a.t("board.redo"), false).OnClick(func() {
					a.boardRedo()
					a.bumpBoard()
				})
				if !canRedo {
					rBtn.Style(style.Opacity(0.35))
				}
				gui.Box().Style(style.Width(1), style.Height(16), style.Margin(0, 4, 0, 4), style.Background(a.chromeHairline()))
				a.iconButton("board-grp", iconGroup, a.t("board.group"), false).OnClick(func() {
					a.groupSelection()
					a.bumpBoard()
				})
				a.iconButton("board-ungrp", iconUngroup, a.t("board.ungroup"), false).OnClick(func() {
					a.ungroupSelection()
					a.bumpBoard()
				})
				a.toolButton("board-front", nil, a.t("board.front"), false).OnClick(func() {
					a.nudgeZ(true)
					a.bumpBoard()
				})
				a.toolButton("board-back", nil, a.t("board.back"), false).OnClick(func() {
					a.nudgeZ(false)
					a.bumpBoard()
				})
				a.iconButton("board-del", iconTrash, a.t("board.delete"), false).OnClick(func() {
					a.confirmDeleteSelection()
				})
			})

			gui.Box().Style(style.Grow(1), style.Height(style.Fill)).DragWindow()

			// Zoom controls.
			gui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
				a.iconButton("board-zout", iconZoomOut, "-", false).OnClick(func() {
					if a.session != nil {
						a.session.ZoomAt(400, 300, 1/1.15)
						a.bumpBoard()
					}
				})
				a.toolButton("board-zreset", nil, fmt.Sprintf("%d%%", zoomPct), false).
					Tooltip(a.t("board.zoomReset")).
					OnClick(func() {
						if a.session != nil {
							a.session.Zoom = 1
							a.session.PanX = 0
							a.session.PanY = 0
							a.bumpBoard()
						}
					})
				a.iconButton("board-zin", iconZoomIn, "+", false).OnClick(func() {
					if a.session != nil {
						a.session.ZoomAt(400, 300, 1.15)
						a.bumpBoard()
					}
				})
			})

			a.toolButton("board-refwin-btn", iconPin, a.t("refwin.open"), a.refWin != nil).OnClick(func() {
				if a.refWin != nil {
					a.closeRefWindow()
				} else {
					a.openRefWindow()
				}
				a.bumpBoard()
			})
			a.iconButton("board-pin-main", iconPin, a.t("refwin.pinWindow"), a.boardAlwaysOnTop).OnClick(func() {
				a.toggleMainAlwaysOnTop()
				a.bumpBoard()
			})
			a.iconButton("board-toggle-map", iconMap, a.t("board.minimap"), a.boardShowMinimap).OnClick(func() {
				a.boardShowMinimap = !a.boardShowMinimap
				a.bumpBoard()
			})
			a.iconButton("board-toggle-tray", iconPanelBottom, a.t("board.drawer"), a.boardDrawerOpen).OnClick(func() {
				a.boardDrawerOpen = !a.boardDrawerOpen
				a.bumpBoard()
			})
			a.iconButton("board-toggle-insp", iconPanelRight, a.t("board.inspector"), a.boardInspectorOpen).OnClick(func() {
				a.boardInspectorOpen = !a.boardInspectorOpen
				a.bumpBoard()
			})

			a.topRightChrome()
		})
}

func (a *App) boardSurface() {
	stageWrap := gui.Box().Key("board-stage-wrap").Style(
		style.Grow(1),
		style.Overflow(style.Clip),
		style.Background(func() style.Color {
			a.themeRev.Get()
			return a.paper
		}),
	)
	stageWrap.Children(func() {
		board := gui.Box().Key("board").
			Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Cursor(func() style.CursorShape {
					a.boardRev.Get()
					switch a.tool {
					case boardToolPan:
						return style.CursorGrab
					case boardToolPen, boardToolHighlight, boardToolRect, boardToolArrow, boardToolFrame, boardToolEraser:
						return style.CursorCrosshair
					default:
						return style.CursorDefault
					}
				}),
			).
			Focusable().
			Ref(&a.boardCanvasEl).
			OnKey(a.boardKey).
			OnKeyUp(a.boardKeyUp).
			OnScroll(a.boardScroll).
			OnPointer(a.boardPointer).
			OnDrop(func(drag assetDrag, at gui.Point) {
				if a.boardCanvasEl.Valid() {
					if lx, ly, ok := a.boardCanvasEl.WindowToLocal(at.X, at.Y); ok {
						a.dropAsset(drag.ID, float64(lx), float64(ly))
						return
					}
				}
				a.dropAsset(drag.ID, 420, 260)
			}).
			Draw(a.paintBoard)
		if a.focusBoard {
			board.AutoFocus()
			a.focusBoard = false
		}
		gui.Watch(a.boardRev.Get, func(_, _ int) {
			if a.focusBoard && a.boardCanvasEl.Valid() {
				a.boardCanvasEl.Focus()
				a.focusBoard = false
			}
		})
		board.Children(func() {})

		gui.Dynamic(func() {
			a.boardRev.Get()
			a.themeRev.Get()
			a.boardFloatingDock()
		})
		gui.Show(func() bool {
			a.boardRev.Get()
			return a.boardShowMinimap
		}, func() {
			a.boardMinimap(stageWrap)
		})
	})
}

// boardFloatingDock renders the studio floating bottom tool dock (Select, Hand,
// Pen, Highlighter, Eraser, Text, Rectangle, Arrow, Section Frame, Stroke Width,
// and Color Palette).
func (a *App) boardFloatingDock() {
	if a.boardStrokeColor == "" {
		a.boardStrokeColor = "#FF5C33"
	}
	if a.boardStrokeWidth <= 0 {
		a.boardStrokeWidth = 3.0
	}
	gui.Row().Key("board-dock-wrap").
		Style(style.Position(style.Absolute), style.Bottom(14), style.Left(0), style.Right(0), style.Justify(style.Center)).
		PassThrough(true).
		Children(func() {
			gui.Row().Key("board-studio-dock").
				Style(style.Padding(5, 8), style.Gap(3), style.Radius(radiusPanel), style.Background(a.popoverSurface()), style.BorderWidth(1), style.BorderColor(a.chromeHairline()), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: a.pal.shadowFloating}), style.Align(style.Center)).
				Children(func() {
					tools := []struct {
						id    int
						icon  *gui.SVG
						label string
						tip   string
					}{
						{boardToolSelect, iconCursor, a.t("board.select"), a.t("board.select") + " (V)"},
						{boardToolPan, iconHand, a.t("board.pan"), a.t("board.pan") + " (H)"},
						{boardToolPen, iconPen, a.t("board.toolPen"), a.t("board.toolPen")},
						{boardToolHighlight, iconHighlighter, a.t("board.toolHighlight"), a.t("board.toolHighlight")},
						{boardToolEraser, iconEraser, a.t("board.toolEraser"), a.t("board.toolEraser")},
						{boardToolText, iconType, a.t("board.text"), a.t("board.text") + " (T)"},
						{boardToolRect, iconRect, a.t("board.toolRect"), a.t("board.toolRect")},
						{boardToolArrow, iconArrowDiag, a.t("board.toolArrow"), a.t("board.toolArrow")},
						{boardToolFrame, iconFrame, a.t("board.toolFrame"), a.t("board.toolFrame")},
					}
					for _, t := range tools {
						tl := t
						active := a.tool == tl.id
						bg := style.Transparent
						fg := a.pal.inkSecondary
						hoverBg := a.pal.surfaceMuted
						hoverFg := a.pal.ink
						if active {
							bg = a.pal.controlOn
							fg = a.pal.controlGlyph
							hoverBg = bg
							hoverFg = fg
						}
						gui.ButtonBase().Key(fmt.Sprintf("bdock-tool-%d", tl.id)).
							Style(
								style.Width(32),
								style.Height(32),
								style.Radius(radiusControl-2),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.Background(bg),
								style.TextColor(fg),
								style.Hover(style.Background(hoverBg), style.TextColor(hoverFg)),
								gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
							).
							Label(tl.label).
							Tooltip(tl.tip).
							OnClick(func() {
								a.tool = tl.id
								a.bumpBoard()
							}).
							Children(func() {
								gui.Icon(tl.icon).Style(style.Width(15), style.Height(15))
							})
					}

					gui.Box().Style(style.Width(1), style.Height(20), style.Margin(0, 4, 0, 4), style.Background(a.chromeHairline()))

					// Stroke width cycle pill (2 / 4 / 8 px).
					wLbl := fmt.Sprintf("%.0fpx", a.boardStrokeWidth)
					a.toolButton("bdock-width", nil, wLbl, false).
						Style(style.Padding(4, 7)).
						Tooltip(a.t("board.strokeWidth")).
						OnClick(func() {
							switch {
							case a.boardStrokeWidth < 3.5:
								a.boardStrokeWidth = 5
							case a.boardStrokeWidth < 7:
								a.boardStrokeWidth = 9
							default:
								a.boardStrokeWidth = 2.5
							}
							a.bumpBoard()
						})

					// Studio annotation color swatches.
					gui.Row().Style(style.Gap(4), style.Padding(0, 4), style.Align(style.Center)).Children(func() {
						for _, hex := range boardStudioColors {
							hc := hex
							col, ok := parseHexColor(hc)
							if !ok {
								continue
							}
							sel := a.boardStrokeColor == hc
							sz := float32(16)
							bw := float32(1)
							bc := a.chromeHairline()
							if sel {
								sz = 19
								bw = 2
								bc = a.pal.controlOn
							}
							gui.ButtonBase().Key("bdock-col-"+hc).
								Style(
									style.Width(sz),
									style.Height(sz),
									style.Radius(radiusPill),
									style.Background(col),
									style.BorderWidth(bw),
									style.BorderColor(bc),
								).
								Tooltip(hc).
								OnClick(func() {
									a.boardStrokeColor = hc
									// If a drawn shape/frame/stroke is selected, recolor it live!
									if a.session != nil {
										snap := a.session.Snapshot()
										changed := false
										for _, id := range a.session.SelectedIDs() {
											if it, ok := a.session.Items[id]; ok && it.Kind != model.KindImage && it.Kind != model.KindGroup {
												it.Color = hc
												a.session.Items[id] = it
												changed = true
											}
										}
										if changed {
											a.session.PushUndo(snap)
											a.markBoard()
											a.flushBoard(true)
										}
									}
									a.bumpBoard()
								})
						}
					})
				})
		})
}

// boardMinimap renders an interactive floating bottom-right overview map of all
// board items, section frames, and the live camera viewport rectangle.
func (a *App) boardMinimap(boardEl gui.Element) {
	if a.session == nil {
		return
	}
	const mw, mh float32 = 164, 108

	computeMapTransform := func(viewR gui.Rect) (minX, minY, scale float64) {
		if a.session == nil {
			return -400, -300, 0.15
		}
		minX, minY = math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for id := range a.session.Items {
			b := canvas.Bounds(a.session.Items, id)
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
		if viewR.W > 0 && viewR.H > 0 {
			vb := a.session.ViewWorld(float64(viewR.W), float64(viewR.H))
			if vb.MinX < minX {
				minX = vb.MinX
			}
			if vb.MinY < minY {
				minY = vb.MinY
			}
			if vb.MaxX > maxX {
				maxX = vb.MaxX
			}
			if vb.MaxY > maxY {
				maxY = vb.MaxY
			}
		}
		if math.IsInf(minX, 1) {
			return -400, -300, 0.15
		}
		pad := 120.0
		minX -= pad
		minY -= pad
		maxX += pad
		maxY += pad
		bw := max(200.0, maxX-minX)
		bh := max(150.0, maxY-minY)
		s := math.Min(float64(mw-12)/bw, float64(mh-12)/bh)
		return minX, minY, s
	}

	panFromMini := func(mx, my float32) {
		if a.session == nil || !boardEl.Valid() {
			return
		}
		viewR := boardEl.Bounds()
		if viewR.W <= 0 || viewR.H <= 0 {
			return
		}
		minX, minY, sc := computeMapTransform(viewR)
		if sc <= 0 {
			return
		}
		wx := minX + (float64(mx)-6)/sc
		wy := minY + (float64(my)-6)/sc
		z := a.session.Zoom
		if z <= 0 {
			z = 1
		}
		a.session.PanX = float64(viewR.W)/2 - wx*z
		a.session.PanY = float64(viewR.H)/2 - wy*z
		a.repaintBoard()
	}

	mini := gui.Box().Key("board-minimap").
		Ref(&a.boardMiniEl).
		Style(
			style.Position(style.Absolute),
			style.Right(14),
			style.Bottom(14),
			style.Width(mw),
			style.Height(mh),
			style.Radius(radiusControl),
			style.Overflow(style.Clip),
			style.Background(func() style.Color {
				a.themeRev.Get()
				if a.dark {
					return style.RGBA(20, 20, 24, 0.92)
				}
				return style.RGBA(255, 255, 255, 0.92)
			}),
			style.BorderWidth(1),
			style.BorderColor(func() style.Color {
				a.themeRev.Get()
				return a.chromeHairline()
			}),
			style.Shadow(func() style.BoxShadow {
				a.themeRev.Get()
				return style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: 0, Color: a.pal.shadowFloating}
			}),
			style.Cursor(style.CursorPointer),
		).
		OnPointer(func(ev gui.PointerEvent) {
			switch ev.Kind {
			case gui.PointerPress:
				if ev.Button != 0 {
					return
				}
				a.boardMiniDrag = true
				panFromMini(ev.X, ev.Y)
			case gui.PointerMove:
				if !a.boardMiniDrag {
					return
				}
				panFromMini(ev.X, ev.Y)
			case gui.PointerRelease, gui.PointerCancel:
				a.boardMiniDrag = false
			}
		})

	mini.Draw(func(p *gui.Painter, r gui.Rect) {
		if a.session == nil {
			return
		}
		var viewR gui.Rect
		if boardEl.Valid() {
			viewR = boardEl.Bounds()
		}
		minX, minY, sc := computeMapTransform(viewR)
		if sc <= 0 {
			return
		}
		toMini := func(wx, wy float64) (float32, float32) {
			return r.X + 6 + float32((wx-minX)*sc), r.Y + 6 + float32((wy-minY)*sc)
		}
		for id, it := range a.session.Items {
			if it.Kind == model.KindGroup {
				continue
			}
			b := canvas.Bounds(a.session.Items, id)
			x0, y0 := toMini(b.MinX, b.MinY)
			x1, y1 := toMini(b.MaxX, b.MaxY)
			ir := gui.Rect{X: x0, Y: y0, W: max(2, x1-x0), H: max(2, y1-y0)}
			switch it.Kind {
			case model.KindFrame:
				col := style.Hex("#FF5C33")
				if c2, ok := parseHexColor(it.Color); ok {
					col = c2
				}
				p.Border(ir, col, 1, 2)
			case model.KindStroke, model.KindHighlight, model.KindRect, model.KindArrow:
				col := style.Hex("#FF5C33")
				if c2, ok := parseHexColor(it.Color); ok {
					col = c2
				}
				p.Fill(ir, style.RGBA(col.R, col.G, col.B, 0.75), 1)
			default:
				p.Fill(ir, style.RGBA(250, 250, 250, 0.42), 1)
			}
		}
		if viewR.W > 0 && viewR.H > 0 {
			vb := a.session.ViewWorld(float64(viewR.W), float64(viewR.H))
			vx0, vy0 := toMini(vb.MinX, vb.MinY)
			vx1, vy1 := toMini(vb.MaxX, vb.MaxY)
			vr := gui.Rect{X: vx0, Y: vy0, W: max(8, vx1-vx0), H: max(6, vy1-vy0)}
			p.Fill(vr, style.RGBA(255, 255, 255, 0.08), 2)
			p.Border(vr, style.Hex("#FFFFFF"), 1.2, 2)
		}
	})
}

func (a *App) boardTray() {
	gui.Column().Key("board-tray-panel").
		Style(
			style.Height(130),
			style.Width(style.Fill),
			style.Overflow(style.Clip),
			style.Background(func() style.Color { a.themeRev.Get(); return a.pal.surface }),
			style.BorderColor(func() style.Color { a.themeRev.Get(); return a.chromeHairline() }),
			style.BorderWidth(1, 0, 0, 0),
			style.Enter(style.Y(20), style.Opacity(0)),
			style.Exit(style.Y(20), style.Opacity(0)),
			gui.Animate(&gui.Transition{Animation: springSmooth, Pose: true, Opacity: true}),
		).
		Children(func() {
			gui.Dynamic(func() {
				a.boardRev.Get()
				a.libRev.Get()
				a.themeRev.Get()
				standalone := a.boardProject == ""
				list := a.projectAssets
				if standalone || a.tray == 1 {
					list = a.allAssets
				}
				trays := []string{a.t("board.trayProject"), a.t("board.trayLibrary")}
				gui.Row().Style(style.Padding(8, 14, 4, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
					if standalone {
						gui.Text(a.t("board.trayLibrary")).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(a.pal.ink))
					} else {
						a.arcPillTabs("board-tray-tabs", a.tray, trays, func(idx int) {
							if a.tray != idx {
								a.tray = idx
								if a.boardTrayScroll != nil {
									a.boardTrayScroll.ScrollTo(0, 0)
								}
								a.bumpBoard()
							}
						})
					}
					gui.Text(a.t("board.clickToPlace")).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted))
					gui.Spacer()
					gui.Textf(a.t("common.itemsCount"), len(list)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
			scroll := gui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Width(style.Fill)).Key("board-tray-scroll")
			scroll.TrackScroll(a.boardTrayScroll)

			const (
				trayCardW   float32 = 98
				trayCardH   float32 = 78
				trayCardGap float32 = 10
				trayStep    float32 = trayCardW + trayCardGap
			)

			scrollSize := scroll.Size()
			scroll.Children(func() {
				gui.Dynamic(func() {
					a.boardRev.Get()
					a.libRev.Get()
					a.themeRev.Get()
					standalone := a.boardProject == ""
					list := a.projectAssets
					if standalone || a.tray == 1 {
						list = a.allAssets
					}
					viewW := scrollSize.Get().Width
					if viewW < 200 {
						viewW = 1100
					}
					scrollX := float32(0)
					if a.boardTrayScroll != nil {
						scrollX = a.boardTrayScroll.X()
					}
					if scrollX < 0 {
						scrollX = 0
					}
					gui.Row().Style(style.Padding(4, 14, 10, 14), style.Gap(trayCardGap), style.Align(style.Center)).Children(func() {
						n := len(list)
						if n == 0 {
							gui.Text(a.t("board.empty")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							return
						}
						minX := scrollX - 2*trayStep
						if minX < 0 {
							minX = 0
						}
						maxX := scrollX + viewW + 2*trayStep
						first := int(minX / trayStep)
						if first < 0 {
							first = 0
						}
						if first >= n {
							first = n - 1
						}
						last := int(maxX / trayStep)
						if last < first {
							last = first
						}
						if last >= n {
							last = n - 1
						}

						if first > 0 {
							leftPad := float32(first)*trayStep - trayCardGap
							if leftPad > 0 {
								gui.Box().Key("tray-lpad").Style(style.Width(leftPad), style.Height(trayCardH))
							}
						}
						for i := first; i <= last; i++ {
							item := list[i]
							name := a.assetName(item)
							dragging := gui.NewSignal(false)
							gui.ButtonBase().Key("tray-"+item.ID).
								Style(
									style.Direction(style.Vertical),
									style.Width(trayCardW),
									style.Height(trayCardH),
									style.Padding(6),
									style.Gap(4),
									style.Radius(radiusControl),
									style.Background(a.pal.surface),
									style.Hover(style.Background(a.pal.surfaceMuted)),
									style.Pressed(style.Background(a.pal.surfaceMuted), style.Scale(0.95)),
									style.Opacity(func() float32 {
										if dragging.Get() {
											return 0.28
										}
										return 1
									}),
									style.Scale(func() float32 {
										if dragging.Get() {
											return 0.54
										}
										return 1
									}),
									gui.Animate(&gui.Transition{Animation: springResponsive, Pose: true, Opacity: true, Colors: true}),
								).
								Drag(assetDrag{ID: item.ID}).
								OnDragging(dragging.Set).
								Label(name).
								Tooltip(name).
								OnClick(func() {
									a.dropAsset(item.ID, 420, 260)
								}).
								Children(func() {
									gui.Box().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
										if bm := a.requestCardBitmap(item); bm != nil {
											gui.Image(bm).Fit(gui.Contain).Style(style.Grow(1), style.Radius(6))
										} else {
											gui.Text(a.assetExt(item)).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(a.pal.inkMuted))
										}
									})
									gui.Text(name).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Width(style.Fill))
								})
						}
						if last < n-1 {
							rem := n - 1 - last
							rightPad := float32(rem)*trayStep - trayCardGap
							if rightPad > 0 {
								gui.Box().Key("tray-rpad").Style(style.Width(rightPad), style.Height(trayCardH))
							}
						}
					})
				})
			})
		})
}

func (a *App) boardInspector() {
	selKey := gui.NewMemo(func() string {
		a.boardRev.Get()
		a.themeRev.Get()
		if a.session == nil {
			return "none"
		}
		ids := a.session.SelectedIDs()
		if len(ids) == 0 {
			return "empty"
		}
		if len(ids) != 1 {
			return fmt.Sprintf("multi:%d", len(ids))
		}
		it := a.session.Items[ids[0]]
		return fmt.Sprintf("one:%s:%s:%t", ids[0], it.Kind, a.dark)
	})
	gui.Column().Key("board-insp-panel").
		Style(
			style.Width(272),
			style.Height(style.Fill),
			style.Overflow(style.Clip),
			style.Background(func() style.Color { a.themeRev.Get(); return a.pal.surface }),
			style.BorderColor(func() style.Color { a.themeRev.Get(); return a.chromeHairline() }),
			style.BorderWidth(0, 0, 0, 1),
			style.Enter(style.X(20), style.Opacity(0)),
			gui.Animate(&gui.Transition{Animation: springSmooth, Pose: true, Opacity: true}),
		).
		Children(func() {
			smoothScrollView(nil).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				gui.Dynamic(func() {
					_ = selKey.Get()
					a.syncSelectionBuffers()
					gui.Column().Style(style.Padding(16), style.Gap(14)).Children(func() {
						if a.session == nil {
							return
						}
						ids := a.session.SelectedIDs()
						if len(ids) == 0 {
							gui.Column().Style(style.Padding(24, 8), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
								gui.Box().Style(style.Width(44), style.Height(44), style.Radius(radiusControl), style.Background(a.pal.surface), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									gui.Icon(iconBoard).Style(style.Width(20), style.Height(20), style.TextColor(a.pal.inkMuted))
								})
								gui.Text(a.t("board.empty")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center), style.LineHeight(1.55))
							})
							return
						}
						if len(ids) != 1 {
							gui.Text(a.t("inspector.multi")).Style(style.FontSize(13), style.FontWeight(style.Bold))
							gui.Row().Style(style.Gap(6)).Children(func() {
								gui.Button(a.t("board.group")).Key("binsp-grp").Style(style.Grow(1), style.Radius(radiusControl)).OnClick(func() {
									a.groupSelection()
									a.bumpBoard()
								})
								gui.Button(a.t("board.delete")).Key("binsp-del").Style(style.Grow(1), style.Radius(radiusControl), style.TextColor(style.Palette.Danger)).OnClick(func() {
									a.confirmDeleteSelection()
								})
							})
							return
						}
						item := a.session.Items[ids[0]]
						itemID := item.ID

						gui.Column().Style(style.Gap(6)).Children(func() {
							a.sectionLabel(a.t("board.notes"))
							notesSig := a.wireString(&a.notesBuf)
							gui.TextInput(notesSig).Key("notes").Style(style.Width(style.Fill)).OnChange(func() {
								a.notesBuf = notesSig.Peek()
								if a.session == nil || a.boundID == "" {
									return
								}
								a.session.SetNotes(a.boundID, a.notesBuf)
								a.markBoard()
							})
						})

						if item.Kind == model.KindText || item.Kind == model.KindFrame {
							gui.Column().Style(style.Gap(6)).Children(func() {
								lbl := a.t("board.body")
								if item.Kind == model.KindFrame {
									lbl = a.t("board.toolFrame")
								}
								a.sectionLabel(lbl)
								editSig := a.wireString(&a.editText)
								var bodyEl gui.Element
								if item.Kind == model.KindText {
									bodyEl = gui.TextArea(editSig).Key("body").
										Style(style.Width(style.Fill), style.Height(96)).
										OnChange(func() {
											a.editText = editSig.Peek()
											a.commitEditText()
											a.repaintBoard()
										})
								} else {
									bodyEl = gui.TextInput(editSig).Key("body").Style(style.Width(style.Fill)).OnChange(func() {
										a.editText = editSig.Peek()
										a.commitEditText()
										a.repaintBoard()
									})
								}
								if a.focusBody {
									bodyEl.AutoFocus()
									a.focusBody = false
								}
								gui.Watch(a.boardRev.Get, func(_, _ int) {
									if a.focusBody && bodyEl.Valid() {
										bodyEl.Focus()
										a.focusBody = false
									}
								})
							})
						}
						if item.Kind == model.KindText {
							gui.Column().Style(style.Gap(6)).Children(func() {
								fontSizeSig := a.wireFloat64(&a.fontSizeBuf)
								gui.Dynamic(func() {
									fs := fontSizeSig.Get()
									a.sectionLabel(fmt.Sprintf("%s (%.0fpx)", a.t("board.fontSize"), fs))
								})
								gui.Slider(fontSizeSig, 10, 72).Key("board-fsize").Style(style.Width(style.Fill)).OnChange(func() {
									a.fontSizeBuf = fontSizeSig.Peek()
									if a.session == nil || a.boundID == "" {
										return
									}
									cur := a.session.Items[a.boundID]
									cur.FontSize = a.fontSizeBuf
									a.fitBoardTextHeight(&cur)
									a.session.Items[a.boundID] = cur
									a.markBoard()
									a.repaintBoard()
								})
							})
						}

						// Reactive properties (color, stroke width, dashed, transform readout).
						gui.Dynamic(func() {
							a.boardRev.Get()
							a.themeRev.Get()
							if a.session == nil {
								return
							}
							curItem, ok := a.session.Items[itemID]
							if !ok {
								return
							}
							if curItem.Kind == model.KindText || curItem.Kind == model.KindRect || curItem.Kind == model.KindArrow || curItem.Kind == model.KindFrame || curItem.Kind == model.KindStroke || curItem.Kind == model.KindHighlight {
								gui.Column().Style(style.Gap(8), style.Padding(12), style.Radius(radiusControl), style.Background(a.pal.surfaceRaised), style.BorderWidth(1), style.BorderColor(a.chromeHairline())).Children(func() {
									a.sectionLabel(a.t("board.strokeColor"))
									gui.Row().Style(style.Gap(5), style.Wrap(true), style.Align(style.Center)).Children(func() {
										for _, hex := range boardStudioColors {
											hc := hex
											col, ok := parseHexColor(hc)
											if !ok {
												continue
											}
											sel := curItem.Color == hc
											bw := float32(1)
											bc := a.chromeHairline()
											if sel {
												bw = 2
												bc = a.pal.controlOn
											}
											gui.ButtonBase().Key("binsp-col-"+hc).
												Style(
													style.Width(18),
													style.Height(18),
													style.Radius(radiusPill),
													style.Background(col),
													style.BorderWidth(bw),
													style.BorderColor(bc),
												).
												Tooltip(hc).
												OnClick(func() {
													a.session.RecordUndo()
													cur := a.session.Items[itemID]
													cur.Color = hc
													a.session.Items[itemID] = cur
													a.boardStrokeColor = hc
													a.markBoard()
													a.flushBoard(true)
													a.bumpBoard()
												})
										}
									})
									if curItem.Kind != model.KindText {
										a.sectionLabel(a.t("board.strokeWidth"))
										gui.Row().Style(style.Gap(4)).Children(func() {
											for _, wOpt := range []struct {
												lbl string
												val float64
											}{{"2px", 2}, {"4px", 4}, {"8px", 8}} {
												wo := wOpt
												active := math.Abs(curItem.StrokeWidth-wo.val) < 1.1
												a.toolButton("binsp-sw-"+wo.lbl, nil, wo.lbl, active).Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Padding(4, 6)).OnClick(func() {
													a.session.RecordUndo()
													cur := a.session.Items[itemID]
													cur.StrokeWidth = wo.val
													a.session.Items[itemID] = cur
													a.boardStrokeWidth = wo.val
													a.markBoard()
													a.flushBoard(true)
													a.bumpBoard()
												})
											}
										})
									}
									if curItem.Kind == model.KindRect || curItem.Kind == model.KindArrow || curItem.Kind == model.KindFrame {
										gui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
											gui.Text(a.t("board.dashed")).Style(style.FontSize(12), style.TextColor(a.pal.ink), style.Grow(1))
											dashed := curItem.Dashed
											a.arcSwitch("binsp-dashed-"+itemID, &dashed, func() {
												a.session.RecordUndo()
												cur := a.session.Items[itemID]
												cur.Dashed = dashed
												a.session.Items[itemID] = cur
												a.markBoard()
												a.flushBoard(true)
												a.bumpBoard()
											})
										})
									}
								})
							}

							gui.Column().Style(style.Gap(6), style.Padding(12), style.Radius(radiusControl), style.Background(a.pal.surface)).Children(func() {
								a.sectionLabel(a.t("board.transform"))
								a.metaRow("X / Y", fmt.Sprintf("%.0f, %.0f", curItem.X, curItem.Y))
								scale := curItem.Scale
								if scale == 0 {
									scale = 1
								}
								a.metaRow("Scale", fmt.Sprintf("%.0f%%", scale*100))
								a.metaRow("Rotation", fmt.Sprintf("%.1f°", curItem.Rotation))
								a.metaRow("Layer", fmt.Sprintf("Z %d", curItem.ZIndex))
							})
						})

						gui.Button(a.t("board.delete")).Key("binsp-remove").
							Style(style.Width(style.Fill), style.Radius(radiusControl), style.TextColor(style.Palette.
								Danger)).
							OnClick(func() { a.confirmDeleteSelection() })
					})
				})
			})
		})
}

func (a *App) syncSelectionBuffers() {
	if a.session == nil {
		a.boundID = ""
		return
	}
	ids := a.session.SelectedIDs()
	if len(ids) != 1 {
		a.boundID = ""
		return
	}
	if ids[0] == a.boundID {
		return
	}
	a.boundID = ids[0]
	item := a.session.Items[ids[0]]
	a.notesBuf = item.Notes
	a.editText = item.Text
	if item.FontSize > 0 {
		a.fontSizeBuf = item.FontSize
	} else {
		a.fontSizeBuf = 18
	}
	a.syncFieldsToSignals()
}

func (a *App) commitEditText() {
	if a.session == nil || a.boundID == "" {
		return
	}
	item, ok := a.session.Items[a.boundID]
	if !ok || item.Text == a.editText {
		return
	}
	a.session.SetText(a.boundID, a.editText)
	if cur, exists := a.session.Items[a.boundID]; exists && cur.Kind == model.KindText {
		a.fitBoardTextHeight(&cur)
		a.session.Items[a.boundID] = cur
	}
	a.markBoard()
}

// fitBoardTextHeight grows a text box's height automatically when wrapped or
// multiline text exceeds its current vertical bounds.
func (a *App) fitBoardTextHeight(cur *model.Placement) {
	if cur == nil || cur.Kind != model.KindText || cur.Text == "" {
		return
	}
	fs := cur.FontSize
	if fs <= 0 {
		fs = 18
	}
	maxW := float32(cur.Width - 12)
	if maxW < 24 {
		maxW = 24
	}
	l := gui.ShapeText(cur.Text, style.FontSize(float32(fs)), maxW)
	needH := float64(l.Height) + 14
	if needH > cur.Height {
		cur.Height = needH
	}
}

// paintWrappedBoardText draws multiline, auto-wrapping text cleanly clipped
// inside a board text item's bounding rect.
func paintWrappedBoardText(p *gui.Painter, rect gui.Rect, pad float32, text string, fontSize float32, col style.Color) {
	if text == "" || rect.W <= 2 || rect.H <= 2 {
		return
	}
	if fontSize < 1 {
		fontSize = 1
	}
	if pad < 2 {
		pad = 2
	}
	if pad > 16 {
		pad = 16
	}
	maxW := rect.W - pad*2
	if maxW < 4 {
		maxW = 4
	}
	p.Clip(rect, 0, func() {
		paintWrappedText(p, rect.X+pad, rect.Y+pad, maxW, text, fontSize, col)
	})
}

func (a *App) markBoard() {
	if a.session == nil {
		return
	}
	a.session.Touch(time.Now())
	a.armFlush()
}

func (a *App) armFlush() {
	if a.flushArmed || a.win == nil || a.session == nil || !a.session.Dirty() {
		return
	}
	a.flushArmed = true
	win := a.win
	go func() {
		time.Sleep(canvas.FlushDelay)
		win.Update(func() {
			a.flushArmed = false
			a.mu.Lock()
			closed := a.closed
			a.mu.Unlock()
			if closed {
				return
			}
			a.flushBoard(false)
			if a.session != nil && a.session.Dirty() {
				a.armFlush()
			}
		})
	}()
}

func (a *App) flushBoard(force bool) {
	if a.session == nil || a.projects == nil || a.boardID == "" {
		return
	}
	items, ok := a.session.Flush(time.Now(), force)
	if !ok {
		return
	}
	if err := a.projects.SavePlacements(a.boardID, items); err != nil {
		a.status = err.Error()
		a.session.Touch(time.Now())
		a.armFlush()
		return
	}
	a.scheduleAutoSync(4 * time.Second)
}

func (a *App) boardUndo() {
	if a.session == nil || !a.session.Undo() {
		return
	}
	a.boundID = ""
	a.gesture = gesture{}
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) boardRedo() {
	if a.session == nil || !a.session.Redo() {
		return
	}
	a.boundID = ""
	a.gesture = gesture{}
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) groupSelection() {
	if a.session == nil {
		return
	}
	snap := a.session.Snapshot()
	if _, err := a.session.Group(a.session.SelectedIDs()); err != nil {
		a.status = a.t("board.needTwo")
		return
	}
	a.session.PushUndo(snap)
	a.boundID = ""
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) ungroupSelection() {
	if a.session == nil {
		return
	}
	a.session.RecordUndo()
	a.session.Ungroup(a.session.SelectedIDs())
	a.boundID = ""
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) nudgeZ(front bool) {
	if a.session == nil {
		return
	}
	ids := a.session.SelectedIDs()
	if len(ids) != 1 {
		return
	}
	a.session.RecordUndo()
	if front {
		a.session.BringFront(ids[0])
	} else {
		a.session.BringBack(ids[0])
	}
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) deleteBoardSelectionInstant() {
	if a.session == nil || len(a.session.SelectedIDs()) == 0 {
		return
	}
	a.session.RecordUndo()
	a.session.Delete(a.session.SelectedIDs())
	a.boundID = ""
	a.gesture = gesture{}
	a.markBoard()
	a.flushBoard(true)
}

func (a *App) confirmDeleteSelection() {
	if a.session == nil || len(a.session.SelectedIDs()) == 0 {
		return
	}
	a.ask(a.t("board.delete"), a.t("board.deleteNote"), a.t("common.remove"), func() {
		if a.session == nil {
			return
		}
		a.session.RecordUndo()
		a.session.Delete(a.session.SelectedIDs())
		a.boundID = ""
		a.markBoard()
		a.flushBoard(true)
	})
}

func (a *App) dropAsset(id string, x, y float64) {
	if a.session == nil {
		return
	}
	asset, ok := a.assetByID[id]
	if !ok && a.lib != nil {
		loaded, err := a.lib.Get(id)
		if err != nil {
			a.status = err.Error()
			return
		}
		asset = loaded
		a.assetByID[id] = asset
	}
	if asset.ID == "" {
		return
	}
	wx, wy := a.session.ScreenToWorld(x, y)
	a.session.RecordUndo()
	a.session.PlaceImage(asset.ID, wx, wy, float64(asset.Width), float64(asset.Height))
	if a.projectID != "" && a.projects != nil {
		_ = a.projects.Reference(a.projectID, asset.ID)
	}
	a.boundID = ""
	a.markBoard()
	a.flushBoard(true)
	a.reload()
	a.bumpBoard()
}

func (a *App) boardKeyUp(ev gui.KeyEvent) bool {
	if a.session == nil {
		return false
	}
	if ev.Key == gui.KeySpace {
		a.spaceDown = false
		return true
	}
	return false
}

func (a *App) boardScroll(ev gui.ScrollEvent) bool {
	s := a.session
	if s == nil {
		return false
	}
	factor := 1.0
	if ev.Precise {
		factor = math.Exp(float64(-ev.DY) * 0.01)
	} else if ev.DY < 0 {
		factor = 1.1
	} else if ev.DY > 0 {
		factor = 1 / 1.1
	}
	s.ZoomAt(float64(ev.X), float64(ev.Y), factor)
	a.bumpBoard()
	return true
}

func (a *App) boardPointer(ev gui.PointerEvent) {
	if a.session == nil {
		return
	}
	switch ev.Kind {
	case gui.PointerPress:
		if a.pointerDown(ev) {
			a.bumpBoard()
		}
	case gui.PointerMove:
		if a.pointerMove(ev) {
			a.repaintBoard()
		}
	case gui.PointerRelease, gui.PointerCancel:
		if a.pointerUp(ev) {
			a.bumpBoard()
		}
	}
}

func (a *App) boardKey(ev gui.KeyEvent) bool {
	s := a.session
	if s == nil {
		return false
	}
	if ev.Key == gui.KeySpace {
		a.spaceDown = true
		return true
	}
	if ev.Repeat {
		return false
	}
	ctrl := ev.Mods&(gui.Ctrl|gui.Cmd) != 0
	shift := ev.Mods&gui.Shift != 0
	switch ev.Key {
	case gui.KeyZ:
		if ctrl {
			if shift {
				a.boardRedo()
			} else {
				a.boardUndo()
			}
			a.bumpBoard()
			return true
		}
	case gui.KeyY:
		if ctrl {
			a.boardRedo()
			a.bumpBoard()
			return true
		}
	case gui.KeyV:
		if !ctrl {
			a.tool = boardToolSelect
			a.bumpBoard()
			return true
		}
	case gui.KeyH:
		if !ctrl {
			a.tool = boardToolPan
			a.bumpBoard()
			return true
		}
	case gui.KeyT:
		if !ctrl {
			a.tool = boardToolText
			a.bumpBoard()
			return true
		}
	case gui.KeyP:
		if !ctrl {
			a.tool = boardToolPen
			a.bumpBoard()
			return true
		}
	case gui.KeyM:
		if !ctrl {
			a.tool = boardToolHighlight
			a.bumpBoard()
			return true
		}
	case gui.KeyE:
		if !ctrl {
			a.tool = boardToolEraser
			a.bumpBoard()
			return true
		}
	case gui.KeyR:
		if !ctrl {
			a.tool = boardToolRect
			a.bumpBoard()
			return true
		}
	case gui.KeyA:
		if !ctrl {
			a.tool = boardToolArrow
			a.bumpBoard()
			return true
		}
	case gui.KeyF:
		if !ctrl {
			a.tool = boardToolFrame
			a.bumpBoard()
			return true
		}
	case gui.KeyG:
		if !ctrl {
			return false
		}
		if shift {
			a.ungroupSelection()
		} else {
			a.groupSelection()
		}
		a.bumpBoard()
		return true
	case gui.KeyDelete, gui.KeyBackspace:
		a.deleteBoardSelectionInstant()
		a.bumpBoard()
		return true
	case gui.KeyBracketRight:
		a.nudgeZ(true)
		a.bumpBoard()
		return true
	case gui.KeyBracketLeft:
		a.nudgeZ(false)
		a.bumpBoard()
		return true
	case gui.KeyEscape:
		s.Select("", false)
		a.boundID = ""
		a.gesture = gesture{}
		a.bumpBoard()
		return true
	}
	return false
}

func (a *App) pointerDown(ev gui.PointerEvent) bool {
	s := a.session
	wx, wy := s.ScreenToWorld(float64(ev.X), float64(ev.Y))
	if ev.Button == 2 || a.spaceDown || (a.tool == 1 && ev.Button == 0) {
		a.gesture = gesture{kind: "pan", x0: float64(ev.X), y0: float64(ev.Y), panX: s.PanX, panY: s.PanY}
		return true
	}
	if ev.Button != 0 {
		return false
	}
	switch a.tool {
	case boardToolPen, boardToolHighlight:
		kind := "draw-pen"
		if a.tool == boardToolHighlight {
			kind = "draw-hl"
		}
		a.gesture = gesture{kind: kind, wx0: wx, wy0: wy, mx1: wx, my1: wy, pts: []float64{wx, wy}}
		return true
	case boardToolEraser:
		a.gesture = gesture{kind: "erase", start: s.Snapshot(), wx0: wx, wy0: wy}
		a.eraseAnnotationAt(wx, wy)
		return true
	case boardToolRect:
		a.gesture = gesture{kind: "draw-rect", wx0: wx, wy0: wy, mx1: wx, my1: wy}
		return true
	case boardToolArrow:
		a.gesture = gesture{kind: "draw-arrow", wx0: wx, wy0: wy, mx1: wx, my1: wy}
		return true
	case boardToolFrame:
		a.gesture = gesture{kind: "draw-frame", wx0: wx, wy0: wy, mx1: wx, my1: wy}
		return true
	case boardToolText:
		if id, part, ok := s.Hit(wx, wy); ok && part == "body" && s.Items[id].Kind == model.KindText {
			s.Select(id, false)
			a.boundID = ""
			a.focusBody = true
			return true
		}
		if _, _, ok := s.Hit(wx, wy); !ok {
			s.RecordUndo()
			s.PlaceText(a.t("board.placeholder"), wx, wy)
			a.boundID = ""
			a.focusBody = true
			a.tool = boardToolSelect
			a.markBoard()
			a.flushBoard(true)
			return true
		}
	}
	id, part, ok := s.Hit(wx, wy)
	if !ok {
		s.Select("", false)
		a.boundID = ""
		a.gesture = gesture{kind: "marquee", wx0: wx, wy0: wy, mx1: wx, my1: wy}
		return true
	}
	if part == "arrow-p0" || part == "arrow-p1" || part == "resize-tl" || part == "resize-tr" || part == "resize-br" || part == "resize-bl" {
		a.gesture = gesture{
			kind: part, ids: []string{id}, start: s.Snapshot(),
			wx0: wx, wy0: wy,
		}
		return true
	}
	if part == "scale" || part == "rotate" || part == "width" {
		item := s.Items[id]
		w := canvas.World(s.Items, id)
		g := gesture{
			kind: part, ids: []string{id}, start: s.Snapshot(),
			wx0: wx, wy0: wy, cx: w.X, cy: w.Y,
			startScale: item.ScaleOrOne(), startRot: item.Rotation, startWidth: item.Width,
		}
		g.startDist = math.Hypot(wx-w.X, wy-w.Y)
		g.startAngle = math.Atan2(wy-w.Y, wx-w.X) * 180 / math.Pi
		lx, _ := canvas.WorldToLocal(s.Items, id, wx, wy)
		g.startLocal = lx
		g.sign = 1
		if lx < 0 {
			g.sign = -1
		}
		a.gesture = g
		return true
	}
	shift := ev.Mods&gui.Shift != 0
	if shift {
		s.Select(id, true)
	} else if !s.Selected[id] {
		s.Select(id, false)
	}
	if ev.Clicks >= 2 && (s.Items[id].Kind == model.KindText || s.Items[id].Kind == model.KindFrame) {
		a.boundID = ""
		a.focusBody = true
		return true
	}
	// Section Frame behavior: moving a Section Frame moves all items inside it together.
	moveIDs := s.SelectedIDs()
	seenMove := map[string]bool{}
	for _, mid := range moveIDs {
		seenMove[mid] = true
	}
	for _, mid := range s.SelectedIDs() {
		if s.Items[mid].Kind == model.KindFrame {
			for _, childID := range s.FrameContainedIDs(mid) {
				if !seenMove[childID] {
					seenMove[childID] = true
					moveIDs = append(moveIDs, childID)
				}
			}
		}
	}
	a.gesture = gesture{
		kind: "move", ids: moveIDs, start: s.Snapshot(),
		wx0: wx, wy0: wy,
	}
	return true
}

func snapAngle15(x0, y0, x1, y1 float64) (float64, float64) {
	dx, dy := x1-x0, y1-y0
	d := math.Hypot(dx, dy)
	if d < 1 {
		return x1, y1
	}
	step := math.Pi / 12.0 // 15 degrees
	ang := math.Round(math.Atan2(dy, dx)/step) * step
	return x0 + d*math.Cos(ang), y0 + d*math.Sin(ang)
}

func (a *App) pointerMove(ev gui.PointerEvent) bool {
	s := a.session
	g := a.gesture
	if g.kind == "" {
		return false
	}
	wx, wy := s.ScreenToWorld(float64(ev.X), float64(ev.Y))
	shift := ev.Mods&gui.Shift != 0
	switch g.kind {
	case "pan":
		s.PanX = g.panX + (float64(ev.X) - g.x0)
		s.PanY = g.panY + (float64(ev.Y) - g.y0)
	case "marquee":
		a.gesture.mx1 = wx
		a.gesture.my1 = wy
	case "draw-pen", "draw-hl":
		pts := a.gesture.pts
		if len(pts) >= 2 {
			lx, ly := pts[len(pts)-2], pts[len(pts)-1]
			if math.Hypot(wx-lx, wy-ly) >= 2.5 {
				a.gesture.pts = append(pts, wx, wy)
			}
		} else {
			a.gesture.pts = append(pts, wx, wy)
		}
		a.gesture.mx1 = wx
		a.gesture.my1 = wy
	case "draw-arrow":
		if shift {
			wx, wy = snapAngle15(g.wx0, g.wy0, wx, wy)
		}
		a.gesture.mx1 = wx
		a.gesture.my1 = wy
	case "draw-rect", "draw-frame":
		a.gesture.mx1 = wx
		a.gesture.my1 = wy
	case "arrow-p0", "arrow-p1":
		if len(g.ids) == 1 {
			idx := 0
			if g.kind == "arrow-p1" {
				idx = 1
			}
			if shift {
				if it, ok := s.Items[g.ids[0]]; ok && len(it.Points) >= 4 {
					ax, ay := it.X+it.Points[2], it.Y+it.Points[3]
					if idx == 1 {
						ax, ay = it.X+it.Points[0], it.Y+it.Points[1]
					}
					wx, wy = snapAngle15(ax, ay, wx, wy)
				}
			}
			s.SetArrowEndpoint(g.ids[0], idx, wx, wy)
			a.markBoard()
		}
	case "resize-tl", "resize-tr", "resize-br", "resize-bl":
		if len(g.ids) == 1 {
			s.ResizeCorner(g.start, g.ids[0], g.kind, wx, wy)
			a.markBoard()
		}
	case "erase":
		a.eraseAnnotationAt(wx, wy)
	case "move":
		s.Move(g.start, g.ids, wx-g.wx0, wy-g.wy0)
		a.markBoard()
	case "scale":
		cur := math.Hypot(wx-g.cx, wy-g.cy)
		if g.startDist > 0.5 && len(g.ids) == 1 {
			s.SetScale(g.ids[0], g.startScale*cur/g.startDist)
			a.markBoard()
		}
	case "rotate":
		if len(g.ids) == 1 {
			ang := math.Atan2(wy-g.cy, wx-g.cx) * 180 / math.Pi
			s.SetRotation(g.ids[0], g.startRot+(ang-g.startAngle))
			a.markBoard()
		}
	case "width":
		if len(g.ids) == 1 {
			lx, _ := canvas.WorldToLocal(s.Items, g.ids[0], wx, wy)
			s.SetWidth(g.ids[0], g.startWidth+g.sign*(lx-g.startLocal)*2)
			a.markBoard()
		}
	}
	return true
}

func (a *App) pointerUp(ev gui.PointerEvent) bool {
	s := a.session
	g := a.gesture
	switch g.kind {
	case "marquee":
		a.applyMarquee(ev.Mods&gui.Shift != 0)
	case "draw-pen", "draw-hl":
		if s != nil && len(g.pts) >= 4 {
			minX, minY := g.pts[0], g.pts[1]
			maxX, maxY := minX, minY
			for i := 2; i+1 < len(g.pts); i += 2 {
				if g.pts[i] < minX {
					minX = g.pts[i]
				}
				if g.pts[i] > maxX {
					maxX = g.pts[i]
				}
				if g.pts[i+1] < minY {
					minY = g.pts[i+1]
				}
				if g.pts[i+1] > maxY {
					maxY = g.pts[i+1]
				}
			}
			cx, cy := (minX+maxX)/2, (minY+maxY)/2
			local := make([]float64, len(g.pts))
			for i := 0; i+1 < len(g.pts); i += 2 {
				local[i] = g.pts[i] - cx
				local[i+1] = g.pts[i+1] - cy
			}
			kind := model.KindStroke
			sw := a.boardStrokeWidth
			op := 1.0
			if g.kind == "draw-hl" {
				kind = model.KindHighlight
				sw = max(14.0, a.boardStrokeWidth*4.5)
				op = 0.34
			}
			s.RecordUndo()
			s.PlaceAnnotation(model.Placement{
				Kind:        kind,
				X:           cx,
				Y:           cy,
				Width:       max(12.0, maxX-minX),
				Height:      max(12.0, maxY-minY),
				Scale:       1,
				Color:       a.boardStrokeColor,
				StrokeWidth: sw,
				Opacity:     op,
				Points:      local,
			})
			a.markBoard()
			a.flushBoard(true)
		}
	case "draw-rect", "draw-frame":
		if s != nil {
			w := math.Abs(g.mx1 - g.wx0)
			h := math.Abs(g.my1 - g.wy0)
			if w >= 12 && h >= 12 {
				cx := (g.wx0 + g.mx1) / 2
				cy := (g.wy0 + g.my1) / 2
				kind := model.KindRect
				label := ""
				if g.kind == "draw-frame" {
					kind = model.KindFrame
					label = "Section"
				}
				s.RecordUndo()
				s.PlaceAnnotation(model.Placement{
					Kind:        kind,
					Text:        label,
					X:           cx,
					Y:           cy,
					Width:       w,
					Height:      h,
					Scale:       1,
					Color:       a.boardStrokeColor,
					StrokeWidth: a.boardStrokeWidth,
				})
				a.tool = boardToolSelect
				a.markBoard()
				a.flushBoard(true)
			}
		}
	case "draw-arrow":
		if s != nil && math.Hypot(g.mx1-g.wx0, g.my1-g.wy0) >= 12 {
			cx := (g.wx0 + g.mx1) / 2
			cy := (g.wy0 + g.my1) / 2
			s.RecordUndo()
			s.PlaceAnnotation(model.Placement{
				Kind:        model.KindArrow,
				X:           cx,
				Y:           cy,
				Width:       max(16.0, math.Abs(g.mx1-g.wx0)),
				Height:      max(16.0, math.Abs(g.my1-g.wy0)),
				Scale:       1,
				Color:       a.boardStrokeColor,
				StrokeWidth: a.boardStrokeWidth,
				Points:      []float64{g.wx0 - cx, g.wy0 - cy, g.mx1 - cx, g.my1 - cy},
			})
			a.tool = boardToolSelect
			a.markBoard()
			a.flushBoard(true)
		}
	case "erase":
		if s != nil && len(s.Items) != len(g.start) {
			s.PushUndo(g.start)
		}
		a.flushBoard(true)
	case "move", "scale", "rotate", "width", "arrow-p0", "arrow-p1", "resize-tl", "resize-tr", "resize-br", "resize-bl":
		if s != nil && g.start != nil && boardItemsMoved(g.start, s.Items) {
			s.PushUndo(g.start)
		}
		a.flushBoard(true)
	}
	a.gesture = gesture{}
	return true
}

func boardItemsMoved(before, after map[string]model.Placement) bool {
	if len(before) != len(after) {
		return true
	}
	for id, a := range before {
		b, ok := after[id]
		if !ok {
			return true
		}
		if a.X != b.X || a.Y != b.Y || a.Scale != b.Scale || a.Rotation != b.Rotation || a.Width != b.Width || a.Height != b.Height || len(a.Points) != len(b.Points) {
			return true
		}
		for i := range a.Points {
			if a.Points[i] != b.Points[i] {
				return true
			}
		}
	}
	return false
}

func (a *App) eraseAnnotationAt(wx, wy float64) {
	s := a.session
	if s == nil {
		return
	}
	id, _, ok := s.Hit(wx, wy)
	if !ok {
		return
	}
	it, exists := s.Items[id]
	if !exists {
		return
	}
	switch it.Kind {
	case model.KindStroke, model.KindHighlight, model.KindRect, model.KindArrow, model.KindFrame:
		s.Delete([]string{id})
		a.markBoard()
	}
}

func (a *App) applyMarquee(shift bool) {
	s := a.session
	g := a.gesture
	box := canvas.Box{
		MinX: math.Min(g.wx0, g.mx1),
		MinY: math.Min(g.wy0, g.my1),
		MaxX: math.Max(g.wx0, g.mx1),
		MaxY: math.Max(g.wy0, g.my1),
	}
	if box.MaxX-box.MinX < 2 && box.MaxY-box.MinY < 2 {
		return
	}
	hit := map[string]bool{}
	for id := range s.Items {
		if canvas.Bounds(s.Items, id).Intersects(box) {
			hit[id] = true
		}
	}
	if !shift {
		s.Selected = map[string]bool{}
	}
	for id := range hit {
		parent := s.Items[id].ParentID
		covered := false
		for parent != "" {
			if hit[parent] {
				covered = true
				break
			}
			next, ok := s.Items[parent]
			if !ok {
				break
			}
			parent = next.ParentID
		}
		if !covered {
			s.Selected[id] = true
		}
	}
	a.boundID = ""
}

func (a *App) paintBoard(p *gui.Painter, r gui.Rect) {
	s := a.session
	if s == nil {
		return
	}
	// Strictly clip all canvas rendering to the board viewport so pan/zoomed
	// placements never bleed over the toolbar, inspector, or bottom tray.
	p.Clip(r, 0, func() {
		a.paintBoardClipped(p, r)
	})
}

func (a *App) paintBoardClipped(p *gui.Painter, r gui.Rect) {
	s := a.session
	// Subtle infinite studio dot grid.
	zoom := s.Zoom
	if zoom <= 0 {
		zoom = 1
	}
	step := 28.0 * zoom
	for step < 18 {
		step *= 2
	}
	for step > 64 {
		step /= 2
	}
	offX := math.Mod(s.PanX*zoom, step)
	if offX < 0 {
		offX += step
	}
	offY := math.Mod(s.PanY*zoom, step)
	if offY < 0 {
		offY += step
	}
	dotColor := a.pal.paperGrid
	if dotColor.A > 0 {
		for y := offY; y < float64(r.H); y += step {
			for x := offX; x < float64(r.W); x += step {
				p.Fill(gui.Rect{X: r.X + float32(x) - 1, Y: r.Y + float32(y) - 1, W: 2, H: 2}, dotColor, 1)
			}
		}
	}

	for _, id := range s.Visible(float64(r.W), float64(r.H)) {
		a.paintItem(p, r, id)
	}
	// Live preview while drawing Pen / Highlighter / Rect / Arrow / Frame / Marquee.
	switch a.gesture.kind {
	case "marquee":
		x0, y0 := s.WorldToScreen(a.gesture.wx0, a.gesture.wy0)
		x1, y1 := s.WorldToScreen(a.gesture.mx1, a.gesture.my1)
		rect := gui.Rect{
			X: r.X + float32(math.Min(x0, x1)),
			Y: r.Y + float32(math.Min(y0, y1)),
			W: float32(math.Abs(x1 - x0)),
			H: float32(math.Abs(y1 - y0)),
		}
		p.Fill(rect, style.RGBA(a.accent.R, a.accent.G, a.accent.B, 0.18), 0)
		p.Border(rect, a.accent, 1, 0)
	case "draw-pen", "draw-hl":
		if len(a.gesture.pts) >= 4 {
			col := style.Hex("#FF5C33")
			if c2, ok := parseHexColor(a.boardStrokeColor); ok {
				col = c2
			}
			sw := float32(max(1.5, a.boardStrokeWidth*zoom))
			if a.gesture.kind == "draw-hl" {
				col = style.RGBA(col.R, col.G, col.B, 0.34)
				sw = float32(max(10.0, a.boardStrokeWidth*4.5*zoom))
			}
			var path gui.Path
			path.Cap(gui.RoundCap).Join(gui.RoundJoin)
			sx0, sy0 := s.WorldToScreen(a.gesture.pts[0], a.gesture.pts[1])
			path.MoveTo(r.X+float32(sx0), r.Y+float32(sy0))
			for i := 2; i+1 < len(a.gesture.pts); i += 2 {
				sx, sy := s.WorldToScreen(a.gesture.pts[i], a.gesture.pts[i+1])
				path.LineTo(r.X+float32(sx), r.Y+float32(sy))
			}
			p.StrokePath(&path, sw, col)
		}
	case "draw-rect", "draw-frame":
		col := style.Hex("#FF5C33")
		if c2, ok := parseHexColor(a.boardStrokeColor); ok {
			col = c2
		}
		x0, y0 := s.WorldToScreen(a.gesture.wx0, a.gesture.wy0)
		x1, y1 := s.WorldToScreen(a.gesture.mx1, a.gesture.my1)
		rect := gui.Rect{
			X: r.X + float32(math.Min(x0, x1)),
			Y: r.Y + float32(math.Min(y0, y1)),
			W: float32(math.Abs(x1 - x0)),
			H: float32(math.Abs(y1 - y0)),
		}
		if a.gesture.kind == "draw-frame" {
			p.Fill(rect, style.RGBA(col.R, col.G, col.B, 0.04), 8)
			p.Border(rect, style.RGBA(col.R, col.G, col.B, 0.78), 1.5, 8)
		} else {
			p.Fill(rect, style.RGBA(col.R, col.G, col.B, 0.08), 8)
			p.Border(rect, col, float32(max(1.5, a.boardStrokeWidth*zoom)), 8)
		}
	case "draw-arrow":
		col := style.Hex("#FF5C33")
		if c2, ok := parseHexColor(a.boardStrokeColor); ok {
			col = c2
		}
		x0, y0 := s.WorldToScreen(a.gesture.wx0, a.gesture.wy0)
		x1, y1 := s.WorldToScreen(a.gesture.mx1, a.gesture.my1)
		paintArrowVec(p, r.X+float32(x0), r.Y+float32(y0), r.X+float32(x1), r.Y+float32(y1), float32(max(2.0, a.boardStrokeWidth*zoom)), col, false)
	}
}

// paintArrowVec draws a true 360-degree vector arrow using gui.Path (never
// Painter.Line, which is axis-aligned only!) with an open
// rounded chevron arrowhead and optional dashed shaft.
func paintArrowVec(p *gui.Painter, x0, y0, x1, y1, width float32, col style.Color, dashed bool) {
	dx := float64(x1 - x0)
	dy := float64(y1 - y0)
	dist := math.Hypot(dx, dy)
	if dist < 2 {
		return
	}
	var shaft gui.Path
	shaft.Cap(gui.RoundCap).Join(gui.RoundJoin).MoveTo(x0, y0).LineTo(x1, y1)
	if dashed {
		shaft.Dash(0, max(6, width*3), max(5, width*2.2))
	}
	p.StrokePath(&shaft, width, col)

	if dist < 6 {
		return
	}
	ang := math.Atan2(dy, dx)
	head := math.Min(20.0, math.Max(10.0, float64(width)*3.6))
	if head > dist*0.45 {
		head = dist * 0.45
	}
	spread := 0.48
	ax := x1 - float32(head*math.Cos(ang-spread))
	ay := y1 - float32(head*math.Sin(ang-spread))
	bx := x1 - float32(head*math.Cos(ang+spread))
	by := y1 - float32(head*math.Sin(ang+spread))
	var chevron gui.Path
	chevron.Cap(gui.RoundCap).Join(gui.RoundJoin).
		MoveTo(ax, ay).
		LineTo(x1, y1).
		LineTo(bx, by)
	p.StrokePath(&chevron, width, col)
}

func paintPlacementAnnotation(p *gui.Painter, item model.Placement, rect gui.Rect, cx, cy float32, scale, zoom float64) {
	col := style.Hex("#FF5C33")
	if c2, ok := parseHexColor(item.Color); ok {
		col = c2
	}
	sw := item.StrokeWidth
	if sw <= 0 {
		sw = 3
	}
	pxW := float32(max(1.5, sw*scale*zoom))
	switch item.Kind {
	case model.KindFrame:
		p.Fill(rect, style.RGBA(col.R, col.G, col.B, 0.035), 8)
		if item.Dashed {
			p.StrokeDashed(rect, style.RGBA(col.R, col.G, col.B, 0.72), 8, 1.5)
		} else {
			p.Border(rect, style.RGBA(col.R, col.G, col.B, 0.72), 1.5, 8)
		}
		title := item.Text
		if title == "" {
			title = "Section"
		}
		fs := float32(max(11.0, 12.5*zoom))
		paintText(p, rect.X+6, rect.Y-fs-6, title, fs, style.RGBA(col.R, col.G, col.B, 0.92))
	case model.KindRect:
		p.Fill(rect, style.RGBA(col.R, col.G, col.B, 0.08), 8)
		if item.Dashed {
			p.StrokeDashed(rect, col, 8, pxW)
		} else {
			p.Border(rect, col, pxW, 8)
		}
	case model.KindArrow:
		if len(item.Points) >= 4 {
			x0 := cx + float32(item.Points[0]*scale*zoom)
			y0 := cy + float32(item.Points[1]*scale*zoom)
			x1 := cx + float32(item.Points[2]*scale*zoom)
			y1 := cy + float32(item.Points[3]*scale*zoom)
			paintArrowVec(p, x0, y0, x1, y1, pxW, col, item.Dashed)
		}
	case model.KindStroke, model.KindHighlight:
		if len(item.Points) >= 4 {
			c := col
			if item.Kind == model.KindHighlight {
				op := item.Opacity
				if op <= 0 {
					op = 0.34
				}
				c = style.RGBA(col.R, col.G, col.B, float32(op))
			}
			var path gui.Path
			path.Cap(gui.RoundCap).Join(gui.RoundJoin)
			path.MoveTo(cx+float32(item.Points[0]*scale*zoom), cy+float32(item.Points[1]*scale*zoom))
			for i := 2; i+1 < len(item.Points); i += 2 {
				path.LineTo(cx+float32(item.Points[i]*scale*zoom), cy+float32(item.Points[i+1]*scale*zoom))
			}
			p.StrokePath(&path, pxW, c)
		}
	}
}

func (a *App) paintItem(p *gui.Painter, origin gui.Rect, id string) {
	s := a.session
	item, ok := s.Items[id]
	if !ok {
		return
	}
	w := canvas.World(s.Items, id)
	scale := w.Scale
	if scale == 0 {
		scale = 1
	}
	zoom := s.Zoom
	if zoom == 0 {
		zoom = 1
	}
	sx, sy := s.WorldToScreen(w.X, w.Y)
	cx := origin.X + float32(sx)
	cy := origin.Y + float32(sy)
	dw := float32(item.Width * scale * zoom)
	dh := float32(item.Height * scale * zoom)
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	p.Transform(gui.Rotation(float32(w.Rot)).Around(cx, cy), func() {
		rect := gui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}
		switch item.Kind {
		case model.KindText:
			txtCol := a.ink
			if c2, ok := parseHexColor(item.Color); ok {
				txtCol = c2
			}
			size := item.FontSize
			if size <= 0 {
				size = 18
			}
			paintWrappedBoardText(p, rect, float32(6*scale*zoom), item.Text, float32(size*scale*zoom), txtCol)
		case model.KindFrame, model.KindRect, model.KindArrow, model.KindStroke, model.KindHighlight:
			paintPlacementAnnotation(p, item, rect, cx, cy, scale, zoom)
		case model.KindGroup:
			p.Border(rect, a.accent, 1, 4)
		default:
			if bm := a.requestCardBitmap(a.assetByID[item.AssetID]); bm != nil {
				p.Image(bm, rect, gui.Contain)
			} else {
				p.Fill(rect, style.RGBA(a.ink.R, a.ink.G, a.ink.B, 0.08), 4)
				label := a.t("library.missing")
				if asset, ok := a.assetByID[item.AssetID]; ok && !asset.Missing {
					label = a.assetName(asset)
				}
				paintText(p, rect.X+6, rect.Y+6, label, 13, a.ink)
			}
		}
		if !s.Selected[id] {
			return
		}
		// Vector Arrow selection: crisp circular draggable endpoint handles only.
		if item.Kind == model.KindArrow && len(item.Points) >= 4 {
			if len(s.Selected) == 1 {
				for _, pt := range [][2]float64{{item.Points[0], item.Points[1]}, {item.Points[2], item.Points[3]}} {
					hx := cx + float32(pt[0]*scale*zoom)
					hy := cy + float32(pt[1]*scale*zoom)
					hr := gui.Rect{X: hx - 5.5, Y: hy - 5.5, W: 11, H: 11}
					p.Fill(hr, a.pal.surface, 5.5)
					p.Border(hr, a.accent, 2, 5.5)
				}
			}
			return
		}
		// Delicate selection outline (crisp 1.5px, never loud solid white cover).
		selColor := style.Hex("#38BDF8")
		if item.Kind == model.KindImage || item.Kind == model.KindGroup {
			selColor = a.accent
		}
		p.Border(rect, selColor, 1.5, 4)
		if len(s.Selected) != 1 {
			return
		}
		handle := float32(8)
		corners := []gui.Rect{
			{X: rect.X - handle/2, Y: rect.Y - handle/2, W: handle, H: handle},
			{X: rect.X + rect.W - handle/2, Y: rect.Y - handle/2, W: handle, H: handle},
			{X: rect.X + rect.W - handle/2, Y: rect.Y + rect.H - handle/2, W: handle, H: handle},
			{X: rect.X - handle/2, Y: rect.Y + rect.H - handle/2, W: handle, H: handle},
		}
		for _, h := range corners {
			p.Fill(h, a.pal.surface, 2)
			p.Border(h, selColor, 1.5, 2)
		}
		// Frames stay cleanly axis-aligned (no rotation handle colliding with "Section" label!).
		if item.Kind != model.KindFrame {
			top := gui.Rect{X: cx - 0.75, Y: rect.Y - 22, W: 1.5, H: 22}
			p.Fill(top, selColor, 0)
			rotKnob := gui.Rect{X: cx - handle/2, Y: rect.Y - 22 - handle/2, W: handle, H: handle}
			p.Fill(rotKnob, a.pal.surface, handle/2)
			p.Border(rotKnob, selColor, 1.5, handle/2)
		}
		if item.Kind == model.KindText {
			lh := gui.Rect{X: rect.X - handle/2, Y: cy - handle/2, W: handle, H: handle}
			rh := gui.Rect{X: rect.X + rect.W - handle/2, Y: cy - handle/2, W: handle, H: handle}
			p.Fill(lh, a.pal.surface, 2)
			p.Border(lh, selColor, 1.5, 2)
			p.Fill(rh, a.pal.surface, 2)
			p.Border(rh, selColor, 1.5, 2)
		}
	})
}
