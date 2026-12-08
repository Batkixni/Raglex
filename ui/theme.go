package ui

import (
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

// Arc UI 4-step border radius scale (from foundation.css & design.md §3).
const (
	radiusControl float32 = 12
	radiusPanel   float32 = 16
	radiusSurface float32 = 20
	radiusPill    float32 = 9999
)

// cubicBezier matches CSS cubic-bezier(x1, y1, x2, y2) with Newton-Raphson solving.
func cubicBezier(x1, y1, x2, y2 float64) gui.Easing {
	return func(t float32) float32 {
		if t <= 0 {
			return 0
		}
		if t >= 1 {
			return 1
		}
		x := float64(t)
		u := x
		for range 6 {
			cx := 3*(1-u)*(1-u)*u*x1 + 3*(1-u)*u*u*x2 + u*u*u
			dx := 3*(1-u)*(1-u)*x1 + 6*(1-u)*u*(x2-x1) + 3*u*u*(1-x2)
			if math.Abs(dx) < 1e-6 {
				break
			}
			u -= (cx - x) / dx
			if u < 0 {
				u = 0
			} else if u > 1 {
				u = 1
			}
		}
		y := 3*(1-u)*(1-u)*u*y1 + 3*(1-u)*u*u*y2 + u*u*u
		return float32(y)
	}
}

// Exact Arc UI motion tokens from motion-tokens.ts.
var (
	easeArcEnter    = cubicBezier(0.16, 1, 0.3, 1)
	easeArcStandard = cubicBezier(0.22, 1, 0.36, 1)
	easeArcExit     = cubicBezier(0.7, 0, 0.84, 0)

	// Presses, active scale, immediate tactile feedback.
	springResponsive = gui.Animation{
		Spring: gui.SpringOptions{Stiffness: 520, Damping: 44},
	}
	// Card hover lifts & image hover zoom.
	springGentle = gui.Animation{
		Spring: gui.SpringOptions{Stiffness: 340, Damping: 34},
	}
	// Toggles, thumbs, small indicators — critically damped, zero bounce.
	springSnappy = gui.Animation{
		Spring: gui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0},
	}
	// Panels, height changes, collapse/expand shifts — critically damped, zero bounce.
	springSmooth = gui.Animation{
		Spring: gui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0},
	}
	// Sidebar & inspector slide open/close — brisk, critically damped, zero bounce.
	springSidebar = gui.Animation{
		Spring: gui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0},
	}
	// Shared-layout highlights & pill morphs — critically damped, zero bounce.
	springMorph = gui.Animation{
		Spring: gui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0},
	}

	animFast = gui.Animation{
		Duration: 160 * time.Millisecond,
		Ease:     easeArcStandard,
	}
	animCardFade = gui.Animation{
		Duration: 220 * time.Millisecond,
		Ease:     easeArcEnter,
	}
	animStandard = gui.Animation{
		Duration: 240 * time.Millisecond,
		Ease:     easeArcEnter,
	}
)

const (
	arcStaggerItem = 35 * time.Millisecond
	arcBlurSoft    = float32(4)
	arcBlurCard    = float32(5)
)

// palette is a pure achromatic monochrome system (zero blue, zero glare/rims),
// directly matching Arc UI foundation.css neutral surfaces.
type palette struct {
	canvas         style.Color // --background: #FFFFFF / #111111
	surface        style.Color // --surface: #F4F4F5 / #18181B
	surfaceRaised  style.Color // --surface-raised: #FFFFFF / #1F1F23
	surfaceMuted   style.Color // --surface-muted: #E4E4E7 / #27272A
	surfaceActive  style.Color // subtle pressed / selected neutral surface
	ink            style.Color // --foreground: #18181B / #FAFAFA
	inkSecondary   style.Color // --text-secondary: #71717A / #A1A1AA
	inkMuted       style.Color // --text-muted: #A1A1AA / #71717A
	inkFaint       style.Color // quietest hint text
	controlOn      style.Color // --control-on: #18181B / #EDEDED
	controlGlyph   style.Color // --control-glyph: #FFFFFF / #18181B
	pillTrack      style.Color // segmented control / tabs track
	pillActive     style.Color // active gliding pill surface
	danger         style.Color // muted rose for destructive actions / missing only
	shadowResting  style.Color // --shadow-resting
	shadowRaised   style.Color // --shadow-raised
	shadowFloating style.Color // --shadow-floating
	paper          style.Color // moodboard canvas paper
	paperInk       style.Color // moodboard default ink
	paperGrid      style.Color // moodboard subtle dot grid
}

