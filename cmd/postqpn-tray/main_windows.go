// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tailscale/walk"
	d "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
	"golang.org/x/sys/windows"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

const donateURL = "https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/"

var (
	colInk   = walk.RGB(0x22, 0x2B, 0x33)
	colMuted = walk.RGB(0x5B, 0x66, 0x70)
	colNavy  = walk.RGB(0x0B, 0x3D, 0x5C)
	colGreen = walk.RGB(0x1F, 0x9D, 0x55)
	colPage  = walk.RGB(0xF4, 0xF6, 0xF8)
)

// app is the window, the tray icon and the engine behind them. Every
// method that touches a widget runs on the UI thread (sync).
type app struct {
	eng *Engine

	mw                                            *walk.MainWindow
	ni                                            *walk.NotifyIcon
	status, detail, safety, speed, usage, version *walk.TextLabel
	connectSaved, paste, copyReply, disconnect    *walk.PushButton
	forget                                        *walk.PushButton
	exitBox, rememberBox                          *walk.CheckBox
	log                                           *walk.TextEdit
	trayToggle                                    *walk.Action
	iconOn, iconOff                               *walk.Icon
	donateFont                                    *walk.Font
	donate                                        *walk.CustomWidget
	logoView                                      *walk.CustomWidget
	headerLogo                                    *walk.Bitmap

	state     State
	reply     string
	hidHint   bool // the "still running next to the clock" balloon was shown
	quitting  bool
	usageMu   sync.Mutex
	used      Usage
	usagePath string
	lastRx    uint64
	lastTx    uint64
	lastSave  time.Time
}

func main() {
	// One tray app at a time: a second start only says so.
	name, _ := windows.UTF16PtrFromString(`Local\PostQPN-tray`)
	if _, err := windows.CreateMutex(nil, false, name); err == windows.ERROR_ALREADY_EXISTS {
		message("PostQPN is already running: look for its icon next to the clock.")
		return
	}
	if _, err := walk.InitApp(); err != nil {
		message("PostQPN could not start its window: " + err.Error())
		os.Exit(1)
	}
	a := &app{}
	a.eng = NewEngine(a, "", version)
	a.usagePath = filepath.Join(remember.DefaultDir(), "tray-usage.json")
	a.used = LoadUsage(a.usagePath)
	var err error
	if a.iconOn, err = walk.NewIconFromImageForDPI(Logo(64, true), 96); err != nil {
		message("PostQPN could not draw its icon: " + err.Error())
		os.Exit(1)
	}
	if a.iconOff, err = walk.NewIconFromImageForDPI(Logo(64, false), 96); err != nil {
		message("PostQPN could not draw its icon: " + err.Error())
		os.Exit(1)
	}
	a.splash(func() {
		if err := a.build(); err != nil {
			message("PostQPN could not open its window: " + err.Error())
			walk.App().Exit(1)
			return
		}
		a.mw.Show()
		a.idle()
		go a.ticker()
	})
	walk.App().Run()
}

// message shows a plain Windows message box (also before walk is ready).
func message(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("PostQPN")
	windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONINFORMATION)
}

func onUI(f func()) { walk.App().Synchronize(f) }

func openURL(u string) {
	_ = windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(u), nil, nil, windows.SW_SHOWNORMAL)
}

