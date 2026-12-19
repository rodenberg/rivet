package sending

import (
	"encoding/json"
	"sort"
	"strconv"
	"sync"

	"rivet/src/domain"
	"rivet/src/shared/eventbus"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
)

// runtimeVariables are set by scripts and "from the response" rows. They
// live in memory, per collection, until the app quits.
type runtimeVariables struct {
	publisher eventbus.Publisher
	mutex     sync.Mutex
	values    map[string]map[string]any
}

func newRuntimeVariables(publisher eventbus.Publisher) *runtimeVariables {
	return &runtimeVariables{publisher: publisher, values: map[string]map[string]any{}}
}

func (store *runtimeVariables) get(collection string, name string) (any, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	value, found := store.values[collection][name]
	return value, found
}

func (store *runtimeVariables) set(collection string, name string, value any) {
	store.mutex.Lock()
	if store.values[collection] == nil {
		store.values[collection] = map[string]any{}
	}
	store.values[collection][name] = value
	store.mutex.Unlock()
	store.changed()
}

func (store *runtimeVariables) remove(collection string, name string) {
	store.mutex.Lock()
	delete(store.values[collection], name)
	store.mutex.Unlock()
	store.changed()
}

func (store *runtimeVariables) clear(collection string) {
	store.mutex.Lock()
	delete(store.values, collection)
	store.mutex.Unlock()
	store.changed()
}

func (store *runtimeVariables) all(collection string) map[string]any {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	copied := map[string]any{}
	for name, value := range store.values[collection] {
		copied[name] = value
	}
	return copied
}

func (store *runtimeVariables) changed() {
	if store.publisher != nil {
		store.publisher.Publish(domain.EventRuntimeVariablesChanged, domain.RuntimeVariablesChangedEvent{})
	}
}

// toValue turns a script value into a variable value.
func toValue(value any) interpolation.Value {
	switch typed := value.(type) {
	case nil:
		return interpolation.Value{Raw: "null", Type: domain.ValueObject}
	case string:
		return interpolation.Value{Raw: typed, Type: domain.ValueString}
	case bool:
		return interpolation.Value{Raw: strconv.FormatBool(typed), Type: domain.ValueBoolean}
	case float64, int, int64:
		return interpolation.Value{Raw: interpolation.Stringify(typed), Type: domain.ValueNumber}
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return interpolation.Value{Raw: "", Type: domain.ValueString}
		}
		return interpolation.Value{Raw: string(encoded), Type: domain.ValueObject}
	}
}

// typedValue turns a stored value into what scripts get: numbers,
// booleans and objects keep their type.
func typedValue(value interpolation.Value) any {
	switch value.Type {
	case domain.ValueNumber:
		if parsed, err := strconv.ParseFloat(value.Raw, 64); err == nil {
			return parsed
		}
	case domain.ValueBoolean:
		if parsed, err := strconv.ParseBool(value.Raw); err == nil {
			return parsed
		}
	case domain.ValueObject:
		var parsed any
		if json.Unmarshal([]byte(value.Raw), &parsed) == nil {
			return parsed
		}
	}
	return value.Raw
}

// scopes holds the variable layers of one send.
type scopes struct {
	data        map[string]interpolation.Value
	request     map[string]interpolation.Value
	folders     []interpolation.Layer // nearest first
	environment map[string]interpolation.Value
	collection  map[string]interpolation.Value

	// reference is the environment the values above come from.
	reference     domain.EnvironmentReference
	collectionKey string
	runtime       *runtimeVariables
	process       map[string]string
	oauth         func(reference string) (string, bool)
	prompts       map[string]string
}

// variableLayer turns a variables table into a layer's values.
func variableLayer(variables []domain.Variable) map[string]interpolation.Value {
	values := map[string]interpolation.Value{}
	for _, variable := range variables {
		if variable.Disabled || variable.Name == "" {
			continue
		}
		valueType := variable.Type
		if valueType == "" {
			valueType = domain.ValueString
		}
		values[variable.Name] = interpolation.Value{Raw: variable.Value, Type: valueType}
	}
	return values
}

