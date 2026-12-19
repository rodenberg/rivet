package opencollection

import (
	"strconv"

	"go.yaml.in/yaml/v3"

	"rivet/src/domain"
)

// File names of a collection.
const (
	CollectionFile        = "opencollection.yml"
	FolderFile            = "folder.yml"
	EnvironmentsDirectory = "environments"
	DotEnvFile            = ".env"
	LegacyCollectionFile  = "bruno.json"
)

// DefaultIgnore are the paths a new collection ignores.
var DefaultIgnore = []string{"node_modules", ".git"}

// readDefaults reads what a collection or folder hands down, from its
// "request" block, its "runtime" block and its docs.
func readDefaults(root *yaml.Node) domain.Defaults {
	block := get(root, "request")
	defaults := domain.Defaults{
		Headers: readKeyValues(block, "headers"),
		Auth:    readAuth(get(block, "auth")),
		Docs:    textAt(root, "docs"),
		Tags:    stringsAt(get(root, "info"), "tags"),
	}
	runtime := get(block, "runtime")
	if runtime == nil {
		runtime = get(root, "runtime")
	}
	// Variables and scripts may sit directly in the request block too.
	if runtime == nil && block != nil && (get(block, "variables") != nil || get(block, "scripts") != nil) {
		runtime = block
	}
	defaults.Variables, defaults.Scripts, defaults.Assertions = readRuntime(runtime)
	return defaults
}

// writeDefaults writes headers, auth, variables, scripts and docs. They go
// in the request block, with the runtime block nested in it.
func writeDefaults(root *yaml.Node, defaults domain.Defaults) {
	block := child(root, "request")
	writeKeyValues(block, "headers", defaults.Headers)
	if defaults.Auth.Mode == "" || defaults.Auth.Mode == domain.AuthInherit {
		// Inherit is the default of a folder; a collection has nothing above it.
		if get(block, "auth") != nil {
			writeAuth(block, "auth", defaults.Auth)
		}
	} else {
		writeAuth(block, "auth", defaults.Auth)
	}
	if get(root, "runtime") != nil {
		writeRuntime(root, defaults.Variables, defaults.Scripts, defaults.Assertions)
	} else {
		// Variables and scripts written directly in the block are moved
		// into its runtime block.
		remove(block, "variables")
		remove(block, "scripts")
		writeRuntime(block, defaults.Variables, defaults.Scripts, defaults.Assertions)
	}
	pruneEmpty(root, "request")
	setText(root, "docs", defaults.Docs)
}

// ReadFolder maps a folder.yml onto the model.
func ReadFolder(parsed *Document, relativePath string) domain.Folder {
	root := parsed.mapping()
	info := get(root, "info")
	folder := domain.Folder{
		RelativePath: relativePath,
		Name:         textAt(info, "name"),
		Sequence:     intAt(info, "seq", 0),
		Defaults:     readDefaults(root),
	}
	if folder.Name == "" {
		folder.Name = nameFromPath(relativePath)
	}
	return folder
}

// EncodeFolder writes a folder.yml.
func EncodeFolder(folder domain.Folder, original *Document) ([]byte, error) {
	parsed := NewDocument()
	if original != nil {
		parsed = original.clone()
	}
	root := parsed.mapping()
	info := child(root, "info")
	set(info, "name", stringNode(folder.Name))
	set(info, "type", stringNode("folder"))
	set(info, "seq", integerNode(folder.Sequence))
	setStrings(info, "tags", folder.Defaults.Tags)
	writeDefaults(root, folder.Defaults)
	return parsed.bytes()
}

