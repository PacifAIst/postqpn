// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"github.com/tailscale/walk"
	d "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
)

// The tray panel's own controls: Win32's buttons and checkboxes cannot be
// coloured for a dark window, so these are drawn (shapes from art.go,
// text by GDI) and handle the mouse and keyboard themselves: hover,
// pressed, disabled, keyboard focus (Tab), Space or Enter to activate.

// The rest of the palette (art.go has the shared part).
var (
	cHeader   = color.RGBA{0x0B, 0x3D, 0x5C, 0xFF} // the logo's navy
	cRaisedHi = color.RGBA{0x1D, 0x60, 0x87, 0xFF}
	cInk      = color.RGBA{0x06, 0x22, 0x33, 0xFF} // text on teal
	cIdle     = color.RGBA{0x5E, 0x7C, 0x8C, 0xFF} // not connected
	cDonate   = color.RGBA{0x17, 0x80, 0x4A, 0xFF}
	cDonateHi = color.RGBA{0x1E, 0x9A, 0x5A, 0xFF}
	cScanOK   = color.RGBA{0x74, 0xD9, 0x9F, 0xFF} // the security line
	cDimFill  = color.RGBA{0x12, 0x38, 0x4F, 0xFF} // disabled
	cDimText  = color.RGBA{0x5F, 0x83, 0x93, 0xFF}
	cDimOn    = color.RGBA{0x27, 0x73, 0x7D, 0xFF} // a switch that is on but locked (while connected)
	cLog      = color.RGBA{0x05, 0x1C, 0x2A, 0xFF} // the details box
)

func wc(c color.RGBA) walk.Color { return walk.RGB(c.R, c.G, c.B) }

// focusCues reports whether Windows shows focus rings in w's window now:
// not after a mouse click, yes once the keyboard (Tab) has been used,
// unless the user turned them on permanently (WM_QUERYUISTATE).
func focusCues(w walk.Window) bool {
	const wmQueryUIState, uisfHideFocus = 0x0129, 0x1
	return win.SendMessage(w.Handle(), wmQueryUIState, 0, 0)&uisfHideFocus == 0
}

func brush(c color.RGBA) d.SolidColorBrush { return d.SolidColorBrush{Color: wc(c)} }

// onBackground puts img (with transparent corners) on a solid colour.
func onBackground(img *image.RGBA, c color.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
	return out
}

// bitmaps keeps one control's rendered images, by state and size.
type bitmaps map[string]*walk.Bitmap

func (b bitmaps) get(key string, make func() *image.RGBA) *walk.Bitmap {
	if bmp, ok := b[key]; ok {
		return bmp
	}
	bmp, err := walk.NewBitmapFromImageForDPI(make(), 96)
	if err != nil {
		return nil
	}
	b[key] = bmp
	return bmp
}

// hoverable is a control that shows the mouse over it.
type hoverable interface{ setHover(bool) }

type pillKind int

const (
	kindPrimary   pillKind = iota // teal: the one main action
	kindSecondary                 // raised navy
	kindDonate                    // green
	kindQuiet                     // text only, for small actions (Forget, Show details)
)

// pill is a rounded button.
type pill struct {
	a        *app
	cw       *walk.CustomWidget
	text     string
	kind     pillKind
	bg       color.RGBA // what lies behind it
	square   bool       // 10 px corners instead of fully round ends
	hover    bool
	down     bool
	disabled bool
	onClick  func()
	cache    bitmaps
}

func newPill(a *app, text string, kind pillKind, bg color.RGBA, onClick func()) *pill {
	return &pill{a: a, text: text, kind: kind, bg: bg, onClick: onClick, cache: bitmaps{}}
}

func (p *pill) decl(min, max d.Size) d.CustomWidget {
	return d.CustomWidget{
		AssignTo:            &p.cw,
		MinSize:             min,
		MaxSize:             max,
		Style:               uint32(win.WS_TABSTOP),
		InvalidatesOnResize: true,
		PaintMode:           d.PaintBuffered,
		PaintPixels:         p.paint,
		OnMouseMove:         func(x, y int, b walk.MouseButton) { p.a.hoverOn(p) },
		OnMouseDown: func(x, y int, b walk.MouseButton) {
			if b == walk.LeftButton && !p.disabled {
				p.down = true
				p.cw.Invalidate()
			}
		},
		OnMouseUp: func(x, y int, b walk.MouseButton) {
			was := p.down
			p.down = false
			p.cw.Invalidate()
			r := p.cw.ClientBoundsPixels()
			if was && !p.disabled && x >= 0 && y >= 0 && x < r.Width && y < r.Height {
				p.onClick()
			}
		},
		OnKeyDown: func(k walk.Key) {
			switch {
			case k == walk.KeyEscape:
				p.a.slideOut()
			case (k == walk.KeySpace || k == walk.KeyReturn) && !p.disabled:
				p.onClick()
			}
		},
	}
}

func (p *pill) setHover(on bool) {
	if p.hover != on {
		p.hover = on
		p.cw.Invalidate()
	}
}

