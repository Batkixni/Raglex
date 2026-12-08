package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// reactiveState holds MyGo 1.0 signals that drive fine-grained retained UI
// updates without remounting active text inputs or scrolling containers.
type reactiveState struct {
	sigOnce sync.Once

	uiRev       *gui.Signal[int] // root screen / shell layout changes
	navRev      *gui.Signal[int] // sidebar navigation tree
	libRev      *gui.Signal[int] // library gallery content
	inspRev     *gui.Signal[int] // right inspector pane
	projRev     *gui.Signal[int] // project view content
	boardRev    *gui.Signal[int] // board toolbar / tray / inspector
	settingsRev *gui.Signal[int] // preferences panel body
	modalRev    *gui.Signal[int] // modal dynamic lists & state
	toastRev    *gui.Signal[int] // toast & import progress overlay
	themeRev    *gui.Signal[int] // theme / glass / language changes
	shortcutRev *gui.Signal[int] // global shortcut table changes

	// Two-way bound signals keyed by App field pointer so TextInput, TextArea,
	// SearchField, Slider, Checkbox, DialogBase, PopoverBase, and AlertDialog
	// stay 100% native MyGo 1.0 signals while staying synchronized with App fields.
	strSigs  map[*string]*gui.Signal[string]
	boolSigs map[*bool]*gui.Signal[bool]
	f64Sigs  map[*float64]*gui.Signal[float64]
	intSigs  map[*int]*gui.Signal[int]

	// Live retained element refs for canvas repainting, marquee hit-testing & focus.
	boardCanvasEl  gui.Element
	boardMiniEl    gui.Element
	refWinCanvasEl gui.Element
	stageEl        gui.Element
	cardEls        map[string]gui.Element
	resolvedTheme  *gui.Theme
	sysDark        bool
	reflowPending  bool

	// Per-card reactive bitmap signals & bounded LIFO decode queue so thumbnail
	// loads update ONLY the single card without tearing down the gallery.
	bitmapSigs    map[string]*gui.Signal[*gui.Bitmap]
	bitmapQueue   []bitmapLoadReq
	bitmapQueued  map[string]bool
	bitmapWorkers int

	// Reveal & transition deduplication so Dynamic updates never replay Enter glitches.
	revealedGen   int
	revealedCards map[string]struct{}
	panelAnimKeys map[string]any
}

type bitmapLoadReq struct {
	id   string
	path string
}

var smoothWheelAnim = gui.Animation{
	Spring: gui.SpringOptions{Duration: 150 * time.Millisecond, Bounce: 0},
}

// smoothScrollView creates a vertical ScrollView with smooth velocity-preserving
// mouse wheel scrolling. Passing ss=nil creates a local ScrollState automatically.
func smoothScrollView(ss *gui.ScrollState) gui.Element {
	if ss == nil {
		ss = gui.NewScrollState()
	}
	sv := gui.ScrollView().TrackScroll(ss)
	attachSmoothWheel(sv, ss)
	return sv
}

// attachSmoothWheel intercepts non-precise mouse wheel notches on a vertical
// ScrollView and drives ScrollState.ScrollTo with a critically-damped spring.
// This avoids an upstream MyGo v1.0.0-beta.4 wheelGlide bug (wheel.go:80)
// where a vsync timestamp earlier than g.start yields a negative cubic factor
// (jumping upward briefly before scrolling down and dropping notches at y=0).
// Precise touchpad gestures pass through natively 1:1.
func attachSmoothWheel(el gui.Element, ss *gui.ScrollState) {
	if ss == nil {
		return
	}
	var (
		targetY float32
		lastAt  time.Time
		lastDir float32
	)
	el.OnScroll(func(ev gui.ScrollEvent) bool {
		if ev.Precise || ev.DY == 0 || ev.Mods&(gui.Ctrl|gui.Cmd) != 0 {
			return false
		}
		curY := ss.Y()
		maxY := ss.MaxY()
		if maxY <= 0 {
			return false
		}
		if (ev.DY > 0 && curY >= maxY-0.5) || (ev.DY < 0 && curY <= 0.5) {
			return false
		}
		now := time.Now()
		if now.Sub(lastAt) > 220*time.Millisecond || lastDir*ev.DY <= 0 {
			targetY = curY
		}
		targetY += ev.DY
		if targetY < 0 {
			targetY = 0
		} else if targetY > maxY {
			targetY = maxY
		}
		lastAt = now
		lastDir = ev.DY
		ss.ScrollTo(0, targetY, smoothWheelAnim)
		return true
	})
}

