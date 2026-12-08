package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/model"
)

// buildTagContextMenu populates a rich right-click menu shared
// by both sidebar tags and the Tag Manager popup.
func (a *App) buildTagContextMenu(m *gui.Menu, tg model.Tag) {
	c := gui.Current()
	a.styleMenu(m)
	tagID := tg.ID
	children := a.tagChildren[tagID]

	a.menuItem(m, iconPlus, a.t("tags.addChild"), "", false).OnClick(func() {
		a.newChildParentID = tagID
		a.newChildTagName = ""
		a.tagManagerOpen = true
		a.bumpModal()
	})
	a.menuItem(m, iconEdit, a.t("tags.edit"), "", false).OnClick(func() {
		a.openEditTagModal(tg)
		a.bumpModal()
	})

	siblings := a.tagChildren[tg.ParentID]
	if len(siblings) > 1 {
		idx := -1
		for i, s := range siblings {
			if s.ID == tagID {
				idx = i
				break
			}
		}
		if idx > 0 {
			a.menuItem(m, iconChevronUp, a.t("common.moveUp"), "", false).OnClick(func() {
				a.moveTagOrder(tagID, -1)
				a.bumpNav()
				a.bumpModal()
			})
		}
		if idx >= 0 && idx < len(siblings)-1 {
			a.menuItem(m, iconChevronDown, a.t("common.moveDown"), "", false).OnClick(func() {
				a.moveTagOrder(tagID, 1)
				a.bumpNav()
				a.bumpModal()
			})
		}
	}

	// Move to parent submenu (cycle-safe).
	forbidden := a.tagDescendantSet(tagID)
	a.menuSub(m, iconFolder, a.t("tags.moveTo"), func(sm *gui.Menu) {
		a.menuRadio(sm, a.t("tags.noParent"), tg.ParentID == "").OnClick(func() {
			a.moveTagParent(tagID, "")
		})
		sm.Separator()
		for _, cand := range a.tags {
			cnd := cand
			if forbidden[cnd.ID] {
				continue
			}
			a.menuRadio(sm, cnd.Name, tg.ParentID == cnd.ID).OnClick(func() {
				a.moveTagParent(tagID, cnd.ID)
			})
		}
	})

	// Tag color submenu (8 curated studio colors + neutral default).
	a.menuSub(m, iconPalette, a.t("tags.color"), func(sm *gui.Menu) {
		a.menuRadio(sm, a.t("tags.colorDefault"), tg.Color == "").OnClick(func() {
			a.setTagColor(tagID, "")
		})
		sm.Separator()
		for _, opt := range tagColorPalette {
			ch := opt
			a.menuRadio(sm, a.t(ch.key), strings.EqualFold(tg.Color, ch.hex)).OnClick(func() {
				a.setTagColor(tagID, ch.hex)
			})
		}
	})

	m.Separator()

	if len(children) > 0 {
		lbl := a.t("tags.expand")
		if a.expandedTags[tagID] {
			lbl = a.t("tags.collapse")
		}
		a.menuItem(m, iconChevronDown, lbl, "", false).OnClick(func() {
			a.toggleTagExpand(tagID)
			a.bumpNav()
			a.bumpModal()
		})
	}
	a.menuItem(m, iconChevronDown, a.t("tags.expandAll"), "", false).OnClick(func() {
		a.expandAllTags(true)
		a.bumpNav()
		a.bumpModal()
	})
	a.menuItem(m, iconChevronRgt, a.t("tags.collapseAll"), "", false).OnClick(func() {
		a.expandAllTags(false)
		a.bumpNav()
		a.bumpModal()
	})

	m.Separator()

	a.menuItem(m, iconCopy, a.t("tags.copyName"), "", false).OnClick(func() {
		c.Clipboard().SetText(tg.Name)
		a.notify(a.t("common.copied"))
	})
	if !a.tagManagerOpen {
		a.menuItem(m, iconTag, a.t("tags.manage"), "", false).OnClick(func() {
			a.tagManagerOpen = true
			a.bumpModal()
		})
	}

	m.Separator()

	a.menuItem(m, iconTrash, a.t("tag.delete"), "Del", true).OnClick(func() {
		a.deleteTagPrompt(tagID)
	})
}

