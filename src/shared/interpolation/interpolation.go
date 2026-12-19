// Package interpolation fills {{variables}} in text. Variables are looked
// up through ordered layers (runtime, request, folders, environment,
// collection, global), the process environment, prompt answers, OAuth 2.0
// tokens and the dynamic $random... variables.
package interpolation

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"rivet/src/domain"
)

// Scopes, from the one that wins to the one that loses.
const (
	ScopeData        = "data"
	ScopeRuntime     = "runtime"
	ScopeRequest     = "request"
	ScopeFolder      = "folder"
	ScopeEnvironment = "environment"
	ScopeCollection  = "collection"
	ScopeGlobal      = "global"
	ScopeProcess     = "process"
	ScopeDynamic     = "dynamic"
	ScopePrompt      = "prompt"
	ScopeOAuth       = "oauth2"
)

// maximumDepth bounds nested variables, as a second guard against cycles.
const maximumDepth = 16

var variablePattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// namePattern is what a variable name may contain.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9_.\-]+$`)

// ValidName tells whether a variable name is allowed.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

// Value is a variable's stored value.
type Value struct {
	Raw    string           `json:"raw"`
	Type   domain.ValueType `json:"type"`
	Secret bool             `json:"secret"`
}

// Layer is one scope's variables.
type Layer struct {
	Scope  string           `json:"scope"`
	Label  string           `json:"label"` // the folder path, environment or collection name
	Values map[string]Value `json:"values"`
}

// Context is everything a fill can look up.
type Context struct {
	// Layers are ordered from the one that wins to the one that loses.
	Layers             []Layer
	ProcessEnvironment map[string]string
	PromptAnswers      map[string]string
	OAuth              func(reference string) (string, bool)
}

// Result is filled text and what went wrong on the way.
type Result struct {
	Text       string
	Unresolved []string
	Cycles     []string
	Secrets    []string
}

// Lookup finds a variable by name through the layers.
func (context *Context) Lookup(name string) (Value, Layer, bool) {
	for _, layer := range context.Layers {
		if value, found := layer.Values[name]; found {
			return value, layer, true
		}
	}
	return Value{}, Layer{}, false
}

// Fill replaces every {{variable}} in text. A variable without a value is
// left as written, so the mistake is visible on the wire.
func (context *Context) Fill(text string) Result {
	result := Result{}
	seenUnresolved := map[string]bool{}
	result.Text = context.fill(text, nil, &result, seenUnresolved)
	return result
}

// FillText is Fill without the report.
func (context *Context) FillText(text string) string {
	return context.Fill(text).Text
}

func (context *Context) fill(text string, stack []string, result *Result, seenUnresolved map[string]bool) string {
	if !strings.Contains(text, "{{") {
		return text
	}
	return variablePattern.ReplaceAllStringFunc(text, func(match string) string {
		expression := strings.TrimSpace(match[2 : len(match)-2])
		value, found, secret, nested, cycle := context.resolve(expression, stack, result, seenUnresolved)
		if cycle {
			result.Cycles = append(result.Cycles, expression)
			return match
		}
		if !found {
			if !seenUnresolved[expression] {
				seenUnresolved[expression] = true
				result.Unresolved = append(result.Unresolved, expression)
			}
			return match
		}
		if secret && value != "" {
			result.Secrets = append(result.Secrets, value)
		}
		if !nested {
			return value
		}
		for _, name := range stack {
			if name == expression {
				result.Cycles = append(result.Cycles, expression)
				return match
			}
		}
		if len(stack) >= maximumDepth {
			result.Cycles = append(result.Cycles, expression)
			return match
		}
		return context.fill(value, append(append([]string{}, stack...), expression), result, seenUnresolved)
	})
}

