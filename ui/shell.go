package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

func (a *App) shell() {
	if a.sidebarWidth < 204 {
		a.sidebarWidth = 240
	} else if a.sidebarWidth > 340 {
		a.sidebarWidth = 340
	}
	if a.cardSize < 128 || a.cardSize > 300 {
		a.cardSize = 184
	}
	shellBg := a.pal.canvas
	if a.glassActive {
		shellBg = s.Transparent
	}
	root := gui.Box().Key("shell-root").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(shellBg))

	sidebarWSig := gui.NewSignal(a.sidebarWidth)
	sidebarResizingSig := gui.NewSignal(false)

	root.Children(func() {
		gui.DynamicOn(func() bool {
			a.uiRev.Get()
			return a.screen == screenBoard
		}, func(isBoard bool) {
			if isBoard {
				a.boardView()
				return
			}

			renderMain := func() {
				mainBg := a.pal.canvas
				if a.glassActive {
					mainBg = s.Transparent
				}
				type mainKey struct {
					preview bool
					screen  screen
				}
				gui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(mainBg)).Children(func() {
					gui.DynamicOn(func() mainKey {
						a.uiRev.Get()
						return mainKey{preview: a.previewOpen, screen: a.screen}
					}, func(k mainKey) {
						if k.preview {
							a.inlinePreviewView()
							return
						}
						switch k.screen {
						case screenProject:
							a.projectView()
						default:
							gui.Show(func() bool {
								a.uiRev.Get()
								return !a.focusMode
							}, func() {
								a.workspaceBar()
							})
							a.libraryView()
						}
					})
				})
			}

			sidebarOpen := func() bool {
				a.uiRev.Get()
				return a.sidebarOpen
			}
			gui.Row().Key("shell-layout").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				gui.Box().Key("sidebar-anim-clip").
					Style(
						s.Width(func() s.Length {
							if sidebarOpen() {
								return s.Px(sidebarWSig.Get())
							}
							return s.Px(0)
						}),
						s.Opacity(func() float32 {
							if sidebarOpen() {
								return 1
							}
							return 0
						}),
						s.Height(s.Fill),
						s.Overflow(s.Clip),
						gui.Animate(&gui.Transition{Animation: springSidebar, Width: true, Opacity: true}),
					).
					Children(func() {
						a.sidebar(sidebarWSig)
					})

				// Fixed 1px flush hairline divider (never shifts layout width on hover/drag).
				gui.Box().Key("sidebar-resize-seam").
					Style(
						s.Width(func() s.Length {
							if sidebarOpen() {
								return s.Px(1)
							}
							return s.Px(0)
						}),
						s.Height(s.Fill),
						s.Background(func() s.Color {
							if sidebarResizingSig.Get() {
								return a.pal.controlOn
							}
							return a.chromeHairline()
						}),
					)

				gui.Box().Key("shell-main-slot").Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(renderMain)
			})

			// Floating 7px hit-area overlay centered over the sidebar seam so resizing
			// never shifts flex layout width, never loses capture, and stays smooth.
			gui.Show(func() bool {
				a.uiRev.Get()
				return a.sidebarOpen
			}, func() {
				gripHover := gui.NewSignal(false)
				grip := gui.Box().Key("sidebar-resize-grip").
					Style(
						s.Position(s.Absolute),
						s.Left(func() s.Length { return s.Px(sidebarWSig.Get() - 3) }),
						s.Top(0), s.Bottom(0), s.Width(7), s.Cursor(s.CursorResizeEW),
					).
					OnHover(gripHover.Set).
					OnPointer(func(ev gui.PointerEvent) {
						switch ev.Kind {
						case gui.PointerPress:
							if ev.Button != 0 {
								return
							}
							a.sidebarResizing = true
							a.sidebarDragStartX = ev.Window.X
							a.sidebarDragStartW = a.sidebarWidth
							sidebarResizingSig.Set(true)
						case gui.PointerMove:
							if !a.sidebarResizing {
								return
							}
							w := a.sidebarDragStartW + (ev.Window.X - a.sidebarDragStartX)
							if w < 204 {
								w = 204
							} else if w > 340 {
								w = 340
							}
							a.sidebarWidth = w
							sidebarWSig.Set(w)
						case gui.PointerRelease, gui.PointerCancel:
							if !a.sidebarResizing {
								return
							}
							if ev.Kind == gui.PointerCancel {
								a.sidebarWidth = a.sidebarDragStartW
								sidebarWSig.Set(a.sidebarWidth)
							}
							a.sidebarResizing = false
							sidebarResizingSig.Set(false)
						}
					})
				grip.Children(func() {
					gui.Show(func() bool { return sidebarResizingSig.Get() || gripHover.Get() }, func() {
						gui.Box().Style(
							s.Position(s.Absolute), s.Left(2), s.Top(0), s.Bottom(0), s.Width(3),
							s.Background(func() s.Color {
								if sidebarResizingSig.Get() {
									return a.pal.controlOn
								}
								return a.pal.surfaceActive
							}),
						)
					})
				})
			})

			// Floating bottom-corner re-open buttons (hidden during Focus Mode for a pure canvas).
			gui.Show(func() bool {
				a.uiRev.Get()
				return !a.focusMode && !a.sidebarOpen
			}, func() {
				gui.Box().Key("reopen-sidebar-wrap").
					Style(
						s.Position(s.Absolute), s.Left(14), s.Bottom(14),
						s.Enter(s.X(-12), s.Scale(0.9), s.Opacity(0)),
						s.Exit(s.X(-12), s.Scale(0.9), s.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
					).
					Children(func() {
						gui.Box().
							Style(s.Radius(radiusPill), s.Background(a.popoverSurface()), s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: a.pal.shadowRaised}), s.Padding(2)).
							Children(func() {
								a.iconButton("bottom-open-sidebar", iconPanelLeft, a.sidebarToggleTooltip(), false).OnClick(func() {
									a.sidebarOpen = true
									a.bumpUI()
								})
							})
					})
			})
			gui.Show(func() bool {
				a.uiRev.Get()
				a.libRev.Get()
				a.inspRev.Get()
				_, hasSel := a.selectedAsset()
				return !a.focusMode && !a.inspectorOpen && ((a.screen == screenLibrary && hasSel) || a.previewOpen)
			}, func() {
				gui.Box().Key("reopen-inspector-wrap").
					Style(
						s.Position(s.Absolute), s.Right(14), s.Bottom(14),
						s.Enter(s.X(12), s.Scale(0.9), s.Opacity(0)),
						s.Exit(s.X(12), s.Scale(0.9), s.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
					).
					Children(func() {
						gui.Box().
							Style(s.Radius(radiusPill), s.Background(a.popoverSurface()), s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: a.pal.shadowRaised}), s.Padding(2)).
							Children(func() {
								a.iconButton("bottom-open-inspector", iconPanelRight, a.t("inspector.toggle"), false).OnClick(func() {
									a.inspectorOpen = true
									a.bumpUI()
								})
							})
					})
			})

			// Whisper-quiet floating Focus Mode exit pill in top-right corner (never traps user).
			gui.Show(func() bool {
				a.uiRev.Get()
				return a.focusMode
			}, func() {
				a.focusModeExitPill()
			})
		})
	})
}

func (a *App) focusModeExitPill() {
	gui.Box().Key("focus-exit-wrap").
		Style(
			s.Position(s.Absolute), s.Top(10), s.Right(12),
			s.Opacity(0.32),
			s.Hover(s.Opacity(0.96)),
			s.Enter(s.Y(-8), s.Opacity(0)),
			s.Exit(s.Y(-8), s.Opacity(0)),
			gui.Animate(&gui.Transition{Animation: animFast, Opacity: true, Pose: true}),
		).
		Children(func() {
			gui.Row().
				Style(s.Radius(radiusPill), s.Background(a.popoverSurface()), s.BorderWidth(1), s.BorderColor(a.chromeHairline()), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: a.pal.shadowRaised}), s.Padding(4, 10), s.Gap(6), s.Align(s.Center)).
				Children(func() {
					a.toolButton("focus-exit-btn", iconRestore, a.t("view.focusExit"), false).
						Style(s.Padding(2, 4)).
						OnClick(func() {
							a.toggleFocusMode()
						})
				})
		})
}

func (a *App) inspectorShouldShow() bool {
	if !a.inspectorOpen {
		return false
	}
	if a.previewOpen {
		_, ok := a.assetByID[a.previewAssetID]
		return ok
	}
	_, ok := a.selectedAsset()
	return ok
}