// tagManagerModal renders a sleek, flat divider-separated Tag Manager matching
// our Preferences & Watch Folders design language, with full-row expand/collapse,
// smooth spring drag-and-drop ordering, and crisp hierarchical guide lines.
func (a *App) tagManagerModal() {
	a.styledDialog("tag-manager-modal", &a.tagManagerOpen, 660, 550, func(_ gui.Element) {
		a.ensureTagTree()
		searchSig := a.wireString(&a.tagSearch)
		rootNameSig := a.wireString(&a.newRootTagName)

		gui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			// Sleek unified header separated by a crisp 1px hairline.
			gui.Row().
				Style(style.Height(54), style.Padding(0, 18), style.Gap(8), style.Align(style.Center), style.BorderColor(a.chromeHairline()), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					gui.Icon(iconTag).Style(style.Width(15), style.Height(15), style.TextColor(a.pal.ink))
					gui.Text(a.t("tags.manage")).Style(style.FontSize(14.5), style.FontWeight(style.Bold), style.SingleLine(true))
					gui.Dynamic(func() {
						a.modalRev.Get()
						a.navRev.Get()
						if a.showSidebarCounts {
							a.pillBadge(strconv.Itoa(len(a.tags)), a.pal.inkSecondary, a.pal.surfaceMuted)
						}
					})

					gui.Spacer()

					gui.SearchField(searchSig).
						Placeholder(a.t("tags.search")).Key("tm-search").
						Style(style.Width(176))

					a.toolButton("tm-exp-all", nil, a.t("tags.expandAll"), false).OnClick(func() {
						a.expandAllTags(true)
						a.bumpNav()
						a.bumpModal()
					})
					a.toolButton("tm-col-all", nil, a.t("tags.collapseAll"), false).OnClick(func() {
						a.expandAllTags(false)
						a.bumpNav()
						a.bumpModal()
					})
					a.iconButton("tm-close", iconX, a.t("common.close"), false).OnClick(func() {
						a.tagManagerOpen = false
						a.bumpModal()
					})
				})

			// Compact flat quick-create bar with refined color dots.
			gui.Row().
				Style(style.Padding(10, 18), style.Gap(10), style.Align(style.Center), style.BorderColor(a.chromeHairline()), style.BorderWidth(0, 0, 1, 0)).
				Children(func() {
					gui.TextInput(rootNameSig).
						Placeholder(a.t("tags.addRoot")).
						OnSubmit(func() {
							a.createTagWithParentAndColor(a.newRootTagName, "", a.newRootTagColor)
							a.newRootTagName = ""
							rootNameSig.Set("")
							a.bumpModal()
						}).Key("tm-new-root").
						Style(style.Grow(1))

					gui.Dynamic(func() {
						a.modalRev.Get()
						if a.showTagColors {
							a.tagColorDots("tm-root-col", a.newRootTagColor, func(hex string) {
								a.newRootTagColor = hex
								a.bumpModal()
							})
						}
					})
					a.arcButton("tm-add-root-btn", "+ "+a.t("tag.create"), true).OnClick(func() {
						a.createTagWithParentAndColor(a.newRootTagName, "", a.newRootTagColor)
						a.newRootTagName = ""
						rootNameSig.Set("")
						a.bumpModal()
					})
				})

			// Scrollable flat divider-separated hierarchical tree.
			smoothScrollView(nil).Key("tm-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				gui.Dynamic(func() {
					a.modalRev.Get()
					a.navRev.Get()
					a.ensureTagTree()
					q := strings.ToLower(strings.TrimSpace(searchSig.Get()))
					gui.Column().Style(style.Width(style.Fill), style.Padding(8, 14, 14, 14), style.Gap(2)).Children(func() {
						roots := a.tagChildren[""]
						if len(roots) == 0 {
							gui.Column().
								Style(style.Width(style.Fill), style.Padding(48, 24), style.Gap(10), style.Align(style.Center), style.Justify(style.Center)).
								Children(func() {
									gui.Icon(iconTag).Style(style.Width(24), style.Height(24), style.TextColor(a.pal.inkFaint))
									gui.Text(a.t("tags.empty")).Style(style.FontSize(14), style.FontWeight(style.Bold))
									gui.Text(a.t("tags.emptyHint")).
										Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.TextAlign(style.Center))
								})
							return
						}

						shown := 0
						for _, root := range roots {
							if q != "" && !a.tagBranchMatches(root.ID, q) {
								continue
							}
							if shown > 0 {
								gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(3, 8), style.Background(a.chromeHairline()))
							}
							shown++
							a.tagManagerRow(root, 0, q)
						}
						if shown == 0 {
							gui.Box().Style(style.Width(style.Fill), style.Padding(32), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								gui.Text(a.t("library.noMatch")).Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary))
							})
						}
					})
				})
			})

			// Minimal footer separated by a crisp 1px top hairline.
			gui.Row().
				Style(style.Height(50), style.Padding(0, 18), style.Gap(10), style.Align(style.Center), style.BorderColor(a.chromeHairline()), style.BorderWidth(1, 0, 0, 0)).
				Children(func() {
					gui.Dynamic(func() {
						a.modalRev.Get()
						a.navRev.Get()
						gui.Textf(a.t("tags.summary"), len(a.tags), len(a.tagChildren[""])).
							Style(style.FontSize(11.5), style.TextColor(a.pal.inkMuted), style.Grow(1), style.SingleLine(true))
					})
					a.arcButton("tm-done", a.t("common.done"), true).OnClick(func() {
						a.tagManagerOpen = false
						a.bumpModal()
					})
				})
		})
	})
}

