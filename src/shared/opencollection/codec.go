// Package opencollection reads and writes the OpenCollection YAML files
// Bruno writes since version 4: opencollection.yml, folder.yml, one file per
// request and environments/<name>.yml. A file is kept as a YAML node tree:
// only the keys Rivet knows are updated on save, so everything else
// (a Bruno "app" block, a future field, comments) survives.
package opencollection

import (
	"bytes"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SupportedMajorVersion is the OpenCollection major version Rivet writes. A
// collection with a higher one opens read-only.
const SupportedMajorVersion = 1

// CurrentVersion is the version written into new collections.
const CurrentVersion = "1.0.0"

// yamlIndent is the indentation Bruno writes.
const yamlIndent = 2

// Document is a parsed file: its node tree and how its lines end.
type Document struct {
	root        *yaml.Node
	windowsEOLs bool
	// spacedKeys are the top-level keys preceded by a blank line. The YAML
	// library drops blank lines, so they are put back on write. nil means a
	// new file, which gets a blank line before every top-level key but the
	// first, as Bruno writes them.
	spacedKeys map[string]bool
}

// NewDocument returns an empty document for a new file.
func NewDocument() *Document {
	return &Document{root: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{newMapping()}}}
}

// Parse reads a file into a document.
func Parse(data []byte) (*Document, error) {
	root := &yaml.Node{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, root); err != nil {
			return nil, describe(err)
		}
	}
	if root.Kind == 0 {
		return NewDocument(), nil
	}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 && root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the file is not a YAML mapping")
	}
	return &Document{root: root, windowsEOLs: bytes.Contains(data, []byte("\r\n")), spacedKeys: spacedKeys(data)}, nil
}

// spacedKeys finds the top-level keys that follow a blank line.
func spacedKeys(data []byte) map[string]bool {
	keys := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for index := 1; index < len(lines); index++ {
		if key, found := topLevelKey(lines[index]); found && strings.TrimSpace(lines[index-1]) == "" {
			keys[key] = true
		}
	}
	return keys
}

// topLevelKey returns the key a line starts at column 0, if any.
func topLevelKey(line string) (string, bool) {
	if line == "" || line[0] == ' ' || line[0] == '#' || line[0] == '-' {
		return "", false
	}
	index := strings.Index(line, ":")
	if index <= 0 {
		return "", false
	}
	return strings.Trim(line[:index], `"'`), true
}

// space puts the blank lines back before top-level keys.
func (parsed *Document) space(output []byte) []byte {
	lines := strings.Split(string(output), "\n")
	spaced := make([]string, 0, len(lines)+len(parsed.spacedKeys))
	first := true
	for _, line := range lines {
		if key, found := topLevelKey(line); found {
			wanted := parsed.spacedKeys == nil || parsed.spacedKeys[key]
			if !first && wanted && len(spaced) > 0 && strings.TrimSpace(spaced[len(spaced)-1]) != "" {
				spaced = append(spaced, "")
			}
			first = false
		}
		spaced = append(spaced, line)
	}
	return []byte(strings.Join(spaced, "\n"))
}

// describe shortens the parser's error, which starts with "yaml: ".
func describe(err error) error {
	return fmt.Errorf("%s", strings.TrimPrefix(err.Error(), "yaml: "))
}

// mapping returns the root mapping.
func (parsed *Document) mapping() *yaml.Node {
	return document(parsed.root)
}

// clone copies the document so a failed encode leaves the original alone.
func (parsed *Document) clone() *Document {
	return &Document{root: cloneNode(parsed.root), windowsEOLs: parsed.windowsEOLs, spacedKeys: parsed.spacedKeys}
}

func cloneNode(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	copied := *node
	copied.Content = make([]*yaml.Node, len(node.Content))
	for index, item := range node.Content {
		copied.Content[index] = cloneNode(item)
	}
	if node.Alias != nil {
		copied.Alias = cloneNode(node.Alias)
	}
	return &copied
}

// bytes writes the document back, with the line endings it was read with.
func (parsed *Document) bytes() ([]byte, error) {
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(yamlIndent)
	if err := encoder.Encode(parsed.root); err != nil {
		return nil, fmt.Errorf("writing YAML: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("writing YAML: %w", err)
	}
	output := parsed.space(buffer.Bytes())
	if parsed.windowsEOLs {
		output = bytes.ReplaceAll(output, []byte("\n"), []byte("\r\n"))
	}
	return output, nil
}

// MajorVersion reads the major version of an opencollection.yml, 0 when
// missing or unreadable.
func MajorVersion(version string) int {
	major := 0
	for _, character := range strings.TrimSpace(version) {
		if character < '0' || character > '9' {
			break
		}
		major = major*10 + int(character-'0')
	}
	return major
}
