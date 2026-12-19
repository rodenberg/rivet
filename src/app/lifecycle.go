package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
)

// lifecycle starts the background components once Wails runs and stops them
// when it quits. It exposes no method to the frontend.
type lifecycle struct {
	services *services
}

// ServiceStartup is called by Wails when the application starts.
func (component *lifecycle) ServiceStartup(context.Context, application.ServiceOptions) error {
	return component.services.start()
}

// ServiceShutdown is called by Wails when the application quits.
func (component *lifecycle) ServiceShutdown() error {
	component.services.shutdown()
	return nil
}

// showWindowWhenNotificationOpens brings the window forward on the target of
// a clicked notification.
func showWindowWhenNotificationOpens(featureServices *services) {
	featureServices.bus.Subscribe(domain.EventNotificationOpened, func(event eventbus.Event) {
		opened, _ := event.Payload.(domain.NotificationOpenedEvent)
		featureServices.showMainWindow(opened.Target)
	})
}

// forwardEventsToFrontend emits every event of the bus to the window under
// the same name.
func forwardEventsToFrontend(bus *eventbus.Bus, instance *application.App) {
	bus.SubscribeAll(func(event eventbus.Event) {
		instance.Event.Emit(event.Name, event.Payload)
	})
}

// showMainWindow brings the main window forward, optionally on a target
// such as "run:<id>" or "tab:<id>".
func (featureServices *services) showMainWindow(target string) {
	window := featureServices.mainWindow
	if window == nil {
		return
	}
	window.Show()
	if window.IsMinimised() {
		window.UnMinimise()
	}
	window.Focus()
	if target != "" {
		featureServices.bus.Publish(domain.EventNavigate, domain.NavigateEvent{Screen: target})
	}
}
