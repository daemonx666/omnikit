// Package desktop wires OmniKit into the operating system: global shortcuts,
// the menu bar / tray icon, keeping the app running when its window is closed,
// and small floating windows (command palette, clipboard history, overlays).
//
// Tools plug in with Handle (an action that a shortcut or the tray menu can
// trigger) and Float (show a frameless window that loads /#/float/<name>).
package desktop

import (
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/daemonx666/omnikit/internal/settings"
)

// Events emitted to the front end.
const (
	// EventNavigate asks the main window to open a route. Payload: Navigate.
	EventNavigate = "app:navigate"
	// EventFloatShow tells a floating window it was (re)shown. Payload: FloatShown.
	EventFloatShow = "float:show"
	// EventShortcuts reports global shortcut registration. Payload: []ShortcutStatus.
	EventShortcuts = "shortcuts:status"
)

// Navigate is the payload of EventNavigate.
type Navigate struct {
	Route string `json:"route"`
	// Input, if set, is handed to the tool the route opens (like clipboard detection does).
	Input *Handoff `json:"input,omitempty"`
}

// Handoff is text passed to a tool when it opens.
type Handoff struct {
	ToolID string `json:"toolId"`
	Text   string `json:"text"`
}

// FloatShown is the payload of EventFloatShow.
type FloatShown struct {
	Name string `json:"name"`
	Data any    `json:"data"`
}

// ShortcutStatus describes one global shortcut action.
type ShortcutStatus struct {
	Action      string `json:"action"`
	Accelerator string `json:"accelerator"`
	// Registered is true when the OS accepted the shortcut.
	Registered bool `json:"registered"`
	// Error is why registration failed ("" when it worked or no shortcut is set).
	Error string `json:"error"`
	// Available is false when no tool handles the action yet.
	Available bool `json:"available"`
}

// Action is something a global shortcut or the tray menu can trigger.
type Action struct {
	ID    string
	Label map[string]string // "zh-CN" / "en", shown in the tray menu
	Run   func()
}

// FloatOptions configures a floating window.
type FloatOptions struct {
	Width, Height int
	// Bounds, if set, places the window exactly (screen coordinates, DIP); used by overlays.
	Bounds *application.Rect
	// HideOnBlur hides the window when it loses focus (palette-style popups).
	HideOnBlur bool
	// Data is passed to the page with EventFloatShow and from Service.DesktopFloatData.
	Data any
}

// Desktop owns the app-level OS integration. Create it with New, then call
// Bind and AttachMain once the app and main window exist. It is safe for concurrent use.
type Desktop struct {
	App *application.App
	// TrayTemplateIcon is the monochrome macOS menu bar icon; TrayIcon is used elsewhere.
	TrayTemplateIcon, TrayIcon []byte

	main     atomic.Pointer[application.WebviewWindow]
	keep     atomic.Bool
	quitting atomic.Bool

	mu        sync.Mutex
	started   bool
	actions   map[string]Action
	order     []string
	want      map[string]string
	bound     map[string]string
	errs      map[string]string
	floats    map[string]*application.WebviewWindow
	floatData map[string]any
	locale    string
	subs      []func(settings.Settings)
	last      *settings.Settings
	update    string     // newer version shown in the tray menu, "" = none
	trayMu    sync.Mutex // serializes tray changes; never held together with mu
	tray      *application.SystemTray
}

// New returns a Desktop. Tools may call Handle right away; call Bind once the
// application exists (before app.Run).
func New() *Desktop {
	d := &Desktop{
		actions:   map[string]Action{},
		want:      map[string]string{},
		bound:     map[string]string{},
		errs:      map[string]string{},
		floats:    map[string]*application.WebviewWindow{},
		floatData: map[string]any{},
		locale:    "en",
	}
	d.keep.Store(true)
	return d
}

// Bind connects d to the application.
func (d *Desktop) Bind(app *application.App) {
	d.App = app
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		// Off the main thread: registering shortcuts dispatches to it synchronously.
		go d.start()
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		go d.ShowMain("", nil)
	})
}