// themeOverrides lets users pick a built-in studio preset or customize
// canvas, surface, accent, and text colors in Preferences.
type themeOverrides struct {
	preset     string
	canvas     string
	surface    string
	accent     string
	text       string
	glass      bool
	glassAlpha float32
}

type themePresetSpec struct {
	id      string
	dark    bool
	canvas  string
	surface string
	accent  string
	text    string
}

var themePresets = []themePresetSpec{
	{id: "", dark: true, canvas: "#111111", surface: "#18181B", accent: "#EDEDED", text: "#FAFAFA"},
	{id: "graphite", dark: true, canvas: "#18191C", surface: "#222428", accent: "#E4E4E7", text: "#F4F5F7"},
	{id: "warm", dark: false, canvas: "#F6F3EE", surface: "#EDE8DF", accent: "#1F1B17", text: "#1F1B17"},
	{id: "midnight", dark: true, canvas: "#090A0D", surface: "#12141A", accent: "#FFFFFF", text: "#FAFAFA"},
	{id: "glass", dark: true, canvas: "#0C0C10", surface: "#18181E", accent: "#EDEDED", text: "#FAFAFA"},
}

func parseHexColor(s string) (style.Color, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return style.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return style.Color{}, false
	}
	return style.RGBA(
		uint8((v>>16)&0xFF),
		uint8((v>>8)&0xFF),
		uint8(v&0xFF),
		1,
	), true
}

func mixColor(a, b style.Color, t float32) style.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	lerp := func(x, y uint8) uint8 {
		v := float32(x)*(1-t) + float32(y)*t
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return style.RGBA(lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), 1)
}

func colorLuminance(c style.Color) float32 {
	return (0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)) / 255
}

func makeThemeWithOverrides(dark bool, ov themeOverrides) (*gui.Theme, palette, bool) {
	if ov.preset != "" && ov.preset != "custom" {
		for _, pr := range themePresets {
			if pr.id == ov.preset {
				dark = pr.dark
				if ov.canvas == "" {
					ov.canvas = pr.canvas
				}
				if ov.surface == "" {
					ov.surface = pr.surface
				}
				if ov.accent == "" {
					ov.accent = pr.accent
				}
				if ov.text == "" {
					ov.text = pr.text
				}
				break
			}
		}
	}
	if c, ok := parseHexColor(ov.canvas); ok {
		dark = colorLuminance(c) < 0.45
	}
	t, p := makeTheme(dark)
	hasCustom := false

	if c, ok := parseHexColor(ov.canvas); ok {
		hasCustom = true
		p.canvas = c
		t.Background = c
		if dark {
			p.paper = mixColor(c, style.Hex("#FFFFFF"), 0.03)
		} else {
			p.paper = mixColor(c, style.Hex("#000000"), 0.03)
		}
	}
	if c, ok := parseHexColor(ov.surface); ok {
		hasCustom = true
		p.surface = c
		t.Surface = c
		if dark {
			p.surfaceRaised = mixColor(c, style.Hex("#FFFFFF"), 0.05)
			p.surfaceMuted = mixColor(c, style.Hex("#FFFFFF"), 0.10)
			p.surfaceActive = mixColor(c, style.Hex("#FFFFFF"), 0.16)
			p.pillTrack = mixColor(p.canvas, c, 0.35)
			p.pillActive = mixColor(c, style.Hex("#FFFFFF"), 0.14)
		} else {
			p.surfaceRaised = mixColor(c, style.Hex("#FFFFFF"), 0.72)
			p.surfaceMuted = mixColor(c, style.Hex("#000000"), 0.07)
			p.surfaceActive = mixColor(c, style.Hex("#000000"), 0.13)
			p.pillTrack = mixColor(c, style.Hex("#000000"), 0.08)
			p.pillActive = style.Hex("#FFFFFF")
		}
		t.SurfaceHover = p.surfaceMuted
		t.SurfacePressed = p.surfaceActive
	}
	if c, ok := parseHexColor(ov.accent); ok {
		hasCustom = true
		p.controlOn = c
		if colorLuminance(c) > 0.56 {
			p.controlGlyph = style.Hex("#141416")
		} else {
			p.controlGlyph = style.Hex("#FFFFFF")
		}
		t.Accent = c
		t.AccentText = p.controlGlyph
		t.Inverse = c
		t.InverseText = p.controlGlyph
		if dark {
			t.AccentHover = mixColor(c, style.Hex("#FFFFFF"), 0.14)
			t.AccentPressed = mixColor(c, style.Hex("#000000"), 0.14)
		} else {
			t.AccentHover = mixColor(c, style.Hex("#000000"), 0.12)
			t.AccentPressed = mixColor(c, style.Hex("#000000"), 0.22)
		}
	}
	if c, ok := parseHexColor(ov.text); ok {
		hasCustom = true
		p.ink = c
		p.paperInk = c
		t.Text = c
		p.inkSecondary = mixColor(c, p.surface, 0.36)
		p.inkMuted = mixColor(c, p.surface, 0.56)
		p.inkFaint = mixColor(c, p.surface, 0.70)
		t.TextMuted = p.inkSecondary
	}
	_ = hasCustom
	if ov.glass {
		alpha := ov.glassAlpha
		if alpha < 0.25 || alpha > 0.96 {
			alpha = 0.85
		}
		sideAlpha := alpha * 0.78
		if sideAlpha < 0.20 {
			sideAlpha = 0.20
		}
		p.canvas = style.RGBA(p.canvas.R, p.canvas.G, p.canvas.B, alpha)
		p.surface = style.RGBA(p.surface.R, p.surface.G, p.surface.B, sideAlpha)
		p.paper = style.RGBA(p.paper.R, p.paper.G, p.paper.B, alpha*0.88)
		t.Background = style.Transparent
		if dark {
			t.Surface = style.RGBA(255, 255, 255, 0.08)
			p.surfaceRaised = style.RGBA(255, 255, 255, 0.055)
			p.surfaceMuted = style.RGBA(255, 255, 255, 0.115)
			p.surfaceActive = style.RGBA(255, 255, 255, 0.175)
			p.pillTrack = style.RGBA(0, 0, 0, 0.28)
			p.pillActive = style.RGBA(255, 255, 255, 0.14)
		} else {
			t.Surface = style.RGBA(255, 255, 255, 0.48)
			p.surfaceRaised = style.RGBA(255, 255, 255, 0.56)
			p.surfaceMuted = style.RGBA(0, 0, 0, 0.065)
			p.surfaceActive = style.RGBA(0, 0, 0, 0.12)
			p.pillTrack = style.RGBA(0, 0, 0, 0.08)
			p.pillActive = style.RGBA(255, 255, 255, 0.76)
		}
		t.SurfaceHover = p.surfaceMuted
		t.SurfacePressed = p.surfaceActive
	}
	return t, p, dark
}

