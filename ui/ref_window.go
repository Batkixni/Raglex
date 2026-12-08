package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/canvas"
	"raglex/internal/model"
)

// openRefWindow opens (or focuses) an Always-on-Top floating reference window
// with independent transparent background support (adjusting background opacity
// 0%..100% independently of reference images), plus horizontal flip, grayscale
// value check, image opacity, and zoom/pan.
func (a *App) openRefWindow() {
	if a.session == nil || a.win == nil {
		return
	}
	if a.refWin != nil && !a.refWin.IsDestroyed() {
		a.refWin.Show()
		a.refWin.Focus()
		return
	}
	a.refWinPinned = true
	if a.refWinImgOpacity < 0.2 || a.refWinImgOpacity > 1.0 {
		a.refWinImgOpacity = 1.0
	}
	if a.refWinBgOpacity < 0.0 || a.refWinBgOpacity > 1.0 {
		a.refWinBgOpacity = 0.85
	}
	a.refWinPanX = a.session.PanX
	a.refWinPanY = a.session.PanY
	a.refWinZoom = a.session.Zoom
	if a.refWinZoom <= 0 {
		a.refWinZoom = 1
	}

	title := "Raglex Ref"
	if a.boardName != "" {
		title = "Raglex Ref · " + a.boardName
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           title,
		Width:           580,
		Height:          440,
		MinWidth:        260,
		MinHeight:       180,
		Frameless:       true,
		Transparent:     true,
		BackgroundColor: "rgba(0,0,0,0)",
		AlwaysOnTop:     true,
		StateKey:        "refwin",
		Content:         gui.View(a.refWinView),
	})
	w.SetOpacity(1.0)
	w.OnClosed(func() {
		if a.win != nil && !a.isClosed() {
			a.win.Update(func() {
				a.refWin = nil
			})
		} else {
			a.refWin = nil
		}
	})
	a.refWin = w
}

func (a *App) closeRefWindow() {
	if a.refWin != nil && !a.refWin.IsDestroyed() {
		w := a.refWin
		a.refWin = nil
		w.Close()
	}
}

func (a *App) toggleMainAlwaysOnTop() {
	a.boardAlwaysOnTop = !a.boardAlwaysOnTop
	if a.win != nil {
		a.win.SetAlwaysOnTop(a.boardAlwaysOnTop)
	}
}

