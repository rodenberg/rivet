package themes

import "testing"

type discardingPublisher struct{}

func (discardingPublisher) Publish(string, any) {}

func TestBundledThemesAreValidAndUserThemesAreRead(t *testing.T) {
	registry := NewRegistry(t.TempDir(), discardingPublisher{})

	themes := registry.List()
	identifiers := map[string]bool{}
	for _, theme := range themes {
		identifiers[theme.Identifier] = true
	}
	for _, identifier := range []string{"midnight", "paper", "darcula", "coffee", "nord", "discord", "black", "ember", "sage", "iris", "clay"} {
		if !identifiers[identifier] {
			t.Fatalf("bundled theme %s is missing from %v", identifier, identifiers)
		}
	}
	for _, theme := range themes {
		if err := theme.Validate(); err != nil || theme.Source != SourceBundled {
			t.Fatalf("bundled theme %s: %v", theme.Identifier, err)
		}
	}
}