func makeTheme(dark bool) (*gui.Theme, palette) {
	if dark {
		t := &gui.Theme{
			Dark:           true,
			Background:     style.Hex("#111111"),
			Surface:        style.Hex("#18181B"),
			SurfaceHover:   style.Hex("#27272A"),
			SurfacePressed: style.Hex("#323236"),
			Border:         style.Transparent,
			Text:           style.Hex("#FAFAFA"),
			TextMuted:      style.Hex("#A1A1AA"),
			Accent:         style.Hex("#EDEDED"),
			AccentHover:    style.Hex("#FFFFFF"),
			AccentPressed:  style.Hex("#D4D4D8"),
			AccentText:     style.Hex("#141416"),
			Danger:         style.Hex("#E07A7A"),
			Warning:        style.Hex("#D4D4D8"),
			Success:        style.Hex("#D4D4D8"),
			Selection:      style.RGBA(255, 255, 255, 0.14),
			Focus:          style.Transparent,
			Inverse:        style.Hex("#EDEDED"),
			InverseText:    style.Hex("#141416"),
			Scrollbar:      style.RGBA(255, 255, 255, 0.16),
			ScrollbarWidth: 5,
			Radius:         radiusControl,
			Spacing:        4,
			FontSize:       13,
		}
		p := palette{
			canvas:         style.Hex("#111111"),
			surface:        style.Hex("#18181B"),
			surfaceRaised:  style.Hex("#1F1F23"),
			surfaceMuted:   style.Hex("#27272A"),
			surfaceActive:  style.Hex("#323236"),
			ink:            style.Hex("#FAFAFA"),
			inkSecondary:   style.Hex("#A1A1AA"),
			inkMuted:       style.Hex("#71717A"),
			inkFaint:       style.Hex("#52525B"),
			controlOn:      style.Hex("#EDEDED"),
			controlGlyph:   style.Hex("#141416"),
			pillTrack:      style.Hex("#141417"),
			pillActive:     style.Hex("#2C2C31"),
			danger:         style.Hex("#E07A7A"),
			shadowResting:  style.RGBA(0, 0, 0, 0.18),
			shadowRaised:   style.RGBA(0, 0, 0, 0.24),
			shadowFloating: style.RGBA(0, 0, 0, 0.38),
			paper:          style.Hex("#141416"),
			paperInk:       style.Hex("#EDEDED"),
			paperGrid:      style.RGBA(255, 255, 255, 0.06),
		}
		return t, p
	}

	t := &gui.Theme{
		Dark:           false,
		Background:     style.Hex("#FFFFFF"),
		Surface:        style.Hex("#F4F4F5"),
		SurfaceHover:   style.Hex("#E4E4E7"),
		SurfacePressed: style.Hex("#D4D4D8"),
		Border:         style.Transparent,
		Text:           style.Hex("#18181B"),
		TextMuted:      style.Hex("#71717A"),
		Accent:         style.Hex("#18181B"),
		AccentHover:    style.Hex("#27272A"),
		AccentPressed:  style.Hex("#09090B"),
		AccentText:     style.Hex("#FFFFFF"),
		Danger:         style.Hex("#B91C1C"),
		Warning:        style.Hex("#71717A"),
		Success:        style.Hex("#18181B"),
		Selection:      style.RGBA(24, 24, 27, 0.12),
		Focus:          style.Transparent,
		Inverse:        style.Hex("#18181B"),
		InverseText:    style.Hex("#FFFFFF"),
		Scrollbar:      style.RGBA(0, 0, 0, 0.15),
		ScrollbarWidth: 5,
		Radius:         radiusControl,
		Spacing:        4,
		FontSize:       13,
	}
	p := palette{
		canvas:         style.Hex("#FFFFFF"),
		surface:        style.Hex("#F4F4F5"),
		surfaceRaised:  style.Hex("#FFFFFF"),
		surfaceMuted:   style.Hex("#E4E4E7"),
		surfaceActive:  style.Hex("#D4D4D8"),
		ink:            style.Hex("#18181B"),
		inkSecondary:   style.Hex("#71717A"),
		inkMuted:       style.Hex("#A1A1AA"),
		inkFaint:       style.Hex("#C4C4CC"),
		controlOn:      style.Hex("#18181B"),
		controlGlyph:   style.Hex("#FFFFFF"),
		pillTrack:      style.Hex("#E4E4E7"),
		pillActive:     style.Hex("#FFFFFF"),
		danger:         style.Hex("#B91C1C"),
		shadowResting:  style.RGBA(0, 0, 0, 0.035),
		shadowRaised:   style.RGBA(0, 0, 0, 0.065),
		shadowFloating: style.RGBA(0, 0, 0, 0.11),
		paper:          style.Hex("#F5F5F4"),
		paperInk:       style.Hex("#18181B"),
		paperGrid:      style.RGBA(0, 0, 0, 0.06),
	}
	return t, p
}