func (a *App) fitRefWinView(viewW, viewH float64) {
	if a.session == nil || len(a.session.Items) == 0 || viewW <= 0 || viewH <= 0 {
		a.refWinZoom = 1
		a.refWinPanX = 0
		a.refWinPanY = 0
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, it := range a.session.Items {
		if it.Kind == model.KindGroup {
			continue
		}
		sc := it.ScaleOrOne()
		hw := (it.Width * sc) / 2
		hh := (it.Height * sc) / 2
		if it.X-hw < minX {
			minX = it.X - hw
		}
		if it.Y-hh < minY {
			minY = it.Y - hh
		}
		if it.X+hw > maxX {
			maxX = it.X + hw
		}
		if it.Y+hh > maxY {
			maxY = it.Y + hh
		}
	}
	if math.IsInf(minX, 1) {
		return
	}
	bw := max(40.0, maxX-minX)
	bh := max(40.0, maxY-minY)
	pad := 32.0
	z := math.Min((viewW-pad*2)/bw, (viewH-pad*2)/bh)
	if z < 0.15 {
		z = 0.15
	} else if z > 4.0 {
		z = 4.0
	}
	cx := (minX + maxX) / 2
	cy := (minY + maxY) / 2
	a.refWinZoom = z
	a.refWinPanX = viewW/2 - cx*z
	a.refWinPanY = viewH/2 - cy*z
}

func (a *App) refWinView() {
	a.ensureSignals()
	c := gui.Current()
	a.captureTheme()
	// Clear the transparent swapchain with alpha 0 so refWinBgOpacity
	// genuinely controls background transparency independently of reference images.
	refTheme := *c.Theme()
	refTheme.Background = s.Transparent
	c.SetTheme(&refTheme)

	if a.refWinImgOpacity < 0.2 || a.refWinImgOpacity > 1.0 {
		a.refWinImgOpacity = 1.0
	}
	bgOpSig := a.wireFloat64(&a.refWinBgOpacity)
	imgOpSig := a.wireFloat64(&a.refWinImgOpacity)
	rootHover := gui.NewSignal(false)
	hudHover := gui.NewSignal(false)
	zoomSig := gui.NewSignal(a.refWinZoom)
	pinnedSig := gui.NewSignal(a.refWinPinned)

	gui.Shortcut(0, gui.KeyEscape, func() {
		a.closeRefWindow()
	})
	gui.Shortcut(0, gui.KeyF, func() {
		a.fitRefWinView(float64(a.refWinViewW), float64(a.refWinViewH))
		zoomSig.Set(a.refWinZoom)
		a.repaintBoard()
	})
	gui.Shortcut(0, gui.KeyH, func() {
		a.refWinFlipH = !a.refWinFlipH
		a.repaintBoard()
	})
	gui.Shortcut(0, gui.KeyG, func() {
		a.refWinGray = !a.refWinGray
		a.repaintBoard()
	})

	bgAlphaVal := func() float32 {
		v := float32(bgOpSig.Get())
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}

	root := gui.Box().Key("refwin-root").
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(func() s.Color {
				a.themeRev.Get()
				alpha := bgAlphaVal()
				if a.dark {
					return s.RGBA(18, 18, 20, alpha)
				}
				return s.RGBA(244, 244, 245, alpha)
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if rootHover.Get() || bgAlphaVal() > 0.08 {
					return s.RGBA(255, 255, 255, 0.10)
				}
				return s.Transparent
			}),
			s.Overflow(s.Clip),
		).
		OnHover(rootHover.Set)

	root.Children(func() {
		// Full-bleed reference canvas with independent image opacity, flip H, pan & zoom.
		stage := gui.Box().Key("refwin-stage").
			Ref(&a.refWinCanvasEl).
			Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Opacity(func() float32 {
					return float32(imgOpSig.Get())
				}),
				s.Cursor(s.CursorGrab),
			).
			OnPointer(func(ev gui.PointerEvent) {
				switch ev.Kind {
				case gui.PointerPress:
					if ev.Button == 0 || ev.Button == 1 || ev.Button == 2 {
						a.refWinDragging = true
						a.refWinDragX = float64(ev.X)
						a.refWinDragY = float64(ev.Y)
						a.refWinStartPanX = a.refWinPanX
						a.refWinStartPanY = a.refWinPanY
					}
				case gui.PointerMove:
					if !a.refWinDragging {
						return
					}
					dx := float64(ev.X) - a.refWinDragX
					if a.refWinFlipH {
						dx = -dx
					}
					a.refWinPanX = a.refWinStartPanX + dx
					a.refWinPanY = a.refWinStartPanY + (float64(ev.Y) - a.refWinDragY)
					a.repaintBoard()
				case gui.PointerRelease, gui.PointerCancel:
					a.refWinDragging = false
				}
			}).
			OnScroll(func(ev gui.ScrollEvent) bool {
				factor := 1.12
				if ev.DY > 0 {
					factor = 1 / 1.12
				}
				oldZ := a.refWinZoom
				if oldZ <= 0 {
					oldZ = 1
				}
				newZ := oldZ * factor
				if newZ < 0.1 {
					newZ = 0.1
				} else if newZ > 8.0 {
					newZ = 8.0
				}
				ex := float64(ev.X)
				if a.refWinFlipH && a.refWinViewW > 0 {
					ex = float64(a.refWinViewW) - ex
				}
				wx := (ex - a.refWinPanX) / oldZ
				wy := (float64(ev.Y) - a.refWinPanY) / oldZ
				a.refWinZoom = newZ
				a.refWinPanX = ex - wx*newZ
				a.refWinPanY = float64(ev.Y) - wy*newZ
				zoomSig.Set(a.refWinZoom)
				a.repaintBoard()
				return true
			})
		stage.Draw(func(p *gui.Painter, r gui.Rect) {
			a.refWinViewW = r.W
			a.refWinViewH = r.H
			if a.session == nil {
				return
			}
			cam := &canvas.Session{
				Items: a.session.Items,
				PanX:  a.refWinPanX,
				PanY:  a.refWinPanY,
				Zoom:  a.refWinZoom,
			}
			if cam.Zoom <= 0 {
				cam.Zoom = 1
			}
			drawAll := func() {
				for _, id := range cam.Visible(float64(r.W), float64(r.H)) {
					item, ok := cam.Items[id]
					if !ok || item.Kind == model.KindGroup {
						continue
					}
					wt := canvas.World(cam.Items, id)
					sc := wt.Scale
					if sc == 0 {
						sc = 1
					}
					sx, sy := cam.WorldToScreen(wt.X, wt.Y)
					cx := r.X + float32(sx)
					cy := r.Y + float32(sy)
					sw := float32(item.Width * sc * cam.Zoom)
					sh := float32(item.Height * sc * cam.Zoom)
					if sw < 1 || sh < 1 {
						continue
					}
					p.Transform(gui.Rotation(float32(wt.Rot)).Around(cx, cy), func() {
						dst := gui.Rect{X: cx - sw/2, Y: cy - sh/2, W: sw, H: sh}
						switch item.Kind {
						case model.KindText:
							p.Fill(dst, a.pal.surface, 8)
							txtCol := a.pal.ink
							if c2, ok := parseHexColor(item.Color); ok {
								txtCol = c2
							}
							sz := item.FontSize
							if sz <= 0 {
								sz = 18
							}
							fs := float32(max(10.0, sz*sc*cam.Zoom))
							paintWrappedBoardText(p, dst, 8, item.Text, fs, txtCol)
						case model.KindFrame, model.KindRect, model.KindArrow, model.KindStroke, model.KindHighlight:
							paintPlacementAnnotation(p, item, dst, cx, cy, sc, cam.Zoom)
						default:
							if bm := a.requestCardBitmap(a.assetByID[item.AssetID]); bm != nil {
								p.Image(bm, dst, gui.Contain)
							} else {
								p.Fill(dst, a.pal.surfaceMuted, 4)
							}
						}
					})
				}
			}
			p.Clip(r, 0, func() {
				if a.refWinFlipH {
					p.Transform(gui.Scaling(-1, 1).Around(r.X+r.W/2, r.Y+r.H/2), drawAll)
				} else {
					drawAll()
				}
			})
		})
		stage.Children(func() {})

		// Compact hover-revealed floating HUD pill bar (fades away cleanly when not hovered).
		gui.Box().Key("refwin-hud").
			OnHover(hudHover.Set).
			Style(
				s.Position(s.Absolute),
				s.Top(8),
				s.Left(8),
				s.Right(8),
				s.Opacity(func() float32 {
					if rootHover.Get() || hudHover.Get() {
						return 0.98
					}
					if bgAlphaVal() > 0.25 {
						return 0.36
					}
					return 0.08
				}),
				gui.Animate(&gui.Transition{Animation: animFast, Opacity: true}),
			).
			Children(func() {
				gui.Row().
					Style(
						s.Height(36),
						s.Padding(0, 8, 0, 12),
						s.Gap(8),
						s.Radius(radiusPill),
						s.Background(s.RGBA(20, 20, 24, 0.88)),
						s.BorderWidth(1),
						s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
						s.Shadow(func() s.BoxShadow {
							a.themeRev.Get()
							return s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: a.pal.shadowFloating}
						}),
						s.Align(s.Center),
					).
					Children(func() {
						// Clean draggable handle + background opacity slider.
						gui.Row().Style(s.Gap(6), s.Height(s.Fill), s.Align(s.Center)).DragWindow().Children(func() {
							gui.Box().Style(s.Width(18), s.Height(4), s.Radius(radiusPill), s.Background(s.RGBA(255, 255, 255, 0.24)))
						})

						gui.Slider(bgOpSig, 0.0, 1.0).Key("refwin-bg-opacity").
							Style(s.Width(74)).
							Tooltip(a.t("refwin.bgOpacity")).
							OnChange(func() {
								a.refWinBgOpacity = bgOpSig.Peek()
								a.syncConfigFromState()
							})

						gui.Box().Style(s.Width(1), s.Height(14), s.Background(s.RGBA(255, 255, 255, 0.12)))

						gui.Slider(imgOpSig, 0.2, 1.0).Key("refwin-img-opacity").
							Style(s.Width(68)).
							Tooltip(a.t("refwin.imgOpacity")).
							OnChange(func() {
								a.refWinImgOpacity = imgOpSig.Peek()
							})

						gui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()

						a.iconButton("refwin-fit", iconMaximize, a.t("refwin.fit"), false).
							Style(s.Width(26), s.Height(26)).
							OnClick(func() {
								a.fitRefWinView(float64(a.refWinViewW), float64(a.refWinViewH))
								zoomSig.Set(a.refWinZoom)
								a.repaintBoard()
							})
						gui.Dynamic(func() {
							pinned := pinnedSig.Get()
							a.iconButton("refwin-pin", iconPin, a.t("refwin.pinWindow"), pinned).
								Style(s.Width(26), s.Height(26)).
								OnClick(func() {
									a.refWinPinned = !a.refWinPinned
									pinnedSig.Set(a.refWinPinned)
									if a.refWin != nil {
										a.refWin.SetAlwaysOnTop(a.refWinPinned)
									}
								})
						})
						a.iconButton("refwin-close", iconX, a.t("common.close"), false).
							Style(s.Width(26), s.Height(26)).
							OnClick(func() {
								a.closeRefWindow()
							})
					})
			})

		// Quiet bottom-left board title watermark (only gently appears on hover).
		gui.Show(func() bool {
			a.boardRev.Get()
			return a.boardName != ""
		}, func() {
			gui.Row().Key("refwin-foot-title").
				Style(
					s.Position(s.Absolute),
					s.Left(12),
					s.Bottom(10),
					s.Padding(3, 9),
					s.Gap(6),
					s.Radius(radiusPill),
					s.Background(s.RGBA(18, 18, 22, 0.72)),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(255, 255, 255, 0.08)),
					s.Opacity(func() float32 {
						if rootHover.Get() {
							return 0.72
						}
						return 0
					}),
					gui.Animate(&gui.Transition{Animation: animFast, Opacity: true}),
				).
				PassThrough(true).
				Children(func() {
					gui.Text(func() string {
						a.boardRev.Get()
						return a.boardName
					}).Style(s.FontSize(11), s.TextColor(s.Hex("#E4E4E7")), s.SingleLine(true), s.MaxWidth(180))
					gui.Text(func() string {
						return fmt.Sprintf("%d%%", int(math.Round(zoomSig.Get()*100)))
					}).Style(s.FontSize(10), s.TextColor(s.Hex("#A1A1AA")), s.SingleLine(true))
				})
		})
	})
}
