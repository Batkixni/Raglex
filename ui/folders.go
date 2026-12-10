package ui

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"

	"raglex/internal/library"
	"raglex/internal/model"
)

// folderReorderDrag is the value dragged when reordering folders in the sidebar.
type folderReorderDrag struct {
	ID string
}

// effectiveBrowseMode returns the active sidebar classification mode:
// "folders" or "tags". When not explicitly chosen by the user yet, libraries
// that already have Folders default to "folders" while tag-only libraries stay
// on "tags" for seamless backward compatibility.
func (a *App) effectiveBrowseMode() string {
	if a.sidebarBrowseMode == "folders" || a.sidebarBrowseMode == "tags" {
		return a.sidebarBrowseMode
	}
	if len(a.folders) > 0 {
		return "folders"
	}
	return "tags"
}

func (a *App) setSidebarBrowseMode(mode string) {
	if mode != "folders" && mode != "tags" {
		return
	}
	a.sidebarBrowseMode = mode
	a.syncConfigFromState()
	a.bumpNav()
}

func (a *App) rebuildFolderTree() {
	a.folderByID = make(map[string]model.Folder, len(a.folders))
	a.folderChildren = make(map[string][]model.Folder)
	for _, f := range a.folders {
		a.folderByID[f.ID] = f
	}
	for _, f := range a.folders {
		pid := f.ParentID
		if pid != "" {
			if _, ok := a.folderByID[pid]; !ok {
				pid = ""
			}
		}
		a.folderChildren[pid] = append(a.folderChildren[pid], f)
	}
	for pid := range a.folderChildren {
		list := a.folderChildren[pid]
		sort.Slice(list, func(i, j int) bool {
			return library.FolderLess(list[i], list[j])
		})
		a.folderChildren[pid] = list
	}
}

func (a *App) ensureFolderTree() {
	if len(a.folders) > 0 && len(a.folderByID) != len(a.folders) {
		a.rebuildFolderTree()
	}
}

// folderDescendantSet returns folderID plus all of its nested subfolder IDs.
func (a *App) folderDescendantSet(folderID string) map[string]bool {
	out := map[string]bool{folderID: true}
	var walk func(id string)
	walk = func(id string) {
		for _, ch := range a.folderChildren[id] {
			if !out[ch.ID] {
				out[ch.ID] = true
				walk(ch.ID)
			}
		}
	}
	walk(folderID)
	return out
}

func (a *App) hasFolder(assetID, folderID string) bool {
	for _, f := range a.assetFolders[assetID] {
		if f.ID == folderID {
			return true
		}
	}
	return false
}

func (a *App) hasAnyFolder(assetID string, set map[string]bool) bool {
	for _, f := range a.assetFolders[assetID] {
		if set[f.ID] {
			return true
		}
	}
	return false
}

func (a *App) folderDisplayCount(folderID string) int {
	if c, ok := a.folderRecursiveCounts[folderID]; ok {
		return c
	}
	return a.folderCounts[folderID]
}

// effectiveFolderColor returns a folder's display color (inheriting its nearest
// colored ancestor so nested subfolders stay visually cohesive).
func (a *App) effectiveFolderColor(folderID string) (style.Color, bool) {
	if !a.showTagColors || folderID == "" {
		return style.Color{}, false
	}
	walk := folderID
	for depth := 0; walk != "" && depth < 16; depth++ {
		f, ok := a.folderByID[walk]
		if !ok {
			break
		}
		if f.Color != "" {
			if col, ok := parseHexColor(f.Color); ok {
				return col, true
			}
		}
		walk = f.ParentID
	}
	return style.Color{}, false
}

func (a *App) folderBranchMatches(folderID, q string) bool {
	f, ok := a.folderByID[folderID]
	if ok && strings.Contains(strings.ToLower(f.Name), q) {
		return true
	}
	for _, ch := range a.folderChildren[folderID] {
		if a.folderBranchMatches(ch.ID, q) {
			return true
		}
	}
	return false
}

func (a *App) folderFullPath(folderID string) string {
	var parts []string
	walk := folderID
	for depth := 0; walk != "" && depth < 16; depth++ {
		f, ok := a.folderByID[walk]
		if !ok {
			break
		}
		parts = append(parts, f.Name)
		walk = f.ParentID
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, " / ")
}

func (a *App) toggleFolderExpand(id string) {
	if a.expandedFolders == nil {
		a.expandedFolders = map[string]bool{}
	}
	a.expandedFolders[id] = !a.expandedFolders[id]
	a.bumpNav()
}

func (a *App) expandAllFolders(expand bool) {
	if !expand {
		a.expandedFolders = map[string]bool{}
		a.bumpNav()
		return
	}
	if a.expandedFolders == nil {
		a.expandedFolders = map[string]bool{}
	}
	for _, f := range a.folders {
		if len(a.folderChildren[f.ID]) > 0 {
			a.expandedFolders[f.ID] = true
		}
	}
	a.bumpNav()
}

