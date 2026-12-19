package environments

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/failures"
	"rivet/src/shared/interpolation"
	"rivet/src/shared/opencollection"
)

// Values returns the variables of an environment with those it inherits
// through "extends", secrets included. Disabled variables are left out.
//
//wails:ignore
func (service *Service) Values(collectionIdentifier string, name string) (map[string]interpolation.Value, error) {
	values := map[string]interpolation.Value{}
	if name == "" {
		return values, nil
	}
	environments, _, err := service.readAll(collectionIdentifier)
	if err != nil {
		return nil, err
	}
	byName := map[string]domain.Environment{}
	for _, environment := range environments {
		byName[environment.Name] = environment
	}
	chain := []domain.Environment{}
	current, found := byName[name]
	for depth := 0; found && depth <= maximumExtendsDepth; depth++ {
		chain = append(chain, current)
		if current.Extends == "" {
			break
		}
		current, found = byName[current.Extends]
	}
	// Parents first, so the environment's own variables win.
	for index := len(chain) - 1; index >= 0; index-- {
		environment := chain[index]
		for _, variable := range environment.Variables {
			if variable.Disabled {
				continue
			}
			value := variable.Value
			if variable.Secret {
				value, _ = service.secret(secretName(collectionIdentifier, environment.Name, variable.Name))
			}
			valueType := variable.Type
			if valueType == "" {
				valueType = domain.ValueString
			}
			values[variable.Name] = interpolation.Value{Raw: value, Type: valueType, Secret: variable.Secret}
		}
	}
	return values, nil
}

// ProcessEnvironment reads the collection's .env file.
//
//wails:ignore
func (service *Service) ProcessEnvironment(collectionIdentifier string) map[string]string {
	if collectionIdentifier == GlobalScope {
		return map[string]string{}
	}
	text, err := service.ReadDotEnv(collectionIdentifier)
	if err != nil {
		return map[string]string{}
	}
	return ParseDotEnv(text)
}

// SetVariable writes a variable into an environment, as bru.setEnvVar does.
// A secret stays a secret.
//
//wails:ignore
func (service *Service) SetVariable(reference domain.EnvironmentReference, name string, value string, valueType domain.ValueType) error {
	return service.updateVariables(reference, func(environment *domain.Environment) bool {
		for index, variable := range environment.Variables {
			if variable.Name == name {
				if variable.Secret {
					environment.Variables[index].Value = value
					environment.Variables[index].SecretChanged = true
					return true
				}
				if variable.Value == value && variable.Type == valueType && !variable.Disabled {
					return false
				}
				environment.Variables[index].Value = value
				environment.Variables[index].Type = valueType
				environment.Variables[index].Disabled = false
				return true
			}
		}
		environment.Variables = append(environment.Variables, domain.EnvironmentVariable{Name: name, Value: value, Type: valueType})
		return true
	})
}

// DeleteVariable removes a variable from an environment.
//
//wails:ignore
func (service *Service) DeleteVariable(reference domain.EnvironmentReference, name string) error {
	return service.updateVariables(reference, func(environment *domain.Environment) bool {
		kept := []domain.EnvironmentVariable{}
		for _, variable := range environment.Variables {
			if variable.Name != name {
				kept = append(kept, variable)
			}
		}
		changed := len(kept) != len(environment.Variables)
		environment.Variables = kept
		return changed
	})
}

// DeleteAllVariables empties an environment.
//
//wails:ignore
func (service *Service) DeleteAllVariables(reference domain.EnvironmentReference) error {
	return service.updateVariables(reference, func(environment *domain.Environment) bool {
		changed := len(environment.Variables) > 0
		environment.Variables = []domain.EnvironmentVariable{}
		return changed
	})
}

func (service *Service) updateVariables(reference domain.EnvironmentReference, update func(environment *domain.Environment) bool) error {
	if reference.Name == "" {
		return failures.New(failures.KindInvalidInput, "No environment is in use. Choose one in the title bar.")
	}
	collectionIdentifier, name := reference.CollectionIdentifier, reference.Name
	service.writeMutex.Lock()
	defer service.writeMutex.Unlock()
	environment, _, err := service.find(collectionIdentifier, name)
	if err != nil {
		return err
	}
	for index, variable := range environment.Variables {
		if variable.Secret {
			_, found := service.secret(secretName(collectionIdentifier, name, variable.Name))
			environment.Variables[index].SecretSet = found
		}
	}
	if !update(&environment) {
		return nil
	}
	return service.save(collectionIdentifier, name, environment)
}

// exportedEnvironment is the JSON of an exported environment, in Bruno's
// export format.
type exportedEnvironment struct {
	Name      string             `json:"name"`
	Extends   string             `json:"extends,omitempty"`
	Color     string             `json:"color,omitempty"`
	Variables []exportedVariable `json:"variables"`
}

type exportedVariable struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Secret  bool   `json:"secret"`
	Type    string `json:"type,omitempty"`
}

// Export writes an environment as JSON, with or without secret values.
func (service *Service) Export(collectionIdentifier string, name string, target string, includeSecrets bool) error {
	environment, _, err := service.find(collectionIdentifier, name)
	if err != nil {
		return err
	}
	exported := exportedEnvironment{Name: environment.Name, Extends: environment.Extends, Color: environment.Color, Variables: []exportedVariable{}}
	for _, variable := range environment.Variables {
		value := variable.Value
		if variable.Secret {
			value = ""
			if includeSecrets {
				value, _ = service.secret(secretName(collectionIdentifier, name, variable.Name))
			}
		}
		typeName := string(variable.Type)
		if typeName == string(domain.ValueString) {
			typeName = ""
		}
		exported.Variables = append(exported.Variables, exportedVariable{Name: variable.Name, Value: value, Enabled: !variable.Disabled, Secret: variable.Secret, Type: typeName})
	}
	data, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(target, append(data, '\n'), 0o600)
}

