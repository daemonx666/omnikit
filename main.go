package main

import (
	"embed"
	"log"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/daemonx666/omnikit/internal/ai"
	"github.com/daemonx666/omnikit/internal/appsvc"
	"github.com/daemonx666/omnikit/internal/desktop"
	"github.com/daemonx666/omnikit/internal/filesvc"
	"github.com/daemonx666/omnikit/internal/jobs"
	"github.com/daemonx666/omnikit/internal/localfiles"
	"github.com/daemonx666/omnikit/internal/media"
	"github.com/daemonx666/omnikit/internal/models"
	"github.com/daemonx666/omnikit/internal/outpath"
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
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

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

	currentSettings := func() settings.Settings {
		s, err := store.Load()
		if err != nil {
			slog.Warn("load settings", "err", err)
		}
		return s
	}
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
	appService.OnChange = func(s settings.Settings) {
		desk.Apply(s)
		// Every window keeps a copy of the settings; tell them all.
		app.Event.Emit("settings:changed", s)
	}
	desk.Apply(currentSettings())

	app = application.New(application.Options{
		Name:        "OmniKit",
		Description: "Local-first all-in-one toolbox",
		Services: []application.Service{
			application.NewService(appService),
			application.NewService(desktop.NewService(desk)),
			application.NewService(filesvc.New()),
			application.NewService(securestore.NewService(secure)),
			application.NewService(jobs.NewService(queue)),
			application.NewService(imagetools.New(imagetools.Deps(deps))),
			application.NewService(pdftools.New(pdftools.Deps(deps))),
			application.NewService(filetools.New(filetools.Deps(deps))),
			application.NewService(officetools.New(officetools.Deps(deps))),
			application.NewService(devtools.New(devtools.Deps(deps))),
			application.NewService(&media.Service{FF: ff, SaveOverride: func(name, p string) error {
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
			}}),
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
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: local.Middleware,
		},
		Mac: application.MacOptions{
			// Closing the window hides it while "keep running" is on; desktop.AttachMain quits otherwise.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		ShouldQuit: desk.ShouldQuit,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "io.github.daemonx666.omnikit",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { desk.ShowMain("", nil) },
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

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