func (a *App) createFolder() {
	if a.lib == nil {
		return
	}
	name := trim(a.newFolderName)
	if name == "" {
		a.status = a.t("folder.needName")
		return
	}
	f, err := a.lib.CreateFolderWithParent(name, a.newFolderParentID)
	if err != nil {
		if errors.Is(err, library.ErrDuplicateName) {
			a.status = a.t("folder.exists")
			return
		}
		a.status = err.Error()
		return
	}
	if a.newFolderParentID != "" {
		if a.expandedFolders == nil {
			a.expandedFolders = map[string]bool{}
		}
		a.expandedFolders[a.newFolderParentID] = true
	}
	a.newFolderName = ""
	a.newFolderParentID = ""
	a.newFolderOpen = false
	a.folderID = f.ID
	a.tagID = ""
	a.navFilter = ""
	a.sidebarBrowseMode = "folders"
	a.reload()
}

func (a *App) openEditFolderModal(f model.Folder) {
	a.editFolderID = f.ID
	a.editFolderName = f.Name
	a.editFolderParentID = f.ParentID
	a.editFolderColor = f.Color
	a.editFolderIcon = f.Icon
	a.editFolderOpen = true
	a.bumpModal()
}

func (a *App) openFolderIconModal(f model.Folder) {
	a.folderIconID = f.ID
	a.folderIconOpen = true
	a.bumpModal()
}

func (a *App) openMoveFolderModal(f model.Folder) {
	a.moveFolderID = f.ID
	a.moveFolderQuery = ""
	a.moveFolderOpen = true
	a.syncFieldsToSignals()
	a.bumpModal()
}

func (a *App) saveEditFolder() {
	if a.lib == nil || a.editFolderID == "" {
		return
	}
	name := trim(a.editFolderName)
	if name == "" {
		a.status = a.t("folder.needName")
		return
	}
	if _, err := a.lib.UpdateFolder(a.editFolderID, name, a.editFolderParentID); err != nil {
		switch {
		case errors.Is(err, library.ErrDuplicateName):
			a.status = a.t("folder.exists")
		case errors.Is(err, library.ErrTagCycle):
			a.status = a.t("folder.cycleErr")
		default:
			a.status = err.Error()
		}
		return
	}
	_ = a.lib.SetFolderColor(a.editFolderID, a.editFolderColor)
	_ = a.lib.SetFolderIcon(a.editFolderID, a.editFolderIcon)
	if a.editFolderParentID != "" {
		if a.expandedFolders == nil {
			a.expandedFolders = map[string]bool{}
		}
		a.expandedFolders[a.editFolderParentID] = true
	}
	a.editFolderOpen = false
	a.reload()
}

func (a *App) setFolderColor(id, hex string) {
	if a.lib == nil || id == "" {
		return
	}
	if err := a.lib.SetFolderColor(id, hex); err != nil {
		a.status = err.Error()
		return
	}
	a.reload()
}

func (a *App) setFolderIcon(id, iconID string) {
	if a.lib == nil || id == "" {
		return
	}
	if err := a.lib.SetFolderIcon(id, iconID); err != nil {
		a.status = err.Error()
		return
	}
	a.reload()
}

func (a *App) moveFolderParent(id, parentID string) {
	if a.lib == nil || id == "" {
		return
	}
	f, ok := a.folderByID[id]
	if !ok {
		return
	}
	if _, err := a.lib.UpdateFolder(id, f.Name, parentID); err != nil {
		if errors.Is(err, library.ErrTagCycle) {
			a.status = a.t("folder.cycleErr")
		} else {
			a.status = err.Error()
		}
		return
	}
	if parentID != "" {
		if a.expandedFolders == nil {
			a.expandedFolders = map[string]bool{}
		}
		a.expandedFolders[parentID] = true
	}
	a.reload()
}

func (a *App) deleteFolderPrompt(id string) {
	a.ensureFolderTree()
	if _, ok := a.folderByID[id]; !ok {
		return
	}
	if len(a.folderChildren[id]) > 0 {
		a.delFolderID = id
		a.delFolderIncludeSubs = true
		a.delFolderOpen = true
		a.bumpModal()
		return
	}
	a.ask(a.t("folder.delete"), a.t("folder.deleteNote"), a.t("common.delete"), func() {
		if err := a.lib.DeleteFolder(id); err != nil {
			a.notify(err.Error())
			return
		}
		if a.folderID == id {
			a.folderID = ""
			a.selectedNav = "tag-all"
			a.lastNav = "tag-all"
		}
		a.reload()
	})
}

func (a *App) executeDeleteSingleFolder() {
	id := a.delFolderID
	includeSubs := a.delFolderIncludeSubs
	a.delFolderOpen = false
	a.delFolderID = ""
	if a.lib == nil || id == "" {
		return
	}
	a.ensureFolderTree()
	desc := a.folderDescendantSet(id)
	if includeSubs {
		n, err := a.lib.DeleteFoldersBatch([]string{id}, true)
		if err != nil {
			a.notify(err.Error())
			return
		}
		if desc[a.folderID] {
			a.folderID = ""
			a.selectedNav = "tag-all"
			a.lastNav = "tag-all"
		}
		a.reload()
		a.notify(fmt.Sprintf(a.t("folder.batchDeleted"), n))
		return
	}
	if err := a.lib.DeleteFolder(id); err != nil {
		a.notify(err.Error())
		return
	}
	if a.folderID == id {
		a.folderID = ""
		a.selectedNav = "tag-all"
		a.lastNav = "tag-all"
	}
	a.reload()
}