// applyBlurReveal runs Arc UI's soft entrance reveal (opacity 0->1, y 6px->0px)
// using native MyGo 1.0 Enter + Transition attributes.
func applyBlurReveal(e gui.Element, _ any, delay time.Duration) {
	anim := animStandard
	anim.Delay = delay
	e.Style(
		style.Enter(style.Opacity(0), style.Y(6)),
		gui.Animate(&gui.Transition{Animation: anim, Opacity: true, Pose: true}),
	)
}

// applyCardBlurFade runs staggered in-place card fade-in with zero vertical jump.
func applyCardBlurFade(e gui.Element, _ any, delay time.Duration) {
	anim := animCardFade
	anim.Delay = delay
	e.Style(
		style.Enter(style.Opacity(0)),
		gui.Animate(&gui.Transition{Animation: anim, Opacity: true}),
	)
}

// applyPanelSwitch runs a smooth directional panel entrance glide.
func applyPanelSwitch(e gui.Element, _ any, dx, dy float32) {
	e.Style(
		style.Enter(style.Opacity(0), style.X(dx), style.Y(dy)),
		gui.Animate(&gui.Transition{Animation: springSmooth, Opacity: true, Pose: true}),
	)
}

type glidingPillMatch string

// glidingPillBg paints an Arc UI shared-layout active selection pill strictly
// behind the active button's icon & text using MyGo 1.0's native Transition.Match
// (Magic Move). Switching active items glides the pill smoothly across rows/tabs.
func glidingPillBg(group string, radius float32, fill, shadow style.Color) {
	gui.Box().PassThrough(true).Style(
		style.Position(style.Absolute),
		style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
		style.Radius(radius),
		style.Background(fill),
		style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Color: shadow}),
		gui.Animate(&gui.Transition{
			Animation: springMorph,
			Match:     glidingPillMatch(group),
			Position:  true,
			Size:      true,
		}),
	)
}

// attachGlidingPill is retained for compatibility; callers render glidingPillBg
// as the first child of the active item so the gliding pill stays behind labels.
func attachGlidingPill(_ gui.Element, _ gui.Element, _ bool, _ float32, _, _ style.Color) {}

