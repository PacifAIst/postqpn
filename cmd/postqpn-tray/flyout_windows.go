// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

// The window is a panel attached to the taskbar, next to the clock, like
// the system's own flyouts and other VPN apps: no title bar and no taskbar
// button; a click on the tray icon slides it in (a short slide with a
// fade), a click anywhere else slides it away. Windows 11 rounds its
// corners and gives it a shadow. With animations turned off in Windows,
// it appears and disappears without motion.

var (
	user32                     = windows.NewLazySystemDLL("user32.dll")
	procMonitorFromPoint       = user32.NewProc("MonitorFromPoint")
	procSetLayeredWindowAttrib = user32.NewProc("SetLayeredWindowAttributes")
)

const (
	panelWidth  = 360 // at 96 DPI
	panelHeight = 620
	slideFrames = 12
	slideStep   = 14 * time.Millisecond
)

// flyout turns the main window into the panel (once, after creation).
func (a *app) flyout() {
	hwnd := a.mw.Handle()
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	style &^= win.WS_CAPTION | win.WS_THICKFRAME | win.WS_SYSMENU | win.WS_MINIMIZEBOX | win.WS_MAXIMIZEBOX
	popup := uint32(win.WS_POPUP) // 0x80000000: the sign bit of the int32 style
	style |= int32(popup) | win.WS_CLIPCHILDREN
	win.SetWindowLong(hwnd, win.GWL_STYLE, style)
	ex := win.GetWindowLong(hwnd, win.GWL_EXSTYLE)
	win.SetWindowLong(hwnd, win.GWL_EXSTYLE, ex|win.WS_EX_TOOLWINDOW|win.WS_EX_LAYERED)
	setAlpha(hwnd, 255)
	// Windows 11: rounded corners (and with them the shadow) and a thin
	// border in the panel's colours. Earlier versions ignore both.
	corner := win.DWMWCP_ROUND
	win.DwmSetWindowAttribute(hwnd, win.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&corner), uint32(unsafe.Sizeof(corner)))
	border := uint32(cRaised.R) | uint32(cRaised.G)<<8 | uint32(cRaised.B)<<16 // COLORREF: 0x00BBGGRR
	win.DwmSetWindowAttribute(hwnd, win.DWMWA_BORDER_COLOR, unsafe.Pointer(&border), 4)
	win.SetWindowPos(hwnd, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_FRAMECHANGED|win.SWP_NOACTIVATE)
	// Focus rings hidden until the keyboard is used, as in dialogs: Tab
	// turns them on (the dialog manager clears the flag).
	const wmChangeUIState, uisSet, uisfHideFocus = 0x0127, 1, 1
	win.SendMessage(hwnd, wmChangeUIState, uisSet|uisfHideFocus<<16, 0)

	a.mw.Deactivating().Attach(func() {
		if a.shown && !a.animating && !a.quitting {
			a.lastAutoHide = time.Now()
			a.slideOut()
		}
	})
}

func setAlpha(hwnd win.HWND, alpha byte) {
	const lwaAlpha = 0x2
	procSetLayeredWindowAttrib.Call(uintptr(hwnd), 0, uintptr(alpha), lwaAlpha)
}

func animationsOn() bool {
	var on int32 = 1
	if !win.SystemParametersInfo(win.SPI_GETCLIENTAREAANIMATION, 0, unsafe.Pointer(&on), 0) {
		return true
	}
	return on != 0
}