// resolve finds the value of one expression. nested tells whether the value
// may itself hold variables; cycle tells that an object path leads back to
// a variable being filled.
func (context *Context) resolve(expression string, stack []string, result *Result, seenUnresolved map[string]bool) (value string, found bool, secret bool, nested bool, cycle bool) {
	switch {
	case strings.HasPrefix(expression, "$oauth2."):
		if context.OAuth == nil {
			return "", false, false, false, false
		}
		token, ok := context.OAuth(expression)
		return token, ok, true, false, false
	case strings.HasPrefix(expression, "$"):
		generated, ok := Dynamic(strings.TrimPrefix(expression, "$"))
		return generated, ok, false, false, false
	case strings.HasPrefix(expression, "process.env."):
		processValue, ok := context.ProcessEnvironment[strings.TrimPrefix(expression, "process.env.")]
		return processValue, ok, false, false, false
	case strings.HasPrefix(expression, "?"):
		answer, ok := context.PromptAnswers[PromptQuestion(expression)]
		return answer, ok, false, false, false
	}
	if stored, _, ok := context.Lookup(expression); ok {
		return stored.Raw, true, stored.Secret, true, false
	}
	base, rest := splitPath(expression)
	if rest == "" {
		return "", false, false, false, false
	}
	stored, _, ok := context.Lookup(base)
	if !ok {
		return "", false, false, false, false
	}
	// The object is filled with the same guard as nested variables, so a
	// path that leads back to itself stops instead of recursing forever.
	if len(stack) >= maximumDepth {
		return "", false, false, false, true
	}
	for _, name := range stack {
		if name == base {
			return "", false, false, false, true
		}
	}
	resolvedBase := context.fill(stored.Raw, append(append([]string{}, stack...), base), result, seenUnresolved)
	selected, ok := SelectPath(resolvedBase, rest)
	return selected, ok, stored.Secret, false, false
}

// splitPath splits "user.name" or "servers[0].port" at the first "." or "[".
func splitPath(expression string) (string, string) {
	index := strings.IndexAny(expression, ".[")
	if index <= 0 {
		return expression, ""
	}
	return expression[:index], expression[index:]
}

// SelectPath reads a path such as ".name" or "[0].port" from JSON text.
func SelectPath(document string, path string) (string, bool) {
	var current any
	if err := json.Unmarshal([]byte(document), &current); err != nil {
		return "", false
	}
	for _, segment := range pathSegments(path) {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[segment]
			if !ok {
				return "", false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(node) {
				return "", false
			}
			current = node[index]
		default:
			return "", false
		}
	}
	return Stringify(current), true
}

// pathSegments splits ".a[0].b" or "a['x y']" into keys and indexes.
func pathSegments(path string) []string {
	segments := []string{}
	var builder strings.Builder
	flush := func() {
		if builder.Len() > 0 {
			segments = append(segments, builder.String())
			builder.Reset()
		}
	}
	for index := 0; index < len(path); index++ {
		character := path[index]
		switch character {
		case '.':
			flush()
		case '[':
			flush()
			end := strings.IndexByte(path[index:], ']')
			if end < 0 {
				builder.WriteString(path[index+1:])
				index = len(path)
				continue
			}
			segments = append(segments, strings.Trim(path[index+1:index+end], `"'`))
			index += end
		default:
			builder.WriteByte(character)
		}
	}
	flush()
	return segments
}

// Stringify turns a JSON value into the text a variable is filled with:
// strings as they are, everything else as JSON.
func Stringify(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
}

// PromptQuestion returns the question of a "?question" expression.
func PromptQuestion(expression string) string {
	return strings.TrimSpace(strings.TrimPrefix(expression, "?"))
}

// References lists the variable expressions used in texts, once each.
func References(texts ...string) []string {
	seen := map[string]bool{}
	references := []string{}
	for _, text := range texts {
		for _, match := range variablePattern.FindAllStringSubmatch(text, -1) {
			expression := strings.TrimSpace(match[1])
			if !seen[expression] {
				seen[expression] = true
				references = append(references, expression)
			}
		}
	}
	return references
}

// PromptQuestions lists the {{?question}} prompts in texts, once each.
func PromptQuestions(texts ...string) []string {
	questions := []string{}
	for _, reference := range References(texts...) {
		if strings.HasPrefix(reference, "?") {
			questions = append(questions, PromptQuestion(reference))
		}
	}
	return questions
}

// Entry is one variable of the "which variables apply here" view.
type Entry struct {
	Name       string `json:"name"`
	Value      string `json:"value"`
	Scope      string `json:"scope"`
	Label      string `json:"label"`
	Secret     bool   `json:"secret"`
	Overridden bool   `json:"overridden"`
}

// Entries lists every variable of every layer, the winning one first for
// each name, then the ones it overrides.
func (context *Context) Entries() []Entry {
	entries := []Entry{}
	seen := map[string]bool{}
	for _, layer := range context.Layers {
		names := make([]string, 0, len(layer.Values))
		for name := range layer.Values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value := layer.Values[name]
			entries = append(entries, Entry{Name: name, Value: value.Raw, Scope: layer.Scope, Label: layer.Label, Secret: value.Secret, Overridden: seen[name]})
			seen[name] = true
		}
	}
	return entries
}