const useMacChrome = runtime.GOOS == "darwin"

// macTrafficLightSpacer reserves exact horizontal clearance for macOS's native
// top-left traffic light buttons when using mygo.TitleBarHidden.
func (a *App) macTrafficLightSpacer() bool {
	c := gui.Current()
	if !useMacChrome {
		return false
	}
	tb := c.TitleBar()
	if tb.Peek().Left <= 0 {
		return false
	}
	gui.Box().Key("mac-traffic-spacer").
		Style(
			style.Width(func() style.Length {
				w := tb.Get().Left - 12
				if w < 64 {
					w = 64
				}
				return style.Px(w)
			}),
			style.Height(20),
		).
		DragWindow()
	return true
}

// topRightChrome renders the top-right window controls slot on Windows/Linux.
func (a *App) topRightChrome() {
	if useMacChrome {
		return
	}
	gui.Box().Style(style.Width(1), style.Height(18), style.Background(a.pal.surfaceMuted))
	a.windowControls()
}

// windowControls renders integrated monochrome frameless window buttons
// (minimize, maximize/restore with Windows 11 Snap Layouts support, close).
func (a *App) windowControls() {
	maximized := a.win != nil && a.win.IsMaximized()

	gui.Row().Key("win-controls").Style(style.Gap(2), style.Align(style.Center)).Children(func() {
		// Minimize.
		gui.ButtonBase().Key("win-min").
			Style(
				style.Width(30), style.Height(28),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(8),
				style.Background(style.Transparent),
				style.TextColor(a.pal.inkSecondary),
				style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
				style.Pressed(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink)),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
			).
			Label(a.t("win.minimize")).
			Tooltip(a.t("win.minimize")).
			OnClick(func() {
				if a.win != nil {
					a.win.Minimize()
				}
			}).
			Children(func() {
				gui.Icon(iconMinimize).Style(style.Width(13), style.Height(13))
			})

		// Maximize / Restore (with Windows 11 Snap Layouts via MaximizeButton).
		maxTip := a.t("win.maximize")
		maxIcon := iconMaximize
		if maximized {
			maxTip = a.t("win.restore")
			maxIcon = iconRestore
		}
		gui.ButtonBase().Key("win-max").
			Style(
				style.Width(30), style.Height(28),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(8),
				style.Background(style.Transparent),
				style.TextColor(a.pal.inkSecondary),
				style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
				style.Pressed(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink)),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
			).
			Label(maxTip).
			Tooltip(maxTip).
			MaximizeButton().
			OnClick(func() {
				if a.win == nil {
					return
				}
				if a.win.IsMaximized() {
					a.win.Unmaximize()
				} else {
					a.win.Maximize()
				}
				a.bumpUI()
			}).
			Children(func() {
				gui.Icon(maxIcon).Style(style.Width(12), style.Height(12))
			})

		// Close.
		closeHoverBg := style.RGBA(185, 28, 28, 0.14)
		if a.dark {
			closeHoverBg = style.RGBA(224, 122, 122, 0.22)
		}
		gui.ButtonBase().Key("win-close").
			Style(
				style.Width(30), style.Height(28),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(8),
				style.Background(style.Transparent),
				style.TextColor(a.pal.inkSecondary),
				style.Hover(style.Background(closeHoverBg), style.TextColor(a.pal.danger)),
				style.Pressed(style.Background(closeHoverBg), style.TextColor(a.pal.danger)),
				gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
			).
			Label(a.t("win.close")).
			Tooltip(a.t("win.close")).
			OnClick(func() {
				if a.win != nil {
					a.win.Close()
				}
			}).
			Children(func() {
				gui.Icon(iconX).Style(style.Width(13), style.Height(13))
			})
	})
}

// macSidebarHeaderUtilities renders Account and Preferences (plus Help) in the
// top-right corner of the left sidebar header on macOS.
func (a *App) macSidebarHeaderUtilities() {
	gui.Row().Key("mac-sb-utilities").Style(style.Gap(2), style.Align(style.Center)).Children(func() {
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
	})
}

// arcButton is a frameless monochrome Arc button with critically damped press scale.
func (a *App) arcButton(key, label string, primary bool) gui.Element {
	baseBg := a.pal.surfaceMuted
	baseFg := a.pal.ink
	hoverBg := a.pal.surfaceActive
	pressBg := a.pal.surfaceActive
	if primary {
		baseBg = a.pal.controlOn
		baseFg = a.pal.controlGlyph
		hoverBg = style.Palette.AccentHover
		pressBg = a.pal.controlOn
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Padding(8, 14),
			style.Radius(radiusControl),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(baseBg),
			style.TextColor(baseFg),
			style.Hover(style.Background(hoverBg)),
			style.Pressed(style.Background(pressBg), style.Scale(0.97)),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
		)
	btn.Children(func() {
		gui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
	})
	return btn
}