// ReadCollection maps an opencollection.yml onto the model. The identifier
// and path come from the registry, not the file.
func ReadCollection(parsed *Document) domain.Collection {
	root := parsed.mapping()
	bruno := path(root, "extensions", "bruno")
	collection := domain.Collection{
		Name:               textAt(get(root, "info"), "name"),
		Defaults:           readDefaults(root),
		DefaultEnvironment: textAt(bruno, "defaultEnvironment"),
		ScriptFlow:         domain.ScriptFlow(textAt(path(bruno, "scripts"), "flow")),
		Ignore:             stringsAt(bruno, "ignore"),
		ReadOnly:           MajorVersion(textAt(root, "opencollection")) > SupportedMajorVersion,
	}
	if collection.ScriptFlow != domain.ScriptFlowSequential {
		collection.ScriptFlow = domain.ScriptFlowSandwich
	}
	if get(bruno, "ignore") == nil {
		collection.Ignore = append([]string{}, DefaultIgnore...)
	}
	presets := get(bruno, "presets")
	collection.Presets = domain.Presets{RequestType: domain.RequestType(textAt(presets, "requestType")), BaseURL: textAt(presets, "requestUrl")}
	if collection.Presets.RequestType == "" {
		collection.Presets.RequestType = domain.RequestHTTP
	}
	configuration := get(root, "config")
	if proxy := get(configuration, "proxy"); proxy != nil && proxy.Kind == yaml.MappingNode {
		collection.Proxy = &domain.ProxyOverride{
			Mode: defaultText(textAt(proxy, "mode"), "inherit"), Protocol: defaultText(textAt(proxy, "protocol"), "http"),
			Host: textAt(proxy, "hostname"), Port: intAt(proxy, "port", 0),
			Username: textAt(path(proxy, "auth"), "username"), Bypass: textAt(proxy, "bypassProxy"),
		}
	}
	collection.ClientCertificates = []domain.ClientCertificate{}
	for index, item := range items(configuration, "clientCertificates") {
		kind := defaultText(textAt(item, "type"), "pem")
		collection.ClientCertificates = append(collection.ClientCertificates, domain.ClientCertificate{
			Identifier:      "collection-" + strconv.Itoa(index),
			HostPattern:     textAt(item, "domain"),
			Kind:            kind,
			CertificatePath: textAt(item, "certificateFilePath"),
			KeyPath:         textAt(item, "keyFilePath"),
			PFXPath:         textAt(item, "pfxFilePath"),
			Enabled:         !readDisabled(item),
		})
	}
	return collection
}

// EncodeCollection writes an opencollection.yml.
func EncodeCollection(collection domain.Collection, original *Document) ([]byte, error) {
	parsed := NewDocument()
	if original != nil {
		parsed = original.clone()
	}
	root := parsed.mapping()
	if get(root, "opencollection") == nil {
		// The version comes first in a new file.
		root.Content = append([]*yaml.Node{{Kind: yaml.ScalarNode, Tag: stringTag, Value: "opencollection"}, stringNode(CurrentVersion)}, root.Content...)
	}
	info := child(root, "info")
	set(info, "name", stringNode(collection.Name))
	if get(root, "bundled") == nil && original == nil {
		set(root, "bundled", booleanNode(false))
	}
	writeDefaults(root, collection.Defaults)

	bruno := child(child(root, "extensions"), "bruno")
	setStrings(bruno, "ignore", collection.Ignore)
	setText(bruno, "defaultEnvironment", collection.DefaultEnvironment)
	scripts := child(bruno, "scripts")
	if collection.ScriptFlow == domain.ScriptFlowSequential {
		set(scripts, "flow", stringNode(string(domain.ScriptFlowSequential)))
	} else if get(scripts, "flow") != nil || original == nil {
		set(scripts, "flow", stringNode(string(domain.ScriptFlowSandwich)))
	}
	pruneEmpty(bruno, "scripts")
	presets := child(bruno, "presets")
	if collection.Presets.RequestType == "" || collection.Presets.RequestType == domain.RequestHTTP {
		remove(presets, "requestType")
	} else {
		set(presets, "requestType", stringNode(string(collection.Presets.RequestType)))
	}
	setText(presets, "requestUrl", collection.Presets.BaseURL)
	pruneEmpty(bruno, "presets")
	pruneEmpty(get(root, "extensions"), "bruno")
	pruneEmpty(root, "extensions")

	configuration := child(root, "config")
	if collection.Proxy == nil || collection.Proxy.Mode == "" || collection.Proxy.Mode == "inherit" {
		remove(configuration, "proxy")
	} else {
		proxy := child(configuration, "proxy")
		set(proxy, "mode", stringNode(collection.Proxy.Mode))
		set(proxy, "protocol", stringNode(defaultText(collection.Proxy.Protocol, "http")))
		setText(proxy, "hostname", collection.Proxy.Host)
		if collection.Proxy.Port > 0 {
			set(proxy, "port", integerNode(collection.Proxy.Port))
		} else {
			remove(proxy, "port")
		}
		if collection.Proxy.Username != "" {
			set(child(proxy, "auth"), "username", stringNode(collection.Proxy.Username))
		} else {
			remove(proxy, "auth")
		}
		setText(proxy, "bypassProxy", collection.Proxy.Bypass)
	}
	certificates := collection.ClientCertificates
	setItems(configuration, "clientCertificates", len(certificates), func(index int) string { return certificates[index].HostPattern }, func(node *yaml.Node) string { return textAt(node, "domain") }, func(index int, item *yaml.Node) {
		certificate := certificates[index]
		set(item, "domain", stringNode(certificate.HostPattern))
		set(item, "type", stringNode(defaultText(certificate.Kind, "pem")))
		setText(item, "certificateFilePath", certificate.CertificatePath)
		setText(item, "keyFilePath", certificate.KeyPath)
		setText(item, "pfxFilePath", certificate.PFXPath)
		setBool(item, "disabled", !certificate.Enabled, false)
	})
	pruneEmpty(root, "config")
	return parsed.bytes()
}

