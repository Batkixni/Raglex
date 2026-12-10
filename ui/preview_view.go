package ui

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/model"
)

// inlinePreviewView renders the full-stage inline Asset Viewer alongside the
// left sidebar and right Info/Similar Inspector panel with seamless edge-to-edge
// chrome, interactive zoom/pan + minimap, and full audio/timeline video playback.
func (a *App) inlinePreviewView() {
	c := gui.Current()
	if _, ok := a.assetByID[a.previewAssetID]; !ok {
		a.closePreview()
		return
	}
	if a.previewZoom <= 0 {
		a.previewZoom = 1.0
	}

	currentAsset := func() (model.Asset, bool) {
		it, ok := a.assetByID[a.previewAssetID]
		return it, ok
	}
	assetSupportsZoom := func(it model.Asset) bool {
		isVideo := model.MediaKind(it.Mime) == model.MediaVideo
		isFont := model.IsFont(it.Mime, it.Path)
		isAudio := model.IsAudio(it.Mime, it.Path)
		isDoc := a.isPluginDocPreview(it)
		return !isVideo && !isFont && !isAudio && !isDoc
	}

	// Viewer keyboard shortcuts (resolve active asset dynamically on each press).
	gui.Shortcut(gui.Cmd, gui.KeyS, func() {
		if it, ok := currentAsset(); ok && a.isPluginDocPreview(it) {
			a.saveDocumentPreview(it)
			a.bumpModal()
		}
	})
	gui.Shortcut(0, gui.KeyEqual, func() {
		if it, ok := currentAsset(); ok && assetSupportsZoom(it) {
			a.setPreviewZoom(a.previewZoom * 1.25)
			a.bumpModal()
		}
	})
	gui.Shortcut(0, gui.KeyMinus, func() {
		if it, ok := currentAsset(); ok && assetSupportsZoom(it) {
			a.setPreviewZoom(a.previewZoom / 1.25)
			a.bumpModal()
		}
	})
	gui.Shortcut(0, gui.Key0, func() {
		if it, ok := currentAsset(); ok && assetSupportsZoom(it) {
			a.previewZoom = 1.0
			a.previewPanX = 0
			a.previewPanY = 0
			a.bumpModal()
		}
	})

	prevRootBg := a.pal.canvas
	if a.glassActive {
		prevRootBg = s.Transparent
	}
	docDraftSig := a.wireString(&a.previewDocDraft)

	gui.Column().Key("inline-preview-root").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(prevRootBg)).Children(func() {
		// Minimal, serene edge-to-edge Viewer Top Bar (reactive to active previewAssetID).
		gui.Row().Key("viewer-topbar").
			Style(s.Height(48), s.Width(s.Fill), s.Padding(0, 10, 0, 12), s.Gap(6), s.Background(a.pal.surface), s.BorderColor(a.chromeHairline()), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0)).
			Children(func() {
				gui.Dynamic(func() {
					a.uiRev.Get()
					a.modalRev.Get()
					asset, ok := currentAsset()
					if !ok {
						return
					}
					isDoc := a.isPluginDocPreview(asset)
					supportsZoom := assetSupportsZoom(asset)

					if !a.sidebarOpen && a.macTrafficLightSpacer() {
						gui.Box().Style(s.Width(1), s.Height(18), s.Background(a.pal.surfaceMuted))
					}
					a.iconButton("viewer-back", iconArrowLeft, a.t("viewer.back")+" (Esc)", false).OnClick(func() {
						a.closePreview()
						a.bumpUI()
					})
					if len(a.assets) > 1 {
						a.iconButton("viewer-prev", iconChevronLeft, a.t("preview.prev"), false).OnClick(func() {
							a.stepPreview(-1)
						})
						a.iconButton("viewer-next", iconChevronRgt, a.t("preview.next"), false).OnClick(func() {
							a.stepPreview(1)
						})
					}

					gui.Row().Style(s.Gap(8), s.Height(s.Fill), s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).DragWindow().Children(func() {
						gui.Text(a.assetName(asset)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.SingleLine(true), s.MaxWidth(360))
						if isDoc {
							gui.Dynamic(func() {
								draft := docDraftSig.Get()
								if chars := countDocChars(draft); chars > 0 {
									gui.Textf(a.t("doc.words"), chars).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
								}
								if draft != a.previewDocText {
									gui.Box().Style(s.Width(6), s.Height(6), s.Radius(radiusPill), s.Background(a.pal.controlOn))
								}
							})
						} else if asset.Width > 0 && asset.Height > 0 {
							gui.Textf("%d × %d", asset.Width, asset.Height).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
						}
					})

					if isDoc {
						draft := docDraftSig.Get()
						docMode := a.previewDocMode
						if docMode == "" {
							docMode = "read"
						}
						seg := gui.Row().Key("doc-mode-seg").
							Style(s.Padding(2), s.Gap(2), s.Radius(radiusControl-2), s.Background(a.pal.surfaceMuted), s.Align(s.Center))
						var activeModeBtn gui.Element
						var hasActiveMode bool
						seg.Children(func() {
							addMode := func(m, lbl string) {
								active := docMode == m
								fg := a.pal.inkMuted
								if active {
									fg = a.pal.ink
								}
								b := gui.ButtonBase().Key("doc-m-"+m).
									Style(
										s.Padding(4, 9), s.Radius(radiusControl-4),
										s.TextColor(fg),
										s.Hover(s.TextColor(a.pal.ink)),
										gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
									).
									OnClick(func() {
										a.previewDocMode = m
										a.bumpModal()
									})
								b.Children(func() {
									if active {
										glidingPillBg("doc-mode-seg", radiusControl-4, a.pal.pillActive, a.pal.shadowResting)
									}
									gui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true))
								})
								if active {
									activeModeBtn = b
									hasActiveMode = true
								}
							}
							addMode("read", a.t("doc.modeRead"))
							addMode("split", a.t("doc.modeSplit"))
							addMode("edit", a.t("doc.modeEdit"))
						})
						attachGlidingPill(seg, activeModeBtn, hasActiveMode, radiusControl-4, a.pal.pillActive, a.pal.shadowResting)

						if docMode != "edit" {
							a.toolButton("doc-focus-btn", nil, a.t("doc.focus"), a.previewDocFocus).
								Style(s.Padding(4, 8)).
								OnClick(func() {
									a.previewDocFocus = !a.previewDocFocus
									a.bumpModal()
								})
						}
						if draft != a.previewDocText {
							a.arcButton("doc-save-btn", a.t("doc.save"), true).
								Style(s.Padding(4, 10)).
								OnClick(func() {
									a.saveDocumentPreview(asset)
									a.bumpModal()
								})
						}
						a.iconButton("doc-copy-btn", iconCopy, a.t("doc.copyText"), false).OnClick(func() {
							c.Clipboard().SetText(a.previewDocDraft)
							a.notify(a.t("common.copied"))
						})
					} else if supportsZoom {
						a.iconButton("viewer-zout", iconZoomOut, "-", false).OnClick(func() {
							a.setPreviewZoom(a.previewZoom / 1.25)
							a.bumpModal()
						})
						a.toolButton("viewer-zfit", nil, fmt.Sprintf("%d%%", int(math.Round(a.previewZoom*100))), false).
							Tooltip(a.t("viewer.fit")).
							Style(s.Padding(4, 8)).
							OnClick(func() {
								a.previewZoom = 1.0
								a.previewPanX = 0
								a.previewPanY = 0
								a.bumpModal()
							})
						a.iconButton("viewer-zin", iconZoomIn, "+", false).OnClick(func() {
							a.setPreviewZoom(a.previewZoom * 1.25)
							a.bumpModal()
						})
					}

					a.topRightChrome()
				})
			})

		// Center Artwork Stage + Optional Right Inspector (Info / Similar).
		stage := func() {
			stageBg := a.pal.canvas
			if a.dark && !a.glassActive {
				stageBg = s.Hex("#0D0D0F")
			}
			box := gui.Column().Key("viewer-stage").
				Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Background(stageBg), s.Align(s.Center), s.Justify(s.Center))
			box.Children(func() {
				gui.DynamicOn(func() string {
					a.uiRev.Get()
					return a.previewAssetID
				}, func(activeID string) {
					asset, ok := a.assetByID[activeID]
					if !ok {
						return
					}
					isVideo := model.MediaKind(asset.Mime) == model.MediaVideo
					isSVG := model.IsSVG(asset.Mime, asset.Path)
					isFont := model.IsFont(asset.Mime, asset.Path)
					isAudio := model.IsAudio(asset.Mime, asset.Path)
					isPDF := model.IsPDF(asset.Mime, asset.Path) || model.IsIllustrator(asset.Mime, asset.Path)
					isDoc := a.isPluginDocPreview(asset)

					gui.Column().Key("viewer-asset-"+activeID).Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						if isDoc {
							a.renderDocumentStage(asset)
						} else if isFont {
							gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								a.renderFontStage(asset)
							})
						} else {
							gui.Dynamic(func() {
								a.uiRev.Get()
								a.modalRev.Get()
								a.libRev.Get()
								if a.previewAssetID != activeID {
									return
								}
								switch {
								case isSVG:
									gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
										a.renderSVGStage(asset)
									})
								case isAudio:
									gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
										a.renderAudioStage(asset)
									})
								case isPDF:
									gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
										a.renderPDFStage(asset)
									})
								case a.previewVideo != nil:
									a.renderVideoStage(asset)
								case isVideo && a.previewVideoErr != "":
									gui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
										gui.Icon(iconVideo).Style(s.Width(36), s.Height(36), s.TextColor(a.pal.inkMuted))
										gui.Text(a.previewVideoErr).Style(s.FontSize(12), s.TextColor(a.pal.inkSecondary), s.TextAlign(s.Center))
										gui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
											if !a.ffmpeg {
												dlLabel := a.t("settings.ffmpegDownload")
												if a.ffmpegInstalling {
													dlLabel = fmt.Sprintf(a.t("settings.ffmpegDownloading"), a.ffmpegInstallProgress)
												}
												a.arcButton("viewer-install-ff", dlLabel, true).OnClick(func() {
													a.installFFmpegAsync()
												})
											}
											if !asset.Missing && asset.Path != "" {
												a.arcButton("viewer-ext-vid", a.t("common.openFile"), a.ffmpeg).OnClick(func() {
													_ = openLocalFile(asset.Path)
												})
											}
										})
									})
								case a.previewBitmap != nil:
									a.renderZoomableImageStage(asset, a.previewBitmap)
								case a.bitmaps[asset.ID] != nil:
									a.renderZoomableImageStage(asset, a.bitmaps[asset.ID])
								case a.previewLoading:
									gui.Text(a.t("preview.loading")).Style(s.FontSize(13), s.TextColor(a.pal.inkMuted))
								default:
									gui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
										gui.Icon(iconFile).Style(s.Width(36), s.Height(36), s.TextColor(a.pal.inkMuted))
										gui.Text(a.assetExt(asset)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(a.pal.inkSecondary))
										if !asset.Missing && asset.Path != "" {
											a.arcButton("viewer-ext-file", a.t("common.openFile"), true).OnClick(func() {
												_ = openLocalFile(asset.Path)
											})
										} else {
											a.toolButton("viewer-copy-path", iconCopy, a.t("common.copyPath"), false).OnClick(func() {
												c.Clipboard().SetText(asset.Path)
												a.notify(a.t("common.copied"))
											})
										}
									})
								}
							})
						}
						gui.Dynamic(func() {
							a.modalRev.Get()
							a.previewStackStrip(asset)
						})
					})
				})
			})
		}

		a.withAnimatedInspector("viewer-insp-layout", stage)
	})
}

