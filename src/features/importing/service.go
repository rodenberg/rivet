// Package importing reads other formats into collections: cURL commands,
// Postman collections (with their scripts translated to bru) and
// environments, Bruno environment exports, and OpenAPI 3 and Swagger 2
// documents. Nothing is written until the user confirms, and imported
// scripts are never run during an import.
package importing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"rivet/src/domain"
	"rivet/src/shared/failures"
)

// Formats Rivet recognises.
const (
	FormatCurl               = "cURL command"
	FormatPostman            = "Postman collection"
	FormatPostmanEnvironment = "Postman environment"
	FormatBrunoEnvironment   = "Bruno environment"
	FormatOpenAPI3           = "OpenAPI 3"
	FormatSwagger2           = "Swagger 2.0"
)

// Limits for documents fetched by URL.
const (
	fetchTimeout = 30 * time.Second
	fetchLimit   = 20 * 1024 * 1024
)

// Collections writes imported collections.
type Collections interface {
	CreateCollection(name string, parent string) (string, error)
	CollectionName(identifier string) string
	SaveCollectionDefaults(identifier string, defaults domain.Defaults) error
	CreateFolder(identifier string, parentPath string, name string, defaults domain.Defaults) (string, error)
	CreateRequest(identifier string, folderPath string, request domain.Request) (string, error)
	// Batch runs writes to a collection that are announced once, at the end.
	Batch(identifier string, work func() error) error
}

// Environments writes imported environments.
type Environments interface {
	Save(collectionIdentifier string, originalName string, environment domain.Environment) error
}

// Dependencies wire the service.
type Dependencies struct {
	Collections  Collections
	Environments Environments
	ChooseFile   func(title string) (string, error)
	// ParseEnvironment reads an environment export file.
	ParseEnvironment func(path string) (domain.Environment, error)
}

// Service is bound to the frontend as Importing.
type Service struct {
	collections      Collections
	environments     Environments
	chooseFile       func(title string) (string, error)
	parseEnvironment func(path string) (domain.Environment, error)
}

// NewService returns the importing service.
func NewService(dependencies Dependencies) *Service {
	return &Service{collections: dependencies.Collections, environments: dependencies.Environments, chooseFile: dependencies.ChooseFile, parseEnvironment: dependencies.ParseEnvironment}
}

// Input is what to import: a file, an address or pasted text.
type Input struct {
	Path string `json:"path"`
	URL  string `json:"url"`
	Text string `json:"text"`
}

// Preview says what an input is and holds, before anything is written.
type Preview struct {
	Format       string          `json:"format"`
	Name         string          `json:"name"`
	Requests     int             `json:"requests"`
	Folders      int             `json:"folders"`
	Environments int             `json:"environments"`
	Translated   int             `json:"translated"`
	Notes        []string        `json:"notes"`
	Request      *domain.Request `json:"request"`
	Summary      string          `json:"summary"`
}

// Target says where an import goes.
type Target struct {
	// Mode is "new" for a new collection, "existing", or "global" for
	// environments that every collection can use.
	Mode                 string `json:"mode"`
	Name                 string `json:"name"`
	ParentFolder         string `json:"parentFolder"`
	CollectionIdentifier string `json:"collectionIdentifier"`
	FolderPath           string `json:"folderPath"`
	RequestName          string `json:"requestName"`
}

// Report says what an import did.
type Report struct {
	CollectionIdentifier string   `json:"collectionIdentifier"`
	CollectionName       string   `json:"collectionName"`
	Requests             int      `json:"requests"`
	Folders              int      `json:"folders"`
	Environments         int      `json:"environments"`
	Translated           int      `json:"translated"`
	Notes                []string `json:"notes"`
	FirstRequest         string   `json:"firstRequest"`
}

// ChooseFile asks for a file to import.
func (service *Service) ChooseFile() (string, error) {
	if service.chooseFile == nil {
		return "", nil
	}
	return service.chooseFile("Choose a file to import")
}

// ParseCurl reads a cURL command into a request.
func (service *Service) ParseCurl(command string) (domain.Request, error) {
	request, err := ParseCurlCommand(command)
	if err != nil {
		return domain.Request{}, failures.Wrap(failures.KindImportUnrecognised, "This cURL command could not be read: "+err.Error(), err)
	}
	return request, nil
}

// Detect reads an input and says what it is.
func (service *Service) Detect(input Input) (Preview, error) {
	parsed, err := service.parse(input)
	if err != nil {
		return Preview{}, err
	}
	preview := Preview{Format: parsed.Format, Name: parsed.Name, Environments: len(parsed.Environments), Translated: parsed.Translated, Notes: parsed.Notes}
	preview.Requests, preview.Folders = count(parsed.Items)
	if parsed.Format == FormatCurl && len(parsed.Items) == 1 {
		preview.Request = parsed.Items[0].Request
	}
	preview.Summary = summary(preview)
	if preview.Notes == nil {
		preview.Notes = []string{}
	}
	return preview, nil
}

