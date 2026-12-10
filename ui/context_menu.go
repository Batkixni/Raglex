package ui

import (
	s "github.com/egoist/mygo/style"
	gui "github.com/egoist/mygo/ui"
)

func (a *App) menuPanelStyle() s.Attr {
	return s.Of(
		s.MinWidth(224),
		s.Padding(5),
		s.Radius(12),
		s.Background(a.popoverSurface()),
		s.BorderWidth(1),
		s.BorderColor(a.chromeHairline()),
		s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 38, Color: a.pal.shadowFloating}),
	)
}

func (a *App) menuItemStyle() s.Attr {
	return s.Of(
		s.Padding(6, 10),
		s.Gap(8),
		s.Radius(7),
	)
}

// styleMenu applies our curated dark/light popover menu look to m.
func (a *App) styleMenu(m *gui.Menu) {
	m.Style(a.menuPanelStyle())
	m.ItemStyle(a.menuItemStyle())
}

func (a *App) popoverMenuBtnOpts() gui.PopoverMenuButtonOptions {
	return gui.PopoverMenuButtonOptions{
		Panel: a.menuPanelStyle(),
		Item:  a.menuItemStyle(),
	}
}

func (a *App) menuDangerHighlightColor() s.Color {
	if a.dark {
		return s.Hex("#B91C1C")
	}
	return s.Hex("#FCA5A5")
}

func (a *App) menuShortcutHighlightColor() s.Color {
	c := a.pal.controlGlyph
	return s.RGBA(c.R, c.G, c.B, 0.68)
}

// menuItem creates a sleek menu row with a left outline SVG icon, clean label,
// optional right-aligned muted keyboard shortcut hint, and optional danger tinting.
func (a *App) menuItem(m *gui.Menu, icon *gui.SVG, label, shortcut string, danger bool) *gui.MenuItem {
	it := m.Item(label)
	if danger {
		it.Danger()
	}
	it.Content(func(x gui.MenuItemContent) {
		gui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			if icon != nil {
				gui.Icon(icon).Style(
					s.Width(14),
					s.Height(14),
					s.TextColor(func() s.Color {
						if x.Highlighted.Get() {
							if danger {
								return a.menuDangerHighlightColor()
							}
							return a.pal.controlGlyph
						}
						if danger {
							return a.pal.danger
						}
						return a.pal.inkSecondary
					}),
				)
			}
			gui.Text(label).Style(
				s.FontSize(12.5),
				s.TextColor(func() s.Color {
					if x.Disabled {
						return a.pal.inkMuted
					}
					if x.Highlighted.Get() {
						if danger {
							return a.menuDangerHighlightColor()
						}
						return a.pal.controlGlyph
					}
					if danger {
						return a.pal.danger
					}
					return a.pal.ink
				}),
				s.SingleLine(true),
				s.Grow(1),
			)
			if shortcut != "" {
				gui.Text(shortcut).Style(
					s.FontSize(11),
					s.TextColor(func() s.Color {
						if x.Highlighted.Get() {
							return a.menuShortcutHighlightColor()
						}
						return a.pal.inkMuted
					}),
					s.SingleLine(true),
				)
			}
		})
	})
	return it
}

// menuSub creates a sleek submenu trigger row with a left outline SVG icon and
// crisp label while retaining MyGo's native submenu hover aim-grace & chevron.
func (a *App) menuSub(m *gui.Menu, icon *gui.SVG, label string, build func(sm *gui.Menu)) *gui.MenuItem {
	it := m.Submenu(label, func(sm *gui.Menu) {
		a.styleMenu(sm)
		build(sm)
	})
	it.Content(func(x gui.MenuItemContent) {
		gui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			if icon != nil {
				gui.Icon(icon).Style(
					s.Width(14),
					s.Height(14),
					s.TextColor(func() s.Color {
						if x.Highlighted.Get() {
							return a.pal.controlGlyph
						}
						return a.pal.inkSecondary
					}),
				)
			}
			gui.Text(label).Style(
				s.FontSize(12.5),
				s.TextColor(func() s.Color {
					if x.Highlighted.Get() {
						return a.pal.controlGlyph
					}
					return a.pal.ink
				}),
				s.SingleLine(true),
				s.Grow(1),
			)
		})
	})
	return it
}

// menuRadio creates a clean radio-selectable menu row with an active check dot
// and high-contrast highlighted foreground text.
func (a *App) menuRadio(m *gui.Menu, label string, checked bool) *gui.MenuItem {
	it := m.Item(label).Radio(checked)
	it.Content(func(x gui.MenuItemContent) {
		gui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			weight := s.Regular
			if checked {
				weight = s.Bold
			}
			gui.Text(label).Style(
				s.FontSize(12.5),
				s.FontWeight(weight),
				s.TextColor(func() s.Color {
					if x.Highlighted.Get() {
						return a.pal.controlGlyph
					}
					if checked {
						return a.pal.ink
					}
					return a.pal.inkSecondary
				}),
				s.SingleLine(true),
				s.Grow(1),
			)
		})
	})
	return it
}