func (a *App) setPreviewZoom(z float64) {
	if z < 0.15 {
		z = 0.15
	} else if z > 8.0 {
		z = 8.0
	}
	a.previewZoom = z
	if z <= 1.01 {
		a.previewPanX = 0
		a.previewPanY = 0
	} else {
		a.clampPreviewPan()
	}
}

func (a *App) clampPreviewPan() {
	if a.previewStageW <= 0 || a.previewStageH <= 0 || a.previewZoom <= 1.0 {
		a.previewPanX = 0
		a.previewPanY = 0
		return
	}
	maxX := float64(a.previewStageW) * (a.previewZoom - 1.0) * 0.55
	maxY := float64(a.previewStageH) * (a.previewZoom - 1.0) * 0.55
	if maxX < 120 {
		maxX = 120
	}
	if maxY < 120 {
		maxY = 120
	}
	if a.previewPanX > maxX {
		a.previewPanX = maxX
	} else if a.previewPanX < -maxX {
		a.previewPanX = -maxX
	}
	if a.previewPanY > maxY {
		a.previewPanY = maxY
	} else if a.previewPanY < -maxY {
		a.previewPanY = -maxY
	}
}

// previewBaseRect computes the fitted (100%) image rectangle inside stage r.
func previewBaseRect(r gui.Rect, imgW, imgH float32) gui.Rect {
	pad := float32(20)
	availW := r.W - pad*2
	availH := r.H - pad*2
	if availW < 40 {
		availW = r.W
	}
	if availH < 40 {
		availH = r.H
	}
	if imgW <= 0 || imgH <= 0 {
		return gui.Rect{X: r.X + pad, Y: r.Y + pad, W: availW, H: availH}
	}
	scale := availW / imgW
	if availH/imgH < scale {
		scale = availH / imgH
	}
	w := imgW * scale
	h := imgH * scale
	return gui.Rect{
		X: r.X + (r.W-w)/2,
		Y: r.Y + (r.H-h)/2,
		W: w,
		H: h,
	}
}