// ShouldQuit is meant for application.Options.ShouldQuit: it lets the main
// window close for real once the user quits.
func (d *Desktop) ShouldQuit() bool {
	d.quitting.Store(true)
	return true
}

// Quit quits the app (tray menu, or closing the window with KeepRunning off).
func (d *Desktop) Quit() {
	d.quitting.Store(true)
	d.App.Quit()
}

// AttachMain makes closing win hide it while KeepRunning is on, and quit otherwise.
func (d *Desktop) AttachMain(win *application.WebviewWindow) {
	d.main.Store(win)
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if d.quitting.Load() {
			return
		}
		e.Cancel()
		if d.keep.Load() {
			win.Hide()
			return
		}
		go d.Quit()
	})
}

// Handle registers an action. Call it before app.Run (tool packages do it in Register).
func (d *Desktop) Handle(a Action) {
	if a.ID == "" || a.Run == nil {
		panic("desktop: action needs an id and Run")
	}
	d.mu.Lock()
	if _, dup := d.actions[a.ID]; !dup {
		d.order = append(d.order, a.ID)
	}
	d.actions[a.ID] = a
	started := d.started
	d.mu.Unlock()
	if started {
		d.syncShortcuts()
		d.rebuildTray()
	}
}

// Trigger runs an action as if its shortcut was pressed.
func (d *Desktop) Trigger(id string) error {
	d.mu.Lock()
	a, ok := d.actions[id]
	d.mu.Unlock()
	if !ok {
		return fmt.Errorf("unknown action %q", id)
	}
	go safeRun(a)
	return nil
}

func safeRun(a Action) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("desktop action panicked", "action", a.ID, "panic", r)
		}
	}()
	a.Run()
}

// Subscribe calls fn (on its own goroutine) with the settings after every save,
// and once right away if settings were already applied. Use it to start/stop
// background work such as the clipboard watcher.
func (d *Desktop) Subscribe(fn func(settings.Settings)) {
	d.mu.Lock()
	d.subs = append(d.subs, fn)
	last := d.last
	d.mu.Unlock()
	if last != nil {
		go fn(*last)
	}
}

// Apply takes the shortcut and keep-running settings. It is cheap to call on
// every settings save: only changed shortcuts are re-registered.
func (d *Desktop) Apply(s settings.Settings) {
	d.keep.Store(s.KeepRunning)
	d.mu.Lock()
	d.want = map[string]string{}
	for k, v := range s.Shortcuts {
		d.want[k] = v
	}
	started := d.started
	d.last = &s
	subs := slices.Clone(d.subs)
	d.mu.Unlock()
	for _, fn := range subs {
		go fn(s)
	}
	if started {
		d.syncShortcuts()
		d.updateTrayVisibility()
	}
}

func (d *Desktop) start() {
	d.mu.Lock()
	d.started = true
	d.mu.Unlock()
	d.rebuildTray()
	d.syncShortcuts()
}

// syncShortcuts makes the registered shortcuts match d.want.
func (d *Desktop) syncShortcuts() {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.App.GlobalShortcut
	ids := d.shortcutIDs()
	// Free changed accelerators first so that swapping two bindings is safe.
	for _, id := range ids {
		if have := d.bound[id]; have != "" && have != d.want[id] {
			if err := gs.Unregister(have); err != nil {
				slog.Warn("unregister shortcut", "action", id, "err", err)
			}
			delete(d.bound, id)
			delete(d.errs, id)
		}
	}
	for _, id := range ids {
		want, have := d.want[id], d.bound[id]
		if want == have && (want == "" || d.errs[id] == "") {
			continue
		}
		if have != "" {
			if err := gs.Unregister(have); err != nil {
				slog.Warn("unregister shortcut", "action", id, "err", err)
			}
			delete(d.bound, id)
		}
		delete(d.errs, id)
		if want == "" {
			continue
		}
		a, ok := d.actions[id]
		if !ok && settings.IsWorkflowShortcut(id) {
			workflow := strings.TrimPrefix(id, "flow:")
			a = Action{ID: id, Run: func() { d.ShowMain("/workspace/automation?run="+workflow, nil) }}
			ok = true
		}
		if !ok && settings.IsToolShortcut(id) {
			tool := strings.TrimPrefix(id, "tool:")
			a = Action{ID: id, Run: func() { d.ShowMain("/tool/"+tool, nil) }}
			ok = true
		}
		if !ok {
			continue
		}
		if err := gs.Register(want, func() { go safeRun(a) }); err != nil {
			d.errs[id] = err.Error()
			continue
		}
		d.bound[id] = want
	}
	status := d.statusLocked()
	go d.App.Event.Emit(EventShortcuts, status)
}

