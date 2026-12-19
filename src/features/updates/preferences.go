package updates

import "strconv"

// SettingsStore keeps the preferences of updates.
type SettingsStore interface {
	Get(key string) (string, bool, error)
	Set(key string, value string) error
}

// automaticChecksSettingKey stores whether the application looks for updates
// on its own.
const automaticChecksSettingKey = "updates.automatic"

// AutomaticChecks reports whether the application looks for updates on its
// own, which it does until the user turns it off.
func (service *Service) AutomaticChecks() bool {
	service.mutex.RLock()
	settings := service.settings
	service.mutex.RUnlock()

	if settings == nil {
		return true
	}
	value, found, err := settings.Get(automaticChecksSettingKey)
	if err != nil || !found {
		return true
	}
	enabled, err := strconv.ParseBool(value)
	return err != nil || enabled
}

// SetAutomaticChecks turns the periodic check for updates on or off.
func (service *Service) SetAutomaticChecks(enabled bool) error {
	service.mutex.RLock()
	settings := service.settings
	service.mutex.RUnlock()

	if settings == nil {
		return ErrNotConfigured
	}
	return settings.Set(automaticChecksSettingKey, strconv.FormatBool(enabled))
}
