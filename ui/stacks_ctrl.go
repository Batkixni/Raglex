package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/model"
)

func (a *App) stackSelectedAssets(ids []string) {
	if a.lib == nil || len(ids) < 2 {
		return
	}
	coverID := ids[0]
	if cur, ok := a.selectedAsset(); ok {
		for _, id := range ids {
			if id == cur.ID {
				coverID = cur.ID
				break
			}
		}
	}
	st, err := a.lib.CreateStack("", ids, coverID)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.selectedIDs = map[string]bool{st.CoverID: true}
	a.multiSelectMode = false
	a.reload()
	a.notify(fmt.Sprintf(a.t("stack.created"), len(st.AssetIDs)))
}

func (a *App) autoStackVersions() {
	if a.lib == nil {
		return
	}
	n, err := a.lib.AutoStackByVersionName()
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.reload()
	if n == 0 {
		a.notify(a.t("stack.autoNone"))
		return
	}
	a.notify(fmt.Sprintf(a.t("stack.autoGrouped"), n))
}

func (a *App) openStackView(stackID string) {
	if stackID == "" {
		return
	}
	if _, ok := a.stackByID[stackID]; !ok {
		return
	}
	a.openStackID = stackID
	a.selectedIDs = map[string]bool{}
	a.assetIndex = -1
	a.revealGen++
	a.applyFilters()
}

func (a *App) closeStackView() {
	if a.openStackID == "" {
		return
	}
	a.openStackID = ""
	a.selectedIDs = map[string]bool{}
	a.assetIndex = -1
	a.revealGen++
	a.applyFilters()
}

func (a *App) setStackCover(stackID, assetID string) {
	if a.lib == nil {
		return
	}
	if _, err := a.lib.SetStackCover(stackID, assetID); err != nil {
		a.notify(err.Error())
		return
	}
	a.reload()
	a.notify(a.t("stack.coverUpdated"))
}

func (a *App) removeFromStack(ids []string) {
	if a.lib == nil || len(ids) == 0 {
		return
	}
	if err := a.lib.RemoveFromStack(ids); err != nil {
		a.notify(err.Error())
		return
	}
	a.reload()
	if a.openStackID != "" {
		if _, ok := a.stackByID[a.openStackID]; !ok {
			a.openStackID = ""
			a.applyFilters()
		}
	}
}

func (a *App) ungroupStack(stackID string) {
	if a.lib == nil || stackID == "" {
		return
	}
	if err := a.lib.UngroupStack(stackID); err != nil {
		a.notify(err.Error())
		return
	}
	if a.openStackID == stackID {
		a.openStackID = ""
	}
	a.reload()
	a.notify(a.t("stack.ungrouped"))
}

func (a *App) stackMembers(stackID string) []model.Asset {
	st, ok := a.stackByID[stackID]
	if !ok {
		return nil
	}
	out := make([]model.Asset, 0, len(st.AssetIDs))
	for _, id := range st.AssetIDs {
		if asset, exists := a.assetByID[id]; exists {
			out = append(out, asset)
		}
	}
	return out
}

// stackBanner renders the header bar shown when inspecting the expanded versions
// inside an Asset Stack.
func (a *App) stackBanner() {
	st, ok := a.stackByID[a.openStackID]
	if !ok {
		return
	}
	stAttrs := []s.Attr{s.Padding(8, 14), s.Gap(10), s.Radius(radiusPanel), s.Background(a.pal.surface), s.Align(s.Center)}
	if a.shouldAnimateKey("stack-banner", a.openStackID) {
		stAttrs = append(stAttrs, s.Enter(s.Y(-6), s.Opacity(0)), gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}))
	}
	gui.Row().Key("stack-open-banner").
		Style(stAttrs...).
		Children(func() {
			a.toolButton("stack-back-btn", iconArrowLeft, a.t("stack.back"), false).OnClick(func() {
				a.closeStackView()
				a.bumpUI()
			})
			gui.Icon(iconLayers).Style(s.Width(15), s.Height(15), s.TextColor(a.pal.ink))
			gui.Text(fmt.Sprintf(a.t("stack.banner"), st.Name, len(st.AssetIDs))).
				Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			gui.Spacer()
			a.toolButton("stack-ungroup-btn", iconUngroup, a.t("stack.ungroup"), false).OnClick(func() {
				a.ungroupStack(st.ID)
				a.bumpUI()
			})
		})
}

// previewStackStrip renders a sleek bottom version switcher inside the Inline
// Preview whenever the active asset belongs to a version stack.
func (a *App) previewStackStrip(active model.Asset) {
	if active.StackID == "" {
		return
	}
	members := a.stackMembers(active.StackID)
	if len(members) < 2 {
		return
	}
	st := a.stackByID[active.StackID]
	gui.Row().Key("preview-stack-strip").
		Style(s.Padding(8, 12), s.Gap(8), s.Radius(radiusPanel), s.Background(a.pal.surface), s.Align(s.Center)).
		Children(func() {
			gui.Icon(iconLayers).Style(s.Width(14), s.Height(14), s.TextColor(a.pal.inkSecondary))
			gui.Text(fmt.Sprintf("%s (%d)", a.t("stack.versions"), len(members))).
				Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.inkSecondary))
			for i, m := range members {
				item := m
				isCur := item.ID == active.ID
				lbl := fmt.Sprintf("v%d · %s", i+1, a.assetName(item))
				if len([]rune(lbl)) > 22 {
					lbl = string([]rune(lbl)[:21]) + "…"
				}
				bg := a.pal.surfaceMuted
				fg := a.pal.inkSecondary
				if isCur {
					bg = a.pal.controlOn
					fg = a.pal.controlGlyph
				}
				gui.ButtonBase().Key("pstack-"+item.ID).
					Style(s.Padding(5, 10), s.Radius(radiusPill), s.Background(bg)).
					OnClick(func() {
						a.openPreview(item)
						a.bumpUI()
					}).
					Children(func() {
						gui.Text(lbl).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
					})
			}
			if active.ID != st.CoverID {
				gui.Spacer()
				a.toolButton("pstack-set-cover", iconCheck, a.t("stack.setCover"), false).OnClick(func() {
					a.setStackCover(st.ID, active.ID)
					a.bumpUI()
				})
			}
		})
}