// buildScopes reads every layer that applies to a request.
func (service *Service) buildScopes(execution Execution, context RequestContext, request domain.Request) (*scopes, error) {
	environments := service.dependencies.Environments
	collectionKey := execution.CollectionIdentifier
	result := &scopes{
		data:          map[string]interpolation.Value{},
		request:       variableLayer(request.Variables.BeforeRequest),
		collection:    map[string]interpolation.Value{},
		environment:   map[string]interpolation.Value{},
		collectionKey: collectionKey,
		runtime:       service.runtime,
		prompts:       execution.PromptAnswers,
	}
	for name, value := range execution.IterationData {
		result.data[name] = toValue(value)
	}
	for index := len(context.Folders) - 1; index >= 0; index-- {
		folder := context.Folders[index]
		result.folders = append(result.folders, interpolation.Layer{Scope: interpolation.ScopeFolder, Label: folder.Name, Values: variableLayer(folder.Defaults.Variables.BeforeRequest)})
	}
	if collectionKey != "" {
		result.collection = variableLayer(context.Collection.Defaults.Variables.BeforeRequest)
		result.process = environments.ProcessEnvironment(collectionKey)
	}
	// One environment applies to every request, in a collection or not.
	if execution.Environment != nil {
		result.reference = *execution.Environment
	} else {
		result.reference = environments.InUse()
	}
	if result.reference.Name != "" {
		values, err := environments.Values(result.reference.CollectionIdentifier, result.reference.Name)
		if err != nil {
			return nil, err
		}
		result.environment = values
	}
	oauth := service.dependencies.OAuth
	result.oauth = func(reference string) (string, bool) { return oauth.Credential(collectionKey, reference) }
	return result, nil
}

// context returns the interpolation context, from the scope that wins to
// the one that loses (Bruno's order, plan section 6.4).
func (scopes *scopes) context() *interpolation.Context {
	runtimeValues := map[string]interpolation.Value{}
	for name, value := range scopes.runtime.all(scopes.collectionKey) {
		runtimeValues[name] = toValue(value)
	}
	layers := []interpolation.Layer{
		{Scope: interpolation.ScopeData, Label: "data file", Values: scopes.data},
		{Scope: interpolation.ScopeRuntime, Label: "runtime", Values: runtimeValues},
		{Scope: interpolation.ScopeRequest, Label: "request", Values: scopes.request},
	}
	layers = append(layers, scopes.folders...)
	layers = append(layers,
		interpolation.Layer{Scope: interpolation.ScopeEnvironment, Label: scopes.reference.Name, Values: scopes.environment},
		interpolation.Layer{Scope: interpolation.ScopeCollection, Label: "collection", Values: scopes.collection},
	)
	return &interpolation.Context{Layers: layers, ProcessEnvironment: scopes.process, PromptAnswers: scopes.prompts, OAuth: scopes.oauth}
}

// secretValues lists the values of secret variables, to mask them.
func (scopes *scopes) secretValues() []string {
	values := []string{}
	for _, value := range scopes.environment {
		if value.Secret && value.Raw != "" {
			values = append(values, value.Raw)
		}
	}
	return values
}

// Variables is bound to the frontend as Variables: the "which variables
// apply here" view and the runtime variables.
type Variables struct {
	service *Service
}

// NewVariables returns the Variables service.
func NewVariables(service *Service) *Variables {
	return &Variables{service: service}
}

// VariableEntry is one variable of the view; secret values are masked.
type VariableEntry struct {
	interpolation.Entry
	Type domain.ValueType `json:"type"`
}

// Resolve lists every variable that applies to a request, with its scope
// and whether it is overridden. Secret values are left out.
func (variables *Variables) Resolve(collectionIdentifier string, relativePath string, request domain.Request) ([]VariableEntry, error) {
	context, err := variables.service.requestContext(collectionIdentifier, relativePath)
	if err != nil {
		return nil, err
	}
	scopes, err := variables.service.buildScopes(Execution{CollectionIdentifier: collectionIdentifier}, context, request)
	if err != nil {
		return nil, err
	}
	interpolationContext := scopes.context()
	entries := []VariableEntry{}
	for _, entry := range interpolationContext.Entries() {
		valueType := domain.ValueString
		for _, layer := range interpolationContext.Layers {
			if layer.Scope == entry.Scope && layer.Label == entry.Label {
				if value, found := layer.Values[entry.Name]; found && value.Type != "" {
					valueType = value.Type
				}
			}
		}
		if entry.Secret {
			entry.Value = ""
		}
		entries = append(entries, VariableEntry{Entry: entry, Type: valueType})
	}
	return entries, nil
}