func (p *pill) setText(s string) {
	if p.text != s {
		p.text = s
		p.cw.Invalidate()
	}
}

func (p *pill) setKind(k pillKind) {
	if p.kind != k {
		p.kind = k
		p.cw.Invalidate()
	}
}

func (p *pill) colors() (fill, text color.RGBA) {
	if p.disabled {
		if p.kind == kindQuiet {
			return p.bg, cDimText
		}
		return cDimFill, cDimText
	}
	switch p.kind {
	case kindPrimary:
		switch {
		case p.down:
			return cTealLo, cInk
		case p.hover:
			return cTealHi, cInk
		}
		return teal, cInk
	case kindDonate:
		if p.hover || p.down {
			return cDonateHi, white
		}
		return cDonate, white
	case kindQuiet:
		if p.hover || p.down {
			return cRaised, cFoam
		}
		return p.bg, cMist
	}
	switch {
	case p.down:
		return cCard, cFoam
	case p.hover:
		return cRaisedHi, cFoam
	}
	return cRaised, cFoam
}

func (p *pill) paint(c *walk.Canvas, _ walk.Rectangle) error {
	b := p.cw.ClientBoundsPixels()
	if b.Width <= 0 || b.Height <= 0 {
		return nil
	}
	fill, text := p.colors()
	focus := p.cw.Focused() && !p.disabled && focusCues(p.cw)
	fw := 0.0
	if focus {
		fw = float64(p.cw.IntFrom96DPI(2))
	}
	radius := float64(b.Height) / 2
	if p.square {
		radius = float64(p.cw.IntFrom96DPI(10))
	}
	key := fmt.Sprintf("%dx%d %v %v %v %v", b.Width, b.Height, fill, p.bg, fw, radius)
	if bmp := p.cache.get(key, func() *image.RGBA { return pillImage(b.Width, b.Height, radius, p.bg, fill, cFoam, fw) }); bmp != nil {
		_ = c.DrawImageStretchedPixels(bmp, b)
	}
	win.SetBkMode(c.HDC(), win.TRANSPARENT)
	font := p.a.fontButton
	if p.kind == kindQuiet {
		font = p.a.fontSmall
	}
	return c.DrawTextPixels(p.text, font, wc(text), b, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
}

// toggle is a setting with a title, a one-line hint and a switch.
type toggle struct {
	a        *app
	cw       *walk.CustomWidget
	title    string
	hint     string
	on       bool
	hover    bool
	disabled bool
	onChange func(on bool) // after a flip by the user; may be nil
	cache    bitmaps
}

func newToggle(a *app, title, hint string, on bool, onChange func(bool)) *toggle {
	return &toggle{a: a, title: title, hint: hint, on: on, onChange: onChange, cache: bitmaps{}}
}

// set changes the switch without calling onChange (a revert after a
// failure, or the state read back from the system).
func (t *toggle) set(on bool) {
	if t.on != on {
		t.on = on
		t.cw.Invalidate()
	}
}

func (t *toggle) decl() d.CustomWidget {
	return d.CustomWidget{
		AssignTo:            &t.cw,
		MinSize:             d.Size{Height: 48},
		MaxSize:             d.Size{Height: 48},
		Style:               uint32(win.WS_TABSTOP),
		InvalidatesOnResize: true,
		PaintMode:           d.PaintBuffered,
		PaintPixels:         t.paint,
		OnMouseMove:         func(x, y int, b walk.MouseButton) { t.a.hoverOn(t) },
		OnMouseUp: func(x, y int, b walk.MouseButton) {
			if b == walk.LeftButton {
				t.flip()
			}
		},
		OnKeyDown: func(k walk.Key) {
			switch k {
			case walk.KeyEscape:
				t.a.slideOut()
			case walk.KeySpace, walk.KeyReturn:
				t.flip()
			}
		},
	}
}

func (t *toggle) flip() {
	if !t.disabled {
		t.on = !t.on
		t.cw.Invalidate()
		if t.onChange != nil {
			t.onChange(t.on)
		}
	}
}

func (t *toggle) setHover(on bool) {
	if t.hover != on {
		t.hover = on
		t.cw.Invalidate()
	}
}

func (t *toggle) setEnabled(on bool) {
	t.disabled = !on
	t.cw.SetEnabled(on)
	t.cw.Invalidate()
}

func (t *toggle) paint(c *walk.Canvas, _ walk.Rectangle) error {
	b := t.cw.ClientBoundsPixels()
	if b.Width <= 0 || b.Height <= 0 {
		return nil
	}
	bg := cCard
	if t.hover && !t.disabled {
		bg = cRaised
	}
	bgBrush, err := walk.NewSolidColorBrush(wc(bg))
	if err != nil {
		return err
	}
	defer bgBrush.Dispose()
	_ = c.FillRectanglePixels(bgBrush, b)

	sw, sh := t.cw.IntFrom96DPI(40), t.cw.IntFrom96DPI(22)
	pad := t.cw.IntFrom96DPI(8)
	track, knob := cOff, cMist
	if t.on {
		track, knob = cTealLo, cFoam
	}
	if t.disabled {
		track, knob = cDimFill, cDimText
		if t.on {
			track, knob = cDimOn, cMist // still reads as on
		}
	}
	key := fmt.Sprintf("%dx%d %v %v %v %v", sw, sh, bg, track, knob, t.on)
	sr := walk.Rectangle{X: b.Width - sw - pad, Y: (b.Height - sh) / 2, Width: sw, Height: sh}
	if bmp := t.cache.get(key, func() *image.RGBA { return switchImage(sw, sh, bg, track, knob, t.on) }); bmp != nil {
		_ = c.DrawImageStretchedPixels(bmp, sr)
	}
	if t.cw.Focused() && !t.disabled && focusCues(t.cw) {
		pen, err := walk.NewCosmeticPen(walk.PenSolid, wc(cFoam))
		if err == nil {
			_ = c.DrawRectanglePixels(pen, walk.Rectangle{X: 1, Y: 1, Width: b.Width - 2, Height: b.Height - 2})
			pen.Dispose()
		}
	}

	win.SetBkMode(c.HDC(), win.TRANSPARENT)
	titleC, hintC := cFoam, cMist
	if t.disabled {
		titleC, hintC = cDimText, cDimText
	}
	textW := b.Width - sw - 3*pad
	half := b.Height / 2
	_ = c.DrawTextPixels(t.title, t.a.fontBody, wc(titleC), walk.Rectangle{X: pad, Y: 0, Width: textW, Height: half + t.cw.IntFrom96DPI(2)}, walk.TextLeft|walk.TextBottom|walk.TextSingleLine|walk.TextEndEllipsis)
	return c.DrawTextPixels(t.hint, t.a.fontSmall, wc(hintC), walk.Rectangle{X: pad, Y: half + t.cw.IntFrom96DPI(1), Width: textW, Height: half}, walk.TextLeft|walk.TextTop|walk.TextSingleLine|walk.TextEndEllipsis)
}

// ring is the status mark: the logo's ring and dot, in the state's colour.
type ring struct {
	cw    *walk.CustomWidget
	color color.RGBA
	cache bitmaps
}

func (r *ring) decl(size int) d.CustomWidget {
	r.cache = bitmaps{}
	r.color = cIdle
	return d.CustomWidget{
		AssignTo:            &r.cw,
		MinSize:             d.Size{Width: size, Height: size},
		MaxSize:             d.Size{Width: size, Height: size},
		InvalidatesOnResize: true,
		PaintMode:           d.PaintBuffered,
		PaintPixels: func(c *walk.Canvas, _ walk.Rectangle) error {
			b := r.cw.ClientBoundsPixels()
			s := min(b.Width, b.Height)
			if s <= 0 {
				return nil
			}
			fillBounds(c, b, cCard)
			key := fmt.Sprintf("%d %v", s, r.color)
			if bmp := r.cache.get(key, func() *image.RGBA { return ringImage(s, cCard, r.color, r.color) }); bmp != nil {
				return c.DrawImageStretchedPixels(bmp, centred(b, s))
			}
			return nil
		},
	}
}

func (r *ring) set(c color.RGBA) {
	if r.color != c {
		r.color = c
		r.cw.Invalidate()
	}
}

// picture draws a fixed image (the logo) into its control's bounds.
type picture struct {
	cw    *walk.CustomWidget
	img   func(size int) *image.RGBA // may have transparent corners
	bg    color.RGBA
	cache bitmaps
}

func (p *picture) decl(size int) d.CustomWidget {
	p.cache = bitmaps{}
	return d.CustomWidget{
		AssignTo:            &p.cw,
		MinSize:             d.Size{Width: size, Height: size},
		MaxSize:             d.Size{Width: size, Height: size},
		InvalidatesOnResize: true,
		PaintMode:           d.PaintBuffered,
		PaintPixels: func(c *walk.Canvas, _ walk.Rectangle) error {
			b := p.cw.ClientBoundsPixels()
			s := min(b.Width, b.Height)
			if s <= 0 {
				return nil
			}
			fillBounds(c, b, p.bg)
			if bmp := p.cache.get(fmt.Sprint(s), func() *image.RGBA { return onBackground(p.img(s), p.bg) }); bmp != nil {
				return c.DrawImageStretchedPixels(bmp, centred(b, s))
			}
			return nil
		},
	}
}

// fillBounds paints a control's whole area: a buffered paint leaves what
// it does not draw black.
func fillBounds(c *walk.Canvas, b walk.Rectangle, col color.RGBA) {
	if br, err := walk.NewSolidColorBrush(wc(col)); err == nil {
		_ = c.FillRectanglePixels(br, b)
		br.Dispose()
	}
}

// centred is the s×s square in the middle of b.
func centred(b walk.Rectangle, s int) walk.Rectangle {
	return walk.Rectangle{X: (b.Width - s) / 2, Y: (b.Height - s) / 2, Width: s, Height: s}
}