// splash shows the logo and "Loading…" for 2 seconds, centred and without
// a title bar, then calls next.
func (a *app) splash(next func()) {
	var sw *walk.MainWindow
	logo, _ := walk.NewBitmapFromImageForDPI(Logo(192, true), 96)
	err := d.MainWindow{
		AssignTo:   &sw,
		Title:      "PostQPN",
		Size:       d.Size{Width: 300, Height: 260},
		Background: d.SolidColorBrush{Color: colPage},
		Layout:     d.VBox{Margins: d.Margins{Left: 20, Top: 24, Right: 20, Bottom: 20}},
		Children: []d.Widget{
			d.ImageView{Image: logo, Mode: d.ImageViewModeZoom, MinSize: d.Size{Width: 96, Height: 96}, MaxSize: d.Size{Width: 96, Height: 96}, Alignment: d.AlignHCenterVNear},
			d.TextLabel{Text: "PostQPN", Font: d.Font{Family: "Segoe UI", PointSize: 16, Bold: true}, TextColor: colNavy, TextAlignment: d.AlignHCenterVNear},
			d.TextLabel{Text: "Loading…", Font: d.Font{Family: "Segoe UI", PointSize: 10}, TextColor: colMuted, TextAlignment: d.AlignHCenterVNear},
		},
	}.Create()
	if err != nil { // no splash: go on without it
		next()
		return
	}
	sw.SetExitOnClose(false)
	hideEmptyBars(sw)
	hwnd := sw.Handle()
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	win.SetWindowLong(hwnd, win.GWL_STYLE, style&^(win.WS_CAPTION|win.WS_THICKFRAME|win.WS_SYSMENU|win.WS_MINIMIZEBOX|win.WS_MAXIMIZEBOX)|win.WS_BORDER)
	var r win.RECT
	win.GetWindowRect(hwnd, &r)
	w, h := r.Right-r.Left, r.Bottom-r.Top
	sx, sy := win.GetSystemMetrics(win.SM_CXSCREEN), win.GetSystemMetrics(win.SM_CYSCREEN)
	win.SetWindowPos(hwnd, win.HWND_TOPMOST, (sx-w)/2, (sy-h)/2, w, h, win.SWP_FRAMECHANGED|win.SWP_SHOWWINDOW)
	sw.Show()
	time.AfterFunc(2*time.Second, func() {
		onUI(func() {
			sw.Close()
			next()
		})
	})
}