func (d *Desktop) shortcutIDs() []string {
	ids := slices.Clone(settings.ShortcutActions)
	for _, accelerators := range []map[string]string{d.want, d.bound, d.errs} {
		for name := range accelerators {
			if (settings.IsToolShortcut(name) || settings.IsWorkflowShortcut(name)) && !slices.Contains(ids, name) {
				ids = append(ids, name)
			}
		}
	}
	slices.Sort(ids[len(settings.ShortcutActions):])
	return ids
}

// Status reports every shortcut action.
func (d *Desktop) Status() []ShortcutStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.statusLocked()
}

func (d *Desktop) statusLocked() []ShortcutStatus {
	out := make([]ShortcutStatus, 0, len(settings.ShortcutActions))
	for _, id := range d.shortcutIDs() {
		_, ok := d.actions[id]
		ok = ok || settings.IsToolShortcut(id) || settings.IsWorkflowShortcut(id)
		out = append(out, ShortcutStatus{
			Action: id, Accelerator: d.want[id], Available: ok,
			Registered: d.bound[id] != "" && d.errs[id] == "", Error: d.errs[id],
		})
	}
	return out
}

// ShowMain brings the main window to the front and, if route is set, opens it.
func (d *Desktop) ShowMain(route string, input *Handoff) {
	w := d.main.Load()
	if w == nil {
		return
	}
	showInDock()
	w.Show()
	w.UnMinimise()
	w.Focus()
	if route != "" {
		d.App.Event.Emit(EventNavigate, Navigate{Route: route, Input: input})
	}
}

// Float shows the floating window name (creating it on first use) and sends it o.Data.
func (d *Desktop) Float(name string, o FloatOptions) {
	if name == "" || !validName(name) {
		slog.Warn("bad float window name", "name", name)
		return
	}
	if o.Width <= 0 {
		o.Width = 640
	}
	if o.Height <= 0 {
		o.Height = 420
	}
	d.mu.Lock()
	d.floatData[name] = o.Data
	w, ok := d.floats[name]
	if !ok {
		w = d.App.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:             "float-" + name,
			Title:            "OmniKit",
			Width:            o.Width,
			Height:           o.Height,
			Frameless:        true,
			AlwaysOnTop:      true,
			Hidden:           true,
			DisableResize:    true,
			HideOnFocusLost:  o.HideOnBlur,
			URL:              "/#/float/" + name,
			BackgroundColour: application.NewRGB(246, 246, 244),
			Mac: application.MacWindow{
				CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
					application.MacWindowCollectionBehaviorFullScreenAuxiliary,
				WindowLevel: application.MacWindowLevelFloating,
			},
			Windows: application.WindowsWindow{HiddenOnTaskbar: true},
		})
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			if d.quitting.Load() {
				return
			}
			e.Cancel()
			w.Hide()
		})
		d.floats[name] = w
	}
	d.mu.Unlock()
	if o.Bounds != nil {
		w.SetBounds(*o.Bounds)
	} else {
		w.SetSize(o.Width, o.Height)
		w.Center()
	}
	w.Show()
	w.Focus()
	d.App.Event.Emit(EventFloatShow, FloatShown{Name: name, Data: o.Data})
}