func (a *App) deleteFolderModal() {
	a.styledDialog("del-folder-modal", &a.delFolderOpen, 430, 0, func(_ gui.Element) {
		if a.delFolderID == "" {
			return
		}
		a.ensureFolderTree()
		f, ok := a.folderByID[a.delFolderID]
		if !ok {
			a.delFolderOpen = false
			a.bumpModal()
			return
		}
		subCount := len(a.folderDescendantSet(a.delFolderID)) - 1
		incSig := a.wireBool(&a.delFolderIncludeSubs)
		gui.Column().Style(style.Padding(22, 24), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				gui.Text(a.t("folder.delete")+" · "+f.Name).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
				a.iconButton("df-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.delFolderOpen = false
					a.bumpModal()
				})
			})
			gui.Dynamic(func() {
				inc := incSig.Get()
				note := a.t("folder.deleteNote")
				if inc && subCount > 0 {
					note = fmt.Sprintf(a.t("folder.deleteWithSubsNote"), f.Name, subCount)
				}
				gui.Text(note).Style(style.FontSize(12.5), style.TextColor(a.pal.inkSecondary), style.LineHeight(1.5))
			})
			if subCount > 0 {
				gui.Checkbox(incSig, a.t("folder.batchIncludeSubs")).Key("df-inc-subs")
			}
			gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Justify(style.End)).Children(func() {
				a.arcButton("df-cancel", a.t("common.cancel"), false).OnClick(func() {
					a.delFolderOpen = false
					a.bumpModal()
				})
				a.arcButton("df-submit", a.t("common.delete"), true).OnClick(func() {
					a.executeDeleteSingleFolder()
					a.bumpModal()
				})
			})
		})
	})
}

func (a *App) openBatchDeleteFoldersModal() {
	a.ensureFolderTree()
	a.batchDelFolderIDs = map[string]bool{}
	a.batchDelIncludeSubs = true
	a.batchDelFoldersOpen = true
	a.bumpModal()
}