func (a *app) build() error {
	font := d.Font{Family: "Segoe UI", PointSize: 10}
	// The header logo, already on the page colour (no alpha to blend), drawn
	// by paintLogo into its widget's own bounds.
	a.headerLogo, _ = walk.NewBitmapFromImageForDPI(onBackground(Logo(128, true), colPage), 96)
	err := d.MainWindow{
		AssignTo:        &a.mw,
		Title:           "PostQPN",
		Icon:            a.iconOn,
		Size:            d.Size{Width: 440, Height: 780},
		MinSize:         d.Size{Width: 400, Height: 420},
		DisableMaximize: true,
		Font:            font,
		Background:      d.SolidColorBrush{Color: colPage},
		Layout:          d.VBox{MarginsZero: true},
		// The content scrolls when the window (or the screen) is too small for
		// it, instead of being pushed under the title bar.
		Children: []d.Widget{d.ScrollView{
			HorizontalFixed: true,
			Background:      d.SolidColorBrush{Color: colPage},
			Layout:          d.VBox{Margins: d.Margins{Left: 16, Top: 14, Right: 16, Bottom: 12}, Spacing: 8},
			Children: []d.Widget{
				d.Composite{
					MinSize: d.Size{Height: 44},
					Layout:  d.HBox{MarginsZero: true, Spacing: 10},
					Children: []d.Widget{
						d.CustomWidget{
							AssignTo: &a.logoView,
							MinSize:  d.Size{Width: 40, Height: 40}, MaxSize: d.Size{Width: 40, Height: 40},
							InvalidatesOnResize: true,
							PaintPixels:         a.paintLogo,
						},
						d.TextLabel{Text: "PostQPN", Font: d.Font{Family: "Segoe UI", PointSize: 16, Bold: true}, TextColor: colNavy},
						d.HSpacer{},
					},
				},
				d.Composite{
					Background: d.SolidColorBrush{Color: walk.RGB(0xFF, 0xFF, 0xFF)},
					Layout:     d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 12}, Spacing: 4},
					Children: []d.Widget{
						d.TextLabel{AssignTo: &a.status, Text: StateIdle.String(), Font: d.Font{Family: "Segoe UI", PointSize: 13, Bold: true}, TextColor: colInk},
						d.TextLabel{AssignTo: &a.detail, MinSize: d.Size{Width: 300}, TextColor: colMuted,
							Text: "1. Copy the invite you received in your messenger.\n2. Click Paste invite and connect.\n3. Send the reply code back the same way."},
						d.TextLabel{AssignTo: &a.safety, Visible: false, MinSize: d.Size{Width: 300}, Font: d.Font{Family: "Segoe UI", PointSize: 13, Bold: true}, TextColor: colNavy},
					},
				},
				d.PushButton{AssignTo: &a.connectSaved, Text: "Connect", MinSize: d.Size{Height: 34}, OnClicked: a.onConnect},
				d.PushButton{AssignTo: &a.paste, Text: "Paste invite and connect", MinSize: d.Size{Height: 34}, OnClicked: a.onPaste},
				d.PushButton{AssignTo: &a.copyReply, Text: "Copy reply code", Enabled: false, OnClicked: a.onCopyReply},
				d.PushButton{AssignTo: &a.disconnect, Text: "Disconnect", Enabled: false, OnClicked: func() { a.eng.Stop() }},
				d.CheckBox{AssignTo: &a.exitBox, Checked: true, Alignment: d.AlignHNearVCenter, Text: "Use as VPN: all internet traffic through the other device (when it offers it)"},
				d.CheckBox{AssignTo: &a.rememberBox, Checked: true, Alignment: d.AlignHNearVCenter, Text: "Remember this server: next time, one click and no codes"},
				d.PushButton{AssignTo: &a.forget, Text: "Forget", Visible: false, OnClicked: a.onForget},
				d.TextLabel{AssignTo: &a.speed, TextColor: colInk, Text: "No connection running."},
				d.TextLabel{AssignTo: &a.usage, TextColor: colMuted},
				d.TextLabel{Text: "Details", Font: d.Font{Family: "Segoe UI", PointSize: 9, Bold: true}, TextColor: colMuted},
				d.TextEdit{AssignTo: &a.log, ReadOnly: true, VScroll: true, MinSize: d.Size{Height: 120}, Font: d.Font{Family: "Consolas", PointSize: 8}},
				d.Composite{
					Layout: d.HBox{MarginsZero: true, Spacing: 10},
					Children: []d.Widget{
						d.CustomWidget{
							AssignTo: &a.donate,
							MinSize:  d.Size{Width: 96, Height: 28}, MaxSize: d.Size{Width: 96, Height: 28},
							ClearsBackground: true, InvalidatesOnResize: true,
							PaintPixels: a.paintDonate,
							OnMouseUp:   func(x, y int, b walk.MouseButton) { openURL(donateURL) },
						},
						d.TextLabel{AssignTo: &a.version, Text: version, TextColor: colMuted, Font: d.Font{Family: "Segoe UI", PointSize: 8}},
						d.HSpacer{},
					},
				},
			}}},
	}.Create()
	if err != nil {
		return err
	}
	a.mw.SetExitOnClose(false)
	hideEmptyBars(a.mw)
	a.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		if a.quitting {
			return
		}
		*canceled = true // closing the window keeps PostQPN next to the clock
		a.mw.Hide()
		if !a.hidHint && a.ni != nil {
			a.hidHint = true
			_ = a.ni.ShowInfo("PostQPN keeps running", "Click the icon next to the clock to open it again. Quit from its menu.")
		}
	})
	return a.buildTray()
}

// hideEmptyBars hides the toolbar and menu bar that every walk MainWindow
// creates. Empty, the toolbar still draws a band of the system colour over
// the top of the content (the layout reserves no room for it), which cut
// off the header.
func hideEmptyBars(mw *walk.MainWindow) {
	if tb := mw.ToolBar(); tb != nil && tb.Actions().Len() == 0 {
		tb.SetVisible(false)
	}
	if mw.Menu() != nil && mw.Menu().Actions().Len() == 0 {
		win.SetMenu(mw.Handle(), 0)
	}
}

// paintLogo draws the header logo stretched over its widget's client area.
func (a *app) paintLogo(c *walk.Canvas, _ walk.Rectangle) error {
	if a.logoView == nil || a.headerLogo == nil {
		return nil
	}
	return c.DrawImageStretchedPixels(a.headerLogo, a.logoView.ClientBoundsPixels())
}

// onBackground puts img (with transparent corners) on a solid colour.
func onBackground(img *image.RGBA, c walk.Color) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	bg := color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: 0xFF}
	draw.Draw(out, out.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
	return out
}