// withAnimatedInspector renders mainContent alongside a smoothly sliding,
// resizable right Inspector panel (shared by Library and Inline Preview).
// The inspector only slides open when an asset is actively selected, keeping
// the browsing stage completely uncluttered when nothing is selected.
func (a *App) withAnimatedInspector(key string, mainContent func()) {
	if a.inspectorWidth < 260 {
		a.inspectorWidth = 316
	} else if a.inspectorWidth > 460 {
		a.inspectorWidth = 460
	}
	inspWSig := gui.NewSignal(a.inspectorWidth)
	inspResizingSig := gui.NewSignal(false)

	row := gui.Row().Key(key).Style(s.Grow(1), s.Width(s.Fill))
	showInsp := func() bool {
		a.uiRev.Get()
		a.inspRev.Get()
		a.libRev.Get()
		return a.inspectorShouldShow()
	}
	row.Children(func() {
		gui.Box().Key(key+"-main").Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(mainContent)

		gui.Box().Key(key+"-resize-seam").
			Style(
				s.Width(func() s.Length {
					if showInsp() {
						return s.Px(1)
					}
					return s.Px(0)
				}),
				s.Height(s.Fill),
				s.Background(func() s.Color {
					if inspResizingSig.Get() {
						return a.pal.controlOn
					}
					return a.chromeHairline()
				}),
			)

		gui.Box().Key(key+"-insp-clip").
			Style(
				s.Width(func() s.Length {
					if showInsp() {
						return s.Px(inspWSig.Get())
					}
					return s.Px(0)
				}),
				s.Opacity(func() float32 {
					if showInsp() {
						return 1
					}
					return 0
				}),
				s.Height(s.Fill), s.Overflow(s.Clip),
				gui.Animate(&gui.Transition{Animation: springSidebar, Width: true, Opacity: true}),
			).
			Children(func() {
				gui.Box().Style(s.Width(func() s.Length { return s.Px(inspWSig.Get()) }), s.Height(s.Fill)).Children(func() {
					gui.Dynamic(func() {
						if !showInsp() {
							return
						}
						a.inspector()
					})
				})
			})

		gui.Show(showInsp, func() {
			gripHover := gui.NewSignal(false)
			grip := gui.Box().Key(key+"-resize-grip").
				Style(
					s.Position(s.Absolute),
					s.Right(func() s.Length { return s.Px(inspWSig.Get() - 3) }),
					s.Top(0), s.Bottom(0), s.Width(7), s.Cursor(s.CursorResizeEW),
				).
				OnHover(gripHover.Set).
				OnPointer(func(ev gui.PointerEvent) {
					switch ev.Kind {
					case gui.PointerPress:
						if ev.Button != 0 {
							return
						}
						a.inspectorResizing = true
						a.inspectorDragX = ev.Window.X
						a.inspectorDragW = a.inspectorWidth
						inspResizingSig.Set(true)
					case gui.PointerMove:
						if !a.inspectorResizing {
							return
						}
						w := a.inspectorDragW - (ev.Window.X - a.inspectorDragX)
						if w < 260 {
							w = 260
						} else if w > 460 {
							w = 460
						}
						a.inspectorWidth = w
						inspWSig.Set(w)
					case gui.PointerRelease, gui.PointerCancel:
						if !a.inspectorResizing {
							return
						}
						if ev.Kind == gui.PointerCancel {
							a.inspectorWidth = a.inspectorDragW
							inspWSig.Set(a.inspectorWidth)
						}
						a.inspectorResizing = false
						inspResizingSig.Set(false)
					}
				})
			grip.Children(func() {
				gui.Show(func() bool { return inspResizingSig.Get() || gripHover.Get() }, func() {
					gui.Box().Style(
						s.Position(s.Absolute), s.Left(2), s.Top(0), s.Bottom(0), s.Width(3),
						s.Background(func() s.Color {
							if inspResizingSig.Get() {
								return a.pal.controlOn
							}
							return a.pal.surfaceActive
						}),
					)
				})
			})
		})
	})
}

func (a *App) libraryTitle() string {
	return "Raglex"
}

func (a *App) currentViewTitle() string {
	if a.screen == screenProject {
		return a.project.Name
	}
	switch a.navFilter {
	case "untagged":
		return a.t("shell.untagged")
	case "uncategorized":
		return a.t("shell.uncategorized")
	case "recent":
		return a.t("shell.recent")
	case "random":
		return a.t("shell.random")
	case "missing":
		return a.t("shell.missing")
	}
	if a.folderID != "" {
		if f, ok := a.folderByID[a.folderID]; ok {
			return f.Name
		}
	}
	if a.tagID != "" {
		if tg, ok := a.tagByID[a.tagID]; ok {
			return "# " + tg.Name
		}
	}
	return a.t("shell.allAssets")
}

type navRowSpec struct {
	id             string
	icon           *gui.SVG
	iconFn         func() *gui.SVG
	depth          int
	glideSelf      bool
	label          func() string
	count          func() int
	tint           func() (s.Color, bool)
	hasChildren    func() bool
	treeHasNesting func() bool
	expanded       func() bool
	onToggleExpand func()
	menu           func(m *gui.Menu)
	onDrop         func([]string)
}

func (a *App) foldersHaveNesting() bool {
	a.ensureFolderTree()
	for pid, ch := range a.folderChildren {
		if pid != "" && len(ch) > 0 {
			return true
		}
	}
	return false
}

func (a *App) tagsHaveNesting() bool {
	a.ensureTagTree()
	for pid, ch := range a.tagChildren {
		if pid != "" && len(ch) > 0 {
			return true
		}
	}
	return false
}

func (a *App) sidebarSearchFilter() string {
	rawQ := strings.ToLower(strings.TrimSpace(a.searchQuery))
	if rawQ == "" {
		return ""
	}
	for _, sb := range a.standaloneBoards {
		if strings.Contains(strings.ToLower(sb.Name), rawQ) {
			return rawQ
		}
	}
	for _, p := range a.projectList {
		if strings.Contains(strings.ToLower(p.Name), rawQ) {
			return rawQ
		}
	}
	for _, f := range a.folders {
		if strings.Contains(strings.ToLower(f.Name), rawQ) {
			return rawQ
		}
	}
	for _, tg := range a.tags {
		if strings.Contains(strings.ToLower(tg.Name), rawQ) {
			return rawQ
		}
	}
	return ""
}

