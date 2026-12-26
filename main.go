package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/daemonx666/omnikit/internal/automation"
	"github.com/daemonx666/omnikit/internal/calendar"
	"github.com/daemonx666/omnikit/internal/insights"
	"github.com/daemonx666/omnikit/internal/localai"
	"github.com/daemonx666/omnikit/internal/portability"
	"github.com/daemonx666/omnikit/internal/workbench"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/appsvc"
	"github.com/daemonx666/omnikit/internal/autostart"
	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/diag"
	"github.com/daemonx666/omnikit/internal/filesvc"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/localfiles"
	"github.com/daemonx666/omnikit/internal/logx"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
	"github.com/daemonx666/omnikit/internal/outpath"
	"github.com/daemonx666/omnikit/internal/platform"
	"github.com/daemonx666/omnikit/internal/securestore"
	"github.com/daemonx666/omnikit/internal/settings"
	"github.com/daemonx666/omnikit/internal/tools/aisystools"
	"github.com/daemonx666/omnikit/internal/tools/aitools"
	"github.com/daemonx666/omnikit/internal/tools/capturetools"
	"github.com/daemonx666/omnikit/internal/tools/cliptools"
	"github.com/daemonx666/omnikit/internal/tools/devtools"
	"github.com/daemonx666/omnikit/internal/tools/docqa"
	"github.com/daemonx666/omnikit/internal/tools/filetools"
	"github.com/daemonx666/omnikit/internal/tools/imagetools"
	"github.com/daemonx666/omnikit/internal/tools/mediatools"
	"github.com/daemonx666/omnikit/internal/tools/officetools"
	"github.com/daemonx666/omnikit/internal/tools/pdftools"
	"github.com/daemonx666/omnikit/internal/tools/speechtools"
	"github.com/daemonx666/omnikit/internal/tools/visiontools"
	"github.com/daemonx666/omnikit/internal/tools/wifitools"
	"github.com/daemonx666/omnikit/internal/update"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// frontend/package.json is the single source of the app version.
//
//go:embed frontend/package.json
var packageJSON []byte

// appVersion returns the "version" field of frontend/package.json.
func appVersion() string {
	var p struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(packageJSON, &p) != nil || p.Version == "" {
		return "0.0.0"
	}
	return p.Version
}

// executable is the running program's real path, for the login item.
func executable() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return p
}

// FilesDroppedEvent is emitted to the front end when files are dropped on the window.
const FilesDroppedEvent = "files:dropped"

// FilesDropped is the payload of FilesDroppedEvent.
type FilesDropped struct {
	Paths []string `json:"paths"`
	// Target is the id of the element with data-file-drop-target that received the drop ("" if none).
	Target string `json:"target"`
}