func (a *App) executeBatchDeleteFolders() {
	if a.lib == nil || len(a.batchDelFolderIDs) == 0 {
		return
	}
	ids := make([]string, 0, len(a.batchDelFolderIDs))
	for id, on := range a.batchDelFolderIDs {
		if on {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	n, err := a.lib.DeleteFoldersBatch(ids, a.batchDelIncludeSubs)
	if err != nil {
		a.notify(err.Error())
		return
	}
	a.batchDelFoldersOpen = false
	a.batchDelFolderIDs = map[string]bool{}
	a.reload()
	if a.folderID != "" {
		if _, ok := a.folderByID[a.folderID]; !ok {
			a.folderID = ""
			a.selectedNav = "tag-all"
			a.lastNav = "tag-all"
			a.applyFilters()
		}
	}
	a.notify(fmt.Sprintf(a.t("folder.batchDeleted"), n))
}

func (a *App) reorderFolderLive(dragID, targetID string) {
	if dragID == "" || targetID == "" || dragID == targetID {
		return
	}
	pair := "f:" + dragID + ">" + targetID
	if a.lastReorderPair == pair && time.Since(a.lastReorderAt) < 180*time.Millisecond {
		return
	}
	a.reorderFolderDrop(dragID, targetID)
	a.lastReorderPair = pair
	a.lastReorderAt = time.Now()
}

func (a *App) reorderFolderDrop(dragID, targetID string) {
	if a.lib == nil || dragID == "" || targetID == "" || dragID == targetID {
		return
	}
	a.ensureFolderTree()
	if _, ok := a.folderByID[dragID]; !ok {
		return
	}
	targetFolder, ok := a.folderByID[targetID]
	if !ok {
		return
	}
	if a.folderDescendantSet(dragID)[targetID] {
		return
	}
	parentID := targetFolder.ParentID
	siblings := a.folderChildren[parentID]
	dragIdx, targetIdx := -1, -1
	for i, s := range siblings {
		if s.ID == dragID {
			dragIdx = i
		}
		if s.ID == targetID {
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return
	}
	insertAfter := dragIdx >= 0 && dragIdx < targetIdx
	ids := make([]string, 0, len(siblings)+1)
	for _, s := range siblings {
		if s.ID == dragID {
			continue
		}
		if !insertAfter && s.ID == targetID {
			ids = append(ids, dragID)
		}
		ids = append(ids, s.ID)
		if insertAfter && s.ID == targetID {
			ids = append(ids, dragID)
		}
	}
	if err := a.lib.ReorderFolders(parentID, ids); err != nil {
		a.notify(err.Error())
		return
	}
	if folders, err := a.lib.Folders(); err == nil {
		a.folders = folders
		a.rebuildFolderTree()
		a.bumpNav()
	}
}

func (a *App) moveFolderOrder(folderID string, delta int) {
	if a.lib == nil || folderID == "" || delta == 0 {
		return
	}
	a.ensureFolderTree()
	f, ok := a.folderByID[folderID]
	if !ok {
		return
	}
	siblings := a.folderChildren[f.ParentID]
	idx := -1
	ids := make([]string, len(siblings))
	for i, s := range siblings {
		ids[i] = s.ID
		if s.ID == folderID {
			idx = i
		}
	}
	next := idx + delta
	if idx < 0 || next < 0 || next >= len(ids) {
		return
	}
	ids[idx], ids[next] = ids[next], ids[idx]
	if err := a.lib.ReorderFolders(f.ParentID, ids); err != nil {
		a.notify(err.Error())
		return
	}
	if folders, err := a.lib.Folders(); err == nil {
		a.folders = folders
		a.rebuildFolderTree()
		a.bumpNav()
	}
}

// setAssetFolderFast links or unlinks a folder on an asset without reloading the entire catalog.
func (a *App) setAssetFolderFast(assetID, folderID string, on bool) {
	if a.lib == nil || assetID == "" || folderID == "" {
		return
	}
	if err := a.lib.SetAssetFolder(assetID, folderID, on); err != nil {
		a.status = err.Error()
		return
	}
	f, ok := a.folderByID[folderID]
	if !ok {
		a.reload()
		return
	}
	cur := a.assetFolders[assetID]
	had := false
	for _, ex := range cur {
		if ex.ID == folderID {
			had = true
			break
		}
	}
	if on && !had {
		wasUncat := len(cur) == 0
		cur = append(cur, f)
		a.assetFolders[assetID] = cur
		if wasUncat && a.uncategorizedCount > 0 {
			a.uncategorizedCount--
		}
	} else if !on && had {
		next := make([]model.Folder, 0, len(cur)-1)
		for _, ex := range cur {
			if ex.ID != folderID {
				next = append(next, ex)
			}
		}
		a.assetFolders[assetID] = next
		if len(next) == 0 {
			a.uncategorizedCount++
		}
	}
	a.recomputeFolderCounts()
	if asset, ok := a.assetByID[assetID]; ok {
		a.assetSearchKey[assetID] = a.buildAssetSearchKey(asset, a.assetTags[assetID], a.assetFolders[assetID])
	}
	if a.folderID != "" || a.navFilter == "uncategorized" || a.searchQuery != "" {
		a.applyFilters()
	}
	a.scheduleAutoSync(4 * time.Second)
	a.bumpNav()
	a.bumpInsp()
}

func (a *App) recomputeFolderCounts() {
	a.folderCounts = make(map[string]int, len(a.folders))
	a.folderRecursiveCounts = make(map[string]int, len(a.folders))
	for _, afolders := range a.assetFolders {
		if len(afolders) == 0 {
			continue
		}
		countedAncestors := map[string]bool{}
		for _, f := range afolders {
			a.folderCounts[f.ID]++
			walk := f.ID
			for walk != "" && !countedAncestors[walk] {
				countedAncestors[walk] = true
				a.folderRecursiveCounts[walk]++
				walk = a.folderByID[walk].ParentID
			}
		}
	}
}

func (a *App) batchApplyFolder(ids []string, folderID string) {
	if len(ids) == 0 || folderID == "" || a.lib == nil {
		return
	}
	applied := 0
	for _, id := range ids {
		if err := a.lib.SetAssetFolder(id, folderID, true); err == nil {
			applied++
		}
	}
	fName := a.folderByID[folderID].Name
	a.notify(fmt.Sprintf(a.t("folder.applied"), applied, fName))
	a.reload()
}

// buildFolderContextMenu populates the right-click menu for sidebar folders.
func (a *App) buildFolderContextMenu(m *gui.Menu, f model.Folder) {
	c := gui.Current()
	a.styleMenu(m)
	folderID := f.ID
	children := a.folderChildren[folderID]

	a.menuItem(m, iconShare, a.t("folder.share"), "", false).OnClick(func() {
		a.openShareFolder(folderID)
	})
	m.Separator()

	a.menuItem(m, iconPlus, a.t("folder.newSub"), "", false).OnClick(func() {
		a.newFolderParentID = folderID
		a.newFolderName = ""
		a.newFolderOpen = true
		if a.expandedFolders == nil {
			a.expandedFolders = map[string]bool{}
		}
		a.expandedFolders[folderID] = true
		a.bumpNav()
	})
	a.menuItem(m, iconEdit, a.t("folder.edit"), "", false).OnClick(func() {
		a.openEditFolderModal(f)
	})

	siblings := a.folderChildren[f.ParentID]
	if len(siblings) > 1 {
		idx := -1
		for i, s := range siblings {
			if s.ID == folderID {
				idx = i
				break
			}
		}
		if idx > 0 {
			a.menuItem(m, iconChevronUp, a.t("common.moveUp"), "", false).OnClick(func() {
				a.moveFolderOrder(folderID, -1)
			})
		}
		if idx >= 0 && idx < len(siblings)-1 {
			a.menuItem(m, iconChevronDown, a.t("common.moveDown"), "", false).OnClick(func() {
				a.moveFolderOrder(folderID, 1)
			})
		}
	}

	// Move to parent via searchable hierarchical folder picker modal.
	a.menuItem(m, iconFolder, a.t("folder.moveTo")+"…", "", false).OnClick(func() {
		a.openMoveFolderModal(f)
	})

	// Custom folder icon picker.
	a.menuItem(m, folderIconSVG(f.Icon), a.t("folder.changeIcon"), "", false).OnClick(func() {
		a.openFolderIconModal(f)
	})

	// Folder color submenu.
	a.menuSub(m, iconPalette, a.t("folder.color"), func(sm *gui.Menu) {
		a.menuRadio(sm, a.t("tags.colorDefault"), f.Color == "").OnClick(func() {
			a.setFolderColor(folderID, "")
		})
		sm.Separator()
		for _, opt := range tagColorPalette {
			ch := opt
			a.menuRadio(sm, a.t(ch.key), strings.EqualFold(f.Color, ch.hex)).OnClick(func() {
				a.setFolderColor(folderID, ch.hex)
			})
		}
	})

	m.Separator()

	if len(children) > 0 {
		lbl := a.t("tags.expand")
		if a.expandedFolders[folderID] {
			lbl = a.t("tags.collapse")
		}
		a.menuItem(m, iconChevronDown, lbl, "", false).OnClick(func() {
			a.toggleFolderExpand(folderID)
		})
	}
	a.menuItem(m, iconChevronDown, a.t("tags.expandAll"), "", false).OnClick(func() {
		a.expandAllFolders(true)
	})
	a.menuItem(m, iconChevronRgt, a.t("tags.collapseAll"), "", false).OnClick(func() {
		a.expandAllFolders(false)
	})

	m.Separator()

	a.menuItem(m, iconCopy, a.t("tags.copyName"), "", false).OnClick(func() {
		c.Clipboard().SetText(f.Name)
		a.notify(a.t("common.copied"))
	})

	m.Separator()

	a.menuItem(m, iconTrash, a.t("folder.delete"), "Del", true).OnClick(func() {
		a.deleteFolderPrompt(folderID)
	})
	if len(a.folders) > 1 {
		a.menuItem(m, iconCheckSquare, a.t("folder.batchDelete")+"…", "", false).OnClick(func() {
			a.openBatchDeleteFoldersModal()
		})
	}
}

// tintedFolderChip renders a compact folder pill in the Inspector with an unlink "×" button.
func (a *App) tintedFolderChip(key string, f model.Folder, onRemove func()) {
	bg := a.pal.surfaceMuted
	fg := a.pal.ink
	border := a.chromeHairline()
	if col, ok := a.effectiveFolderColor(f.ID); ok {
		alphaBg := float32(0.17)
		if !a.dark {
			alphaBg = 0.12
		}
		bg = style.RGBA(col.R, col.G, col.B, alphaBg)
		border = style.RGBA(col.R, col.G, col.B, 0.45)
	}
	gui.Row().Key(key).
		Style(style.Padding(3, 6, 3, 8), style.Gap(5), style.Radius(radiusPill), style.Background(bg), style.BorderWidth(1), style.BorderColor(border), style.Align(style.Center)).
		Children(func() {
			iconCol := fg
			if col, ok := a.effectiveFolderColor(f.ID); ok {
				iconCol = col
			}
			gui.Icon(folderIconSVG(f.Icon)).Style(style.Width(12), style.Height(12), style.TextColor(iconCol))
			gui.Text(a.folderFullPath(f.ID)).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
			if onRemove != nil {
				gui.ButtonBase().Key(key+"-rm").
					Style(
						style.Width(16), style.Height(16),
						style.Align(style.Center), style.Justify(style.Center), style.Radius(8),
						style.Background(style.Transparent), style.TextColor(fg),
						style.Hover(style.Background(a.pal.surfaceActive)),
					).
					OnClick(onRemove).
					Children(func() {
						gui.Icon(iconX).Style(style.Width(10), style.Height(10))
					})
			}
		})
}

// folderIconPickerGrid renders a crisp wrapped grid of studio vector icons
// tinted with the folder's active color when selected.
func (a *App) folderIconPickerGrid(keyPrefix, selectedIcon, colorHex string, onPick func(iconID string)) {
	tintCol, hasTint := parseHexColor(colorHex)
	gui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Wrap(true)).Children(func() {
		for _, opt := range folderIconChoices {
			it := opt
			active := selectedIcon == it.id
			bg := a.pal.surface
			fg := a.pal.inkSecondary
			hoverBg := a.pal.surfaceMuted
			borderCol := a.chromeHairline()
			borderW := float32(1)
			if active {
				bg = a.pal.surfaceActive
				fg = a.pal.ink
				borderCol = a.pal.controlOn
				borderW = 1.5
				if hasTint {
					fg = tintCol
					borderCol = tintCol
				}
			}
			tip := it.name
			if it.id == "" {
				tip = a.t("folder.iconDefault")
			}
			gui.ButtonBase().Key(keyPrefix+"-"+it.id).
				Style(
					style.Width(34), style.Height(34), style.Radius(9),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(bg), style.TextColor(fg),
					style.BorderWidth(borderW), style.BorderColor(borderCol),
					style.Hover(style.Background(hoverBg), style.TextColor(a.pal.ink)),
					style.Pressed(style.Scale(0.94)),
					gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
				).
				Label(tip).
				Tooltip(tip).
				OnClick(func() { onPick(it.id) }).
				Children(func() {
					gui.Icon(it.svg).Style(style.Width(16), style.Height(16))
				})
		}
	})
}

// folderIconModal provides instant 1-click custom icon selection from the
// folder right-click menu.
func (a *App) folderIconModal() {
	a.styledDialog("folder-icon-modal", &a.folderIconOpen, 412, 0, func(_ gui.Element) {
		a.ensureFolderTree()
		f, ok := a.folderByID[a.folderIconID]
		if !ok {
			return
		}
		gui.Column().Style(style.Padding(20, 22), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				icCol := a.pal.ink
				if col, ok := a.effectiveFolderColor(f.ID); ok {
					icCol = col
				}
				gui.Icon(folderIconSVG(f.Icon)).Style(style.Width(17), style.Height(17), style.TextColor(icCol))
				gui.Text(a.t("folder.icon")+" · "+f.Name).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
				a.iconButton("fi-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.folderIconOpen = false
					a.bumpModal()
				})
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				a.navRev.Get()
				cur, ok := a.folderByID[a.folderIconID]
				if !ok {
					return
				}
				a.folderIconPickerGrid("fi-grid", cur.Icon, cur.Color, func(iconID string) {
					a.setFolderIcon(cur.ID, iconID)
					a.folderIconOpen = false
					a.bumpModal()
				})
			})
		})
	})
}