// summary is the text of the Import button: "Import 48 requests and 3
// environments".
func summary(preview Preview) string {
	parts := []string{}
	if preview.Requests > 0 {
		parts = append(parts, pluralize(preview.Requests, "request"))
	}
	if preview.Environments > 0 {
		parts = append(parts, pluralize(preview.Environments, "environment"))
	}
	if len(parts) == 0 {
		return "Nothing to import"
	}
	return "Import " + strings.Join(parts, " and ")
}

// load reads the bytes of an input.
func (service *Service) load(input Input) ([]byte, string, error) {
	switch {
	case strings.TrimSpace(input.Text) != "":
		return []byte(input.Text), "", nil
	case input.Path != "":
		data, err := os.ReadFile(input.Path)
		if err != nil {
			return nil, "", failures.Wrap(failures.KindFileNotFound, "The file "+filepath.Base(input.Path)+" could not be read.", err)
		}
		return data, strings.TrimSuffix(filepath.Base(input.Path), filepath.Ext(input.Path)), nil
	case input.URL != "":
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, input.URL, nil)
		if err != nil {
			return nil, "", failures.New(failures.KindInvalidInput, "The address "+input.URL+" is not valid.")
		}
		request.Header.Set("Accept", "application/json, application/yaml, text/yaml, */*")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return nil, "", failures.Wrap(failures.KindNetwork, "The address could not be fetched: "+err.Error(), err)
		}
		defer response.Body.Close()
		if response.StatusCode >= 400 {
			return nil, "", failures.New(failures.KindNetwork, fmt.Sprintf("The address answered %d.", response.StatusCode))
		}
		data, err := io.ReadAll(io.LimitReader(response.Body, fetchLimit))
		return data, "", err
	}
	return nil, "", failures.New(failures.KindInvalidInput, "Choose a file, paste text or give an address.")
}

// parse recognises and reads an input.
func (service *Service) parse(input Input) (Imported, error) {
	data, fallbackName, err := service.load(input)
	if err != nil {
		return Imported{}, err
	}
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(strings.ToLower(trimmed), "curl ") || strings.HasPrefix(strings.ToLower(trimmed), "curl\t") {
		request, err := ParseCurlCommand(trimmed)
		if err != nil {
			return Imported{}, failures.Wrap(failures.KindImportUnrecognised, "This cURL command could not be read: "+err.Error(), err)
		}
		return Imported{Format: FormatCurl, Name: request.Name, Items: []ImportedItem{{Name: request.Name, Request: &request}}, Notes: []string{}}, nil
	}
	document := map[string]any{}
	if err := json.Unmarshal([]byte(trimmed), &document); err != nil {
		if yamlErr := yaml.Unmarshal([]byte(trimmed), &document); yamlErr != nil || len(document) == 0 {
			return Imported{}, unrecognised()
		}
	}
	switch {
	case isPostman(document):
		return ParsePostman([]byte(trimmed))
	case isOpenAPI(document):
		imported, err := ParseOpenAPI(document)
		if err == nil && imported.Format == "OpenAPI 3" {
			imported.Format = FormatOpenAPI3
		}
		return imported, err
	case document["values"] != nil && (document["_postman_variable_scope"] != nil || document["name"] != nil):
		environment, err := service.environmentFromJSON(trimmed, fallbackName)
		if err != nil {
			return Imported{}, err
		}
		return Imported{Format: FormatPostmanEnvironment, Name: environment.Name, Environments: []ImportedEnvironment{environment}, Notes: []string{}}, nil
	case document["variables"] != nil && document["name"] != nil && document["info"] == nil:
		environment, err := service.environmentFromJSON(trimmed, fallbackName)
		if err != nil {
			return Imported{}, err
		}
		return Imported{Format: FormatBrunoEnvironment, Name: environment.Name, Environments: []ImportedEnvironment{environment}, Notes: []string{}}, nil
	case document["_type"] == "export" || document["__export_format"] != nil || strings.HasPrefix(fmt.Sprint(document["type"]), "collection.insomnia"):
		return Imported{}, failures.New(failures.KindNotSupported, "Insomnia exports are planned for version 1.1.")
	case object(document["log"])["entries"] != nil:
		return Imported{}, failures.New(failures.KindNotSupported, "HAR files are planned for version 1.1.")
	case document["opencollection"] != nil:
		return Imported{}, failures.New(failures.KindInvalidInput, "This is an OpenCollection file. Open its folder as a collection instead of importing it.")
	}
	return Imported{}, unrecognised()
}