// arcDangerButton is a frameless destructive action button for irreversible deletes.
func (a *App) arcDangerButton(key, label string) gui.Element {
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Padding(8, 14),
			style.Radius(radiusControl),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(a.pal.danger),
			style.TextColor(style.Hex("#FFFFFF")),
			style.Hover(style.Background(style.Hex("#DC2626"))),
			style.Pressed(style.Background(style.Hex("#B91C1C")), style.Scale(0.97)),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
		)
	btn.Children(func() {
		gui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
	})
	return btn
}

// iconButton is a frameless circular monochrome icon button.
func (a *App) iconButton(key string, icon *gui.SVG, tip string, active bool) gui.Element {
	baseBg := style.Transparent
	baseFg := a.pal.inkSecondary
	if active {
		baseBg = a.pal.surfaceMuted
		baseFg = a.pal.ink
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Width(32), style.Height(32),
			style.Align(style.Center), style.Justify(style.Center),
			style.Radius(radiusPill),
			style.Background(baseBg),
			style.TextColor(baseFg),
			style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink)),
			style.Pressed(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink), style.Scale(0.94)),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
		).
		Label(tip).
		Tooltip(tip)
	btn.Children(func() {
		gui.Icon(icon).Style(style.Width(15), style.Height(15))
	})
	return btn
}

// toolButton is a frameless monochrome toolbar action with tactile spring press.
func (a *App) toolButton(key string, icon *gui.SVG, label string, active bool) gui.Element {
	baseBg := style.Transparent
	baseFg := a.pal.inkSecondary
	hoverAttr := style.Hover(style.Background(a.pal.surfaceMuted), style.TextColor(a.pal.ink))
	pressAttr := style.Pressed(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink), style.Scale(0.97))
	if active {
		baseBg = a.pal.controlOn
		baseFg = a.pal.controlGlyph
		hoverAttr = style.Hover(style.Background(a.pal.controlOn))
		pressAttr = style.Pressed(style.Scale(0.97))
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Padding(6, 12),
			style.Gap(6),
			style.Radius(radiusControl),
			style.Align(style.Center),
			style.Background(baseBg),
			style.TextColor(baseFg),
			hoverAttr,
			pressAttr,
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
		)
	btn.Children(func() {
		if icon != nil {
			gui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		if label != "" {
			gui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
		}
	})
	return btn
}

// arcPillTabs renders an Arc UI segmented tab track.
func (a *App) arcPillTabs(group string, selected int, labels []string, onSelect func(int)) {
	track := gui.Row().Key("track-"+group).
		Style(style.Padding(3), style.Gap(2), style.Radius(radiusControl), style.Background(a.pal.pillTrack), style.Align(style.Center))
	var activeBtn gui.Element
	var hasActive bool
	track.Children(func() {
		for i, lbl := range labels {
			idx := i
			active := selected == idx
			baseFg := a.pal.inkSecondary
			if active {
				baseFg = a.pal.ink
			}
			btn := gui.ButtonBase().Key(fmt.Sprintf("%s-%d", group, idx)).
				Style(
					style.Padding(5, 12),
					style.Radius(radiusControl-3),
					style.Align(style.Center),
					style.TextColor(baseFg),
					style.Hover(style.TextColor(a.pal.ink)),
					gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
				).
				OnClick(func() {
					onSelect(idx)
					a.bumpUI()
				})
			btn.Children(func() {
				if active {
					glidingPillBg("pill-"+group, radiusControl-3, a.pal.pillActive, a.pal.shadowResting)
				}
				gui.Text(lbl).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
			})
			if active {
				activeBtn = btn
				hasActive = true
			}
		}
	})
	attachGlidingPill(track, activeBtn, hasActive, radiusControl-3, a.pal.pillActive, a.pal.shadowResting)
}