// ReadEnvironment maps an environment file onto the model.
func ReadEnvironment(parsed *Document, fallbackName string) domain.Environment {
	root := parsed.mapping()
	environment := domain.Environment{
		Name:      defaultText(textAt(root, "name"), fallbackName),
		Extends:   textAt(root, "extends"),
		Color:     textAt(root, "color"),
		Variables: []domain.EnvironmentVariable{},
	}
	for _, item := range items(root, "variables") {
		valueType := domain.ValueType(textAt(item, "type"))
		if valueType == "" {
			valueType = domain.ValueString
		}
		environment.Variables = append(environment.Variables, domain.EnvironmentVariable{
			Name: textAt(item, "name"), Value: textAt(item, "value"), Type: valueType,
			Secret: boolAt(item, "secret", false), Disabled: readDisabled(item), Description: textAt(item, "description"),
		})
	}
	return environment
}

// EncodeEnvironment writes an environment file. Secret values are never
// written: the file records only that the variable is a secret.
func EncodeEnvironment(environment domain.Environment, original *Document) ([]byte, error) {
	parsed := NewDocument()
	// Environment files are short and written without blank lines.
	parsed.spacedKeys = map[string]bool{}
	if original != nil {
		parsed = original.clone()
	}
	root := parsed.mapping()
	set(root, "name", stringNode(environment.Name))
	setText(root, "extends", environment.Extends)
	setText(root, "color", environment.Color)
	variables := environment.Variables
	if len(variables) == 0 {
		set(root, "variables", newSequence())
	} else {
		setItems(root, "variables", len(variables), func(index int) string { return variables[index].Name }, nameOf, func(index int, item *yaml.Node) {
			variable := variables[index]
			set(item, "name", stringNode(variable.Name))
			if variable.Secret {
				remove(item, "value")
				set(item, "secret", booleanNode(true))
			} else {
				set(item, "value", stringNode(variable.Value))
				remove(item, "secret")
			}
			if variable.Type == "" || variable.Type == domain.ValueString {
				remove(item, "type")
			} else {
				set(item, "type", stringNode(string(variable.Type)))
			}
			setText(item, "description", variable.Description)
			remove(item, "enabled")
			setBool(item, "disabled", variable.Disabled, false)
		})
	}
	return parsed.bytes()
}
