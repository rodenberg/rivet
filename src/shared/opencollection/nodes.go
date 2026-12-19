package opencollection

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The helpers below read and update a YAML node tree in place, so keys the
// codec does not know survive a save with their order and comments.

const (
	stringTag   = "!!str"
	integerTag  = "!!int"
	booleanTag  = "!!bool"
	mapTag      = "!!map"
	sequenceTag = "!!seq"
	nullTag     = "!!null"
)

func newMapping() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: mapTag}
}

func newSequence() *yaml.Node {
	return &yaml.Node{Kind: yaml.SequenceNode, Tag: sequenceTag}
}

// stringNode is a string scalar. Multi-line text is written as block text so
// it diffs line by line.
func stringNode(value string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: stringTag, Value: value}
	if strings.Contains(value, "\n") && blockSafe(value) {
		node.Style = yaml.LiteralStyle
	}
	return node
}

// blockSafe tells whether text can be written as a literal block: trailing
// spaces on a line and leading blank lines are lost or rejected by it.
func blockSafe(value string) bool {
	for _, line := range strings.Split(value, "\n") {
		if strings.HasSuffix(line, " ") || strings.HasSuffix(line, "\t") {
			return false
		}
	}
	return !strings.HasPrefix(value, "\n") && !strings.HasPrefix(value, " ")
}

func integerNode(value int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: integerTag, Value: strconv.Itoa(value)}
}

func booleanNode(value bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: booleanTag, Value: strconv.FormatBool(value)}
}

// document returns the root mapping of a parsed document, creating it when
// the document is empty.
func document(root *yaml.Node) *yaml.Node {
	if root.Kind == 0 {
		root.Kind = yaml.DocumentNode
	}
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
			root.Content = []*yaml.Node{newMapping()}
		}
		return root.Content[0]
	}
	return root
}

// get returns the value of key in a mapping, or nil.
func get(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			return mapping.Content[index+1]
		}
	}
	return nil
}

// path follows keys through nested mappings.
func path(mapping *yaml.Node, keys ...string) *yaml.Node {
	current := mapping
	for _, key := range keys {
		current = get(current, key)
		if current == nil {
			return nil
		}
	}
	return current
}

// set replaces the value of key, or appends the key at the end.
func set(mapping *yaml.Node, key string, value *yaml.Node) {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			keep := mapping.Content[index+1]
			// A scalar keeps its comments when replaced by a scalar.
			if keep.Kind == yaml.ScalarNode && value.Kind == yaml.ScalarNode {
				value.HeadComment, value.LineComment, value.FootComment = keep.HeadComment, keep.LineComment, keep.FootComment
				if keep.Value == value.Value && keep.Tag == value.Tag {
					return
				}
				// Keep the quoting style the file used when it still fits.
				if value.Style == 0 && keep.Style != yaml.LiteralStyle && keep.Style != yaml.FoldedStyle && !strings.Contains(value.Value, "\n") {
					value.Style = keep.Style
				}
			}
			mapping.Content[index+1] = value
			return
		}
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: stringTag, Value: key}, value)
}

// child returns the mapping under key, creating it when missing.
func child(mapping *yaml.Node, key string) *yaml.Node {
	existing := get(mapping, key)
	if existing != nil && existing.Kind == yaml.MappingNode {
		return existing
	}
	created := newMapping()
	set(mapping, key, created)
	return created
}

// remove deletes key from a mapping.
func remove(mapping *yaml.Node, key string) {
	if mapping == nil {
		return
	}
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value == key {
			mapping.Content = append(mapping.Content[:index], mapping.Content[index+2:]...)
			return
		}
	}
}

// setText sets a string, or removes the key when the text is empty.
func setText(mapping *yaml.Node, key string, value string) {
	if value == "" {
		remove(mapping, key)
		return
	}
	set(mapping, key, stringNode(value))
}

// setBool sets a boolean, or removes the key when it equals the default.
func setBool(mapping *yaml.Node, key string, value bool, fallback bool) {
	if value == fallback {
		remove(mapping, key)
		return
	}
	set(mapping, key, booleanNode(value))
}