// Preview fills a text the way a send would; secrets are left as
// placeholders.
func (variables *Variables) Preview(collectionIdentifier string, relativePath string, request domain.Request, text string) (string, error) {
	context, err := variables.service.requestContext(collectionIdentifier, relativePath)
	if err != nil {
		return "", err
	}
	scopes, err := variables.service.buildScopes(Execution{CollectionIdentifier: collectionIdentifier}, context, request)
	if err != nil {
		return "", err
	}
	hideSecrets(scopes)
	return scopes.context().FillText(text), nil
}

// hideSecrets replaces secret values with their placeholder. OAuth 2.0
// tokens stay as {{$oauth2...}} too.
func hideSecrets(scopes *scopes) {
	scopes.oauth = nil
	for name, value := range scopes.environment {
		if value.Secret {
			scopes.environment[name] = interpolation.Value{Raw: "{{" + name + "}}", Type: value.Type, Secret: true}
		}
	}
}

// RuntimeEntry is a runtime variable for the viewer.
type RuntimeEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Runtime lists the runtime variables of a collection.
func (variables *Variables) Runtime(collectionIdentifier string) []RuntimeEntry {
	entries := []RuntimeEntry{}
	for name, value := range variables.service.runtime.all(collectionIdentifier) {
		entries = append(entries, RuntimeEntry{Name: name, Value: toValue(value).Raw})
	}
	sort.Slice(entries, func(left, right int) bool { return entries[left].Name < entries[right].Name })
	return entries
}

// ClearRuntime forgets the runtime variables of a collection.
func (variables *Variables) ClearRuntime(collectionIdentifier string) {
	variables.service.runtime.clear(collectionIdentifier)
}

// SetFromSelection stores a selected value as a variable in a scope:
// runtime, environment or collection.
func (variables *Variables) SetFromSelection(collectionIdentifier string, scope string, name string, value string) error {
	if !interpolation.ValidName(name) {
		return failures.New(failures.KindInvalidInput, "Variable names may contain only letters, digits, \"_\", \"-\" and \".\".")
	}
	return variables.service.setVariable(collectionIdentifier, variables.service.dependencies.Environments.InUse(), scope, name, value)
}

// DynamicNames lists the dynamic variables for autocomplete.
func (variables *Variables) DynamicNames() []string {
	return interpolation.DynamicNames()
}

// setVariable writes a variable to a scope; files are written for the
// environment and collection scopes, as Bruno does since v4. Scripts made
// for Bruno or Postman may say "global", which is the same environment here.
func (service *Service) setVariable(collectionIdentifier string, environment domain.EnvironmentReference, scope string, name string, value any) error {
	switch scope {
	case interpolation.ScopeRuntime:
		service.runtime.set(collectionIdentifier, name, value)
		return nil
	case interpolation.ScopeEnvironment, interpolation.ScopeGlobal:
		converted := toValue(value)
		return service.dependencies.Environments.SetVariable(environment, name, converted.Raw, converted.Type)
	case interpolation.ScopeCollection:
		if collectionIdentifier == "" {
			return failures.New(failures.KindInvalidInput, "This request is not in a collection.")
		}
		return service.dependencies.Collections.SaveCollectionVariable(collectionIdentifier, name, toValue(value).Raw, false)
	}
	return failures.New(failures.KindInvalidInput, "Variables cannot be set in the "+scope+" scope.")
}

// requestContext returns the collection and folders of a request, or an
// empty context for a scratch request.
func (service *Service) requestContext(collectionIdentifier string, relativePath string) (RequestContext, error) {
	if collectionIdentifier == "" {
		return RequestContext{ScriptsAllowed: true}, nil
	}
	folder := ""
	if relativePath != "" {
		folder = parentPath(relativePath)
	}
	return service.dependencies.Collections.FolderContext(collectionIdentifier, folder)
}

func parentPath(relativePath string) string {
	for index := len(relativePath) - 1; index >= 0; index-- {
		if relativePath[index] == '/' {
			return relativePath[:index]
		}
	}
	return ""
}