// placement is where the panel goes on the monitor under the mouse (where
// the tray icon was clicked): in the corner next to the clock, inside the
// work area, and the direction it slides in from (towards the taskbar).
func (a *app) placement() (x, y, w, h, dx, dy int32) {
	var pt win.POINT
	win.GetCursorPos(&pt)
	packed := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
	mon, _, _ := procMonitorFromPoint.Call(packed, win.MONITOR_DEFAULTTONEAREST)
	var mi win.MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	win.GetMonitorInfo(win.HMONITOR(mon), &mi)
	work, full := mi.RcWork, mi.RcMonitor

	gap := int32(a.mw.IntFrom96DPI(12))
	w = int32(a.mw.IntFrom96DPI(panelWidth))
	h = min(int32(a.mw.IntFrom96DPI(panelHeight)), work.Bottom-work.Top-2*gap)
	x, y = work.Right-w-gap, work.Bottom-h-gap // taskbar at the bottom (the usual case)
	dx, dy = 0, 1
	switch {
	case work.Top > full.Top: // taskbar at the top
		y, dy = work.Top+gap, -1
	case work.Left > full.Left: // at the left
		x, dx, dy = work.Left+gap, -1, 0
	case work.Right < full.Right: // at the right
		dx, dy = 1, 0
	}
	return
}

func ease(t float64) float64 { // cubic ease-out
	t--
	return t*t*t + 1
}

// slideIn shows the panel next to the clock.
func (a *app) slideIn() {
	hwnd := a.mw.Handle()
	if a.shown {
		win.SetForegroundWindow(hwnd)
		return
	}
	if a.animating {
		return
	}
	x, y, w, h, dx, dy := a.placement()
	a.shown = true
	a.refresh()
	if !animationsOn() {
		win.SetWindowPos(hwnd, win.HWND_TOPMOST, x, y, w, h, 0)
		setAlpha(hwnd, 255)
		a.mw.Show()
		win.SetForegroundWindow(hwnd)
		return
	}
	dist := int32(a.mw.IntFrom96DPI(24))
	a.animating = true
	setAlpha(hwnd, 0)
	win.SetWindowPos(hwnd, win.HWND_TOPMOST, x+dx*dist, y+dy*dist, w, h, 0)
	a.mw.Show()
	win.SetForegroundWindow(hwnd)
	go func() {
		for i := 1; i <= slideFrames; i++ {
			time.Sleep(slideStep)
			t := ease(float64(i) / slideFrames)
			off := int32(float64(dist) * (1 - t))
			onUI(func() {
				win.SetWindowPos(hwnd, 0, x+dx*off, y+dy*off, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
				setAlpha(hwnd, byte(255*t))
			})
		}
		onUI(func() { a.animating = false })
	}()
}

// slideOut hides the panel (PostQPN keeps running next to the clock).
func (a *app) slideOut() {
	hwnd := a.mw.Handle()
	if !a.shown || a.animating {
		return
	}
	a.hoverOn(nil)
	if !animationsOn() {
		a.mw.Hide()
		a.shown = false
		return
	}
	var r win.RECT
	win.GetWindowRect(hwnd, &r)
	_, _, _, _, dx, dy := a.placement()
	dist := int32(a.mw.IntFrom96DPI(16))
	a.animating = true
	go func() {
		const frames = 8
		for i := 1; i <= frames; i++ {
			time.Sleep(slideStep)
			t := float64(i) / frames
			off := int32(float64(dist) * t * t)
			onUI(func() {
				win.SetWindowPos(hwnd, 0, r.Left+dx*off, r.Top+dy*off, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
				setAlpha(hwnd, byte(255*(1-t)))
			})
		}
		onUI(func() {
			a.mw.Hide()
			setAlpha(hwnd, 255)
			a.shown = false
			a.animating = false
		})
	}()
}

// togglePanel answers a click on the tray icon. A click that just hid the
// panel (it lost the focus to the taskbar) does not show it again.
func (a *app) togglePanel() {
	switch {
	case a.shown:
		a.slideOut()
	case time.Since(a.lastAutoHide) < 400*time.Millisecond:
	default:
		a.slideIn()
	}
}

// hoverOn moves the mouse-over highlight to h (nil: no control).
func (a *app) hoverOn(h hoverable) {
	if a.hovered == h {
		return
	}
	if a.hovered != nil {
		a.hovered.setHover(false)
	}
	a.hovered = h
	if h != nil {
		h.setHover(true)
	}
}