// paintDonate draws the small green button, in device pixels. The widget's
// own client area, not Canvas.BoundsPixels (which is the whole screen's
// size), and transparent text (GDI draws text on an opaque background by
// default).
func (a *app) paintDonate(c *walk.Canvas, _ walk.Rectangle) error {
	if a.donate == nil {
		return nil
	}
	b := a.donate.ClientBoundsPixels()
	win.SetBkMode(c.HDC(), win.TRANSPARENT)
	brush, err := walk.NewSolidColorBrush(colGreen)
	if err != nil {
		return err
	}
	defer brush.Dispose()
	r := 14 * c.DPI() / 96
	if err := c.FillRoundedRectanglePixels(brush, b, walk.Size{Width: r, Height: r}); err != nil {
		return err
	}
	if a.donateFont == nil {
		if a.donateFont, err = walk.NewFont("Segoe UI", 9, walk.FontBold); err != nil {
			return err
		}
	}
	return c.DrawTextPixels("♥ Donate", a.donateFont, walk.RGB(0xFF, 0xFF, 0xFF), b, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
}

func (a *app) buildTray() error {
	ni, err := walk.NewNotifyIcon()
	if err != nil {
		return err
	}
	a.ni = ni
	_ = ni.SetIcon(a.iconOff)
	_ = ni.SetToolTip("PostQPN: " + StateIdle.String())
	ni.MouseUp().Attach(func(x, y int, b walk.MouseButton) {
		if b == walk.LeftButton {
			a.showWindow()
		}
	})
	add := func(text string, f func()) *walk.Action {
		act := walk.NewAction()
		_ = act.SetText(text)
		act.Triggered().Attach(f)
		_ = ni.ContextMenu().Actions().Add(act)
		return act
	}
	add("Open PostQPN", a.showWindow)
	a.trayToggle = add("Connect", func() {
		if a.eng.Running() {
			a.eng.Stop()
		} else {
			a.onConnect()
		}
	})
	_ = ni.ContextMenu().Actions().Add(walk.NewSeparatorAction())
	add("♥ Donate", func() { openURL(donateURL) })
	_ = ni.ContextMenu().Actions().Add(walk.NewSeparatorAction())
	add("Quit", a.quit)
	return ni.SetVisible(true)
}

func (a *app) showWindow() {
	a.mw.Show()
	win.ShowWindow(a.mw.Handle(), win.SW_RESTORE)
	win.SetForegroundWindow(a.mw.Handle())
}

// quit ends the session first (the other device is told, routes and DNS
// settings are restored), then exits.
func (a *app) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	exit := func() {
		a.saveUsage(true)
		if a.ni != nil {
			_ = a.ni.Dispose()
		}
		walk.App().Exit(0)
	}
	if !a.eng.Running() {
		exit()
		return
	}
	a.status.SetText("Disconnecting…")
	a.eng.Stop()
	go func() {
		a.eng.Wait(10 * time.Second)
		onUI(exit)
	}()
}

// ---- buttons

func (a *app) onPaste() {
	text, _ := walk.Clipboard().Text()
	if FindInvite(text) == "" {
		a.detail.SetText("Copy the invite code (PQN1-…) or link from your messenger first, then click again.")
		return
	}
	a.log.SetText("")
	a.reply = ""
	if err := a.eng.Join(text, a.exitBox.Checked(), a.rememberBox.Checked()); err != nil {
		a.detail.SetText(capital(err.Error()) + ".")
		return
	}
	a.busy()
}

func (a *app) onConnect() {
	a.log.SetText("")
	if err := a.eng.Connect(a.exitBox.Checked()); err != nil {
		a.detail.SetText(capital(err.Error()) + ".")
		a.refreshRemembered()
		return
	}
	a.busy()
}

func (a *app) onCopyReply() {
	if a.reply != "" {
		_ = walk.Clipboard().SetText(a.reply)
		a.detail.SetText("Reply code copied: send it to the other device.")
	}
}

