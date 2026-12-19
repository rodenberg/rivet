package updates

import "testing"

type memorySettings map[string]string

func (settings memorySettings) Get(key string) (string, bool, error) {
	value, found := settings[key]
	return value, found, nil
}

func (settings memorySettings) Set(key, value string) error {
	settings[key] = value
	return nil
}

func TestAutomaticChecksAreOnUntilTurnedOff(t *testing.T) {
	service := NewService(memorySettings{}, "0.8.0")
	if !service.AutomaticChecks() {
		t.Fatal("automatic checks should start on")
	}
	if err := service.SetAutomaticChecks(false); err != nil {
		t.Fatal(err)
	}
	if service.AutomaticChecks() {
		t.Fatal("automatic checks should be off once turned off")
	}
}
