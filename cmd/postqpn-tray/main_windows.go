// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/tailscale/walk"
	d "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
	"golang.org/x/sys/windows"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

const (
	donateURL = "https://whydonate.com/en/fundraising/support-100-free-open-source-github-repositories/"
	// What the security workflow checks on every push (docs/guides/security-badges.md).
	securityLine = "✓ Passed CodeQL and Semgrep security scans"
)

// instanceName guards against a second copy running. A preview build (for
// screenshots during development) sets another with -ldflags -X, so that
// it can run next to the real app.
var instanceName = "PostQPN-tray"

// demo is set only in a demo build (demo_windows.go, go build -tags demo):
// scripted sessions with example addresses, for the website's screenshots.
var demo func(a *app)

// app is the panel, the tray icon and the engine behind them. Every method
// that touches a widget runs on the UI thread (onUI).
type app struct {
	eng *Engine

	mw                                   *walk.MainWindow
	ni                                   *walk.NotifyIcon
	status, detail, safety, speed, usage *walk.TextLabel
	safetyHint                           *walk.TextLabel
	log                                  *walk.TextEdit
	connectSaved, paste, copyReply       *pill
	disconnect, donate, details, forget  *pill
	exitVia, rememberIt                  *toggle
	killToggle, startToggle              *toggle
	mark                                 *ring
	logo                                 *picture
	trayToggle                           *walk.Action
	iconOn, iconOff                      *walk.Icon
	fontButton, fontBody, fontSmall      *walk.Font
	hovered                              hoverable
	scroll                               *walk.ScrollView

	state        State
	reply        string
	shown        bool // the panel is out
	animating    bool
	lastAutoHide time.Time
	quitting     bool

	usageMu   sync.Mutex
	used      Usage
	usagePath string
	lastRx    uint64
	lastTx    uint64
	lastSave  time.Time

	settings     Settings
	settingsPath string
	ks           killSwitch
	exitActive   bool // this session sends all traffic through the server
	autostarted  bool // started by Windows at sign-in (--autostart)
}