func unrecognised() error {
	return failures.New(failures.KindImportUnrecognised, "This is not a format Rivet can import. Rivet reads cURL commands, Postman collections and environments, Bruno environments and OpenAPI or Swagger documents.")
}

// environmentFromJSON reads a Postman or Bruno environment export.
func (service *Service) environmentFromJSON(text string, fallbackName string) (domain.Environment, error) {
	file, err := os.CreateTemp("", "rivet-environment-*.json")
	if err != nil {
		return domain.Environment{}, err
	}
	defer os.Remove(file.Name())
	if _, err := file.WriteString(text); err != nil {
		file.Close()
		return domain.Environment{}, err
	}
	file.Close()
	environment, err := service.parseEnvironment(file.Name())
	if err != nil {
		return domain.Environment{}, failures.Wrap(failures.KindImportUnrecognised, err.Error(), err)
	}
	if environment.Name == "" || strings.HasPrefix(environment.Name, "rivet-environment-") {
		environment.Name = defaultText(fallbackName, "Imported")
	}
	return environment, nil
}

// Import writes an input to its target.
func (service *Service) Import(input Input, target Target) (Report, error) {
	parsed, err := service.parse(input)
	if err != nil {
		return Report{}, err
	}
	report := Report{Translated: parsed.Translated, Notes: parsed.Notes}
	if report.Notes == nil {
		report.Notes = []string{}
	}
	collection := target.CollectionIdentifier
	folder := target.FolderPath
	if target.Mode == "global" {
		if len(parsed.Items) > 0 || len(parsed.Environments) == 0 {
			return Report{}, failures.New(failures.KindInvalidInput, "Only environments can be global. Choose a collection for the requests.")
		}
		service.saveEnvironments("", parsed.Environments, &report)
		return report, nil
	}
	if target.Mode == "new" || collection == "" {
		name := defaultText(strings.TrimSpace(target.Name), parsed.Name)
		collection, err = service.collections.CreateCollection(name, target.ParentFolder)
		if err != nil {
			return Report{}, err
		}
		if err := service.collections.SaveCollectionDefaults(collection, parsed.Collection); err != nil {
			return Report{}, err
		}
		folder = ""
	} else if parsed.Format != FormatCurl && len(parsed.Items) > 0 && !emptyDefaults(parsed.Collection) {
		// A whole collection imported into an existing one goes in a
		// folder of its own, with what it hands down.
		folder, err = service.collections.CreateFolder(collection, folder, parsed.Name, parsed.Collection)
		if err != nil {
			return Report{}, err
		}
		report.Folders++
	}
	report.CollectionIdentifier = collection
	report.CollectionName = service.collections.CollectionName(collection)
	if parsed.Format == FormatCurl && len(parsed.Items) == 1 && target.RequestName != "" {
		parsed.Items[0].Request.Name = target.RequestName
	}
	err = service.collections.Batch(collection, func() error { return service.writeItems(collection, folder, parsed.Items, &report) })
	if err != nil {
		return report, err
	}
	service.saveEnvironments(collection, parsed.Environments, &report)
	return report, nil
}

// saveEnvironments writes environments to a collection, or to the global
// ones without a collection. One that cannot be saved becomes a note.
func (service *Service) saveEnvironments(collection string, environments []ImportedEnvironment, report *Report) {
	for _, environment := range environments {
		if err := service.environments.Save(collection, "", environment); err != nil {
			report.Notes = append(report.Notes, "The environment "+environment.Name+" was not imported: "+failures.MessageOf(err))
			continue
		}
		report.Environments++
	}
}

func emptyDefaults(defaults domain.Defaults) bool {
	return len(defaults.Headers) == 0 && (defaults.Auth.Mode == "" || defaults.Auth.Mode == domain.AuthNone || defaults.Auth.Mode == domain.AuthInherit) &&
		len(defaults.Variables.BeforeRequest) == 0 && defaults.Scripts.Empty() && defaults.Docs == ""
}

func (service *Service) writeItems(collection string, folder string, items []ImportedItem, report *Report) error {
	for _, item := range items {
		if item.Folder {
			path, err := service.collections.CreateFolder(collection, folder, item.Name, item.Defaults)
			if err != nil {
				return err
			}
			report.Folders++
			if err := service.writeItems(collection, path, item.Items, report); err != nil {
				return err
			}
			continue
		}
		if item.Request == nil {
			continue
		}
		path, err := service.collections.CreateRequest(collection, folder, *item.Request)
		if err != nil {
			return err
		}
		if report.FirstRequest == "" {
			report.FirstRequest = path
		}
		report.Requests++
	}
	return nil
}