// renderZoomableImageStage renders an interactive mouse-wheel zoomable,
// click-and-drag pannable image viewer with a bottom-right
// Navigator Minimap whenever zoomed > 100%.
func (a *App) renderZoomableImageStage(asset model.Asset, bm *gui.Bitmap) {
	imgW, imgH := gui.ImageSize(bm)
	if imgW <= 0 || imgH <= 0 {
		imgW = float32(max(asset.Width, 1))
		imgH = float32(max(asset.Height, 1))
	}

	zoomSig := gui.NewSignal(a.previewZoom)
	panXSig := gui.NewSignal(a.previewPanX)
	panYSig := gui.NewSignal(a.previewPanY)
	draggingSig := gui.NewSignal(a.previewDragging)

	var stageEl gui.Element
	var miniEl gui.Element
	syncCanvas := func() {
		zoomSig.Set(a.previewZoom)
		panXSig.Set(a.previewPanX)
		panYSig.Set(a.previewPanY)
		draggingSig.Set(a.previewDragging)
		if stageEl.Valid() {
			stageEl.Repaint()
		}
		if miniEl.Valid() {
			miniEl.Repaint()
		}
	}

	wrap := gui.Box().Key("prev-img-wrap-"+asset.ID).
		Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip))

	wrap.Children(func() {
		stageCanvas := gui.Box().Key("prev-img-canvas-"+asset.ID).
			Ref(&stageEl).
			Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Cursor(func() s.CursorShape {
					if draggingSig.Get() {
						return s.CursorGrabbing
					}
					if zoomSig.Get() > 1.01 {
						return s.CursorGrab
					}
					return s.CursorDefault
				}),
			).
			OnScroll(func(ev gui.ScrollEvent) bool {
				factor := 1.14
				if ev.DY > 0 {
					factor = 1 / 1.14
				}
				oldZ := a.previewZoom
				if oldZ <= 0 {
					oldZ = 1
				}
				newZ := oldZ * factor
				if newZ < 0.15 {
					newZ = 0.15
				} else if newZ > 8.0 {
					newZ = 8.0
				}
				if a.previewStageW > 0 && a.previewStageH > 0 {
					cx := float64(a.previewStageW) / 2
					cy := float64(a.previewStageH) / 2
					relX := float64(ev.X) - cx - a.previewPanX
					relY := float64(ev.Y) - cy - a.previewPanY
					ratio := newZ / oldZ
					a.previewPanX = float64(ev.X) - cx - relX*ratio
					a.previewPanY = float64(ev.Y) - cy - relY*ratio
				}
				a.previewZoom = newZ
				if newZ <= 1.01 {
					a.previewPanX = 0
					a.previewPanY = 0
				} else {
					a.clampPreviewPan()
				}
				syncCanvas()
				return true
			}).
			OnPointer(func(ev gui.PointerEvent) {
				switch ev.Kind {
				case gui.PointerPress:
					if ev.Button != 0 && ev.Button != 1 {
						return
					}
					if ev.Clicks >= 2 {
						if a.previewZoom > 1.05 {
							a.previewZoom = 1.0
							a.previewPanX = 0
							a.previewPanY = 0
						} else {
							oldZ := a.previewZoom
							if oldZ <= 0 {
								oldZ = 1
							}
							newZ := 2.25
							cx := float64(a.previewStageW) / 2
							cy := float64(a.previewStageH) / 2
							a.previewPanX = (cx - float64(ev.X)) * (newZ/oldZ - 1)
							a.previewPanY = (cy - float64(ev.Y)) * (newZ/oldZ - 1)
							a.previewZoom = newZ
							a.clampPreviewPan()
						}
						syncCanvas()
						return
					}
					if a.previewZoom > 1.01 || ev.Button == 1 {
						a.previewDragging = true
						a.previewDragX = float64(ev.X)
						a.previewDragY = float64(ev.Y)
						a.previewDragStartX = a.previewPanX
						a.previewDragStartY = a.previewPanY
						syncCanvas()
					}
				case gui.PointerMove:
					if !a.previewDragging {
						return
					}
					a.previewPanX = a.previewDragStartX + (float64(ev.X) - a.previewDragX)
					a.previewPanY = a.previewDragStartY + (float64(ev.Y) - a.previewDragY)
					a.clampPreviewPan()
					syncCanvas()
				case gui.PointerRelease, gui.PointerCancel:
					if a.previewDragging {
						a.previewDragging = false
						syncCanvas()
					}
				}
			})

		stageCanvas.Draw(func(p *gui.Painter, r gui.Rect) {
			a.previewStageW = r.W
			a.previewStageH = r.H
			base := previewBaseRect(r, imgW, imgH)
			z := float32(a.previewZoom)
			if z <= 0 {
				z = 1
			}
			dw := base.W * z
			dh := base.H * z
			cx := r.X + r.W/2 + float32(a.previewPanX)
			cy := r.Y + r.H/2 + float32(a.previewPanY)
			dst := gui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}

			p.Clip(r, 0, func() {
				if a.thumbBg == "checker" {
					p.Clip(dst, 6, func() {
						a.paintCheckerboard(p, dst, 12)
					})
				} else if col, ok := a.thumbBgSolidColor(); ok {
					p.Fill(dst, col, 6)
				}
				if !a.grayscalePreview {
					p.Image(bm, dst, gui.Contain)
				}
			})
		})

		if a.grayscalePreview {
			stageSize := stageCanvas.Size()
			stageCanvas.Children(func() {
				computeDst := func() gui.Rect {
					sz := stageSize.Get()
					base := previewBaseRect(gui.Rect{W: sz.Width, H: sz.Height}, imgW, imgH)
					z := float32(zoomSig.Get())
					if z <= 0 {
						z = 1
					}
					dw := base.W * z
					dh := base.H * z
					cx := sz.Width/2 + float32(panXSig.Get())
					cy := sz.Height/2 + float32(panYSig.Get())
					return gui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}
				}
				gui.Image(bm).Fit(gui.Contain).Grayscale(true).
					PassThrough(true).
					Style(
						s.Position(s.Absolute),
						s.Left(func() s.Length { return s.Px(computeDst().X) }),
						s.Top(func() s.Length { return s.Px(computeDst().Y) }),
						s.Width(func() s.Length { return s.Px(computeDst().W) }),
						s.Height(func() s.Length { return s.Px(computeDst().H) }),
					)
			})
		}

		// Interactive Bottom-Right Navigator Minimap when zoomed in.
		gui.Show(func() bool { return zoomSig.Get() > 1.02 }, func() {
			const maxMini float32 = 132
			miniW, miniH := maxMini, maxMini
			if imgW > imgH {
				miniH = max(48, maxMini*(imgH/imgW))
			} else if imgH > imgW {
				miniW = max(48, maxMini*(imgW/imgH))
			}
			panFromMini := func(mx, my float32) {
				stageR := gui.Rect{W: a.previewStageW, H: a.previewStageH}
				base := previewBaseRect(stageR, imgW, imgH)
				z := a.previewZoom
				dw := float64(base.W) * z
				dh := float64(base.H) * z
				nx := float64(mx)/float64(miniW) - 0.5
				ny := float64(my)/float64(miniH) - 0.5
				a.previewPanX = -nx * dw
				a.previewPanY = -ny * dh
				a.clampPreviewPan()
				syncCanvas()
			}
			mini := gui.Box().Key("prev-minimap-"+asset.ID).
				Ref(&miniEl).
				Style(
					s.Position(s.Absolute), s.Right(16), s.Bottom(16), s.Width(miniW), s.Height(miniH),
					s.Radius(8), s.Overflow(s.Clip), s.Background(s.RGBA(14, 14, 18, 0.88)),
					s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
					s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: a.pal.shadowFloating}),
					s.Cursor(s.CursorPointer),
				).
				OnPointer(func(ev gui.PointerEvent) {
					switch ev.Kind {
					case gui.PointerPress:
						if ev.Button != 0 {
							return
						}
						a.previewMiniDrag = true
						panFromMini(ev.X, ev.Y)
					case gui.PointerMove:
						if !a.previewMiniDrag {
							return
						}
						panFromMini(ev.X, ev.Y)
					case gui.PointerRelease, gui.PointerCancel:
						a.previewMiniDrag = false
					}
				})
			mini.Draw(func(p *gui.Painter, r gui.Rect) {
				p.Image(bm, r, gui.Contain)
				stageR := gui.Rect{W: a.previewStageW, H: a.previewStageH}
				base := previewBaseRect(stageR, imgW, imgH)
				z := float32(a.previewZoom)
				dw := base.W * z
				dh := base.H * z
				if dw <= 0 || dh <= 0 {
					return
				}
				imgLeft := a.previewStageW/2 + float32(a.previewPanX) - dw/2
				imgTop := a.previewStageH/2 + float32(a.previewPanY) - dh/2
				u0 := clamp01f(-imgLeft / dw)
				v0 := clamp01f(-imgTop / dh)
				u1 := clamp01f((a.previewStageW - imgLeft) / dw)
				v1 := clamp01f((a.previewStageH - imgTop) / dh)
				vx := r.X + u0*r.W
				vy := r.Y + v0*r.H
				vw := max(10, (u1-u0)*r.W)
				vh := max(10, (v1-v0)*r.H)
				dim := s.RGBA(0, 0, 0, 0.42)
				if vy > r.Y {
					p.Fill(gui.Rect{X: r.X, Y: r.Y, W: r.W, H: vy - r.Y}, dim, 0)
				}
				if vy+vh < r.Y+r.H {
					p.Fill(gui.Rect{X: r.X, Y: vy + vh, W: r.W, H: r.Y + r.H - (vy + vh)}, dim, 0)
				}
				if vx > r.X {
					p.Fill(gui.Rect{X: r.X, Y: vy, W: vx - r.X, H: vh}, dim, 0)
				}
				if vx+vw < r.X+r.W {
					p.Fill(gui.Rect{X: vx + vw, Y: vy, W: r.X + r.W - (vx + vw), H: vh}, dim, 0)
				}
				p.Border(gui.Rect{X: vx, Y: vy, W: vw, H: vh}, s.Hex("#FFFFFF"), 1.6, 3)
			})
		})
	})
}

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// renderVideoStage renders the native GPU hardware-decoded VideoPlayer with
// synchronized audio, draggable timeline scrubber, volume/mute, speed, and loop.
func (a *App) renderVideoStage(asset model.Asset) {
	vp := a.previewVideo
	if vp == nil {
		return
	}
	playingSig := gui.NewSignal(vp.Playing())
	durSig := gui.NewSignal(max(0.0, vp.Duration().Seconds()))
	scrubSig := a.wireFloat64(&a.previewScrubVal)
	volSig := a.wireFloat64(&a.previewVideoVol)
	loopSig := gui.NewSignal(a.previewLoop)
	if a.previewVideoRate <= 0 {
		a.previewVideoRate = 1.0
	}
	rateSig := gui.NewSignal(a.previewVideoRate)
	mutedSig := gui.NewSignal(a.previewVideoMuted)

	var frameLoop *gui.FrameLoop
	startTicker := func() {
		if frameLoop != nil {
			frameLoop.Start()
			return
		}
		frameLoop = gui.OnFrame(func(_ gui.Frame) bool {
			if a.previewVideo != vp {
				return false
			}
			p := vp.Playing()
			playingSig.Set(p)
			durSec := vp.Duration().Seconds()
			if durSec < 0 {
				durSec = 0
			}
			durSig.Set(durSec)
			posSec := vp.Position().Seconds()
			if posSec < 0 {
				posSec = 0
			}
			if durSec > 0 && posSec > durSec {
				posSec = durSec
			}
			if !a.previewScrubbing {
				a.previewScrubVal = posSec
				scrubSig.Set(posSec)
			}
			return p
		})
	}
	if vp.Playing() {
		startTicker()
	}

	gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 20, 14, 20), s.Gap(12), s.Align(s.Center)).Children(func() {
		gui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			gui.Video(vp).
				Fit(gui.Contain).
				Grayscale(a.grayscalePreview).
				Key("prev-video-"+asset.ID).
				Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8))
		})

		// Studio Video Transport Bar with scrubbable timeline + volume + speed + loop.
		gui.Column().Key("prev-vid-bar").
			Style(s.Width(s.Fill), s.MaxWidth(760), s.Padding(10, 16, 10, 16), s.Gap(6), s.Radius(radiusPanel), s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: a.pal.shadowRaised})).
			Children(func() {
				// Interactive scrubbable timeline bar.
				gui.Show(func() bool { return durSig.Get() > 0.05 }, func() {
					durSec := durSig.Peek()
					gui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						gui.Text(func() string { return formatDuration(scrubSig.Get()) }).
							Style(s.FontSize(11), s.TextColor(a.pal.inkSecondary), s.Width(42), s.SingleLine(true))
						gui.Slider(scrubSig, 0, durSec).Key("prev-vid-seek-" + asset.ID).
							Style(s.Grow(1)).
							OnChange(func() {
								vp.Seek(time.Duration(scrubSig.Peek() * float64(time.Second)))
							})
						gui.Text(func() string { return formatDuration(durSig.Get()) }).
							Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.Width(42), s.TextAlign(s.End), s.SingleLine(true))
					})
				})

				// Playback, Audio Volume, Speed, and Loop controls.
				gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.Dynamic(func() {
						playing := playingSig.Get()
						playIcon := iconPlay
						playLbl := a.t("preview.play")
						if playing {
							playIcon = iconPause
							playLbl = a.t("preview.pause")
						}
						a.toolButton("prev-vid-toggle", playIcon, playLbl, playing).OnClick(func() {
							if vp.Playing() {
								vp.Pause()
								playingSig.Set(false)
							} else {
								if vp.Ended() {
									vp.Seek(0)
								}
								vp.Play()
								playingSig.Set(true)
								startTicker()
							}
						})
					})

					gui.Dynamic(func() {
						lp := loopSig.Get()
						a.toolButton("prev-vid-loop", iconRepeat, a.t("preview.loop"), lp).OnClick(func() {
							a.previewLoop = !a.previewLoop
							vp.SetLoop(a.previewLoop)
							loopSig.Set(a.previewLoop)
						})
					})

					gui.Dynamic(func() {
						rt := rateSig.Get()
						rateLbl := fmt.Sprintf("%.1f×", rt)
						a.toolButton("prev-vid-rate", nil, rateLbl, rt != 1.0).
							Tooltip(a.t("video.speed")).
							Style(s.Padding(4, 8)).
							OnClick(func() {
								rates := []float64{0.5, 1.0, 1.5, 2.0}
								next := 1.0
								for i, r := range rates {
									if math.Abs(r-a.previewVideoRate) < 0.05 {
										next = rates[(i+1)%len(rates)]
										break
									}
								}
								a.previewVideoRate = next
								vp.SetRate(next)
								rateSig.Set(next)
							})
					})

					gui.Spacer()

					gui.Dynamic(func() {
						muted := mutedSig.Get()
						vol := volSig.Get()
						volIcon := iconVolume
						volTip := a.t("video.mute")
						if muted || vol <= 0.01 {
							volIcon = iconVolumeMute
							volTip = a.t("video.unmute")
						}
						a.iconButton("prev-vid-mute", volIcon, volTip, muted).OnClick(func() {
							a.previewVideoMuted = !a.previewVideoMuted
							vp.SetMuted(a.previewVideoMuted)
							mutedSig.Set(a.previewVideoMuted)
						})
					})
					gui.Slider(volSig, 0, 1).Key("prev-vid-vol").
						Style(s.Width(86)).
						OnChange(func() {
							v := volSig.Peek()
							if v > 0.01 && a.previewVideoMuted {
								a.previewVideoMuted = false
								vp.SetMuted(false)
								mutedSig.Set(false)
							}
							vp.SetVolume(v)
						})
				})
			})
	})
}