// arcNavRowReactive renders a retained sidebar row (used inside gui.For) whose
// node stays alive across sibling reorders and navRev updates so MyGo's native
// Position glide smoothly springs rows into place and drag sessions never drop.
func (a *App) arcNavRowReactive(spec navRowSpec) {
	id := spec.id
	indent := float32(spec.depth * 16)
	isTag := strings.HasPrefix(id, "tag:")
	isFolder := strings.HasPrefix(id, "folder:")
	isProject := strings.HasPrefix(id, "project:")
	isTreeRow := spec.hasChildren != nil && spec.onToggleExpand != nil
	padRight := float32(10)
	if isTreeRow {
		padRight = 6
	}

	wrapAttrs := []s.Attr{s.Width(s.Fill)}
	if spec.glideSelf {
		wrapAttrs = append(wrapAttrs, gui.Animate(&gui.Transition{
			Animation: springSnappy,
			Position:  true,
		}))
	}
	wrap := gui.Box().Key("nav-wrap-" + id).Style(wrapAttrs...)

	dropHover := gui.NewSignal(false)
	if spec.onDrop != nil {
		wrap.OnDragOver(func(_ assetBatchDrag, over bool) {
			dropHover.Set(over)
		}).OnDrop(func(drag assetBatchDrag, _ gui.Point) {
			dropHover.Set(false)
			if len(drag.IDs) > 0 {
				spec.onDrop(drag.IDs)
			}
		})
	}

	wrap.Children(func() {
		dragging := gui.NewSignal(false)
		hovering := gui.NewSignal(false)
		isActive := func() bool {
			a.navRev.Get()
			return a.selectedNav == id
		}

		btn := gui.ButtonBase().Key("nav-" + id).
			OnHover(hovering.Set).
			Style(
				s.Width(s.Fill), s.Padding(7, padRight, 7, 8+indent), s.Gap(7), s.Radius(radiusControl), s.Align(s.Center),
				s.Background(func() s.Color {
					if dropHover.Get() {
						return a.pal.surfaceActive
					}
					if dragging.Get() {
						return a.pal.surfaceMuted
					}
					if hovering.Get() && !isActive() {
						return a.pal.surfaceMuted
					}
					return s.Transparent
				}),
				s.BorderWidth(func() float32 {
					if dropHover.Get() {
						return 1
					}
					return 0
				}),
				s.BorderColor(a.pal.controlOn),
				s.TextColor(func() s.Color {
					if dropHover.Get() || hovering.Get() || isActive() {
						return a.pal.ink
					}
					return a.pal.inkSecondary
				}),
				s.Opacity(func() float32 {
					if dragging.Get() {
						return 0.24
					}
					return 1
				}),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Opacity: true}),
			).
			OnClick(func() {
				a.handleNav(id)
			})
		if spec.menu != nil {
			btn.PopoverMenu(func(m *gui.Menu) {
				a.styleMenu(m)
				spec.menu(m)
			})
		}

		onDragging := func(on bool) {
			dragging.Set(on)
			if !on {
				a.lastReorderPair = ""
			}
		}
		if isTag {
			tagID := strings.TrimPrefix(id, "tag:")
			btn.Drag(tagReorderDrag{ID: tagID}).
				OnDragging(onDragging).
				OnDragOver(func(d tagReorderDrag, over bool) {
					if over && d.ID != tagID {
						a.reorderTagLive(d.ID, tagID)
						a.bumpNav()
					}
				}).
				OnDrop(func(_ tagReorderDrag, _ gui.Point) {
					a.lastReorderPair = ""
				})
		} else if isFolder {
			folderID := strings.TrimPrefix(id, "folder:")
			btn.Drag(folderReorderDrag{ID: folderID}).
				OnDragging(onDragging).
				OnDragOver(func(d folderReorderDrag, over bool) {
					if over && d.ID != folderID {
						a.reorderFolderLive(d.ID, folderID)
					}
				}).
				OnDrop(func(_ folderReorderDrag, _ gui.Point) {
					a.lastReorderPair = ""
				})
		} else if isProject {
			projID := strings.TrimPrefix(id, "project:")
			btn.Drag(projectReorderDrag{ID: projID}).
				OnDragging(onDragging).
				OnDragOver(func(d projectReorderDrag, over bool) {
					if over && d.ID != projID {
						a.reorderProjectLive(d.ID, projID)
						a.bumpNav()
					}
				}).
				OnDrop(func(_ projectReorderDrag, _ gui.Point) {
					a.lastReorderPair = ""
				})
		}

		btn.Children(func() {
			gui.Show(isActive, func() {
				glidingPillBg("sidebar-nav", radiusControl, a.pal.pillActive, a.pal.shadowResting)
			})
			if spec.iconFn != nil {
				gui.DynamicOn(spec.iconFn, func(ic *gui.SVG) {
					if ic == nil {
						return
					}
					if spec.tint != nil {
						gui.Icon(ic).Style(
							s.Width(15), s.Height(15),
							s.TextColor(func() s.Color {
								a.navRev.Get()
								if col, ok := spec.tint(); ok {
									return col
								}
								if dropHover.Get() || hovering.Get() || isActive() {
									return a.pal.ink
								}
								return a.pal.inkSecondary
							}),
						)
					} else {
						gui.Icon(ic).Style(s.Width(15), s.Height(15))
					}
				})
			} else if spec.icon != nil {
				if spec.tint != nil {
					gui.Icon(spec.icon).Style(
						s.Width(15), s.Height(15),
						s.TextColor(func() s.Color {
							a.navRev.Get()
							if col, ok := spec.tint(); ok {
								return col
							}
							if dropHover.Get() || hovering.Get() || isActive() {
								return a.pal.ink
							}
							return a.pal.inkSecondary
						}),
					)
				} else {
					gui.Icon(spec.icon).Style(s.Width(15), s.Height(15))
				}
			}
			gui.Text(spec.label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
			if spec.count != nil || isTreeRow {
				gui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					if spec.count != nil {
						gui.Show(func() bool {
							a.navRev.Get()
							return a.showSidebarCounts && spec.count() > 0
						}, func() {
							gui.Text(func() string {
								a.navRev.Get()
								return strconv.Itoa(spec.count())
							}).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
						})
					}
					if isTreeRow {
						showSlot := func() bool {
							a.navRev.Get()
							if spec.treeHasNesting != nil {
								return spec.treeHasNesting()
							}
							return true
						}
						gui.Show(showSlot, func() {
							gui.Box().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								gui.Show(spec.hasChildren, func() {
									gui.ButtonBase().Key("nav-exp-"+id).
										Style(
											s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.Radius(6),
											s.Background(s.Transparent), s.TextColor(a.pal.inkMuted),
											s.Hover(s.Background(a.pal.surfaceActive), s.TextColor(a.pal.ink)),
											s.Pressed(s.Background(a.pal.surfaceActive), s.TextColor(a.pal.ink)),
											gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
										).
										OnClick(spec.onToggleExpand).
										Children(func() {
											gui.Icon(iconChevronRgt).Style(
												s.Width(12), s.Height(12),
												s.Rotate(func() float32 {
													if spec.expanded() {
														return 90
													}
													return 0
												}),
												gui.Animate(&gui.Transition{Animation: springSnappy, Pose: true}),
											)
										})
								})
							})
						})
						gui.Show(func() bool { return !showSlot() }, func() {
							gui.Box().Style(s.Width(4), s.Height(1))
						})
					}
				})
			}
		})
	})
}

// arcNavItem renders a stationary sidebar row with optional colored icon,
// crisp vector expand/collapse chevron, right-click menu, and drag-drop target.
// The active pill glides smoothly underneath all labels.
func (a *App) arcNavItem(
	id string,
	icon *gui.SVG,
	iconTint *s.Color,
	label string,
	count int,
	depth int,
	hasChildren bool,
	expanded bool,
	onToggleExpand func(),
	menu func(m *gui.Menu),
	onDrop func([]string),
) (gui.Element, bool) {
	active := a.selectedNav == id
	indent := float32(depth * 18)

	wrap := gui.Box().Key("nav-wrap-" + id).Style(s.Width(s.Fill))

	dropHover := gui.NewSignal(false)
	if onDrop != nil {
		wrap.OnDragOver(func(_ assetBatchDrag, over bool) {
			dropHover.Set(over)
		}).OnDrop(func(drag assetBatchDrag, _ gui.Point) {
			dropHover.Set(false)
			if len(drag.IDs) > 0 {
				onDrop(drag.IDs)
			}
		})
	}

	var btn gui.Element
	wrap.Children(func() {
		baseFg := a.pal.inkSecondary
		if active {
			baseFg = a.pal.ink
		}
		hoverBg := a.pal.surfaceMuted
		if active {
			hoverBg = s.Transparent
		}

		btn = gui.ButtonBase().Key("nav-"+id).
			Style(
				s.Width(s.Fill), s.Padding(7, 10, 7, 8+indent), s.Gap(7), s.Radius(radiusControl), s.Align(s.Center),
				s.Background(func() s.Color {
					if dropHover.Get() {
						return a.pal.surfaceActive
					}
					return s.Transparent
				}),
				s.BorderWidth(func() float32 {
					if dropHover.Get() {
						return 1
					}
					return 0
				}),
				s.BorderColor(a.pal.controlOn),
				s.TextColor(func() s.Color {
					if dropHover.Get() {
						return a.pal.ink
					}
					return baseFg
				}),
				s.Hover(s.Background(hoverBg), s.TextColor(a.pal.ink)),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Opacity: true}),
			).
			OnClick(func() {
				a.handleNav(id)
			})
		if menu != nil {
			btn.PopoverMenu(func(m *gui.Menu) {
				a.styleMenu(m)
				menu(m)
			})
		}

		btn.Children(func() {
			if active {
				glidingPillBg("sidebar-nav", radiusControl, a.pal.pillActive, a.pal.shadowResting)
			}
			if hasChildren && onToggleExpand != nil {
				chevIcon := iconChevronRgt
				if expanded {
					chevIcon = iconChevronDown
				}
				gui.ButtonBase().Key("nav-exp-"+id).
					Style(
						s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.Radius(6),
						s.Background(s.Transparent), s.TextColor(a.pal.inkSecondary),
						s.Hover(s.Background(a.pal.surfaceActive), s.TextColor(a.pal.ink)),
						s.Pressed(s.Background(a.pal.surfaceActive), s.TextColor(a.pal.ink)),
						gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
					).
					OnClick(onToggleExpand).
					Children(func() {
						gui.Icon(chevIcon).Style(s.Width(12), s.Height(12))
					})
			} else if depth > 0 {
				gui.Box().Style(s.Width(10), s.Height(1))
			}
			if icon != nil {
				if iconTint != nil {
					gui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(*iconTint))
				} else {
					gui.Icon(icon).Style(s.Width(15), s.Height(15))
				}
			}
			gui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
			if a.showSidebarCounts && count > 0 {
				gui.Text(strconv.Itoa(count)).Style(s.FontSize(11), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
			}
		})
	})
	return btn, active
}