// settledSize returns a signal tracking el.Size() whose updates are delivered
// at the start of the next frame (via c.Post, before layout) instead of at the
// end of the current frame (after layout). This guarantees that Dynamic blocks
// reacting to container size never leave newly built children un-laid-out
// (W=0, H=0) at frame end, and filters sub-pixel spring settle jitter.
func settledSize(el gui.Element) *gui.Signal[gui.Size] {
	c := gui.Current()
	raw := el.Size()
	out := gui.NewSignal(gui.Size{})
	var last gui.Size
	gui.Watch(raw.Get, func(sz, _ gui.Size) {
		if sz.Width <= 0 && sz.Height <= 0 {
			return
		}
		dw := sz.Width - last.Width
		if dw < 0 {
			dw = -dw
		}
		dh := sz.Height - last.Height
		if dh < 0 {
			dh = -dh
		}
		if last.Width > 0 && dw < 1 && dh < 1 {
			return
		}
		last = sz
		next := sz
		c.Post(func() {
			out.Set(next)
		})
	})
	return out
}

// settledScrollY tracks ss.Y() and delivers post-mount scroll updates at the
// start of the next frame (before layout) via c.Post so ScrollState.sync(true)
// at frame end never tears down cards into un-laid-out (W=0, H=0) nodes.
// Manual-scroll anchor release still runs synchronously on every scroll update.
// chunkPx quantizes virtualization rebuilds so smooth wheel scrolling within
// the overscan buffer runs on pure GPU scroll with zero Dynamic teardowns.
func (a *App) settledScrollY(ss *gui.ScrollState, lastRendered *float32, chunkPx float32) *gui.Signal[float32] {
	c := gui.Current()
	out := gui.NewSignal(float32(0))
	first := true
	var latest float32
	var posted bool
	if chunkPx < 1 {
		chunkPx = 1
	}
	gui.Watch(ss.Y, func(y, _ float32) {
		latest = y
		if first {
			first = false
			out.Set(y)
			return
		}
		a.syncReflowAnchorManualScroll(y, ss.MaxY())
		if !posted {
			posted = true
			c.Post(func() {
				posted = false
				dy := latest - *lastRendered
				if dy < 0 {
					dy = -dy
				}
				atTopEdge := latest <= 1 && *lastRendered > 1
				maxY := ss.MaxY()
				atBotEdge := maxY > 0 && latest >= maxY-1 && *lastRendered < maxY-1
				if dy < chunkPx && !atTopEdge && !atBotEdge {
					return
				}
				out.Set(latest)
			})
		}
	})
	return out
}

func (a *App) bitmapSignal(id string) *gui.Signal[*gui.Bitmap] {
	a.ensureSignals()
	if sig, ok := a.bitmapSigs[id]; ok {
		return sig
	}
	sig := gui.NewSignal(a.bitmaps[id])
	a.bitmapSigs[id] = sig
	return sig
}

func (a *App) dropBitmapSignal(id string) {
	if a.bitmapSigs == nil {
		return
	}
	if sig, ok := a.bitmapSigs[id]; ok {
		sig.Set(nil)
		delete(a.bitmapSigs, id)
	}
}

func (a *App) clearBitmapSignals() {
	for id, sig := range a.bitmapSigs {
		sig.Set(nil)
		delete(a.bitmapSigs, id)
	}
	a.bitmapQueue = nil
	a.bitmapQueued = map[string]bool{}
}