// moveFolderModal replaces the oversized flat submenu with a clean, searchable,
// scrollable hierarchical folder tree picker.
func (a *App) moveFolderModal() {
	a.styledDialog("move-folder-modal", &a.moveFolderOpen, 440, 500, func(_ gui.Element) {
		a.ensureFolderTree()
		src, ok := a.folderByID[a.moveFolderID]
		if !ok {
			return
		}
		qSig := a.wireString(&a.moveFolderQuery)
		gui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 22), style.Gap(12)).Children(func() {
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				icCol := a.pal.ink
				if col, ok := a.effectiveFolderColor(src.ID); ok {
					icCol = col
				}
				gui.Icon(folderIconSVG(src.Icon)).Style(style.Width(16), style.Height(16), style.TextColor(icCol))
				gui.Text(a.t("folder.moveTo")).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
				a.iconButton("mf-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.moveFolderOpen = false
					a.bumpModal()
				})
			})
			gui.Text(fmt.Sprintf(a.t("folder.moveToSub"), src.Name)).Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary), style.SingleLine(true))

			gui.SearchField(qSig).
				Placeholder(a.t("folder.moveToSearch")).
				Key("mf-search").
				AutoFocus().
				OnChange(func() {
					a.moveFolderQuery = qSig.Peek()
					a.bumpModal()
				}).
				Style(style.Width(style.Fill))

			gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

			smoothScrollView(nil).Key("mf-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				gui.Dynamic(func() {
					a.modalRev.Get()
					a.navRev.Get()
					a.ensureFolderTree()
					cur, ok := a.folderByID[a.moveFolderID]
					if !ok {
						return
					}
					forbidden := a.folderDescendantSet(cur.ID)
					q := strings.ToLower(strings.TrimSpace(a.moveFolderQuery))

					renderDestRow := func(key string, targetID string, icon *gui.SVG, iconCol style.Color, label string, sub string, depth int, active bool) {
						indent := float32(depth * 16)
						bg := style.Transparent
						if active {
							bg = a.pal.surfaceActive
						}
						gui.ButtonBase().Key(key).
							Style(
								style.Width(style.Fill), style.Padding(7, 10, 7, 10+indent), style.Gap(8), style.Radius(9), style.Align(style.Center),
								style.Background(bg),
								style.Hover(style.Background(a.pal.surfaceMuted)),
							).
							OnClick(func() {
								a.moveFolderParent(cur.ID, targetID)
								a.moveFolderOpen = false
								a.bumpModal()
							}).
							Children(func() {
								gui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(iconCol))
								gui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(a.pal.ink), style.SingleLine(true), style.Grow(1))
								if sub != "" {
									gui.Text(sub).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true), style.MaxWidth(150))
								}
								if active {
									gui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.TextColor(a.pal.controlOn))
								}
							})
					}

					gui.Column().Style(style.Width(style.Fill), style.Gap(2), style.Padding(4, 0)).Children(func() {
						// Pinned root destination.
						if q == "" || strings.Contains(strings.ToLower(a.t("folder.noParent")), q) {
							renderDestRow("mf-root", "", iconHome, a.pal.inkSecondary, a.t("folder.noParent"), "", 0, cur.ParentID == "")
						}
						if q != "" {
							// Flat filtered search results showing full breadcrumb path.
							var walkFlat func(list []model.Folder)
							walkFlat = func(list []model.Folder) {
								for _, f := range list {
									if forbidden[f.ID] {
										continue
									}
									full := a.folderFullPath(f.ID)
									if strings.Contains(strings.ToLower(f.Name), q) || strings.Contains(strings.ToLower(full), q) {
										icCol := a.pal.inkSecondary
										if col, ok := a.effectiveFolderColor(f.ID); ok {
											icCol = col
										}
										parentHint := ""
										if f.ParentID != "" {
											parentHint = a.folderFullPath(f.ParentID)
										}
										renderDestRow("mf-it-"+f.ID, f.ID, folderIconSVG(f.Icon), icCol, f.Name, parentHint, 0, cur.ParentID == f.ID)
									}
									if ch := a.folderChildren[f.ID]; len(ch) > 0 {
										walkFlat(ch)
									}
								}
							}
							walkFlat(a.folderChildren[""])
						} else {
							// Full indented tree in sibling order.
							var walkTree func(list []model.Folder, depth int)
							walkTree = func(list []model.Folder, depth int) {
								for _, f := range list {
									if forbidden[f.ID] {
										continue
									}
									icCol := a.pal.inkSecondary
									if col, ok := a.effectiveFolderColor(f.ID); ok {
										icCol = col
									}
									renderDestRow("mf-it-"+f.ID, f.ID, folderIconSVG(f.Icon), icCol, f.Name, "", depth, cur.ParentID == f.ID)
									if ch := a.folderChildren[f.ID]; len(ch) > 0 {
										walkTree(ch, depth+1)
									}
								}
							}
							walkTree(a.folderChildren[""], 0)
						}
					})
				})
			})
		})
	})
}