func (a *app) onForget() {
	a.eng.Forget()
	a.detail.SetText("Forgotten. The next connection needs a new invite.")
	a.refreshRemembered()
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- states

func (a *app) idle() {
	a.connectSaved.SetEnabled(true)
	a.paste.SetEnabled(true)
	a.copyReply.SetEnabled(false)
	a.disconnect.SetEnabled(false)
	a.exitBox.SetEnabled(true)
	a.rememberBox.SetEnabled(true)
	a.refreshRemembered()
	_ = a.trayToggle.SetText("Connect")
	_ = a.trayToggle.SetEnabled(a.eng.Remembered() != "")
}

func (a *app) busy() {
	a.connectSaved.SetEnabled(false)
	a.paste.SetEnabled(false)
	a.disconnect.SetEnabled(true)
	a.exitBox.SetEnabled(false)
	a.rememberBox.SetEnabled(false)
	a.forget.SetVisible(false)
	_ = a.trayToggle.SetText("Disconnect")
	_ = a.trayToggle.SetEnabled(true)
}

// refreshRemembered shows "Connect to SERVER" and "Forget SERVER" when a
// server is remembered.
func (a *app) refreshRemembered() {
	server := a.eng.Remembered()
	has := server != ""
	a.connectSaved.SetVisible(has)
	a.connectSaved.SetText("Connect to " + server)
	a.forget.SetVisible(has && !a.eng.Running())
	a.forget.SetText("Forget " + server)
}

func (a *app) setState(s State, detail string) {
	a.state = s
	a.status.SetText(s.String())
	if detail != "" {
		a.detail.SetText(detail)
	}
	icon := a.iconOff
	if s == StateConnected {
		icon = a.iconOn
	}
	_ = a.ni.SetIcon(icon)
	_ = a.ni.SetToolTip("PostQPN: " + s.String())
	if s != StateIdle {
		a.busy()
	}
}

// ---- View (from the engine's goroutines)

func (a *app) Line(s string) {
	onUI(func() {
		if a.log.TextLength() > 200_000 {
			t := a.log.Text()
			a.log.SetText(t[len(t)/2:])
		}
		a.log.AppendText(s + "\r\n")
	})
}

func (a *app) State(s State, detail string) { onUI(func() { a.setState(s, detail) }) }

func (a *app) Reply(code string) {
	onUI(func() {
		a.reply = code
		a.copyReply.SetEnabled(true)
		_ = walk.Clipboard().SetText(code) // copied at once; the button copies it again
	})
}

func (a *app) Safety(n string) {
	onUI(func() {
		a.safety.SetText("Safety number: " + n + "\nIt must match the other screen.")
		a.safety.SetVisible(true)
	})
}

func (a *app) Ended(code ui.Code, detail string) {
	onUI(func() {
		a.setState(StateIdle, "")
		if code == ui.CodeOK || code == ui.CodeInterrupted {
			a.detail.SetText("Disconnected. The keys were erased.")
			a.log.AppendText("✔ Disconnected. The keys were erased.\r\n")
		} else {
			a.detail.SetText(detail)
			a.log.AppendText(fmt.Sprintf("✖ %s (exit code %d)\r\n", detail, code))
		}
		a.safety.SetVisible(false)
		a.idle()
	})
}

// ---- speed and usage, once a second

func (a *app) ticker() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		rx, tx, ok := a.eng.Counters()
		now := time.Now()
		a.usageMu.Lock()
		var drx, dtx uint64
		if ok {
			if rx < a.lastRx || tx < a.lastTx { // a new session: its counters start at zero
				a.lastRx, a.lastTx = 0, 0
			}
			drx, dtx = rx-a.lastRx, tx-a.lastTx
			a.lastRx, a.lastTx = rx, tx
			a.used.Add(drx+dtx, now)
		} else {
			a.lastRx, a.lastTx = 0, 0
		}
		today, month := a.used.Today(now), a.used.ThisMonth(now)
		a.usageMu.Unlock()
		a.saveUsage(false)
		onUI(func() {
			if ok {
				a.speed.SetText("Speed: ↓ " + HumanRate(drx) + "   ↑ " + HumanRate(dtx))
			} else {
				a.speed.SetText("No connection running.")
			}
			a.usage.SetText("Data used: today " + HumanBytes(today) + " · this month " + HumanBytes(month))
		})
	}
}

// saveUsage writes the usage file every 30 s (always if force).
func (a *app) saveUsage(force bool) {
	a.usageMu.Lock()
	defer a.usageMu.Unlock()
	if !force && time.Since(a.lastSave) < 30*time.Second {
		return
	}
	a.lastSave = time.Now()
	_ = a.used.Save(a.usagePath)
}