// HideFloat hides a floating window.
func (d *Desktop) HideFloat(name string) {
	d.mu.Lock()
	w := d.floats[name]
	d.mu.Unlock()
	if w != nil {
		w.Hide()
	}
}

// FloatData is the data last passed to Float(name).
func (d *Desktop) FloatData(name string) any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.floatData[name]
}

func validName(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// SetLocale sets the tray menu language ("zh-CN" or "en").
func (d *Desktop) SetLocale(loc string) {
	if !slices.Contains([]string{"zh-CN", "en"}, loc) {
		loc = "en"
	}
	d.mu.Lock()
	changed := d.locale != loc
	d.locale = loc
	d.mu.Unlock()
	if changed {
		d.rebuildTray()
	}
}

var trayText = map[string]map[string]string{
	"open":     {"zh-CN": "打开 OmniKit", "en": "Open OmniKit"},
	"settings": {"zh-CN": "设置…", "en": "Settings…"},
	"quit":     {"zh-CN": "退出 OmniKit", "en": "Quit OmniKit"},
	"update":   {"zh-CN": "有新版本 %s…", "en": "New version %s…"},
}

// SetUpdate shows "New version …" in the tray menu ("" removes it).
func (d *Desktop) SetUpdate(version string) {
	d.mu.Lock()
	changed := d.update != version
	d.update = version
	d.mu.Unlock()
	if changed {
		d.rebuildTray()
	}
}

func (d *Desktop) rebuildTray() {
	d.mu.Lock()
	if !d.started {
		d.mu.Unlock()
		return
	}
	loc := d.locale
	update := d.update
	acts := make([]Action, 0, len(d.order))
	for _, id := range d.order {
		if a := d.actions[id]; a.Label != nil {
			acts = append(acts, a)
		}
	}
	d.mu.Unlock()

	tr := func(m map[string]string) string {
		if v := m[loc]; v != "" {
			return v
		}
		return m["en"]
	}
	menu := application.NewMenu()
	menu.Add(tr(trayText["open"])).OnClick(func(*application.Context) { go d.ShowMain("", nil) })
	if update != "" {
		menu.Add(fmt.Sprintf(tr(trayText["update"]), update)).OnClick(func(*application.Context) { go d.ShowMain("/settings/about", nil) })
	}
	if len(acts) > 0 {
		menu.AddSeparator()
		for _, a := range acts {
			menu.Add(tr(a.Label)).OnClick(func(*application.Context) { go safeRun(a) })
		}
	}
	menu.AddSeparator()
	menu.Add(tr(trayText["settings"])).OnClick(func(*application.Context) { go d.ShowMain("/settings", nil) })
	menu.Add(tr(trayText["quit"])).OnClick(func(*application.Context) { go d.Quit() })

	d.trayMu.Lock()
	defer d.trayMu.Unlock()
	if d.tray == nil {
		t := d.App.SystemTray.New()
		t.SetTooltip("OmniKit")
		if runtime.GOOS == "darwin" {
			if len(d.TrayTemplateIcon) > 0 {
				t.SetTemplateIcon(d.TrayTemplateIcon)
			}
		} else {
			if len(d.TrayIcon) > 0 {
				t.SetIcon(d.TrayIcon)
			}
			// Windows: a left click opens the window; the menu is on right click.
			t.OnClick(func() { go d.ShowMain("", nil) })
		}
		d.tray = t
	}
	d.tray.SetMenu(menu)
	d.setTrayVisible()
}

func (d *Desktop) updateTrayVisibility() {
	d.trayMu.Lock()
	defer d.trayMu.Unlock()
	d.setTrayVisible()
}

func (d *Desktop) setTrayVisible() {
	if d.tray == nil {
		return
	}
	if d.keep.Load() {
		d.tray.Show()
	} else {
		d.tray.Hide()
	}
}