// editFolderModal edits a folder's name, parent folder, color, and custom icon.
func (a *App) editFolderModal() {
	a.styledDialog("edit-folder-modal", &a.editFolderOpen, 460, 0, func(_ gui.Element) {
		if a.editFolderID == "" {
			return
		}
		gui.Column().Style(style.Padding(22, 24), style.Gap(14)).Children(func() {
			gui.Row().Style(style.Align(style.Center)).Children(func() {
				gui.Text(a.t("folder.edit")).Style(style.FontSize(16), style.FontWeight(style.Bold), style.Grow(1))
				a.iconButton("ef-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.editFolderOpen = false
					a.bumpModal()
				})
			})

			gui.Column().Style(style.Gap(6)).Children(func() {
				a.sectionLabel(a.t("folder.new"))
				gui.TextInput(a.wireString(&a.editFolderName)).
					OnSubmit(func() { a.saveEditFolder() }).Key("ef-name").
					AutoFocus().
					Style(style.Width(style.Fill))
			})

			gui.Dynamic(func() {
				a.modalRev.Get()
				forbidden := a.folderDescendantSet(a.editFolderID)
				parentLabel := a.t("folder.noParent")
				if a.editFolderParentID != "" {
					if _, ok := a.folderByID[a.editFolderParentID]; ok {
						parentLabel = a.folderFullPath(a.editFolderParentID)
					}
				}
				gui.Column().Style(style.Gap(6)).Children(func() {
					a.sectionLabel(a.t("folder.parent"))
					gui.PopoverMenuButton(parentLabel, func(m *gui.Menu) {
						a.styleMenu(m)
						a.menuRadio(m, a.t("folder.noParent"), a.editFolderParentID == "").OnClick(func() {
							a.editFolderParentID = ""
							a.bumpModal()
						})
						m.Separator()
						for _, f := range a.folders {
							cand := f
							if forbidden[cand.ID] {
								continue
							}
							a.menuRadio(m, a.folderFullPath(cand.ID), a.editFolderParentID == cand.ID).OnClick(func() {
								a.editFolderParentID = cand.ID
								a.bumpModal()
							})
						}
					}, a.popoverMenuBtnOpts()).Key("ef-parent").
						Style(style.Width(style.Fill))
				})

				gui.Column().Style(style.Gap(8)).Children(func() {
					a.sectionLabel(a.t("folder.color"))
					a.tagColorDots("ef-col", a.editFolderColor, func(hex string) {
						a.editFolderColor = hex
						a.bumpModal()
					})
				})

				gui.Column().Style(style.Gap(8)).Children(func() {
					a.sectionLabel(a.t("folder.icon"))
					a.folderIconPickerGrid("ef-icon", a.editFolderIcon, a.editFolderColor, func(iconID string) {
						a.editFolderIcon = iconID
						a.bumpModal()
					})
				})
			})

			gui.Divider()
			gui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				a.arcButton("ef-cancel", a.t("common.cancel"), false).OnClick(func() {
					a.editFolderOpen = false
					a.bumpModal()
				})
				a.arcButton("ef-submit", a.t("common.save"), true).OnClick(func() {
					a.saveEditFolder()
				})
			})
		})
	})
}

