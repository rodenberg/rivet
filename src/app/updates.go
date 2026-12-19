package app

import (
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"rivet/src/features/updates"
)

// configureUpdates connects the update service to the Wails updater and the
// GitHub releases of the repository the updates feature names. Without a
// repository it does nothing: the service stays unconfigured and no update
// request is ever sent. The updater runs without its own window: the
// application asks before installing, shows the progress itself and restarts
// only when the user says so.
func configureUpdates(instance *application.App, service *updates.Service) error {
	if !updates.Configured() {
		return nil
	}
	provider, err := updates.NewGitHubProvider(updates.Repository, func() time.Duration {
		return updates.MinimumAgeOf(service)
	})
	if err != nil {
		return fmt.Errorf("configure update provider: %w", err)
	}

	if err := instance.Updater.Init(updater.Config{
		CurrentVersion: Version,
		Providers:      []updater.Provider{provider},
		Window:         updater.WindowNone,
	}); err != nil {
		return fmt.Errorf("configure updater: %w", err)
	}

	updates.Use(service, instance.Updater, updates.GitHubChangelog{Repository: updates.Repository})
	return nil
}
