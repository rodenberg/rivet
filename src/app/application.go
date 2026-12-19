// Package app owns the application lifecycle: it creates the Wails
// application, wires the feature services and opens the main window. It
// holds no business logic.
package app

import (
	"embed"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"rivet/src/domain"
	"rivet/src/features/windowchrome"
	"rivet/src/shared/runtimeguard"
)

const (
	applicationName        = "Rivet"
	applicationDescription = "A local API client: collections of requests as plain files"

	mainWindowTitle     = "Rivet"
	mainWindowWidth     = 1440
	mainWindowHeight    = 900
	mainWindowMinWidth  = 960
	mainWindowMinHeight = 600
)

// Run creates the Wails application and blocks until it quits.
func Run(frontendAssets embed.FS) error {
	featureServices, err := newServices()
	if err != nil {
		return err
	}
	defer featureServices.shutdown()

	instance := application.New(application.Options{
		Name:           applicationName,
		Description:    applicationDescription,
		SingleInstance: singleInstance(featureServices),
		Services: []application.Service{
			application.NewService(&lifecycle{services: featureServices}),
			application.NewService(featureServices.Collections),
			application.NewService(featureServices.Environments),
			application.NewService(featureServices.Sending),
			application.NewService(featureServices.Variables),
			application.NewService(featureServices.OAuth),
			application.NewService(featureServices.Cookies),
			application.NewService(featureServices.History),
			application.NewService(featureServices.Network),
			application.NewService(featureServices.Prompts),
			application.NewService(featureServices.Runner),
			application.NewService(featureServices.Importing),
			application.NewService(featureServices.Exporting),
			application.NewService(featureServices.GraphQL),
			application.NewService(featureServices.Tabs),
			application.NewService(featureServices.General),
			application.NewService(featureServices.Notifications),
			application.NewService(featureServices.Themes),
			application.NewService(featureServices.Plugins),
			application.NewService(featureServices.Updates),
			application.NewService(featureServices.WindowChrome),
			application.NewService(featureServices.Application),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendAssets),
			Middleware: func(next http.Handler) http.Handler {
				return runtimeguard.Middleware(featureServices.Sending.MediaMiddleware(next))
			},
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	if err := configureUpdates(instance, featureServices.Updates); err != nil {
		return err
	}

	window := instance.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            mainWindowTitle,
		Width:            mainWindowWidth,
		Height:           mainWindowHeight,
		MinWidth:         mainWindowMinWidth,
		MinHeight:        mainWindowMinHeight,
		BackgroundColour: application.NewRGB(16, 17, 22),
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBarHiddenInsetUnified,
		},
		URL:            "/",
		EnableFileDrop: true,
	})
	featureServices.mainWindow = window

	forwardEventsToFrontend(featureServices.bus, instance)
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		windowchrome.LockToolbar(window.NativeWindow())
	})
	window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		featureServices.Notifications.SetWindowFocused(true)
		go featureServices.Collections.CheckForChanges()
	})
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		featureServices.Notifications.SetWindowFocused(false)
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		featureServices.bus.Publish(domain.EventFilesDropped, filesDropped(event.Context().DroppedFiles(), event.Context().DropTargetDetails()))
	})
	instance.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		featureServices.showMainWindow("")
	})
	showWindowWhenNotificationOpens(featureServices)

	return instance.Run()
}