func (a *App) sidebar(sidebarWSig *gui.Signal[float32]) {
	searchSig := a.wireString(&a.searchQuery)

	gui.Column().
		Style(s.Width(func() s.Length { return s.Px(sidebarWSig.Get()) }), s.Height(s.Fill), s.Overflow(s.Clip), s.Background(a.pal.surface)).
		Children(func() {
			// Sidebar top header:
			// - macOS: native traffic lights clearance (left) + account & settings (right)
			// - Windows/Linux: clean brand header (logo + title)
			gui.Row().
				Style(s.Height(48), s.Padding(0, 10, 0, 14), s.Gap(6), s.Align(s.Center)).
				DragWindow().
				Children(func() {
					if useMacChrome {
						a.macTrafficLightSpacer()
						gui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
						a.macSidebarHeaderUtilities()
					} else {
						if bm := a.brandLogo(); bm != nil {
							gui.Image(bm).Fit(gui.Contain).Style(s.Width(20), s.Height(20))
						}
						gui.Text(a.libraryTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.Grow(1), s.SingleLine(true))
					}
				})

			// Single unified search bar (kept outside navRev Dynamic so typing never loses focus).
			gui.Row().Style(s.Padding(6, 10, 6, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
				searchAttrs := []s.Attr{s.Grow(1)}
				if a.glassActive {
					searchAttrs = append(searchAttrs, s.BorderWidth(1), s.BorderColor(a.chromeHairline()))
				}
				gui.SearchField(searchSig).
					Placeholder(a.t("library.search")).Key("library-search").
					Ref(&a.searchEl).
					Label(a.t("library.search")).
					OnChange(func() {
						a.searchQuery = searchSig.Peek()
						a.projSearchQuery = a.searchQuery
						a.applyFilters()
						a.bumpNav()
					}).
					Style(searchAttrs...)
				a.iconButton("sb-goto-btn", iconCommand, fmt.Sprintf("%s (%s)", a.t("goto.title"), a.shortcutLabel("quick_goto")), a.gotoOpen).OnClick(func() {
					a.openGotoModal()
				})
			})

			// Scrollable navigation tree with gliding pill highlight.
			// Keep sidebar-nav-track mounted outside Dynamic so MyGo's e.enters()
			// sees an already-laid-out parent and plays Enter/Match transitions cleanly.
			smoothScrollView(nil).Key("nav-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				track := gui.Column().Key("sidebar-nav-track").Style(s.Padding(4, 10, 12, 10), s.Gap(2))
				track.Children(func() {
					gui.Dynamic(func() {
						a.navRev.Get()
						a.ensureTagTree()
						a.ensureFolderTree()
						sf := a.sidebarSearchFilter()

						addNav := func(id string, icon *gui.SVG, tint *s.Color, label string, count int, depth int, hasChildren, expanded bool, onToggle func(), menu func(m *gui.Menu), onDrop func([]string)) {
							a.arcNavItem(id, icon, tint, label, count, depth, hasChildren, expanded, onToggle, menu, onDrop)
						}

						addNav("tag-all", iconLibrary, nil, a.t("shell.allAssets"), a.allAssetsCount, 0, false, false, nil, nil, nil)
						if a.showSidebarUntagged {
							addNav("filter-untagged", iconInbox, nil, a.t("shell.untagged"), a.untaggedCount, 0, false, false, nil, nil, nil)
						}
						if a.showSidebarRecent {
							addNav("filter-recent", iconClock, nil, a.t("shell.recent"), 0, 0, false, false, nil, nil, nil)
						}
						if a.showSidebarRandom {
							addNav("filter-random", iconShuffle, nil, a.t("shell.random"), 0, 0, false, false, nil, nil, nil)
						}
						if a.showSidebarMissing && a.missingCount > 0 {
							addNav("filter-missing", iconAlert, nil, a.t("shell.missing"), a.missingCount, 0, false, false, nil, nil, nil)
						}
						if a.showSidebarTagMgr {
							addNav("manage-tags", iconTag, nil, a.t("tags.manage"), len(a.tags), 0, false, false, nil, nil, nil)
						}

						// Boards section header with inline "+" creator button.
						gui.Row().Style(s.Width(s.Fill), s.Padding(14, 4, 4, 10), s.Align(s.Center)).Children(func() {
							a.sectionLabel(a.t("shell.boards"))
							gui.Spacer()
							a.miniHeaderButton("sb-add-board", iconPlus, a.t("board.newStandalone"), a.newStandaloneBoardOpen).OnClick(func() {
								a.newStandaloneBoardOpen = !a.newStandaloneBoardOpen
								a.bumpNav()
							})
						})

						if a.newStandaloneBoardOpen {
							rowAttrs := []s.Attr{s.Padding(4, 4, 6, 4), s.Gap(4), s.Align(s.Center)}
							if a.shouldAnimateKey("sb-new-board", true) {
								rowAttrs = append(rowAttrs, s.Enter(s.Y(-6), s.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
							}
							gui.Row().Key("inline-new-board-row").
								Style(rowAttrs...).
								Children(func() {
									gui.TextInput(a.wireString(&a.newStandaloneBoardName)).
										Placeholder(a.t("board.newStandalone")).
										OnSubmit(func() { a.createStandaloneBoard() }).Key("new-standalone-board").
										AutoFocus().
										Style(s.Grow(1))

									a.iconButton("new-sb-ok", iconCheck, a.t("project.addBoard"), true).OnClick(func() {
										a.createStandaloneBoard()
									})
									a.iconButton("new-sb-x", iconX, a.t("common.cancel"), false).OnClick(func() {
										a.newStandaloneBoardOpen = false
										a.newStandaloneBoardName = ""
										a.bumpNav()
									})
								})
						} else {
							a.shouldAnimateKey("sb-new-board", false)
						}

						for _, sb := range a.standaloneBoards {
							board := sb
							if sf != "" && !strings.Contains(strings.ToLower(board.Name), sf) {
								continue
							}
							bID := board.ID
							addNav("board:"+bID, iconBoard, nil, board.Name, a.boardCounts[bID], 0, false, false, nil, func(m *gui.Menu) {
								if len(a.projectList) > 0 {
									a.menuSub(m, iconFolder, a.t("board.moveToProject"), func(sm *gui.Menu) {
										for _, p := range a.projectList {
											proj := p
											a.menuItem(sm, iconFolder, proj.Name, "", false).OnClick(func() {
												a.moveBoardToProject(bID, proj.ID)
											})
										}
									})
									m.Separator()
								}
								a.menuItem(m, iconTrash, a.t("board.deleteBoard"), "Del", true).OnClick(func() {
									a.deleteStandaloneBoardPrompt(board)
								})
							}, func(ids []string) {
								a.sendAssetsToBoard(ids, bID)
							})
						}

						// Projects section header with inline "+" creator button.
						gui.Row().Style(s.Width(s.Fill), s.Padding(14, 4, 4, 10), s.Align(s.Center)).Children(func() {
							a.sectionLabel(a.t("shell.projects"))
							gui.Spacer()
							a.miniHeaderButton("sb-add-proj", iconPlus, a.t("project.new"), false).OnClick(func() {
								a.openNewProjectModal()
								a.bumpModal()
							})
						})
					})

					// Retained reorderable Projects list: gui.For keeps each row node
					// alive across swaps so Position glides smoothly with springSnappy.
					gui.Column().Key("sb-projects-list").Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						gui.For(func() []string {
							a.navRev.Get()
							sf := a.sidebarSearchFilter()
							ids := make([]string, 0, len(a.projectList))
							for _, p := range a.projectList {
								if sf != "" && !strings.Contains(strings.ToLower(p.Name), sf) {
									continue
								}
								ids = append(ids, p.ID)
							}
							return ids
						}, func(id string) string { return id }, func(projID string) {
							a.arcNavRowReactive(navRowSpec{
								id:        "project:" + projID,
								icon:      iconFolder,
								depth:     0,
								glideSelf: true,
								label: func() string {
									a.navRev.Get()
									for _, p := range a.projectList {
										if p.ID == projID {
											return p.Name
										}
									}
									return ""
								},
								menu: func(m *gui.Menu) {
									idx := -1
									for i, p := range a.projectList {
										if p.ID == projID {
											idx = i
											break
										}
									}
									moved := false
									if idx > 0 {
										moved = true
										a.menuItem(m, iconChevronUp, a.t("common.moveUp"), "", false).OnClick(func() {
											a.moveProjectOrder(projID, -1)
											a.bumpNav()
										})
									}
									if idx >= 0 && idx < len(a.projectList)-1 {
										moved = true
										a.menuItem(m, iconChevronDown, a.t("common.moveDown"), "", false).OnClick(func() {
											a.moveProjectOrder(projID, 1)
											a.bumpNav()
										})
									}
									if moved {
										m.Separator()
									}
									a.menuItem(m, iconEdit, a.t("project.edit"), "", false).OnClick(func() {
										a.openProject(projID)
										a.openEditProjectModal()
										a.bumpModal()
									})
									a.menuItem(m, iconTrash, a.t("project.delete"), "Del", true).OnClick(func() {
										a.deleteProjectPrompt(projID)
									})
								},
								onDrop: func(ids []string) {
									a.batchReferenceToProject(ids, projID)
								},
							})
						})
					})

					// Active classification section (Folders <-> Tags) kept in its own
					// DynamicOn keyed by browseMode so switching modes plays the smooth
					// horizontal slide while gui.For trees stay mounted for live spring reordering.
					gui.DynamicOn(func() string {
						a.navRev.Get()
						return a.effectiveBrowseMode()
					}, func(browseMode string) {
						enterX := float32(14)
						paneKey := "sb-pane-tags"
						if browseMode == "folders" {
							enterX = -14
							paneKey = "sb-pane-folders"
						}
						guideCol := s.RGBA(255, 255, 255, 0.22)
						if !a.dark {
							guideCol = s.RGBA(24, 24, 27, 0.18)
						}
						pane := gui.Column().Key(paneKey).Style(
							s.Width(s.Fill), s.Gap(2),
							s.Enter(s.X(enterX), s.Opacity(0)),
							gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}),
						)
						pane.Children(func() {
							// Header + inline creator form.
							gui.Dynamic(func() {
								a.navRev.Get()
								if browseMode == "folders" {
									gui.Row().Style(s.Width(s.Fill), s.Padding(14, 4, 4, 10), s.Gap(2), s.Align(s.Center)).Children(func() {
										a.sectionLabel(a.t("shell.folders"))
										gui.Spacer()
										a.miniHeaderButton("sb-add-folder", iconPlus, a.t("folder.new"), a.newFolderOpen).OnClick(func() {
											a.newFolderParentID = ""
											a.newFolderOpen = !a.newFolderOpen
											a.bumpNav()
										})
									})

									if a.newFolderOpen {
										placeholder := a.t("folder.new")
										if a.newFolderParentID != "" {
											if pf, ok := a.folderByID[a.newFolderParentID]; ok {
												placeholder = pf.Name + " / " + a.t("folder.newSub")
											}
										}
										nfAttrs := []s.Attr{s.Padding(4, 4, 6, 4), s.Gap(4), s.Align(s.Center)}
										if a.shouldAnimateKey("sb-new-folder", true) {
											nfAttrs = append(nfAttrs, s.Enter(s.Y(-6), s.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
										}
										gui.Row().Key("inline-new-folder-row").
											Style(nfAttrs...).
											Children(func() {
												gui.TextInput(a.wireString(&a.newFolderName)).
													Placeholder(placeholder).
													OnSubmit(func() { a.createFolder() }).Key("new-folder").
													AutoFocus().
													Style(s.Grow(1))

												a.iconButton("new-folder-ok", iconCheck, a.t("folder.create"), true).OnClick(func() {
													a.createFolder()
												})
												a.iconButton("new-folder-x", iconX, a.t("common.cancel"), false).OnClick(func() {
													a.newFolderOpen = false
													a.newFolderName = ""
													a.newFolderParentID = ""
													a.bumpNav()
												})
											})
									} else {
										a.shouldAnimateKey("sb-new-folder", false)
									}
								} else {
									gui.Row().Style(s.Width(s.Fill), s.Padding(14, 4, 4, 10), s.Align(s.Center)).Children(func() {
										a.sectionLabel(a.t("shell.tags"))
										gui.Spacer()
										a.miniHeaderButton("sb-add-tag", iconPlus, a.t("tag.new"), a.newTagOpen).OnClick(func() {
											a.newTagOpen = !a.newTagOpen
											a.bumpNav()
										})
									})

									if a.newTagOpen {
										ntAttrs := []s.Attr{s.Padding(4, 4, 6, 4), s.Gap(4), s.Align(s.Center)}
										if a.shouldAnimateKey("sb-new-tag", true) {
											ntAttrs = append(ntAttrs, s.Enter(s.Y(-6), s.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
										}
										gui.Row().Key("inline-new-tag-row").
											Style(ntAttrs...).
											Children(func() {
												gui.TextInput(a.wireString(&a.newTagName)).
													Placeholder(a.t("tag.new")).
													OnSubmit(func() { a.createTag() }).Key("new-tag").
													AutoFocus().
													Style(s.Grow(1))

												a.iconButton("new-tag-ok", iconCheck, a.t("tag.create"), true).OnClick(func() {
													a.createTag()
												})
												a.iconButton("new-tag-x", iconX, a.t("common.cancel"), false).OnClick(func() {
													a.newTagOpen = false
													a.newTagName = ""
													a.bumpNav()
												})
											})
									} else {
										a.shouldAnimateKey("sb-new-tag", false)
									}
								}
							})

							if browseMode == "folders" {
								var renderFolderFor func(parentID string, depth int)
								renderFolderFor = func(parentID string, depth int) {
									gui.For(func() []string {
										a.navRev.Get()
										a.ensureFolderTree()
										sf := a.sidebarSearchFilter()
										list := a.folderChildren[parentID]
										ids := make([]string, 0, len(list))
										for _, f := range list {
											if sf != "" && !a.folderBranchMatches(f.ID, sf) {
												continue
											}
											ids = append(ids, f.ID)
										}
										return ids
									}, func(id string) string { return id }, func(fid string) {
										gui.Column().Key("folder-node-"+fid).
											Style(
												s.Width(s.Fill), s.Gap(2),
												gui.Animate(&gui.Transition{Animation: springSnappy, Position: true}),
											).
											Children(func() {
												a.arcNavRowReactive(navRowSpec{
													id: "folder:" + fid,
													iconFn: func() *gui.SVG {
														a.navRev.Get()
														if f, ok := a.folderByID[fid]; ok {
															return folderIconSVG(f.Icon)
														}
														return iconFolder
													},
													depth: depth,
													label: func() string {
														a.navRev.Get()
														if f, ok := a.folderByID[fid]; ok {
															return f.Name
														}
														return ""
													},
													count: func() int {
														a.navRev.Get()
														return a.folderDisplayCount(fid)
													},
													tint: func() (s.Color, bool) {
														a.navRev.Get()
														return a.effectiveFolderColor(fid)
													},
													hasChildren: func() bool {
														a.navRev.Get()
														a.ensureFolderTree()
														return len(a.folderChildren[fid]) > 0
													},
													treeHasNesting: func() bool {
														a.navRev.Get()
														return a.foldersHaveNesting()
													},
													expanded: func() bool {
														a.navRev.Get()
														return a.expandedFolders[fid] || a.sidebarSearchFilter() != ""
													},
													onToggleExpand: func() { a.toggleFolderExpand(fid) },
													menu: func(m *gui.Menu) {
														if f, ok := a.folderByID[fid]; ok {
															a.buildFolderContextMenu(m, f)
														}
													},
													onDrop: func(ids []string) { a.batchApplyFolder(ids, fid) },
												})

												gui.Show(func() bool {
													a.navRev.Get()
													a.ensureFolderTree()
													return len(a.folderChildren[fid]) > 0 && (a.expandedFolders[fid] || a.sidebarSearchFilter() != "")
												}, func() {
													lineX := float32(depth*16) + 15
													chCol := gui.Column().Key("folder-ch-"+fid).
														Style(
															s.Width(s.Fill), s.Gap(2),
															s.Enter(s.Y(-6), s.Opacity(0)),
															gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
														).
														Draw(func(p *gui.Painter, r gui.Rect) {
															if r.H > 6 {
																p.Fill(gui.Rect{X: r.X + lineX, Y: r.Y + 2, W: 1, H: r.H - 6}, guideCol, 0.5)
															}
														})
													chCol.Children(func() {
														renderFolderFor(fid, depth+1)
													})
												})
											})
									})
								}
								gui.Column().Key("sb-folders-list").Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									renderFolderFor("", 0)
								})
							} else {
								var renderTagFor func(parentID string, depth int)
								renderTagFor = func(parentID string, depth int) {
									gui.For(func() []string {
										a.navRev.Get()
										a.ensureTagTree()
										sf := a.sidebarSearchFilter()
										list := a.tagChildren[parentID]
										ids := make([]string, 0, len(list))
										for _, tg := range list {
											if sf != "" && !a.tagBranchMatches(tg.ID, sf) {
												continue
											}
											ids = append(ids, tg.ID)
										}
										return ids
									}, func(id string) string { return id }, func(tagID string) {
										gui.Column().Key("tag-node-"+tagID).
											Style(
												s.Width(s.Fill), s.Gap(2),
												gui.Animate(&gui.Transition{Animation: springSnappy, Position: true}),
											).
											Children(func() {
												a.arcNavRowReactive(navRowSpec{
													id:    "tag:" + tagID,
													icon:  iconTag,
													depth: depth,
													label: func() string {
														a.navRev.Get()
														if tg, ok := a.tagByID[tagID]; ok {
															return tg.Name
														}
														return ""
													},
													count: func() int {
														a.navRev.Get()
														return a.tagDisplayCount(tagID)
													},
													tint: func() (s.Color, bool) {
														a.navRev.Get()
														return a.effectiveTagColor(tagID)
													},
													hasChildren: func() bool {
														a.navRev.Get()
														a.ensureTagTree()
														return len(a.tagChildren[tagID]) > 0
													},
													treeHasNesting: func() bool {
														a.navRev.Get()
														return a.tagsHaveNesting()
													},
													expanded: func() bool {
														a.navRev.Get()
														return a.expandedTags[tagID] || a.sidebarSearchFilter() != ""
													},
													onToggleExpand: func() { a.toggleTagExpand(tagID); a.bumpNav() },
													menu: func(m *gui.Menu) {
														if tg, ok := a.tagByID[tagID]; ok {
															a.buildTagContextMenu(m, tg)
														}
													},
													onDrop: func(ids []string) { a.batchApplyTag(ids, tagID) },
												})

												gui.Show(func() bool {
													a.navRev.Get()
													a.ensureTagTree()
													return len(a.tagChildren[tagID]) > 0 && (a.expandedTags[tagID] || a.sidebarSearchFilter() != "")
												}, func() {
													lineX := float32(depth*16) + 15
													chCol := gui.Column().Key("tag-ch-"+tagID).
														Style(
															s.Width(s.Fill), s.Gap(2),
															s.Enter(s.Y(-6), s.Opacity(0)),
															gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
														).
														Draw(func(p *gui.Painter, r gui.Rect) {
															if r.H > 6 {
																p.Fill(gui.Rect{X: r.X + lineX, Y: r.Y + 2, W: 1, H: r.H - 6}, guideCol, 0.5)
															}
														})
													chCol.Children(func() {
														renderTagFor(tagID, depth+1)
													})
												})
											})
									})
								}
								gui.Column().Key("sb-tags-list").Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									renderTagFor("", 0)
								})
							}
						})
					})
				})
			})

			// Live Cloud Sync Progress Bar (shown only while syncing).
			gui.Dynamic(func() {
				a.toastRev.Get()
				a.navRev.Get()
				a.sidebarSyncBar()
			})

			// Pinned bottom-left Folders / Tags switcher right above the footer.
			// Keep segTrack permanently mounted so glidingPillBg smoothly morphs horizontally.
			gui.Box().Key("sb-browse-footer-bar").
				Style(s.Width(s.Fill), s.Padding(8, 10, 4, 10), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0)).
				Children(func() {
					segTrack := gui.Row().Key("sb-browse-seg").
						Style(s.Width(s.Fill), s.Padding(3), s.Gap(2), s.Radius(radiusControl), s.Background(a.pal.surfaceMuted), s.Align(s.Center))
					segTrack.Children(func() {
						gui.Dynamic(func() {
							a.navRev.Get()
							browseMode := a.effectiveBrowseMode()
							modeBtn := func(key, mode string, icon *gui.SVG, label string) {
								active := browseMode == mode
								fg := a.pal.inkMuted
								if active {
									fg = a.pal.ink
								}
								btn := gui.ButtonBase().Key(key).
									Style(
										s.Grow(1), s.Padding(5, 8), s.Gap(5), s.Radius(radiusControl-3), s.Align(s.Center), s.Justify(s.Center),
										s.TextColor(fg),
										s.Hover(s.TextColor(a.pal.ink)),
										gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
									).
									OnClick(func() {
										a.setSidebarBrowseMode(mode)
									})
								btn.Children(func() {
									if active {
										glidingPillBg("sb-browse-seg", radiusControl-3, a.pal.pillActive, a.pal.shadowResting)
									}
									gui.Icon(icon).Style(s.Width(13), s.Height(13))
									gui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
								})
							}
							modeBtn("sb-mode-folders", "folders", iconFolder, a.t("shell.browseByFolders"))
							modeBtn("sb-mode-tags", "tags", iconTag, a.t("shell.browseByTags"))
						})
					})
				})

			// Sidebar bottom footer.
			if useMacChrome {
				gui.Row().
					Style(s.Height(44), s.Padding(0, 10, 0, 14), s.Gap(8), s.Align(s.Center), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0)).
					Children(func() {
						if bm := a.brandLogo(); bm != nil {
							gui.Image(bm).Fit(gui.Contain).Style(s.Width(20), s.Height(20))
						}
						gui.Text(a.libraryTitle()).Style(s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
						gui.Show(func() bool {
							a.uiRev.Get()
							return a.sidebarOpen
						}, func() {
							a.iconButton("sb-collapse-btn", iconPanelLeft, a.sidebarToggleTooltip(), false).OnClick(func() {
								a.sidebarOpen = false
								a.bumpUI()
							})
						})
					})
			} else {
				gui.Dynamic(func() {
					a.modalRev.Get()
					a.settingsRev.Get()
					gui.Row().
						Style(s.Height(44), s.Padding(0, 10), s.Gap(4), s.Align(s.Center)).
						Children(func() {
							acctTip := a.t("account.openSidebar")
							if a.accountEmail != "" {
								acctTip = a.accountEmail
							}
							a.iconButton("sb-account", iconUser, acctTip, a.settingsOpen && a.settingsTab == settingsTabAccount).OnClick(func() {
								a.openSettings(settingsTabAccount)
							})
							a.iconButton("sb-settings", iconSettings, a.settingsOpenTooltip(), a.settingsOpen && a.settingsTab != settingsTabAccount).OnClick(func() {
								a.openSettings(a.settingsTab)
							})
							a.iconButton("sb-help-guide", iconHelp, a.t("onboarding.open"), a.onboardingOpen).OnClick(func() {
								a.openOnboarding()
							})
							gui.Spacer()
							gui.Show(func() bool {
								a.uiRev.Get()
								return a.sidebarOpen
							}, func() {
								a.iconButton("sb-collapse-btn", iconPanelLeft, a.sidebarToggleTooltip(), false).OnClick(func() {
									a.sidebarOpen = false
									a.bumpUI()
								})
							})
						})
				})
			}
		})
}