func (a *App) tagColorDots(keyPrefix, selected string, onPick func(string)) {
	gui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
		// Neutral (clear color) dot.
		noneAttrs := []style.Attr{
			style.Width(14), style.Height(14),
			style.Radius(radiusPill), style.Background(a.pal.surfaceMuted),
		}
		if selected == "" {
			noneAttrs = append(noneAttrs, style.BorderWidth(1.5), style.BorderColor(a.pal.controlOn))
		}
		gui.ButtonBase().Key(keyPrefix+"-none").
			Style(noneAttrs...).
			Tooltip(a.t("tags.colorDefault")).
			OnClick(func() { onPick("") })
		for i, opt := range tagColorPalette {
			ch := opt
			if col, ok := parseHexColor(ch.hex); ok {
				attrs := []style.Attr{
					style.Width(14), style.Height(14),
					style.Radius(radiusPill), style.Background(col),
				}
				if strings.EqualFold(selected, ch.hex) {
					attrs = append(attrs, style.BorderWidth(2), style.BorderColor(a.pal.ink))
				}
				gui.ButtonBase().Key(fmt.Sprintf("%s-%d", keyPrefix, i)).
					Style(attrs...).
					Tooltip(a.t(ch.key)).
					OnClick(func() { onPick(ch.hex) })
			}
		}
	})
}

func (a *App) tagBranchMatches(id, q string) bool {
	if strings.Contains(strings.ToLower(a.tagByID[id].Name), q) {
		return true
	}
	for _, ch := range a.tagChildren[id] {
		if a.tagBranchMatches(ch.ID, q) {
			return true
		}
	}
	return false
}