// batchDeleteFoldersModal lets users check multiple folders at once and delete
// them in a single action (optionally including all nested subfolders).
func (a *App) batchDeleteFoldersModal() {
	a.styledDialog("batch-del-folders-modal", &a.batchDelFoldersOpen, 480, 520, func(_ gui.Element) {
		a.ensureFolderTree()
		if a.batchDelFolderIDs == nil {
			a.batchDelFolderIDs = map[string]bool{}
		}
		incSig := a.wireBool(&a.batchDelIncludeSubs)

		computeEffective := func() (map[string]bool, int) {
			a.modalRev.Get()
			inc := incSig.Get()
			effectiveSet := map[string]bool{}
			for id, on := range a.batchDelFolderIDs {
				if !on {
					continue
				}
				if inc {
					for did := range a.folderDescendantSet(id) {
						effectiveSet[did] = true
					}
				} else {
					effectiveSet[id] = true
				}
			}
			return effectiveSet, len(effectiveSet)
		}

		gui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 22), style.Gap(12)).Children(func() {
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				gui.Icon(iconTrash).Style(style.Width(17), style.Height(17), style.TextColor(a.pal.danger))
				gui.Text(a.t("folder.batchDelete")).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1), style.SingleLine(true))
				a.iconButton("bdf-close", iconX, a.t("common.close"), false).OnClick(func() {
					a.batchDelFoldersOpen = false
					a.bumpModal()
				})
			})
			gui.Text(a.t("folder.batchDeleteSub")).Style(style.FontSize(12), style.TextColor(a.pal.inkSecondary))

			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				gui.Checkbox(incSig, a.t("folder.batchIncludeSubs")).Key("bdf-inc-subs")
				gui.Spacer()
			})
			gui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				a.toolButton("bdf-all", nil, a.t("folder.batchSelectAll"), false).Style(style.Padding(3, 8)).OnClick(func() {
					for _, f := range a.folders {
						a.batchDelFolderIDs[f.ID] = true
					}
					a.bumpModal()
				})
				a.toolButton("bdf-none", nil, a.t("folder.batchClear"), false).Style(style.Padding(3, 8)).OnClick(func() {
					a.batchDelFolderIDs = map[string]bool{}
					a.bumpModal()
				})
			})

			gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))

			smoothScrollView(nil).Key("bdf-scroll").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				gui.Dynamic(func() {
					effectiveSet, _ := computeEffective()
					gui.Column().Style(style.Width(style.Fill), style.Gap(2), style.Padding(4, 0)).Children(func() {
						var renderRows func(list []model.Folder, depth int)
						renderRows = func(list []model.Folder, depth int) {
							for _, folder := range list {
								f := folder
								fid := f.ID
								checked := a.batchDelFolderIDs[fid]
								implied := !checked && effectiveSet[fid]
								indent := float32(depth * 20)
								row := gui.ButtonBase().Key("bdf-row-"+fid).
									Style(
										style.Width(style.Fill), style.Padding(6, 10, 6, 8+indent), style.Gap(8), style.Radius(8), style.Align(style.Center),
										style.Background(style.Transparent),
										style.Hover(style.Background(a.pal.surfaceMuted)),
									).
									OnClick(func() {
										if a.batchDelFolderIDs[fid] {
											delete(a.batchDelFolderIDs, fid)
										} else {
											a.batchDelFolderIDs[fid] = true
										}
										a.bumpModal()
									})
								row.Children(func() {
									chkBg := a.pal.surfaceMuted
									if checked {
										chkBg = a.pal.danger
									} else if implied {
										chkBg = style.RGBA(224, 122, 122, 0.45)
									}
									gui.Box().Style(style.Width(16), style.Height(16), style.Radius(4), style.Background(chkBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										if checked || implied {
											gui.Icon(iconCheck).Style(style.Width(10), style.Height(10), style.TextColor(style.Hex("#FFFFFF")))
										}
									})
									icCol := a.pal.inkSecondary
									if col, ok := a.effectiveFolderColor(fid); ok {
										icCol = col
									}
									gui.Icon(folderIconSVG(f.Icon)).Style(style.Width(14), style.Height(14), style.TextColor(icCol))
									gui.Text(f.Name).Style(style.FontSize(13), style.TextColor(a.pal.ink), style.Grow(1), style.SingleLine(true))
									if cnt := a.folderDisplayCount(fid); cnt > 0 {
										gui.Textf("%d", cnt).Style(style.FontSize(11), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
									}
								})
								if ch := a.folderChildren[fid]; len(ch) > 0 {
									renderRows(ch, depth+1)
								}
							}
						}
						renderRows(a.folderChildren[""], 0)
					})
				})
			})

			gui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(a.chromeHairline()))
			gui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Justify(style.End)).Children(func() {
				a.arcButton("bdf-cancel", a.t("common.cancel"), false).OnClick(func() {
					a.batchDelFoldersOpen = false
					a.bumpModal()
				})
				gui.Dynamic(func() {
					_, selectedCount := computeEffective()
					a.arcButton("bdf-submit", fmt.Sprintf(a.t("folder.batchDeleteBtn"), selectedCount), true).
						Disabled(selectedCount == 0).
						OnClick(func() {
							a.executeBatchDeleteFolders()
							a.bumpModal()
						})
				})
			})
		})
	})
}
