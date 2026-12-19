package app

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"rivet/src/features/collections"
	"rivet/src/features/cookies"
	"rivet/src/features/environments"
	"rivet/src/features/exporting"
	"rivet/src/features/general"
	"rivet/src/features/graphql"
	"rivet/src/features/history"
	"rivet/src/features/importing"
	"rivet/src/features/network"
	"rivet/src/features/notifications"
	"rivet/src/features/oauth"
	"rivet/src/features/plugins"
	"rivet/src/features/prompts"
	"rivet/src/features/runner"
	"rivet/src/features/scripting"
	"rivet/src/features/sending"
	"rivet/src/features/settings"
	"rivet/src/features/tabs"
	"rivet/src/features/themes"
	"rivet/src/features/updates"
	"rivet/src/features/windowchrome"
	"rivet/src/shared/applicationpaths"
	"rivet/src/shared/database"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/secrets"
	"rivet/src/shared/transport"
)

// memorySecretsVariable keeps the secrets in memory instead of the
// Keychain, for a throwaway test profile.
const memorySecretsVariable = "RIVET_MEMORY_SECRETS"

// pruneInterval is how often the history is pruned while the app runs.
const pruneInterval = 24 * time.Hour

// services holds the feature services bound to the frontend and the
// components they share. Dependencies are wired here so features never
// construct each other.
type services struct {
	shutdownOnce sync.Once
	paths        applicationpaths.Paths
	home         string
	database     *sql.DB
	bus          *eventbus.Bus
	settings     *settings.Repository
	secrets      secrets.Store
	client       *transport.Client
	mainWindow   *application.WebviewWindow
	stopPruning  chan struct{}

	Collections   *collections.Service
	Environments  *environments.Service
	Sending       *sending.Service
	Variables     *sending.Variables
	OAuth         *oauth.Service
	Cookies       *cookies.Service
	History       *history.Service
	Network       *network.Service
	Prompts       *prompts.Service
	Runner        *runner.Service
	Importing     *importing.Service
	Exporting     *exporting.Service
	GraphQL       *graphql.Service
	Tabs          *tabs.Service
	General       *general.Service
	Notifications *notifications.Service
	Themes        *themes.Service
	Plugins       *plugins.Service
	Updates       *updates.Service
	WindowChrome  *windowchrome.Service
	Application   *ApplicationService
}