func (a *App) shouldRevealCard(gen int, id string) bool {
	if a.revealedGen != gen || a.revealedCards == nil {
		a.revealedGen = gen
		a.revealedCards = make(map[string]struct{}, 64)
	}
	if _, seen := a.revealedCards[id]; seen {
		return false
	}
	a.revealedCards[id] = struct{}{}
	return true
}

func (a *App) shouldAnimateKey(slot string, key any) bool {
	if a.panelAnimKeys == nil {
		a.panelAnimKeys = map[string]any{}
	}
	if prev, ok := a.panelAnimKeys[slot]; ok && prev == key {
		return false
	}
	a.panelAnimKeys[slot] = key
	return true
}

func (a *App) ensureSignals() {
	a.sigOnce.Do(func() {
		a.uiRev = gui.NewSignal(0)
		a.navRev = gui.NewSignal(0)
		a.libRev = gui.NewSignal(0)
		a.inspRev = gui.NewSignal(0)
		a.projRev = gui.NewSignal(0)
		a.boardRev = gui.NewSignal(0)
		a.settingsRev = gui.NewSignal(0)
		a.modalRev = gui.NewSignal(0)
		a.toastRev = gui.NewSignal(0)
		a.themeRev = gui.NewSignal(0)
		a.shortcutRev = gui.NewSignal(0)
		a.strSigs = map[*string]*gui.Signal[string]{}
		a.boolSigs = map[*bool]*gui.Signal[bool]{}
		a.f64Sigs = map[*float64]*gui.Signal[float64]{}
		a.intSigs = map[*int]*gui.Signal[int]{}
		a.cardEls = map[string]gui.Element{}
		a.bitmapSigs = map[string]*gui.Signal[*gui.Bitmap]{}
		a.bitmapQueued = map[string]bool{}
		a.panelAnimKeys = map[string]any{}
		if a.bentoScroll == nil {
			a.bentoScroll = gui.NewScrollState()
		}
		if a.masonryScroll == nil {
			a.masonryScroll = gui.NewScrollState()
		}
		if a.boardTrayScroll == nil {
			a.boardTrayScroll = gui.NewScrollState()
		}
		if a.gridScroll == nil {
			a.gridScroll = gui.NewScrollState()
		}
	})
}

func bumpSig(sig *gui.Signal[int]) {
	if sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

// syncFieldsToSignals pushes any Go-side mutations of App fields into their
// bound MyGo 1.0 signals (only notifying signals whose value actually changed).
func (a *App) syncFieldsToSignals() {
	a.ensureSignals()
	for ptr, sig := range a.strSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	for ptr, sig := range a.boolSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	for ptr, sig := range a.f64Sigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
	for ptr, sig := range a.intSigs {
		if ptr != nil && sig.Peek() != *ptr {
			sig.Set(*ptr)
		}
	}
}

// bumpUI synchronizes all bound field signals and notifies reactive UI regions.
func (a *App) bumpUI() {
	a.ensureSignals()
	a.syncFieldsToSignals()
	bumpSig(a.uiRev)
	bumpSig(a.navRev)
	bumpSig(a.libRev)
	bumpSig(a.inspRev)
	bumpSig(a.projRev)
	bumpSig(a.boardRev)
	bumpSig(a.modalRev)
	bumpSig(a.toastRev)
	if a.boardCanvasEl.Valid() {
		a.boardCanvasEl.Repaint()
	}
	if a.boardMiniEl.Valid() {
		a.boardMiniEl.Repaint()
	}
	if a.refWinCanvasEl.Valid() {
		a.refWinCanvasEl.Repaint()
	}
}

func (a *App) bumpNav()      { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.navRev) }
func (a *App) bumpLib()      { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.libRev) }
func (a *App) bumpInsp()     { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.inspRev) }
func (a *App) bumpProj()     { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.projRev) }
func (a *App) bumpBoard()    { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.boardRev); a.repaintBoard() }
func (a *App) bumpSettings() { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.settingsRev) }
func (a *App) bumpModal()    { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.modalRev) }
func (a *App) bumpToast()    { a.ensureSignals(); a.syncFieldsToSignals(); bumpSig(a.toastRev) }