// sidebarSyncBar renders a sleek live sync progress strip pinned right above
// the sidebar footer/settings bar whenever Cloud Sync is active.
func (a *App) sidebarSyncBar() {
	if !a.syncBusy || a.syncHidden {
		return
	}
	stageLabel := a.t("sync.syncing")
	switch a.syncStage {
	case "scanning":
		stageLabel = a.t("sync.stage.scanning")
	case "pushing":
		stageLabel = a.t("sync.stage.pushing")
	case "uploading":
		stageLabel = a.t("sync.stage.uploading")
	case "pulling":
		stageLabel = a.t("sync.stage.pulling")
	case "downloading":
		stageLabel = a.t("sync.stage.downloading")
	}

	var targetPct float32 = 14
	countText := ""
	if a.syncTotal > 0 {
		pct := float32(a.syncDone) * 100 / float32(a.syncTotal)
		if pct < 4 {
			pct = 4
		} else if pct > 100 {
			pct = 100
		}
		targetPct = pct
		countText = fmt.Sprintf("%d / %d", a.syncDone, a.syncTotal)
	}

	gui.ButtonBase().Key("sb-sync-bar").
		Style(
			s.Width(s.Fill), s.Padding(9, 12), s.BorderColor(a.chromeHairline()), s.BorderWidth(1, 0, 0, 0),
			s.Background(a.pal.surface),
			s.Hover(s.Background(a.pal.surfaceMuted)),
			s.Enter(s.Y(6), s.Opacity(0)),
			s.Exit(s.Y(6), s.Opacity(0)),
			gui.Animate(&gui.Transition{Animation: springSmooth, Colors: true, Opacity: true, Pose: true}),
		).
		Label(a.t("sync.sidebarTip")).
		Tooltip(a.t("sync.sidebarTip")).
		OnClick(func() {
			a.openSettings(settingsTabAccount)
		}).
		Children(func() {
			gui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				gui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					gui.Spinner()
					gui.Text(stageLabel).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
					if countText != "" {
						gui.Text(countText).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
					}
				})
				gui.Box().Key("sb-sync-track").
					Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Overflow(s.Clip), s.Background(a.pal.surfaceActive)).
					Children(func() {
						gui.Box().Key("sb-sync-fill").
							Style(
								s.Width(s.Percent(targetPct)), s.Height(s.Fill), s.Radius(2), s.Background(a.pal.controlOn),
								gui.Animate(&gui.Transition{Animation: animFast, Width: true}),
							)
					})
				if a.syncCurrent != "" {
					gui.Text(a.syncCurrent).Style(s.FontSize(10), s.TextColor(a.pal.inkMuted), s.SingleLine(true))
				}
			})
		})
}