// arcPillTabsWithIcons is arcPillTabs with leading SVG icons.
func (a *App) arcPillTabsWithIcons(group string, selected int, items []struct {
	icon  *gui.SVG
	label string
}, onSelect func(int)) {
	track := gui.Row().Key("track-"+group).
		Style(style.Padding(3), style.Gap(2), style.Radius(radiusControl), style.Background(a.pal.pillTrack), style.Align(style.Center))
	var activeBtn gui.Element
	var hasActive bool
	track.Children(func() {
		for i, it := range items {
			idx := i
			item := it
			active := selected == idx
			baseFg := a.pal.inkSecondary
			if active {
				baseFg = a.pal.ink
			}
			btn := gui.ButtonBase().Key(fmt.Sprintf("%s-%d", group, idx)).
				Style(
					style.Padding(5, 12),
					style.Gap(6),
					style.Radius(radiusControl-3),
					style.Align(style.Center),
					style.TextColor(baseFg),
					style.Hover(style.TextColor(a.pal.ink)),
					gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
				).
				OnClick(func() {
					onSelect(idx)
					a.bumpUI()
				})
			btn.Children(func() {
				if active {
					glidingPillBg("pill-"+group, radiusControl-3, a.pal.pillActive, a.pal.shadowResting)
				}
				if item.icon != nil {
					gui.Icon(item.icon).Style(style.Width(14), style.Height(14))
				}
				gui.Text(item.label).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
			})
			if active {
				activeBtn = btn
				hasActive = true
			}
		}
	})
	attachGlidingPill(track, activeBtn, hasActive, radiusControl-3, a.pal.pillActive, a.pal.shadowResting)
}

// arcSwitch renders an Arc UI monochrome toggle switch following foundation.css:
// thumb glides with springSnappy (260ms, zero bounce) via reactive signal.
func (a *App) arcSwitch(key string, val *bool, onChange func()) gui.Element {
	sig := a.wireBool(val)
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Width(40), style.Height(22),
			style.Padding(3),
			style.Radius(radiusPill),
			style.Justify(style.Start),
			style.Align(style.Center),
			style.Background(func() style.Color {
				if sig.Get() {
					return a.pal.controlOn
				}
				return a.pal.surfaceActive
			}),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true}),
		).
		OnClick(func() {
			next := !sig.Peek()
			*val = next
			sig.Set(next)
			if onChange != nil {
				onChange()
			}
			a.bumpUI()
		})
	btn.Children(func() {
		gui.Box().
			Style(
				style.Width(16), style.Height(16),
				style.Radius(radiusPill),
				style.Background(func() style.Color {
					if sig.Get() {
						return a.pal.controlGlyph
					}
					if !a.dark {
						return style.Hex("#FFFFFF")
					}
					return a.pal.inkSecondary
				}),
				style.X(func() float32 {
					if sig.Get() {
						return 18
					}
					return 0
				}),
				style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Color: a.pal.shadowResting}),
				gui.Animate(&gui.Transition{Animation: springSnappy, Colors: true, Pose: true}),
			)
	})
	return btn
}

// tagChip renders a pure monochrome Arc pill chip.
func (a *App) tagChip(key, label string, active bool) gui.Element {
	baseBg := a.pal.surfaceMuted
	baseFg := a.pal.inkSecondary
	hoverAttr := style.Hover(style.Background(a.pal.surfaceActive), style.TextColor(a.pal.ink))
	if active {
		baseBg = a.pal.controlOn
		baseFg = a.pal.controlGlyph
		hoverAttr = style.Hover(style.Background(a.pal.controlOn))
	}
	btn := gui.ButtonBase().Key(key).
		Style(
			style.Padding(5, 11),
			style.Gap(5),
			style.Radius(radiusPill),
			style.Align(style.Center),
			style.Background(baseBg),
			style.TextColor(baseFg),
			hoverAttr,
			style.Pressed(style.Scale(0.96)),
			gui.Animate(&gui.Transition{Animation: animFast, Colors: true, Pose: true}),
		)
	btn.Children(func() {
		if active {
			gui.Icon(iconCheck).Style(style.Width(11), style.Height(11))
		}
		gui.Text(label).Style(style.FontSize(12), style.SingleLine(true))
	})
	return btn
}

// pillBadge renders a quiet frameless monochrome capsule.
func (a *App) pillBadge(text string, fg, bg style.Color) {
	gui.Box().Style(style.Padding(3, 8), style.Radius(radiusPill), style.Background(bg)).Children(func() {
		gui.Text(text).Style(style.FontSize(10), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
	})
}

func (a *App) sectionLabel(text string) {
	gui.Text(text).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(a.pal.inkMuted), style.LetterSpacing(0.4))
}

func (a *App) metaRow(label, value string) {
	gui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		gui.Text(label).Style(style.Width(72), style.FontSize(12), style.TextColor(a.pal.inkMuted), style.SingleLine(true))
		gui.Text(value).Style(style.Grow(1), style.FontSize(12), style.TextColor(a.pal.ink), style.SingleLine(true))
	})
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}