func (a *App) tagManagerRow(tg model.Tag, depth int, q string) {
	children := a.tagChildren[tg.ID]
	hasChildren := len(children) > 0
	expanded := a.expandedTags[tg.ID] || q != ""
	indent := float32(depth * 22)

	iconColor := a.pal.inkSecondary
	if col, ok := a.effectiveTagColor(tg.ID); ok {
		iconColor = col
	}

	guideCol := style.RGBA(255, 255, 255, 0.14)
	if !a.dark {
		guideCol = style.RGBA(0, 0, 0, 0.12)
	}

	gui.Column().Key("tm-node-"+tg.ID).
		Style(style.Width(style.Fill), style.Gap(2), gui.Animate(&gui.Transition{Animation: springSnappy, Position: true})).
		Children(func() {
			dragging := gui.NewSignal(false)
			row := gui.ButtonBase().Key("tm-row-"+tg.ID).
				Style(
					style.Width(style.Fill), style.Padding(7, 8, 7, 8+indent), style.Gap(8), style.Radius(8), style.Align(style.Center),
					style.Background(func() style.Color {
						if dragging.Get() {
							return a.pal.surfaceMuted
						}
						return style.Transparent
					}),
					style.Opacity(func() float32 {
						if dragging.Get() {
							return 0.24
						}
						return 1
					}),
					style.Hover(style.Background(a.settingsRowHoverBg())),
					gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Opacity: true}),
				).
				OnClick(func() {
					if hasChildren {
						a.toggleTagExpand(tg.ID)
						a.bumpNav()
						a.bumpModal()
					} else {
						a.tagManagerOpen = false
						a.handleNav("tag:" + tg.ID)
						a.bumpModal()
					}
				})

			row.Drag(tagReorderDrag{ID: tg.ID}).
				OnDragging(dragging.Set).
				PopoverMenu(func(m *gui.Menu) {
					a.buildTagContextMenu(m, tg)
				}).
				OnDragOver(func(d tagReorderDrag, over bool) {
					if over && d.ID != tg.ID {
						a.reorderTagLive(d.ID, tg.ID)
						a.bumpNav()
						a.bumpModal()
					}
				}).
				OnDrop(func(_ tagReorderDrag, _ gui.Point) {
					a.lastReorderPair = ""
				})

			row.Children(func() {
				if hasChildren {
					chevRot := float32(0)
					if expanded {
						chevRot = 90
					}
					gui.ButtonBase().Key("tm-tog-"+tg.ID).
						Style(
							style.Width(22), style.Height(22),
							style.Align(style.Center), style.Justify(style.Center), style.Radius(6),
							style.Background(style.Transparent), style.TextColor(a.pal.inkMuted),
							style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
							style.Pressed(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
							gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
						).
						Tooltip(a.t("tags.expand")).
						OnClick(func() {
							a.toggleTagExpand(tg.ID)
							a.bumpNav()
							a.bumpModal()
						}).
						Children(func() {
							gui.Icon(iconChevronRgt).Style(
								style.Width(12), style.Height(12),
								style.Rotate(chevRot),
								gui.Animate(&gui.Transition{Animation: springSnappy, Pose: true}),
							)
						})
				} else {
					gui.Box().Style(style.Width(22), style.Height(22))
				}

				gui.Icon(iconTag).Style(style.Width(14), style.Height(14), style.TextColor(iconColor))

				nameAttrs := []style.Attr{style.FontSize(13), style.TextColor(a.pal.ink), style.Grow(1), style.SingleLine(true)}
				if depth == 0 {
					nameAttrs = append(nameAttrs, style.FontWeight(style.Bold))
				}
				gui.Text(tg.Name).Style(nameAttrs...)

				if hasChildren && !expanded {
					a.pillBadge(fmt.Sprintf("+%d", len(children)), a.pal.inkMuted, a.pal.surfaceMuted)
				}
				if a.showSidebarCounts {
					if cnt := a.tagDisplayCount(tg.ID); cnt > 0 {
						gui.Text(strconv.Itoa(cnt)).
							Style(style.FontSize(11.5), style.TextColor(a.pal.inkMuted), style.Padding(0, 4), style.SingleLine(true))
					}
				}

				// Compact quiet monochrome actions on the right.
				gui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
					a.miniHeaderButton("tm-view-"+tg.ID, iconEye, a.t("tags.viewAssets"), false).OnClick(func() {
						a.tagManagerOpen = false
						a.handleNav("tag:" + tg.ID)
						a.bumpModal()
					})
					a.miniHeaderButton("tm-addch-"+tg.ID, iconPlus, a.t("tags.addChild"), a.newChildParentID == tg.ID).OnClick(func() {
						if a.newChildParentID == tg.ID {
							a.newChildParentID = ""
							a.newChildTagName = ""
						} else {
							a.newChildParentID = tg.ID
							a.newChildTagName = ""
							a.expandedTags[tg.ID] = true
						}
						a.bumpModal()
					})
					a.miniHeaderButton("tm-edit-"+tg.ID, iconEdit, a.t("tags.edit"), false).OnClick(func() {
						a.openEditTagModal(tg)
						a.bumpModal()
					})
					a.miniHeaderButton("tm-del-"+tg.ID, iconTrash, a.t("tag.delete"), false).OnClick(func() {
						a.deleteTagPrompt(tg.ID)
					})
				})
			})

			if a.newChildParentID == tg.ID {
				childSig := a.wireString(&a.newChildTagName)
				gui.Row().Key("tm-inline-ch-"+tg.ID).
					Style(
						style.Width(style.Fill), style.Padding(6, 10, 6, 36+indent), style.Gap(8), style.Radius(8),
						style.Background(a.settingsRowHoverBg()), style.Align(style.Center),
						style.Enter(style.Y(-4), style.Opacity(0)),
						style.Exit(style.Y(-4), style.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}),
					).
					Children(func() {
						gui.TextInput(childSig).
							Placeholder(a.t("tags.addChild")).
							OnSubmit(func() {
								a.createTagWithParent(a.newChildTagName, tg.ID)
								a.newChildTagName = ""
								a.newChildParentID = ""
								childSig.Set("")
								a.bumpModal()
							}).Key("tm-ch-in-" + tg.ID).
							AutoFocus().
							Style(style.Grow(1))

						a.arcButton("tm-ch-ok-"+tg.ID, a.t("tag.create"), true).OnClick(func() {
							a.createTagWithParent(a.newChildTagName, tg.ID)
							a.newChildTagName = ""
							a.newChildParentID = ""
							childSig.Set("")
							a.bumpModal()
						})
						a.iconButton("tm-ch-x-"+tg.ID, iconX, a.t("common.cancel"), false).OnClick(func() {
							a.newChildParentID = ""
							a.newChildTagName = ""
							childSig.Set("")
							a.bumpModal()
						})
					})
			}

			if hasChildren && expanded {
				lineX := indent + 19
				chCol := gui.Column().Key("tm-ch-"+tg.ID).
					Style(
						style.Width(style.Fill), style.Gap(2),
						style.Enter(style.Y(-4), style.Opacity(0)),
						style.Exit(style.Y(-4), style.Opacity(0)),
						gui.Animate(&gui.Transition{Animation: springSnappy, Position: true, Opacity: true, Pose: true}),
					).
					Draw(func(p *gui.Painter, r gui.Rect) {
						if r.H > 6 {
							p.Fill(gui.Rect{X: r.X + lineX, Y: r.Y + 2, W: 1, H: r.H - 6}, guideCol, 0.5)
						}
					})
				chCol.Children(func() {
					for _, ch := range children {
						if q != "" && !a.tagBranchMatches(ch.ID, q) {
							continue
						}
						a.tagManagerRow(ch, depth+1, q)
					}
				})
			}
		})
}