func (a *App) miniHeaderButton(key string, icon *gui.SVG, tip string, active bool) gui.Element {
	bg := s.Transparent
	fg := a.pal.inkMuted
	if active {
		bg = a.pal.surfaceMuted
		fg = a.pal.ink
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Radius(6),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(a.pal.surfaceMuted), s.TextColor(a.pal.ink)),
			s.Pressed(s.Background(a.pal.surfaceMuted), s.TextColor(a.pal.ink)),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
		).
		Label(tip).Tooltip(tip)
	btn.Children(func() {
		gui.Icon(icon).Style(s.Width(13), s.Height(13))
	})
	return btn
}

func (a *App) deleteTagPrompt(id string) {
	a.ask(a.t("tag.delete"), a.t("tag.deleteNote"), a.t("common.delete"), func() {
		if err := a.lib.DeleteTag(id); err != nil {
			a.notify(err.Error())
			return
		}
		if a.tagID == id {
			a.tagID = ""
			a.selectedNav = "tag-all"
			a.lastNav = "tag-all"
		}
		a.reload()
	})
}

// workspaceBar is the responsive seamless edge-to-edge Library top bar:
// fuses cleanly with the window edge and includes the Global Display Options Popover & Web URL import.
func (a *App) workspaceBar() {
	if a.focusMode {
		return
	}
	bar := gui.Row().Key("floating-navbar").
		Style(s.Height(48), s.Width(s.Fill), s.Padding(0, 10, 0, 14), s.Gap(6), s.Overflow(s.Clip), s.Align(s.Center), s.Background(a.pal.surface), s.BorderColor(a.chromeHairline()), s.BorderWidth(0, 0, 1, 0))

	displayOpenSig := a.wireBool(&a.displayPopoverOpen)
	cardSizeSig := a.wireFloat64(&a.cardSize)
	cardGapSig := a.wireFloat64(&a.cardGap)
	cardRadiusSig := a.wireFloat64(&a.cardRadius)

	barSize := bar.Size()
	sizeTierMemo := gui.NewMemo(func() int {
		barW := barSize.Get().Width
		if barW > 0 && barW < 740 {
			return 2
		}
		if barW > 0 && barW < 920 {
			return 1
		}
		return 0
	})
	bar.Children(func() {
		// Left + center dynamic section (title, item count, share, filter).
		gui.Row().Style(s.Grow(1), s.Height(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			gui.Dynamic(func() {
				a.libRev.Get()
				a.navRev.Get()
				tier := sizeTierMemo.Get()
				compact := tier >= 1
				tight := tier >= 2

				titleMaxW := float32(200)
				if tight {
					titleMaxW = 110
				} else if compact {
					titleMaxW = 150
				}

				if !a.sidebarOpen && a.macTrafficLightSpacer() {
					gui.Box().Style(s.Width(1), s.Height(18), s.Background(a.pal.surfaceMuted))
				}
				gui.Row().Style(s.Gap(8), s.Height(s.Fill), s.Align(s.Center)).DragWindow().Children(func() {
					gui.Text(a.currentViewTitle()).Style(s.FontWeight(s.Bold), s.FontSize(14), s.SingleLine(true), s.MaxWidth(titleMaxW))
					if !tight && a.showSidebarCounts {
						a.pillBadge(fmt.Sprintf(a.t("common.itemsCount"), len(a.assets)), a.pal.inkSecondary, a.pal.surfaceMuted)
					}
				})

				gui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()

				if a.folderID != "" {
					if compact {
						a.iconButton("top-share-folder", iconShare, a.t("folder.share"), false).OnClick(func() {
							a.openShareFolder(a.folderID)
						})
					} else {
						a.toolButton("top-share-folder", iconShare, a.t("share.send"), false).OnClick(func() {
							a.openShareFolder(a.folderID)
						})
					}
				}

				filterActive := a.filterBarOpen || a.kindFilter != 0 || a.minRating != 0
				if compact {
					a.iconButton("top-filter", iconFilter, a.t("library.filter"), filterActive).OnClick(func() {
						a.filterBarOpen = !a.filterBarOpen
						a.bumpLib()
					})
				} else {
					filterLabel := a.t("library.filter")
					if a.kindFilter != 0 || a.minRating != 0 {
						filterLabel = filterLabel + " ·"
					}
					a.toolButton("top-filter", iconFilter, filterLabel, filterActive).OnClick(func() {
						a.filterBarOpen = !a.filterBarOpen
						a.bumpLib()
					})
				}
			})
		})

		// Retained Layout/Display Popover button (kept outside libRev Dynamic so
		// live Gap & Corner Radius sliders never lose pointer capture mid-drag).
		layoutBtn := gui.ButtonBase().Key("top-layout").
			Style(
				s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
				s.Padding(6, 10), s.Radius(radiusControl),
				s.Background(func() s.Color {
					if displayOpenSig.Get() {
						return a.pal.surfaceActive
					}
					return s.Transparent
				}),
				s.TextColor(func() s.Color {
					if displayOpenSig.Get() {
						return a.pal.ink
					}
					return a.pal.inkSecondary
				}),
				s.Hover(s.Background(a.pal.surfaceMuted), s.TextColor(a.pal.ink)),
				s.Pressed(s.Background(a.pal.surfaceActive), s.TextColor(a.pal.ink)),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
			).
			Label(a.t("library.layout")).
			Tooltip(a.t("library.layout")).
			OnClick(func() {
				a.displayPopoverOpen = !a.displayPopoverOpen
				displayOpenSig.Set(a.displayPopoverOpen)
			})
		layoutBtn.Children(func() {
			gui.DynamicOn(func() string {
				a.libRev.Get()
				return a.layoutMode
			}, func(mode string) {
				layoutIcon := iconLayoutBento
				switch mode {
				case layoutMasonry:
					layoutIcon = iconLayoutMasonry
				case layoutGrid:
					layoutIcon = iconLibrary
				}
				gui.Icon(layoutIcon).Style(s.Width(14), s.Height(14))
			})
			gui.Show(func() bool { return sizeTierMemo.Get() == 0 }, func() {
				gui.Text(a.t("library.layout")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
			})
		})

		// Global View Display Options Popover.
		gui.PopoverBase(layoutBtn, displayOpenSig, func(p gui.Element) {
			p.Style(
				s.Width(292), s.Padding(14), s.Radius(radiusPanel),
				s.Background(a.popoverSurface()),
				s.BorderWidth(1), s.BorderColor(a.chromeHairline()),
				s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 34, Color: a.pal.shadowFloating}),
				s.Enter(s.Y(-6), s.Opacity(0)),
				s.Exit(s.Y(-6), s.Opacity(0)),
				gui.Animate(&gui.Transition{Animation: springSnappy, Opacity: true, Pose: true}),
			).Children(func() {
				gui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					// 1. Layout Mode selector.
					gui.Dynamic(func() {
						a.libRev.Get()
						a.modalRev.Get()
						gui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							a.sectionLabel(a.t("view.layoutMode"))
							gui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								modes := []struct {
									id    string
									icon  *gui.SVG
									label string
								}{
									{layoutBento, iconLayoutBento, a.t("library.layout.bento")},
									{layoutMasonry, iconLayoutMasonry, a.t("library.layout.masonry")},
									{layoutGrid, iconLibrary, a.t("library.layout.grid")},
								}
								for _, m := range modes {
									md := m
									active := a.layoutMode == md.id
									a.toolButton("disp-lay-"+md.id, md.icon, md.label, active).
										Style(s.Grow(1), s.Padding(6, 6), s.Align(s.Center), s.Justify(s.Center)).
										OnClick(func() {
											a.setLayoutMode(md.id)
											a.displayPopoverOpen = false
											displayOpenSig.Set(false)
											a.bumpLib()
										})
								}
							})
						})
					})

					// 2. Live Card Spacing (0..28px) & Corner Radius (0..24px) sliders
					// kept outside Dynamic so dragging stays 60fps smooth with zero capture loss.
					gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.chromeHairline()))
					gui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						gui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							gui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								gui.Text(a.t("view.cardGap")).Style(s.FontSize(12), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
								gui.Text(func() string {
									return fmt.Sprintf("%dpx", int(math.Round(cardGapSig.Get())))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
							})
							gui.Slider(cardGapSig, 0, 28).Key("disp-card-gap").Style(s.Width(s.Fill)).OnChange(func() {
								a.cardGap = math.Round(cardGapSig.Peek())
								a.syncConfigFromState()
								a.bumpLib()
								a.bumpProj()
							})
						})
						gui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							gui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								gui.Text(a.t("view.cardRadius")).Style(s.FontSize(12), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
								gui.Text(func() string {
									return fmt.Sprintf("%dpx", int(math.Round(cardRadiusSig.Get())))
								}).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkSecondary), s.SingleLine(true))
							})
							gui.Slider(cardRadiusSig, 0, 24).Key("disp-card-radius").Style(s.Width(s.Fill)).OnChange(func() {
								a.cardRadius = math.Round(cardRadiusSig.Peek())
								a.syncConfigFromState()
								a.bumpLib()
								a.bumpProj()
							})
						})
					})

					// 3. Thumbnail Background & Display Toggles.
					gui.Dynamic(func() {
						a.libRev.Get()
						a.modalRev.Get()
						a.uiRev.Get()
						gui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.chromeHairline()))
							a.sectionLabel(a.t("view.thumbBg"))
							gui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
								bgs := []struct {
									id    string
									label string
									col   s.Color
								}{
									{"", a.t("view.thumbBgNone"), s.Transparent},
									{"black", a.t("view.thumbBgBlack"), s.Hex("#09090B")},
									{"gray", a.t("view.thumbBgGray"), s.Hex("#6B7280")},
									{"white", a.t("view.thumbBgWhite"), s.Hex("#F4F4F5")},
									{"checker", a.t("view.thumbBgChecker"), s.Transparent},
								}
								for _, bgOpt := range bgs {
									opt := bgOpt
									active := a.thumbBg == opt.id
									bbg := a.pal.surface
									bfg := a.pal.inkSecondary
									hoverBg := a.pal.surfaceMuted
									hoverFg := a.pal.ink
									if active {
										bbg = a.pal.controlOn
										bfg = a.pal.controlGlyph
										hoverBg = bbg
										hoverFg = bfg
									}
									gui.ButtonBase().Key("disp-bg-"+opt.id).
										Style(
											s.Grow(1), s.Padding(5, 4), s.Gap(4), s.Radius(radiusControl-2),
											s.Align(s.Center), s.Justify(s.Center),
											s.Background(bbg), s.TextColor(bfg),
											s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
										).
										Label(opt.label).
										Tooltip(opt.label).
										OnClick(func() { a.setThumbBg(opt.id); a.bumpLib(); a.bumpModal() }).
										Children(func() {
											swAttrs := []s.Attr{s.Width(12), s.Height(12), s.Radius(3), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(a.chromeHairline())}
											if opt.id == "" {
												swAttrs = append(swAttrs, s.Background(a.pal.surfaceMuted))
											} else if opt.id != "checker" {
												swAttrs = append(swAttrs, s.Background(opt.col))
											}
											sw := gui.Box().Style(swAttrs...)
											if opt.id == "checker" {
												sw.Draw(func(pt *gui.Painter, r gui.Rect) { a.paintCheckerboard(pt, r, 4) })
											}
											gui.Text(opt.label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true))
										})
								}
							})

							gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.chromeHairline()))
							switchRow := func(key, lbl string, val *bool, onChange func()) {
								gui.Row().Style(s.Width(s.Fill), s.Padding(2, 0), s.Align(s.Center)).Children(func() {
									gui.Text(lbl).Style(s.FontSize(12), s.TextColor(a.pal.ink), s.Grow(1), s.SingleLine(true))
									a.arcSwitch(key, val, onChange)
								})
							}
							switchRow("disp-sw-title", a.t("view.showTitle"), &a.showCardCaption, func() {
								a.layoutGen++
								a.syncConfigFromState()
								a.bumpLib()
							})
							switchRow("disp-sw-ext", a.t("view.showExt"), &a.showCardExt, func() {
								a.syncConfigFromState()
								a.bumpLib()
							})
							switchRow("disp-sw-rating", a.t("view.showRating"), &a.showCardRating, func() {
								a.syncConfigFromState()
								a.bumpLib()
							})
							switchRow("disp-sw-counts", a.t("pref.sbCounts"), &a.showSidebarCounts, func() {
								a.syncConfigFromState()
								a.bumpUI()
							})
							switchRow("disp-sw-gray", a.t("view.grayscale"), &a.grayscalePreview, func() {
								a.syncConfigFromState()
								a.bumpLib()
							})
							switchRow("disp-sw-glass", a.t("view.glassMode"), &a.glassMode, func() {
								a.syncWindowVibrancy()
								a.syncConfigFromState()
								a.bumpTheme()
							})
							gui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.chromeHairline()))
							switchRow("disp-sw-sb", a.t("view.showSidebar"), &a.sidebarOpen, func() { a.bumpUI() })
							switchRow("disp-sw-insp", a.t("view.showInspector"), &a.inspectorOpen, func() { a.bumpUI() })
							focusVal := a.focusMode
							focusTitle := a.t("view.focusMode")
							if sc := a.shortcutLabel("focus_mode"); sc != "" {
								focusTitle = fmt.Sprintf("%s (%s)", focusTitle, sc)
							}
							switchRow("disp-sw-focus", focusTitle, &focusVal, func() {
								a.toggleFocusMode()
							})
						})
					})
				})
			})
		}, gui.Placement{Side: gui.SideBottom, Align: s.End, Offset: 6})

		gui.Dynamic(func() {
			a.libRev.Get()
			a.navRev.Get()
			gui.PopoverMenuButton(a.t("library.sort"), func(m *gui.Menu) {
				a.styleMenu(m)
				opts := []struct {
					id    int
					label string
				}{
					{sortNewest, a.t("library.sortNewest")},
					{sortOldest, a.t("library.sortOldest")},
					{sortName, a.t("library.sortName")},
					{sortRating, a.t("library.sortRating")},
				}
				for _, o := range opts {
					opt := o
					a.menuRadio(m, opt.label, a.sortBy == opt.id).OnClick(func() {
						a.sortBy = opt.id
						a.applyFilters()
						a.syncConfigFromState()
					})
				}
			}, a.popoverMenuBtnOpts()).Key("top-sort")

			gui.PopoverMenuButton("+ "+a.t("library.import"), func(m *gui.Menu) {
				a.styleMenu(m)
				a.menuItem(m, iconImport, a.t("library.files"), a.shortcutLabel("import_files"), false).OnClick(func() {
					a.startImport(false)
				})
				a.menuItem(m, iconFolder, a.t("library.folder"), "", false).OnClick(func() {
					a.startImport(true)
				})
				watchLabel := a.t("watch.section")
				if len(a.watchFolders) > 0 {
					watchLabel = fmt.Sprintf("%s (%d)", watchLabel, len(a.watchFolders))
				}
				a.menuItem(m, iconRefresh, watchLabel, "", false).OnClick(func() {
					a.watchFoldersOpen = true
					a.bumpModal()
				})
				if a.isPluginEnabled("raglex.library-migrator") {
					a.menuSub(m, iconImport, a.t("plugins.migrateMenu"), func(sm *gui.Menu) {
						a.menuItem(sm, iconFolder, a.t("plugins.migrateLibOpt"), "", false).OnClick(func() {
							a.startMigrateExternalLibrary()
						})
						a.menuItem(sm, iconImport, a.t("plugins.migratePackOpt"), "", false).OnClick(func() {
							a.startMigrateExternalPack()
						})
					})
				}
				m.Separator()
				a.menuItem(m, iconLink, a.t("webimport.menu"), a.shortcutLabel("web_import"), false).OnClick(func() {
					a.webImportOpen = true
					a.webImportURL = ""
					a.bumpModal()
				})
				a.menuItem(m, iconShare, a.t("account.receiveMenu"), "", false).OnClick(func() {
					a.pairRecvOpen = true
					a.bumpModal()
				})
			}, a.popoverMenuBtnOpts()).Key("top-import")

			a.iconButton("top-multiselect", iconCheckSquare, a.t("batch.multiMode"), a.multiSelectMode || len(a.selectedIDs) > 1).OnClick(func() {
				a.multiSelectMode = !a.multiSelectMode
				if !a.multiSelectMode && len(a.selectedIDs) > 1 {
					a.selectedIDs = map[string]bool{}
				}
				a.bumpLib()
			})
		})

		// Retained Zoom Slider (kept strictly outside libRev Dynamic so dragging
		// stays 60fps smooth without losing pointer capture, plus wheel zoom support).
		gui.Show(func() bool { return sizeTierMemo.Get() == 0 }, func() {
			zoomRow := gui.Row().Key("card-zoom-row").Style(s.Gap(6), s.Align(s.Center)).OnScroll(func(ev gui.ScrollEvent) bool {
				if ev.DY == 0 {
					return false
				}
				step := float64(14)
				if ev.DY > 0 {
					step = -14
				}
				next := cardSizeSig.Peek() + step
				if next < 128 {
					next = 128
				} else if next > 300 {
					next = 300
				}
				if next != a.cardSize {
					a.cardSize = next
					cardSizeSig.Set(next)
					a.syncConfigFromState()
					a.bumpLib()
					a.bumpProj()
				}
				return true
			})
			zoomRow.Children(func() {
				gui.Icon(iconZoomIn).Style(s.Width(13), s.Height(13), s.TextColor(a.pal.inkMuted))
				gui.Slider(cardSizeSig, 128, 300).Key("card-zoom").Style(s.Width(80)).OnChange(func() {
					a.cardSize = math.Round(cardSizeSig.Peek())
					a.syncConfigFromState()
					a.bumpLib()
					a.bumpProj()
				})
			})
		})

		gui.Dynamic(func() {
			a.uiRev.Get()
			a.libRev.Get()
			a.topRightChrome()
		})
	})
}