// pruneEmpty removes key when its mapping or sequence has no content.
func pruneEmpty(mapping *yaml.Node, key string) {
	value := get(mapping, key)
	if value != nil && (value.Kind == yaml.MappingNode || value.Kind == yaml.SequenceNode) && len(value.Content) == 0 {
		remove(mapping, key)
	}
}

// text returns the string value of a scalar, or "".
func text(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag == nullTag {
		return ""
	}
	return node.Value
}

// textAt reads a string under key.
func textAt(mapping *yaml.Node, key string) string {
	return text(get(mapping, key))
}

// boolAt reads a boolean under key, or the fallback.
func boolAt(mapping *yaml.Node, key string, fallback bool) bool {
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.ScalarNode {
		return fallback
	}
	parsed, err := strconv.ParseBool(node.Value)
	if err != nil {
		return fallback
	}
	return parsed
}

// intAt reads an integer under key, or the fallback.
func intAt(mapping *yaml.Node, key string, fallback int) int {
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.ScalarNode {
		return fallback
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(node.Value))
	if err != nil {
		return fallback
	}
	return parsed
}

// optionalIntAt reads an integer under key, or nil.
func optionalIntAt(mapping *yaml.Node, key string) *int {
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.ScalarNode {
		return nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(node.Value))
	if err != nil {
		return nil
	}
	return &parsed
}

// optionalBoolAt reads a boolean under key, or nil.
func optionalBoolAt(mapping *yaml.Node, key string) *bool {
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.ScalarNode {
		return nil
	}
	parsed, err := strconv.ParseBool(node.Value)
	if err != nil {
		return nil
	}
	return &parsed
}

// stringsAt reads a list of strings under key.
func stringsAt(mapping *yaml.Node, key string) []string {
	node := get(mapping, key)
	values := []string{}
	if node == nil || node.Kind != yaml.SequenceNode {
		return values
	}
	for _, item := range node.Content {
		if value := text(item); value != "" {
			values = append(values, value)
		}
	}
	return values
}

// setStrings sets a list of strings, or removes the key when empty.
func setStrings(mapping *yaml.Node, key string, values []string) {
	if len(values) == 0 {
		remove(mapping, key)
		return
	}
	sequence := newSequence()
	existing := get(mapping, key)
	if existing != nil && existing.Kind == yaml.SequenceNode {
		sequence.Style = existing.Style
	}
	for _, value := range values {
		sequence.Content = append(sequence.Content, stringNode(value))
	}
	set(mapping, key, sequence)
}

// items returns the mappings of a sequence under key.
func items(mapping *yaml.Node, key string) []*yaml.Node {
	node := get(mapping, key)
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	result := []*yaml.Node{}
	for _, item := range node.Content {
		if item.Kind == yaml.MappingNode {
			result = append(result, item)
		}
	}
	return result
}

// setItems rebuilds a sequence of mappings under key. Each new item starts
// from the old item at the same position when it has the same identity, so
// keys the codec does not know survive. An empty list removes the key.
func setItems(mapping *yaml.Node, key string, count int, identity func(index int) string, oldIdentity func(node *yaml.Node) string, fill func(index int, item *yaml.Node)) {
	if count == 0 {
		remove(mapping, key)
		return
	}
	old := items(mapping, key)
	used := make([]bool, len(old))
	sequence := newSequence()
	for index := 0; index < count; index++ {
		item := reuse(old, used, index, identity(index), oldIdentity)
		fill(index, item)
		sequence.Content = append(sequence.Content, item)
	}
	set(mapping, key, sequence)
}

// reuse picks the old item for a position: the same position when it has
// the same identity, otherwise the first unused item with that identity.
func reuse(old []*yaml.Node, used []bool, index int, identity string, oldIdentity func(node *yaml.Node) string) *yaml.Node {
	if index < len(old) && !used[index] && oldIdentity(old[index]) == identity {
		used[index] = true
		return old[index]
	}
	for position, node := range old {
		if !used[position] && oldIdentity(node) == identity {
			used[position] = true
			return node
		}
	}
	return newMapping()
}
