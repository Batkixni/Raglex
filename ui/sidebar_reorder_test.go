package ui

import (
	"image"
	"image/png"
	"math"
	"os"
	"testing"
	"time"

	gui "github.com/egoist/mygo/ui"

	"raglex/internal/i18n"
	"raglex/internal/library"
	"raglex/internal/project"
)

func TestSidebarDragReorderAnimation(t *testing.T) {
	root := t.TempDir()
	lib, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	tagA, err := lib.CreateTag("TagAlpha")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateTag("TagBeta"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateTag("TagGamma"); err != nil {
		t.Fatal(err)
	}

	if _, err := lib.CreateFolder("FolderOne"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolder("FolderTwo"); err != nil {
		t.Fatal(err)
	}

	store := project.New(lib.DB)
	if _, err := store.Create("ProjFirst", "", []string{tagA.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create("ProjSecond", "", []string{tagA.ID}); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	a.lib = lib
	a.projects = store
	a.lang = i18n.ZhHant
	a.cfg.LibraryPath = root
	a.screen = screenLibrary
	a.sidebarOpen = true
	a.sidebarBrowseMode = "tags"
	a.reload()

	tt := gui.NewTester(a.View, 1280, 820)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)

	assertGlidesUp := func(kind, label string, beforeY float32) {
		t.Helper()
		r0, _ := tt.Find(label)
		tt.Advance(32 * time.Millisecond)
		r32, _ := tt.Find(label)
		tt.Advance(400 * time.Millisecond)
		rEnd, _ := tt.Find(label)
		t.Logf("%s %q Y glide: before=%.1f -> t0=%.1f -> t32ms=%.1f -> settled=%.1f", kind, label, beforeY, r0.Y, r32.Y, rEnd.Y)
		if !(rEnd.Y < beforeY-10) {
			t.Fatalf("%s %q did not move up: before=%.1f settled=%.1f", kind, label, beforeY, rEnd.Y)
		}
		// Immediately after swap, the row must still be gliding from its previous position
		// (not snapped straight to the final destination).
		if r0.Y <= rEnd.Y+10 {
			t.Errorf("%s %q snapped immediately instead of gliding! before=%.1f t0=%.1f settled=%.1f", kind, label, beforeY, r0.Y, rEnd.Y)
		}
		if !(r32.Y < r0.Y && r32.Y > rEnd.Y+1) {
			t.Errorf("%s %q did not pass through intermediate spring position at 32ms: t0=%.1f t32ms=%.1f settled=%.1f", kind, label, r0.Y, r32.Y, rEnd.Y)
		}
	}

	// 1. Tags drag-to-reorder: single swap glides smoothly + continuous drag to 3rd row stays alive.
	rAlpha, ok := tt.Find("TagAlpha")
	if !ok {
		t.Fatalf("TagAlpha not found, texts=%v", tt.Texts())
	}
	rBeta, ok := tt.Find("TagBeta")
	if !ok {
		t.Fatalf("TagBeta not found")
	}
	rGamma, ok := tt.Find("TagGamma")
	if !ok {
		t.Fatalf("TagGamma not found")
	}

	start := gui.Point{X: rAlpha.X + 20, Y: rAlpha.Y + rAlpha.H/2}
	mid := gui.Point{X: rBeta.X + 20, Y: rBeta.Y + rBeta.H/2}
	tt.Press(start, 0)
	tt.MoveTo(gui.Point{X: start.X, Y: start.Y + 8})
	tt.MoveTo(mid)

	if a.tagChildren[""][0].Name != "TagBeta" || a.tagChildren[""][1].Name != "TagAlpha" {
		t.Fatalf("expected [TagBeta, TagAlpha, TagGamma], got [%s, %s, %s]",
			a.tagChildren[""][0].Name, a.tagChildren[""][1].Name, a.tagChildren[""][2].Name)
	}
	assertGlidesUp("tag", "TagBeta", rBeta.Y)

	// Continue dragging TagAlpha over TagGamma without releasing.
	end := gui.Point{X: rGamma.X + 20, Y: rGamma.Y + rGamma.H/2}
	tt.MoveTo(end)
	if a.tagChildren[""][2].Name != "TagAlpha" {
		t.Fatalf("continuous drag to TagGamma failed: got [%s, %s, %s]",
			a.tagChildren[""][0].Name, a.tagChildren[""][1].Name, a.tagChildren[""][2].Name)
	}
	assertGlidesUp("tag", "TagGamma", rGamma.Y)
	tt.Release(end)
	tt.Advance(300 * time.Millisecond)

	// 2. Folders drag-to-reorder glides smoothly.
	a.sidebarBrowseMode = "folders"
	a.bumpNav()
	tt.Advance(500 * time.Millisecond)

	rf1, ok := tt.Find("FolderOne")
	if !ok {
		t.Fatalf("FolderOne not found")
	}
	rf2, ok := tt.Find("FolderTwo")
	if !ok {
		t.Fatalf("FolderTwo not found")
	}
	tt.Press(gui.Point{X: rf1.X + 20, Y: rf1.Y + rf1.H/2}, 0)
	tt.MoveTo(gui.Point{X: rf1.X + 20, Y: rf1.Y + rf1.H/2 + 8})
	tt.MoveTo(gui.Point{X: rf2.X + 20, Y: rf2.Y + rf2.H/2})
	if a.folderChildren[""][0].Name != "FolderTwo" {
		t.Fatalf("folder drag failed: got [%s, %s]", a.folderChildren[""][0].Name, a.folderChildren[""][1].Name)
	}
	assertGlidesUp("folder", "FolderTwo", rf2.Y)
	tt.Release(gui.Point{X: rf2.X + 20, Y: rf2.Y + rf2.H/2})
	tt.Advance(300 * time.Millisecond)

	// 3. Projects drag-to-reorder glides smoothly.
	rp1, ok := tt.Find("ProjFirst")
	if !ok {
		t.Fatalf("ProjFirst not found")
	}
	rp2, ok := tt.Find("ProjSecond")
	if !ok {
		t.Fatalf("ProjSecond not found")
	}
	tt.Press(gui.Point{X: rp1.X + 20, Y: rp1.Y + rp1.H/2}, 0)
	tt.MoveTo(gui.Point{X: rp1.X + 20, Y: rp1.Y + rp1.H/2 + 8})
	tt.MoveTo(gui.Point{X: rp2.X + 20, Y: rp2.Y + rp2.H/2})
	if a.projectList[0].Name != "ProjSecond" {
		t.Fatalf("project drag failed: got [%s, %s]", a.projectList[0].Name, a.projectList[1].Name)
	}
	assertGlidesUp("project", "ProjSecond", rp2.Y)
	tt.Release(gui.Point{X: rp2.X + 20, Y: rp2.Y + rp2.H/2})
}

func TestSidebarTreeHierarchyAlignment(t *testing.T) {
	root := t.TempDir()
	lib, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()

	// Mirror a mixed leaf/parent multi-depth folder tree.
	if _, err := lib.CreateFolder("Elements"); err != nil {
		t.Fatal(err)
	}
	hs, err := lib.CreateFolder("High School Memories")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Trip", hs.ID); err != nil {
		t.Fatal(err)
	}

	layoutF, err := lib.CreateFolder("Layout")
	if err != nil {
		t.Fatal(err)
	}
	_ = lib.SetFolderColor(layoutF.ID, "#22C55E")
	amv, err := lib.CreateFolderWithParent("AMV/MAD", layoutF.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Mor - Copy", amv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Draw", layoutF.ID); err != nil {
		t.Fatal(err)
	}
	gfx, err := lib.CreateFolderWithParent("Graphics", layoutF.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Posters", gfx.ID); err != nil {
		t.Fatal(err)
	}
	mv, err := lib.CreateFolderWithParent("MV", layoutF.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Singer", mv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Vtuber", mv.ID); err != nil {
		t.Fatal(err)
	}

	logos, err := lib.CreateFolder("Logos")
	if err != nil {
		t.Fatal(err)
	}
	_ = lib.SetFolderColor(logos.ID, "#EF4444")

	movies, err := lib.CreateFolder("Movies")
	if err != nil {
		t.Fatal(err)
	}
	_ = lib.SetFolderColor(movies.ID, "#EAB308")
	if _, err := lib.CreateFolderWithParent("Animation", movies.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CreateFolderWithParent("Film", movies.ID); err != nil {
		t.Fatal(err)
	}

	a := NewApp()
	a.lib = lib
	a.projects = project.New(lib.DB)
	a.lang = i18n.ZhHant
	a.cfg.LibraryPath = root
	a.screen = screenLibrary
	a.sidebarOpen = true
	a.sidebarBrowseMode = "folders"
	a.reload()
	a.expandedFolders[layoutF.ID] = true
	a.expandedFolders[amv.ID] = true
	a.expandedFolders[mv.ID] = true
	a.expandedFolders[movies.ID] = true
	a.selectedNav = "folder:" + logos.ID
	a.bumpNav()

	tt := gui.NewTester(a.View, 1280, 960)
	tt.Frame()
	tt.Advance(500 * time.Millisecond)

	mustFind := func(name string) gui.Rect {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("%q not found, texts=%v", name, tt.Texts())
		}
		return r
	}

	rElem := mustFind("Elements")
	rHS := mustFind("High School Memories")
	rLayout := mustFind("Layout")
	rLogos := mustFind("Logos")
	rMovies := mustFind("Movies")
	rAMV := mustFind("AMV/MAD")
	rDraw := mustFind("Draw")
	rGfx := mustFind("Graphics")
	rMV := mustFind("MV")
	rMor := mustFind("Mor - Copy")
	rSinger := mustFind("Singer")
	rAnim := mustFind("Animation")

	assertSameX := func(aName string, ax float32, bName string, bx float32) {
		t.Helper()
		if math.Abs(float64(ax-bx)) > 0.5 {
			t.Errorf("sibling X mismatch: %s.X=%.1f != %s.X=%.1f", aName, ax, bName, bx)
		}
	}

	// Depth 0: leaf ("Elements", "Logos") and parents ("High School Memories", "Layout", "Movies") MUST share exact X.
	assertSameX("Elements", rElem.X, "High School Memories", rHS.X)
	assertSameX("Elements", rElem.X, "Layout", rLayout.X)
	assertSameX("Elements", rElem.X, "Logos", rLogos.X)
	assertSameX("Elements", rElem.X, "Movies", rMovies.X)

	// Depth 1: leaf ("Draw", "Animation") and parents ("AMV/MAD", "Graphics", "MV") MUST share exact X = depth0 + 16.
	assertSameX("AMV/MAD", rAMV.X, "Draw", rDraw.X)
	assertSameX("AMV/MAD", rAMV.X, "Graphics", rGfx.X)
	assertSameX("AMV/MAD", rAMV.X, "MV", rMV.X)
	assertSameX("AMV/MAD", rAMV.X, "Animation", rAnim.X)
	if math.Abs(float64((rAMV.X-rElem.X)-16)) > 0.5 {
		t.Errorf("expected depth 1 indent +16px, got %.1f (root=%.1f child=%.1f)", rAMV.X-rElem.X, rElem.X, rAMV.X)
	}

	// Depth 2: leaf ("Mor - Copy", "Singer") MUST share exact X = depth0 + 32.
	assertSameX("Mor - Copy", rMor.X, "Singer", rSinger.X)
	if math.Abs(float64((rMor.X-rElem.X)-32)) > 0.5 {
		t.Errorf("expected depth 2 indent +32px, got %.1f (root=%.1f grandchild=%.1f)", rMor.X-rElem.X, rElem.X, rMor.X)
	}

	if snapPath := os.Getenv("RAGLEX_TREE_PREVIEW_PNG"); snapPath != "" {
		img := tt.Image()
		sub := img.SubImage(image.Rect(0, 260, 250, 880))
		if f, err := os.Create(snapPath); err == nil {
			_ = png.Encode(f, sub)
			_ = f.Close()
		}
	}

	// Clicking the right-aligned chevron on High School Memories expands its child ("Trip").
	if tt.HasText("Trip") {
		t.Fatalf("expected Trip to be collapsed initially")
	}
	// Sidebar width is 240, track right padding is 10, button right padding is 6, chevron is 20px wide => center around x = 214.
	tt.ClickAt(gui.Point{X: 214, Y: rHS.Y + rHS.H/2})
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Trip") {
		t.Fatalf("clicking right-aligned chevron did not expand High School Memories! expanded=%v", a.expandedFolders[hs.ID])
	}
}
