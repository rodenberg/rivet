package domain

import "strings"

// Appearance tells whether a theme is light or dark.
type Appearance string

// Appearances.
const (
	AppearanceLight Appearance = "light"
	AppearanceDark  Appearance = "dark"
)

// Theme overrides the design tokens of the interface and the palette of the
// terminals. Tokens are CSS custom properties such as "--color-accent";
// terminal colors use the xterm.js theme keys such as "background".
type Theme struct {
	Identifier string            `json:"identifier"`
	Name       string            `json:"name"`
	Appearance Appearance        `json:"appearance"`
	Tokens     map[string]string `json:"tokens"`
	Terminal   map[string]string `json:"terminal"`
	Source     string            `json:"source"`
}

// Validate reports whether the theme can be applied. Token names must be CSS
// custom properties and values must not escape their declaration.
func (theme Theme) Validate() error {
	if strings.TrimSpace(theme.Identifier) == "" || strings.TrimSpace(theme.Name) == "" {
		return errEmptyField("theme identifier and name")
	}
	if theme.Appearance != AppearanceLight && theme.Appearance != AppearanceDark {
		return errInvalidField("theme appearance must be light or dark")
	}
	for name, value := range theme.Tokens {
		if !strings.HasPrefix(name, "--") || strings.ContainsAny(value, ";{}") {
			return errInvalidField("theme token " + name + " is invalid")
		}
	}
	return nil
}