func newServices() (*services, error) {
	paths, err := applicationpaths.Resolve()
	if err != nil {
		return nil, err
	}
	connection, err := database.Open(paths.DatabaseFile())
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		connection.Close()
		return nil, fmt.Errorf("locating the home folder: %w", err)
	}
	var secretStore secrets.Store = secrets.NewStore(paths.Root)
	if os.Getenv(memorySecretsVariable) != "" {
		secretStore = secrets.NewMemoryStore()
	}
	bus := eventbus.New()
	settingsStore := settings.NewRepository(connection)
	featureServices := &services{paths: paths, home: home, database: connection, bus: bus, settings: settingsStore, secrets: secretStore, client: transport.NewClient()}
	featureServices.Application = &ApplicationService{services: featureServices}

	featureServices.General = general.NewService(settingsStore, bus, home)
	featureServices.Notifications = notifications.NewService(connection, settingsStore, bus)
	featureServices.Notifications.SetSystemSwitch(featureServices.General.SystemNotifications)
	themeRegistry := themes.NewRegistry(paths.ThemesDirectory(), bus)
	featureServices.Themes = themes.NewService(themeRegistry)
	featureServices.Plugins = plugins.NewService(plugins.Dependencies{
		Directory:  paths.PluginsDirectory(),
		Themes:     themeRegistry,
		Settings:   settingsStore,
		Publisher:  bus,
		ShowFolder: showFolder,
	})
	featureServices.Updates = updates.NewService(settingsStore, Version)
	featureServices.WindowChrome = windowchrome.NewService(featureServices.nativeWindow)
	featureServices.Prompts = prompts.NewService(bus)
	featureServices.Tabs = tabs.NewService(connection)
	featureServices.Cookies = cookies.NewService(connection, settingsStore, bus)
	featureServices.History = history.NewService(connection, settingsStore, bus, paths.ResponsesDirectory())
	featureServices.Network = network.NewService(connection, settingsStore, secretStore, bus, featureServices.client)
	featureServices.OAuth = oauth.NewService(connection, secretStore, bus, openInBrowser)

	featureServices.Collections = collections.NewService(collections.Dependencies{
		Database:      connection,
		Publisher:     bus,
		DefaultFolder: featureServices.General.DefaultFolder,
		PathChanged: func(collection string, oldPath string, newPath string, newCollection string) {
			featureServices.Tabs.RenamePath(collection, oldPath, newPath, newCollection)
			featureServices.History.RenamePath(collection, oldPath, newPath, newCollection)
		},
	})
	featureServices.Environments = environments.NewService(environments.Dependencies{
		GlobalDirectory: paths.EnvironmentsDirectory(),
		Collections:     featureServices.Collections,
		Secrets:         secretStore,
		Settings:        settingsStore,
		Publisher:       bus,
	})

	featureServices.Sending = sending.NewService(sending.Dependencies{
		Collections:  collectionsForSending{featureServices.Collections},
		Environments: featureServices.Environments,
		Network:      networkForSending{featureServices.Network},
		OAuth:        oauthForSending{featureServices.OAuth},
		Cookies:      featureServices.Cookies,
		History:      historyForSending{featureServices.History},
		Prompts:      featureServices.Prompts,
		Notifier:     notifier{services: featureServices},
		Engine:       scripting.NewEngine(),
		Client:       featureServices.client,
		Publisher:    bus,
		Version:      Version,
		Home:         home,
		OpenBrowser:  openInBrowser,
		ChooseSave:   featureServices.Application.chooseSave,
	})
	featureServices.Variables = sending.NewVariables(featureServices.Sending)

	featureServices.Runner = runner.NewService(runner.Dependencies{
		Database:    connection,
		Settings:    settingsStore,
		Publisher:   bus,
		Collections: collectionsForRunner{service: featureServices.Collections, environments: featureServices.Environments},
		Execute:     featureServices.executeForRunner,
		Notifier:    notifier{services: featureServices},
		ChooseSave:  featureServices.Application.chooseSave,
		ChooseFile:  featureServices.Application.chooseOneFile,
	})
	featureServices.Importing = importing.NewService(importing.Dependencies{
		Collections:      collectionsForImporting{featureServices.Collections},
		Environments:     featureServices.Environments,
		ChooseFile:       featureServices.Application.chooseOneFile,
		ParseEnvironment: environments.ParseEnvironmentFile,
	})
	featureServices.Exporting = exporting.NewService(collectionsForExporting{featureServices.Collections}, featureServices.Environments.Export, featureServices.Application.chooseSave)
	featureServices.GraphQL = graphql.NewService(connection, featureServices.introspect, featureServices.Application.chooseOneFile)
	return featureServices, nil
}

// start runs once the application runs: plugins, collections, pruning and
// the interrupted runs of the last session.
func (featureServices *services) start() error {
	if err := featureServices.Notifications.Start(featureServices.context()); err != nil {
		slog.Warn("starting the notifications", "error", err)
	}
	featureServices.Plugins.Reload()
	featureServices.Runner.MarkInterrupted()
	if err := featureServices.Collections.Start(); err != nil {
		slog.Warn("opening the collections", "error", err)
	}
	if err := featureServices.History.Prune(); err != nil {
		slog.Warn("pruning the history", "error", err)
	}
	featureServices.stopPruning = make(chan struct{})
	go func(stop chan struct{}) {
		ticker := time.NewTicker(pruneInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_ = featureServices.History.Prune()
			}
		}
	}(featureServices.stopPruning)
	return nil
}

func (featureServices *services) shutdown() {
	featureServices.shutdownOnce.Do(featureServices.stop)
}

func (featureServices *services) stop() {
	if featureServices.stopPruning != nil {
		close(featureServices.stopPruning)
	}
	featureServices.Sending.CancelAll()
	featureServices.Runner.StopAll()
	featureServices.Collections.Stop()
	featureServices.Cookies.ClearOnExit()
	featureServices.Notifications.Stop()
	_ = featureServices.database.Close()
}

// nativeWindow returns the platform window once the application runs.
func (featureServices *services) nativeWindow() unsafe.Pointer {
	if featureServices.mainWindow == nil {
		return nil
	}
	return featureServices.mainWindow.NativeWindow()
}