func main() {
	// One tray app at a time: a second start only says so.
	name, _ := windows.UTF16PtrFromString(`Local\` + instanceName)
	if _, err := windows.CreateMutex(nil, false, name); err == windows.ERROR_ALREADY_EXISTS {
		message("PostQPN is already running: click its icon next to the clock.")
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
	a.settingsPath = filepath.Join(remember.DefaultDir(), "tray-settings.json")
	a.settings = LoadSettings(a.settingsPath)
	for _, arg := range os.Args[1:] {
		if arg == "--autostart" {
			a.autostarted = true
		}
	}
	var err error
	if a.iconOn, err = walk.NewIconFromImageForDPI(TrayIcon(64, true), 96); err == nil {
		a.iconOff, err = walk.NewIconFromImageForDPI(TrayIcon(64, false), 96)
	}
	if err == nil {
		a.fontButton, err = walk.NewFont("Segoe UI Semibold", 11, 0)
	}
	if err == nil {
		a.fontBody, err = walk.NewFont("Segoe UI", 10, 0)
	}
	if err == nil {
		a.fontSmall, err = walk.NewFont("Segoe UI", 9, 0)
	}
	if err != nil {
		message("PostQPN could not prepare its window: " + err.Error())
		os.Exit(1)
	}
	start := func() {
		if err := a.build(); err != nil {
			message("PostQPN could not open its window: " + err.Error())
			walk.App().Exit(1)
			return
		}
		if demo != nil {
			demo(a)
		}
		a.refresh()
		go a.ticker()
		if a.autostarted {
			// Started with Windows: connect quietly to the remembered
			// server; the panel stays next to the clock until clicked.
			if a.eng.Remembered() != "" {
				a.onConnect()
			}
			return
		}
		a.slideIn() // once at start, so that people see where it lives
	}
	if a.autostarted {
		start()
	} else {
		a.splash(start)
	}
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

// hideEmptyBars hides the toolbar and menu bar that every walk MainWindow
// creates. Empty, the toolbar still draws a band of the system colour over
// the top of the content (the layout reserves no room for it).
func hideEmptyBars(mw *walk.MainWindow) {
	if tb := mw.ToolBar(); tb != nil && tb.Actions().Len() == 0 {
		tb.SetVisible(false)
	}
	if mw.Menu() != nil && mw.Menu().Actions().Len() == 0 {
		win.SetMenu(mw.Handle(), 0)
	}
}

var procSetWindowTheme = windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowTheme")

// darkScrollbars gives a window Windows' dark scrollbars (Windows 10 1809
// and later; older versions keep the light ones).
func darkScrollbars(hwnd win.HWND) {
	theme, _ := windows.UTF16PtrFromString("DarkMode_Explorer")
	procSetWindowTheme.Call(uintptr(hwnd), uintptr(unsafe.Pointer(theme)), 0)
}

// roundCorners asks Windows 11 for rounded corners (ignored before).
func roundCorners(hwnd win.HWND) {
	corner := win.DWMWCP_ROUND
	win.DwmSetWindowAttribute(hwnd, win.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&corner), uint32(unsafe.Sizeof(corner)))
}

// splash shows the logo, "Loading…" and the security line for 2 seconds,
// centred and without a title bar, then calls next.
func (a *app) splash(next func()) {
	var sw *walk.MainWindow
	logo := &picture{img: func(s int) *image.RGBA { return Logo(s, true) }, bg: cAbyss}
	err := d.MainWindow{
		AssignTo:   &sw,
		Title:      "PostQPN",
		Size:       d.Size{Width: 320, Height: 280},
		Background: brush(cAbyss),
		Layout:     d.VBox{Margins: d.Margins{Left: 20, Top: 28, Right: 20, Bottom: 20}, Spacing: 6},
		Children: []d.Widget{
			d.Composite{
				Layout:   d.HBox{MarginsZero: true},
				Children: []d.Widget{d.HSpacer{}, logo.decl(88), d.HSpacer{}},
			},
			d.TextLabel{Text: "PostQPN", Font: d.Font{Family: "Segoe UI Semibold", PointSize: 18}, TextColor: wc(cFoam), TextAlignment: d.AlignHCenterVNear},
			d.TextLabel{Text: "Loading…", Font: d.Font{Family: "Segoe UI", PointSize: 10}, TextColor: wc(cMist), TextAlignment: d.AlignHCenterVNear},
			d.VSpacer{},
			d.TextLabel{Text: securityLine, Font: d.Font{Family: "Segoe UI", PointSize: 9}, TextColor: wc(cScanOK), TextAlignment: d.AlignHCenterVNear},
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
	win.SetWindowLong(hwnd, win.GWL_STYLE, style&^(win.WS_CAPTION|win.WS_THICKFRAME|win.WS_SYSMENU|win.WS_MINIMIZEBOX|win.WS_MAXIMIZEBOX))
	ex := win.GetWindowLong(hwnd, win.GWL_EXSTYLE)
	win.SetWindowLong(hwnd, win.GWL_EXSTYLE, ex|win.WS_EX_TOOLWINDOW)
	roundCorners(hwnd)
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
	a.logo = &picture{img: func(s int) *image.RGBA { return Logo(s, true) }, bg: cHeader}
	a.mark = &ring{}
	a.donate = newPill(a, "♥ Donate", kindDonate, cHeader, func() { openURL(donateURL) })
	a.connectSaved = newPill(a, "Connect", kindPrimary, cAbyss, a.onConnect)
	a.paste = newPill(a, "Paste invite and connect", kindSecondary, cAbyss, a.onPaste)
	a.copyReply = newPill(a, "Copy reply code", kindSecondary, cAbyss, a.onCopyReply)
	a.disconnect = newPill(a, "Disconnect", kindSecondary, cAbyss, func() { a.eng.Stop() })
	a.details = newPill(a, "Show details", kindQuiet, cAbyss, a.onDetails)
	a.forget = newPill(a, "Forget server", kindQuiet, cAbyss, a.onForget)
	save := func(bool) {
		a.settings.UseVPN, a.settings.Remember, a.settings.KillSwitch = a.exitVia.on, a.rememberIt.on, a.killToggle.on
		_ = a.settings.Save(a.settingsPath)
	}
	a.exitVia = newToggle(a, "Use as VPN", "All internet traffic through your server", a.settings.UseVPN, save)
	a.rememberIt = newToggle(a, "Remember this server", "Next time: one click, no codes", a.settings.Remember, save)
	a.killToggle = newToggle(a, "Kill switch", "Block the internet if the VPN drops", a.settings.KillSwitch, func(on bool) {
		save(on)
		a.applyKillSwitch()
	})
	a.startToggle = newToggle(a, "Start with Windows", "Connect at sign-in, stay connected", autostartEnabled(), func(on bool) {
		if err := setAutostart(on); err != nil {
			// The switch goes back; the card says so in one line, the
			// details and a notification give the reason.
			a.startToggle.set(!on)
			what := "on"
			if !on {
				what = "off"
			}
			a.detail.SetText("Start with Windows could not be turned " + what + ".")
			reason := err.Error()
			if reason != "" {
				reason = strings.ToUpper(reason[:1]) + reason[1:]
			}
			a.log.AppendText("✖ Start with Windows: " + reason + "\r\n")
			if a.ni != nil {
				_ = a.ni.ShowWarning("Start with Windows", reason)
			}
		}
	})
	unhover := func(x, y int, b walk.MouseButton) { a.hoverOn(nil) }
	big := d.Size{Height: 40}

	err := d.MainWindow{
		AssignTo:   &a.mw,
		Title:      "PostQPN",
		Icon:       a.iconOn,
		Size:       d.Size{Width: panelWidth, Height: panelHeight},
		Font:       d.Font{Family: "Segoe UI", PointSize: 10},
		Background: brush(cAbyss),
		Layout:     d.VBox{MarginsZero: true, SpacingZero: true},
		Children: []d.Widget{
			d.Composite{ // header: the name, and Donate at the top right
				Background:  brush(cHeader),
				MinSize:     d.Size{Height: 54},
				MaxSize:     d.Size{Height: 54},
				Layout:      d.HBox{Margins: d.Margins{Left: 16, Top: 12, Right: 14, Bottom: 12}, Spacing: 10},
				OnMouseMove: unhover,
				Children: []d.Widget{
					a.logo.decl(28),
					d.TextLabel{Text: "PostQPN", Font: d.Font{Family: "Segoe UI Semibold", PointSize: 13}, TextColor: wc(cFoam)},
					d.HSpacer{},
					a.donate.decl(d.Size{Width: 98, Height: 30}, d.Size{Width: 98, Height: 30}),
				},
			},
			d.ScrollView{
				AssignTo:        &a.scroll,
				HorizontalFixed: true,
				Background:      brush(cAbyss),
				Layout:          d.VBox{Margins: d.Margins{Left: 16, Top: 16, Right: 16, Bottom: 14}, Spacing: 10},
				OnMouseMove:     unhover,
				Children: []d.Widget{
					d.Composite{ // the state: the ring, the headline and what to do
						Background:  brush(cCard),
						Layout:      d.HBox{Margins: d.Margins{Left: 14, Top: 14, Right: 14, Bottom: 14}, Spacing: 14},
						OnMouseMove: unhover,
						Children: []d.Widget{
							a.mark.decl(52),
							d.Composite{
								Layout: d.VBox{MarginsZero: true, Spacing: 3},
								Children: []d.Widget{
									d.TextLabel{AssignTo: &a.status, Text: StateIdle.String(), Font: d.Font{Family: "Segoe UI Semibold", PointSize: 15}, TextColor: wc(cFoam)},
									d.TextLabel{AssignTo: &a.detail, MinSize: d.Size{Width: 200}, Font: d.Font{Family: "Segoe UI", PointSize: 9}, TextColor: wc(cMist)},
									d.TextLabel{AssignTo: &a.safety, Visible: false, Font: d.Font{Family: "Segoe UI Semibold", PointSize: 11}, TextColor: wc(teal)},
									d.TextLabel{AssignTo: &a.safetyHint, Visible: false, Text: "Compare it with the other screen.", Font: d.Font{Family: "Segoe UI", PointSize: 8}, TextColor: wc(cMist)},
								},
							},
						},
					},
					a.connectSaved.decl(big, d.Size{}),
					a.paste.decl(big, d.Size{}),
					a.copyReply.decl(big, d.Size{}),
					a.disconnect.decl(big, d.Size{}),
					d.Composite{ // the two settings, on by default
						Background:  brush(cCard),
						Layout:      d.VBox{Margins: d.Margins{Left: 6, Top: 6, Right: 6, Bottom: 6}, Spacing: 2},
						OnMouseMove: unhover,
						Children:    []d.Widget{a.exitVia.decl(), a.rememberIt.decl(), a.killToggle.decl(), a.startToggle.decl()},
					},
					d.Composite{ // speed and data used
						Background:  brush(cCard),
						Layout:      d.VBox{Margins: d.Margins{Left: 14, Top: 10, Right: 14, Bottom: 10}, Spacing: 3},
						OnMouseMove: unhover,
						Children: []d.Widget{
							d.TextLabel{AssignTo: &a.speed, Text: "No connection running.", TextColor: wc(cFoam)},
							d.TextLabel{AssignTo: &a.usage, Font: d.Font{Family: "Segoe UI", PointSize: 9}, TextColor: wc(cMist)},
						},
					},
					d.Composite{
						Layout:   d.HBox{MarginsZero: true},
						Children: []d.Widget{a.details.decl(d.Size{Width: 120, Height: 28}, d.Size{Width: 120, Height: 28}), d.HSpacer{}},
					},
					d.TextEdit{AssignTo: &a.log, Visible: false, ReadOnly: true, VScroll: true, MinSize: d.Size{Height: 150},
						Background: brush(cLog), TextColor: wc(cMist), Font: d.Font{Family: "Consolas", PointSize: 8}},
					d.VSpacer{},
					d.TextLabel{Text: securityLine, Font: d.Font{Family: "Segoe UI", PointSize: 9}, TextColor: wc(cScanOK)},
					d.Composite{
						Layout: d.HBox{MarginsZero: true},
						Children: []d.Widget{
							d.TextLabel{Text: "Version " + version, Font: d.Font{Family: "Segoe UI", PointSize: 8}, TextColor: wc(cDimText)},
							d.HSpacer{},
							a.forget.decl(d.Size{Width: 150, Height: 26}, d.Size{Width: 200, Height: 26}),
						},
					},
				},
			},
		},
	}.Create()
	if err != nil {
		return err
	}
	a.mw.SetExitOnClose(false)
	hideEmptyBars(a.mw)
	a.flyout()
	// walk ignores Visible: false at creation for these: hide them here.
	a.log.SetVisible(false) // "Show details" opens it
	a.safety.SetVisible(false)
	a.safetyHint.SetVisible(false)
	escape := func(k walk.Key) {
		if k == walk.KeyEscape {
			a.slideOut()
		}
	}
	a.mw.KeyDown().Attach(escape)
	a.log.KeyDown().Attach(escape)
	darkScrollbars(a.scroll.Handle())
	darkScrollbars(a.log.Handle())
	a.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		if a.quitting {
			return
		}
		*canceled = true // Alt+F4 or Escape: the panel slides away, PostQPN stays next to the clock
		a.slideOut()
	})
	for _, p := range []*pill{a.donate, a.connectSaved, a.paste, a.copyReply, a.disconnect, a.details, a.forget} {
		p := p
		p.cw.SetCursor(walk.CursorHand())
		p.cw.FocusedChanged().Attach(func() { p.cw.Invalidate() })
	}
	for _, t := range []*toggle{a.exitVia, a.rememberIt, a.killToggle, a.startToggle} {
		t := t
		t.cw.SetCursor(walk.CursorHand())
		t.cw.FocusedChanged().Attach(func() { t.cw.Invalidate() })
	}
	return a.buildTray()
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
			a.togglePanel()
		}
	})
	add := func(text string, f func()) *walk.Action {
		act := walk.NewAction()
		_ = act.SetText(text)
		act.Triggered().Attach(f)
		_ = ni.ContextMenu().Actions().Add(act)
		return act
	}
	add("Open PostQPN", a.slideIn)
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

// quit ends the session first (the other device is told, routes and DNS
// settings are restored), then exits.
func (a *app) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	exit := func() {
		a.ks.release()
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

// ---- actions

func (a *app) onPaste() {
	text, _ := walk.Clipboard().Text()
	if FindInvite(text) == "" {
		a.detail.SetText("Copy the invite code (PQN1-…) or link from your messenger first, then click again.")
		return
	}
	a.log.SetText("")
	a.reply = ""
	if err := a.eng.Join(text, a.exitVia.on, a.rememberIt.on); err != nil {
		a.detail.SetText(capital(err.Error()) + ".")
		return
	}
	a.refresh()
}

func (a *app) onConnect() {
	a.log.SetText("")
	if err := a.eng.Connect(a.exitVia.on); err != nil {
		a.detail.SetText(capital(err.Error()) + ".")
		a.refresh()
		return
	}
	a.refresh()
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
	a.refresh()
}

func (a *app) onDetails() {
	show := !a.log.Visible()
	a.log.SetVisible(show)
	if show {
		a.details.setText("Hide details")
	} else {
		a.details.setText("Show details")
	}
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---- state

// refresh shows only what can be done now: Connect / Paste when idle,
// Disconnect (and Copy reply code while pairing) when busy.
func (a *app) refresh() {
	busy := a.eng.Running()
	server := a.eng.Remembered()
	has := server != ""

	a.connectSaved.cw.SetVisible(!busy && has)
	a.connectSaved.setText("Connect to " + server)
	a.paste.cw.SetVisible(!busy)
	if has {
		a.paste.setKind(kindSecondary)
	} else {
		a.paste.setKind(kindPrimary)
	}
	a.copyReply.cw.SetVisible(busy && a.reply != "")
	a.disconnect.cw.SetVisible(busy)
	a.exitVia.setEnabled(!busy)
	a.rememberIt.setEnabled(!busy)
	a.forget.cw.SetVisible(has && !busy)
	a.forget.setText("Forget " + server)
	if !busy && a.state == StateIdle && a.detail.Text() == "" {
		if has {
			a.detail.SetText("Ready to connect to your server.")
		} else {
			a.detail.SetText("Copy the invite, then paste it here.")
		}
	}
	if a.trayToggle != nil {
		if busy {
			_ = a.trayToggle.SetText("Disconnect")
		} else {
			_ = a.trayToggle.SetText("Connect")
		}
		_ = a.trayToggle.SetEnabled(busy || has)
	}
}

func (a *app) setState(s State, detail string) {
	a.state = s
	a.status.SetText(s.String())
	if detail != "" {
		a.detail.SetText(detail)
	}
	switch s {
	case StateConnected:
		a.mark.set(teal)
	case StateIdle:
		a.mark.set(cIdle)
	default:
		a.mark.set(cAmber)
	}
	icon := a.iconOff
	if s == StateConnected {
		icon = a.iconOn
	}
	_ = a.ni.SetIcon(icon)
	_ = a.ni.SetToolTip("PostQPN: " + s.String())
	a.refresh()
}

// ---- View (from the engine's goroutines)

func (a *app) Line(s string) {
	onUI(func() {
		if a.log.TextLength() > 200_000 {
			t := a.log.Text()
			a.log.SetText(t[len(t)/2:])
		}
		a.log.AppendText(s + "\r\n")
		if strings.Contains(s, exitLine) {
			a.exitActive = true
			a.applyKillSwitch() // a new tunnel after a reconnect: the filters follow it
		}
	})
}

func (a *app) State(s State, detail string) { onUI(func() { a.setState(s, detail) }) }

func (a *app) Reply(code string) {
	onUI(func() {
		a.reply = code
		_ = walk.Clipboard().SetText(code) // copied at once; the button copies it again
		a.refresh()
	})
}

func (a *app) Safety(n string) {
	onUI(func() {
		a.safety.SetText("Safety number " + n)
		a.safety.SetVisible(true)
		a.safetyHint.SetVisible(true)
	})
}

func (a *app) Ended(code ui.Code, detail string) {
	onUI(func() {
		a.reply = ""
		a.exitActive = false
		a.applyKillSwitch() // no session and no reconnect any more: the internet opens again
		a.setState(StateIdle, "")
		if code == ui.CodeOK || code == ui.CodeInterrupted {
			a.detail.SetText("Disconnected. The keys were erased.")
			a.log.AppendText("✔ Disconnected. The keys were erased.\r\n")
		} else {
			a.detail.SetText(detail)
			a.log.AppendText(fmt.Sprintf("✖ %s (exit code %d)\r\n", detail, code))
		}
		a.safety.SetVisible(false)
		a.safetyHint.SetVisible(false)
		a.refresh()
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
				a.speed.SetText("↓ " + HumanRate(drx) + "    ↑ " + HumanRate(dtx))
			} else {
				a.speed.SetText("No connection running.")
			}
			a.usage.SetText("Data used today " + HumanBytes(today) + ", this month " + HumanBytes(month))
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