// Conflict answers for an import whose name already exists.
const (
	ConflictReplace  = "replace"
	ConflictKeepBoth = "keep-both"
	ConflictSkip     = "skip"
)

// ImportResult says what an import did.
type ImportResult struct {
	Imported  []string `json:"imported"`
	Skipped   []string `json:"skipped"`
	Conflicts []string `json:"conflicts"`
	Problems  []string `json:"problems"`
}

// Import reads Postman or Bruno environment files. With an empty conflict
// answer, names that already exist are reported and nothing is written.
func (service *Service) Import(collectionIdentifier string, files []string, conflict string) (ImportResult, error) {
	result := ImportResult{Imported: []string{}, Skipped: []string{}, Conflicts: []string{}, Problems: []string{}}
	parsed := []domain.Environment{}
	for _, file := range files {
		environment, err := ParseEnvironmentFile(file)
		if err != nil {
			result.Problems = append(result.Problems, filepath.Base(file)+": "+err.Error())
			continue
		}
		if _, _, err := service.find(collectionIdentifier, environment.Name); err == nil {
			result.Conflicts = append(result.Conflicts, environment.Name)
		}
		parsed = append(parsed, environment)
	}
	if len(result.Conflicts) > 0 && conflict == "" {
		return result, nil
	}
	for _, environment := range parsed {
		originalName := ""
		if _, _, err := service.find(collectionIdentifier, environment.Name); err == nil {
			switch conflict {
			case ConflictSkip:
				result.Skipped = append(result.Skipped, environment.Name)
				continue
			case ConflictReplace:
				originalName = environment.Name
			default:
				base := environment.Name
				for counter := 2; ; counter++ {
					environment.Name = fmt.Sprintf("%s %d", base, counter)
					if _, _, err := service.find(collectionIdentifier, environment.Name); err != nil {
						break
					}
				}
			}
		}
		if err := service.Save(collectionIdentifier, originalName, environment); err != nil {
			result.Problems = append(result.Problems, environment.Name+": "+failures.MessageOf(err))
			continue
		}
		result.Imported = append(result.Imported, environment.Name)
	}
	return result, nil
}

// ParseEnvironmentFile reads a Postman environment, a Bruno environment
// export, or an OpenCollection environment file. Secret values become
// secrets with SecretChanged set, so Save puts them in the Keychain.
func ParseEnvironmentFile(file string) (domain.Environment, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return domain.Environment{}, err
	}
	fallback := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	fallback = strings.TrimSuffix(fallback, ".postman_environment")
	trimmed := strings.TrimSpace(string(data))
	if !strings.HasPrefix(trimmed, "{") {
		parsed, err := opencollection.Parse(data)
		if err != nil {
			return domain.Environment{}, fmt.Errorf("not an environment file: %w", err)
		}
		return opencollection.ReadEnvironment(parsed, fallback), nil
	}
	var document struct {
		Name      string `json:"name"`
		Extends   string `json:"extends"`
		Color     string `json:"color"`
		Variables []struct {
			Name    string `json:"name"`
			Value   any    `json:"value"`
			Enabled *bool  `json:"enabled"`
			Secret  bool   `json:"secret"`
			Type    string `json:"type"`
		} `json:"variables"`
		Values []struct {
			Key     string `json:"key"`
			Value   any    `json:"value"`
			Enabled *bool  `json:"enabled"`
			Type    string `json:"type"`
		} `json:"values"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return domain.Environment{}, fmt.Errorf("not an environment file: %w", err)
	}
	environment := domain.Environment{Name: document.Name, Extends: document.Extends, Color: document.Color, Variables: []domain.EnvironmentVariable{}}
	if environment.Name == "" {
		environment.Name = fallback
	}
	for _, variable := range document.Variables {
		row := domain.EnvironmentVariable{Name: variable.Name, Value: interpolation.Stringify(variable.Value), Secret: variable.Secret, Disabled: variable.Enabled != nil && !*variable.Enabled, Type: valueType(variable.Type)}
		if variable.Value == nil {
			row.Value = ""
		}
		row.SecretChanged = row.Secret && row.Value != ""
		environment.Variables = append(environment.Variables, row)
	}
	for _, value := range document.Values {
		row := domain.EnvironmentVariable{Name: value.Key, Value: interpolation.Stringify(value.Value), Secret: value.Type == "secret", Disabled: value.Enabled != nil && !*value.Enabled, Type: domain.ValueString}
		if value.Value == nil {
			row.Value = ""
		}
		row.SecretChanged = row.Secret && row.Value != ""
		environment.Variables = append(environment.Variables, row)
	}
	if document.Variables == nil && document.Values == nil {
		return domain.Environment{}, fmt.Errorf("no variables found")
	}
	return environment, nil
}

func valueType(name string) domain.ValueType {
	switch domain.ValueType(name) {
	case domain.ValueNumber, domain.ValueBoolean, domain.ValueObject:
		return domain.ValueType(name)
	}
	return domain.ValueString
}