func aspectRatioLabel(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	a, b := w, h
	for b != 0 {
		a, b = b, a%b
	}
	rw, rh := w/a, h/a
	if rw > 32 || rh > 32 {
		return fmt.Sprintf("%.2f:1", float64(w)/float64(h))
	}
	return fmt.Sprintf("%d:%d", rw, rh)
}

// chromeHairline returns a crisp 1px edge-to-edge panel separator color.
func (a *App) chromeHairline() style.Color {
	if a.glassActive {
		if a.dark {
			return style.RGBA(255, 255, 255, 0.11)
		}
		return style.RGBA(0, 0, 0, 0.10)
	}
	if a.dark {
		return style.RGBA(255, 255, 255, 0.08)
	}
	return style.RGBA(0, 0, 0, 0.09)
}

// popoverSurface returns a crisp, solid backdrop for floating menus, popovers,
// and modals so overlay text stays razor-legible even in Frosted Glass mode.
func (a *App) popoverSurface() style.Color {
	if !a.glassActive {
		return a.pal.surfaceRaised
	}
	if a.dark {
		return style.Hex("#18181D")
	}
	return style.Hex("#FFFFFF")
}

// paintCheckerboard draws a neutral transparency grid inside r.
func (a *App) paintCheckerboard(p *gui.Painter, r gui.Rect, cell float32) {
	if cell < 4 {
		cell = 10
	}
	c1 := style.Hex("#323238")
	c2 := style.Hex("#242429")
	if !a.dark {
		c1 = style.Hex("#EAEAEF")
		c2 = style.Hex("#D4D4DC")
	}
	p.Fill(r, c2, 0)
	for y := r.Y; y < r.Y+r.H; y += cell {
		row := int((y - r.Y) / cell)
		h := cell
		if y+h > r.Y+r.H {
			h = r.Y + r.H - y
		}
		for x := r.X; x < r.X+r.W; x += cell {
			col := int((x - r.X) / cell)
			if (row+col)%2 != 0 {
				continue
			}
			w := cell
			if x+w > r.X+r.W {
				w = r.X + r.W - x
			}
			p.Fill(gui.Rect{X: x, Y: y, W: w, H: h}, c1, 0)
		}
	}
}

// thumbBgSolidColor returns the solid fill for a non-checker thumbnail background.
func (a *App) thumbBgSolidColor() (style.Color, bool) {
	switch a.thumbBg {
	case "black":
		return style.Hex("#09090B"), true
	case "gray":
		return style.Hex("#6B7280"), true
	case "white":
		return style.Hex("#F4F4F5"), true
	default:
		return style.Transparent, false
	}
}

// applyThumbBg styles an image container element according to the global
// Thumbnail Background preference ("", "black", "gray", "white", "checker").
func (a *App) applyThumbBg(el gui.Element, fallback style.Color, cell float32) {
	if a.thumbBg == "checker" {
		el.Draw(func(p *gui.Painter, r gui.Rect) {
			a.paintCheckerboard(p, r, cell)
		})
		return
	}
	if col, ok := a.thumbBgSolidColor(); ok {
		el.Style(style.Background(col))
		return
	}
	el.Style(style.Background(fallback))
}

// setThumbBg updates the global thumbnail background and refreshes any
// alpha-capable assets whose cached thumbnail was an opaque JPEG.
func (a *App) setThumbBg(mode string) {
	if a.thumbBg == mode {
		return
	}
	a.thumbBg = mode
	a.syncConfigFromState()
	if mode != "" {
		for _, asset := range a.allAssets {
			if hasAlphaFormat(asset.Mime, asset.Path) && strings.HasSuffix(strings.ToLower(asset.ThumbnailPath), ".jpg") {
				delete(a.bitmaps, asset.ID)
				a.dropBitmapSignal(asset.ID)
				delete(a.bitmapPaths, asset.ID)
			}
		}
	}
	a.bumpLib()
	a.bumpProj()
}

func hasAlphaFormat(mime, path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".webp", ".gif", ".ico", ".svg", ".psd", ".psb", ".tga", ".tif", ".tiff":
		return true
	}
	low := strings.ToLower(mime)
	return strings.Contains(low, "png") || strings.Contains(low, "webp") || strings.Contains(low, "svg") || strings.Contains(low, "photoshop") || strings.Contains(low, "gif")
}

func normalizeWebURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return s
	}
	if strings.Contains(s, ".") && !strings.ContainsAny(s, " \t\r\n") {
		return "https://" + s
	}
	return ""
}

func shortWebHost(raw string) string {
	u, err := url.Parse(normalizeWebURL(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
}