func (a *App) bumpTheme() {
	a.ensureSignals()
	a.syncFieldsToSignals()
	bumpSig(a.themeRev)
	a.bumpUI()
	bumpSig(a.settingsRev)
}

func (a *App) bumpShortcuts() {
	a.ensureSignals()
	bumpSig(a.shortcutRev)
}

func (a *App) repaintBoard() {
	if a.boardCanvasEl.Valid() {
		a.boardCanvasEl.Repaint()
	}
	if a.boardMiniEl.Valid() {
		a.boardMiniEl.Repaint()
	}
	if a.refWinCanvasEl.Valid() {
		a.refWinCanvasEl.Repaint()
	}
}

func (a *App) strSig(ptr *string) *gui.Signal[string] {
	a.ensureSignals()
	if sig, ok := a.strSigs[ptr]; ok {
		return sig
	}
	sig := gui.NewSignal(*ptr)
	a.strSigs[ptr] = sig
	return sig
}

func (a *App) boolSig(ptr *bool) *gui.Signal[bool] {
	a.ensureSignals()
	if sig, ok := a.boolSigs[ptr]; ok {
		return sig
	}
	sig := gui.NewSignal(*ptr)
	a.boolSigs[ptr] = sig
	return sig
}

func (a *App) f64Sig(ptr *float64) *gui.Signal[float64] {
	a.ensureSignals()
	if sig, ok := a.f64Sigs[ptr]; ok {
		return sig
	}
	sig := gui.NewSignal(*ptr)
	a.f64Sigs[ptr] = sig
	return sig
}

func (a *App) intSig(ptr *int) *gui.Signal[int] {
	a.ensureSignals()
	if sig, ok := a.intSigs[ptr]; ok {
		return sig
	}
	sig := gui.NewSignal(*ptr)
	a.intSigs[ptr] = sig
	return sig
}

// wireString returns a persistent *gui.Signal[string] for ptr and watches user
// edits back into *ptr for the lifetime of the enclosing component.
func (a *App) wireString(ptr *string) *gui.Signal[string] {
	sig := a.strSig(ptr)
	gui.Watch(sig.Get, func(v, _ string) {
		*ptr = v
	})
	return sig
}

// wireBool returns a persistent *gui.Signal[bool] for ptr and watches user
// toggles/dismissals back into *ptr.
func (a *App) wireBool(ptr *bool) *gui.Signal[bool] {
	sig := a.boolSig(ptr)
	gui.Watch(sig.Get, func(v, _ bool) {
		*ptr = v
	})
	return sig
}

// wireFloat64 returns a persistent *gui.Signal[float64] for ptr and watches
// slider changes back into *ptr.
func (a *App) wireFloat64(ptr *float64) *gui.Signal[float64] {
	sig := a.f64Sig(ptr)
	gui.Watch(sig.Get, func(v, _ float64) {
		*ptr = v
	})
	return sig
}

// wireInt returns a persistent *gui.Signal[int] for ptr and watches updates
// back into *ptr.
func (a *App) wireInt(ptr *int) *gui.Signal[int] {
	sig := a.intSig(ptr)
	gui.Watch(sig.Get, func(v, _ int) {
		*ptr = v
	})
	return sig
}

// paintText draws a single unwrapped line of text at (x, y) using MyGo 1.0's
// ShapeText + Painter.Text API.
func paintText(p *gui.Painter, x, y float32, str string, size float32, col style.Color) {
	if str == "" {
		return
	}
	if size < 1 {
		size = 1
	}
	l := p.ShapeText(str, style.FontSize(size), 0)
	p.Text(l, x, y, col)
}

// paintWrappedText draws wrapped multiline text at (x, y) constrained to maxW.
func paintWrappedText(p *gui.Painter, x, y, maxW float32, str string, size float32, col style.Color) {
	if str == "" {
		return
	}
	if size < 1 {
		size = 1
	}
	if maxW < 4 {
		maxW = 4
	}
	l := p.ShapeText(str, style.FontSize(size), maxW)
	p.Text(l, x, y, col)
}