func main() {
	path, err := settings.DefaultPath()
	if err != nil {
		// Fall back to the working directory; settings still work for this session.
		path = filepath.Join(".", "omnikit-settings.json")
	}
	store := settings.NewStore(path)
	dataDir := filepath.Dir(path)
	version := appVersion()
	background := slices.Contains(os.Args[1:], autostart.Flag)

	closeLog, err := logx.Setup(filepath.Join(dataDir, "logs"))
	if err != nil {
		slog.Warn("log file unavailable", "err", logx.Scrub(err.Error()))
	}
	defer closeLog()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic", "panic", r, "stack", logx.Scrub(string(debug.Stack())))
			closeLog()
			panic(r)
		}
	}()

	currentSettings := func() settings.Settings {
		s, err := store.Load()
		if err != nil {
			slog.Warn("load settings", "err", logx.Scrub(err.Error()))
		}
		return s
	}
	startup := currentSettings()
	slog.Info("start", "version", version, "os", platform.OSVersion(), "arch", runtime.GOARCH,
		"language", startup.Language, "background", background)
	deps := struct {
		DataDir        string
		NetworkAllowed func(string) bool
	}{
		DataDir: dataDir,
		NetworkAllowed: func(id string) bool {
			return slices.Contains(currentSettings().NetworkTools, id)
		},
	}

	var app *application.App
	ff := &media.FFmpeg{Loc: &media.Locator{
		DataDir:   dataDir,
		Overrides: func() map[string]string { return currentSettings().BinaryPaths },
	}}
	modelManager := &models.Manager{
		Dir:            filepath.Join(dataDir, "models"),
		Emit:           func(e models.ProgressEvent) { app.Event.Emit(models.EventName, e) },
		NetworkAllowed: deps.NetworkAllowed,
	}
	local := localfiles.New()
	desk := desktop.New()
	desk.TrayTemplateIcon = desktop.TemplateIcon(36)
	desk.TrayIcon = desktop.ScaledIcon(appIcon, 32)
	desk.Handle(desktop.Action{
		ID:    settings.ShortcutPalette,
		Label: map[string]string{"zh-CN": "命令面板", "en": "Command Palette"},
		Run: func() {
			desk.Float("palette", desktop.FloatOptions{Width: 640, Height: 440, HideOnBlur: true})
		},
	})
	for _, x := range []struct{ id, zh, en, route string }{
		{settings.ShortcutToday, "今日工作台", "Today", "/"}, {settings.ShortcutCapture, "快速记录", "Quick capture", "/workspace/inbox?new=inbox"}, {settings.ShortcutFlows, "自动化", "Automations", "/workspace/automation"},
	} {
		desk.Handle(desktop.Action{ID: x.id, Label: map[string]string{"zh-CN": x.zh, "en": x.en}, Run: func() { desk.ShowMain(x.route, nil) }})
	}
	desk.Handle(desktop.Action{ID: settings.ShortcutMonitor, Label: map[string]string{"zh-CN": "系统概览", "en": "System monitor"}, Run: func() { desk.Float("monitor", desktop.FloatOptions{Width: 340, Height: 260, HideOnBlur: true}) }})
	secure := securestore.New(filepath.Join(dataDir, "secure"), securestore.OSKeyring{})
	m4 := struct {
		DataDir        string
		NetworkAllowed func(string) bool
		Desktop        *desktop.Desktop
		Settings       func() settings.Settings
		Secure         *securestore.Store
	}{dataDir, deps.NetworkAllowed, desk, currentSettings, secure}
	gateway := &ai.Gateway{Settings: currentSettings, Keys: secure}
	m5 := struct {
		DataDir        string
		NetworkAllowed func(string) bool
		Desktop        *desktop.Desktop
		Settings       func() settings.Settings
		Secure         *securestore.Store
		AI             *ai.Gateway
	}{dataDir, deps.NetworkAllowed, desk, currentSettings, secure, gateway}
	m3 := struct {
		DataDir        string
		NetworkAllowed func(string) bool
		FF             *media.FFmpeg
		Models         *models.Manager
		Local          *localfiles.Registry
	}{dataDir, deps.NetworkAllowed, ff, modelManager, local}

	registry := jobs.NewRegistry()
	imagetools.Register(registry, imagetools.Deps(deps))
	pdftools.Register(registry, pdftools.Deps(deps))
	filetools.Register(registry, filetools.Deps(deps))
	officetools.Register(registry, officetools.Deps(deps))
	devtools.Register(registry, devtools.Deps(deps))
	mediatools.Register(registry, mediatools.Deps(m3))
	speechtools.Register(registry, speechtools.Deps(m3))
	visiontools.Register(registry, visiontools.Deps(m3))
	cliptools.Register(registry, cliptools.Deps(m4))
	capturetools.Register(registry, capturetools.Deps(m4))
	wifitools.Register(registry, wifitools.Deps(m4))
	aitools.Register(registry, aitools.Deps(m5))
	docqa.Register(registry, docqa.Deps(m5))
	aisystools.Register(registry, aisystools.Deps(m5))
	queue := jobs.NewQueue(registry,
		func(u jobs.Update) { app.Event.Emit(jobs.EventName, u) },
		func() outpath.Policy {
			s := currentSettings()
			if s.OutputMode == settings.OutputFolder && s.OutputFolder != "" {
				return outpath.Policy{Folder: s.OutputFolder}
			}
			return outpath.Policy{}
		},
	)

	appService := appsvc.New(store)
	// saveWith changes settings from Go and tells every window.
	saveWith := func(fn func(*settings.Settings)) error {
		s := currentSettings()
		fn(&s)
		_, err := appService.SaveSettings(s)
		return err
	}

	// Launch at login: the system's login item is the truth. Once the app has
	// started (a second instance never gets that far), make the setting match
	// it and point an existing item at this copy of the app, which may have
	// been moved since.
	syncLoginItem := func() {
		on, err := autostart.Enabled()
		if err != nil {
			slog.Warn("read login item", "err", logx.Scrub(err.Error()))
			return
		}
		if on {
			if err := autostart.Set(true, executable()); err != nil {
				slog.Warn("refresh login item", "err", logx.Scrub(err.Error()))
			}
		}
		if currentSettings().LaunchAtLogin != on {
			if err := saveWith(func(c *settings.Settings) { c.LaunchAtLogin = on }); err != nil {
				slog.Warn("save settings", "err", logx.Scrub(err.Error()))
			}
		}
	}
	applyLoginItem := func(s settings.Settings) {
		on, err := autostart.Enabled()
		if err != nil || on == s.LaunchAtLogin {
			return
		}
		if err := autostart.Set(s.LaunchAtLogin, executable()); err != nil {
			slog.Warn("set login item", "on", s.LaunchAtLogin, "err", logx.Scrub(err.Error()))
			// Show the real state again.
			go saveWith(func(c *settings.Settings) { c.LaunchAtLogin = on })
			return
		}
		slog.Info("login item", "on", s.LaunchAtLogin)
	}

	updates := update.New(update.Deps{
		Version:  version,
		Settings: currentSettings,
		Update:   saveWith,
		Emit: func(st update.Status) {
			latest := ""
			if st.Latest != nil {
				latest = st.Latest.Version
			}
			desk.SetUpdate(latest)
			app.Event.Emit(update.EventName, st)
		},
	})
	var lastUpdateCheck atomic.Bool
	lastUpdateCheck.Store(startup.UpdateCheck)

	appService.OnChange = func(s settings.Settings) {
		desk.Apply(s)
		applyLoginItem(s)
		if lastUpdateCheck.Swap(s.UpdateCheck) != s.UpdateCheck {
			updates.Poke()
		}
		// Every window keeps a copy of the settings; tell them all.
		app.Event.Emit("settings:changed", s)
	}
	desk.Apply(currentSettings())
	mediaService := &media.Service{FF: ff, SaveOverride: func(name, p string) error {
		s := currentSettings()
		if s.BinaryPaths == nil {
			s.BinaryPaths = map[string]string{}
		}
		if p == "" {
			delete(s.BinaryPaths, name)
		} else {
			s.BinaryPaths[name] = p
		}
		_, err := store.Save(s)
		return err
	}}
	diagService := diag.New(diag.Deps{
		Version:  version,
		DataDir:  dataDir,
		Settings: currentSettings,
		Program:  mediaService.MediaProgram,
		Models:   func() []models.Status { return modelManager.List("") },
		LaunchAtLogin: func() bool {
			on, _ := autostart.Enabled()
			return on
		},
	})

	// Workspace services are isolated from the existing tool databases.
	serviceCtx, cancelServices := context.WithCancel(context.Background())
	var lifecycle sync.Mutex
	notifier := notifications.New()
	var notificationsReady atomic.Bool
	notifier.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error == nil {
			desk.ShowMain("/workspace/notifications", nil)
		}
	})
	emit := func(event string, payload any) {
		if app != nil && serviceCtx.Err() == nil {
			app.Event.Emit(event, payload)
		}
	}
	workspace := workbench.New(workbench.Deps{DataDir: dataDir, Emit: emit,
		Permission: func(request bool) (bool, error) {
			if !notificationsReady.Load() {
				return false, nil
			}
			if request {
				return notifier.RequestNotificationAuthorization()
			}
			return notifier.CheckNotificationAuthorization()
		},
		Notify: func(id, title, body string) error {
			if !notificationsReady.Load() {
				return os.ErrPermission
			}
			allowed, err := notifier.CheckNotificationAuthorization()
			if err != nil {
				return err
			}
			if !allowed || serviceCtx.Err() != nil {
				return os.ErrPermission
			}
			return notifier.SendNotification(notifications.NotificationOptions{ID: id, Title: title, Body: body})
		}})
	flows, flowErr := automation.New(automation.Deps{DataDir: dataDir, Registry: registry, AI: gateway, Brief: workspace.Brief, Capture: workspace.Capture, Notify: workspace.Notify, Emit: emit})
	services := []application.Service{application.NewService(workspace), application.NewService(calendar.New()), application.NewService(localai.New()), application.NewService(insights.NewService()), application.NewService(portability.NewService())}
	if flowErr == nil {
		services = append(services, application.NewService(flows))
	} else {
		slog.Error("automation unavailable", "err", logx.Scrub(flowErr.Error()))
	}
	// AppKit may terminate without returning from Run. The Wails hook and
	// fallback for early returns share one stop operation. Stop producers
	// before the database that receives their output and notifications.
	shutdown := sync.OnceFunc(func() {
		cancelServices()
		lifecycle.Lock()
		defer lifecycle.Unlock()
		hadNotifications := notificationsReady.Swap(false)
		if flows != nil {
			flows.Close()
		}
		workspace.Close()
		if hadNotifications {
			if err := notifier.ServiceShutdown(); err != nil {
				slog.Warn("notification shutdown", "err", logx.Scrub(err.Error()))
			}
		}
	})
	defer shutdown()
	app = application.New(application.Options{
		OnShutdown:  shutdown,
		Name:        "OmniKit",
		Description: "Personal workspace and local tools",
		Services: append(services,
			application.NewService(appService),
			application.NewService(desktop.NewService(desk)),
			application.NewService(updates),
			application.NewService(diagService),
			application.NewService(filesvc.New()),
			application.NewService(securestore.NewService(secure)),
			application.NewService(jobs.NewService(queue)),
			application.NewService(imagetools.New(imagetools.Deps(deps))),
			application.NewService(pdftools.New(pdftools.Deps(deps))),
			application.NewService(filetools.New(filetools.Deps(deps))),
			application.NewService(officetools.New(officetools.Deps(deps))),
			application.NewService(devtools.New(devtools.Deps(deps))),
			application.NewService(mediaService),
			application.NewService(models.NewService(modelManager)),
			application.NewService(localfiles.NewService(local)),
			application.NewService(mediatools.New(mediatools.Deps(m3))),
			application.NewService(speechtools.New(speechtools.Deps(m3))),
			application.NewService(visiontools.New(visiontools.Deps(m3))),
			application.NewService(cliptools.New(cliptools.Deps(m4))),
			application.NewService(capturetools.New(capturetools.Deps(m4))),
			application.NewService(wifitools.New(wifitools.Deps(m4))),
			application.NewService(ai.NewService(gateway, func(name string, data any) { app.Event.Emit(name, data) })),
			application.NewService(aitools.New(aitools.Deps(m5))),
			application.NewService(docqa.New(docqa.Deps(m5))),
			application.NewService(aisystools.New(aisystools.Deps(m5))),
		),
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: local.Middleware,
		},
		Mac: application.MacOptions{
			// Closing the window hides it while "keep running" is on; desktop.AttachMain quits otherwise.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
			// A login start runs menu bar only; desktop.ShowMain brings the Dock icon back.
			ActivationPolicy: activationPolicy(background),
		},
		ShouldQuit: desk.ShouldQuit,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.daemonx666.omnikit",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				// A login start while OmniKit already runs should not pop up the window.
				if !slices.Contains(d.Args, autostart.Flag) {
					desk.ShowMain("", nil)
				}
			},
		},
	})
	desk.Bind(app)

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:           "main",
		Title:          "OmniKit",
		Width:          1200,
		Height:         760,
		MinWidth:       960,
		MinHeight:      600,
		Hidden:         background,
		EnableFileDrop: true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 44,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(246, 246, 244),
		URL:              "/",
	})
	desk.AttachMain(win)
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		payload := FilesDropped{Paths: e.Context().DroppedFiles()}
		if t := e.Context().DropTargetDetails(); t != nil {
			payload.Target = t.ElementID
		}
		app.Event.Emit(FilesDroppedEvent, payload)
	})

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		lifecycle.Lock()
		defer lifecycle.Unlock()
		if serviceCtx.Err() != nil {
			return
		}
		go syncLoginItem()
		updates.Start(serviceCtx)
		if err := notifier.ServiceStartup(serviceCtx, application.ServiceOptions{}); err == nil {
			notificationsReady.Store(true)
		} else {
			slog.Warn("native notifications unavailable", "err", logx.Scrub(err.Error()))
		}
		workspace.Start()
		if flows != nil {
			flows.Start()
		}
	})
	if err := app.Run(); err != nil {
		shutdown()
		log.Fatal(err)
	}
}

func activationPolicy(background bool) application.ActivationPolicy {
	if background {
		return application.ActivationPolicyAccessory
	}
	return application.ActivationPolicyRegular
}
