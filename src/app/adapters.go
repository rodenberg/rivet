package app

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"time"

	"rivet/src/domain"
	"rivet/src/features/collections"
	"rivet/src/features/environments"
	"rivet/src/features/graphql"
	"rivet/src/features/history"
	"rivet/src/features/network"
	"rivet/src/features/oauth"
	"rivet/src/features/runner"
	"rivet/src/features/sending"
	"rivet/src/shared/failures"
	"rivet/src/shared/transport"
)

// collectionsForSending adapts the collections service to the send pipeline.
type collectionsForSending struct{ service *collections.Service }

func (adapter collectionsForSending) FolderContext(identifier string, folderPath string) (sending.RequestContext, error) {
	context, err := adapter.service.FolderContext(identifier, folderPath)
	return sending.RequestContext{
		Collection: context.Collection, Folders: context.Folders, ScriptsAllowed: context.ScriptsAllowed,
		HistoryExcluded: context.HistoryExcluded,
	}, err
}

func (adapter collectionsForSending) FindRequest(identifier string, reference string) (string, bool) {
	return adapter.service.FindRequest(identifier, reference)
}

func (adapter collectionsForSending) ReadRequest(identifier string, relativePath string) (domain.Request, error) {
	file, err := adapter.service.ReadRequest(identifier, relativePath)
	return file.Request, err
}

func (adapter collectionsForSending) ReadModule(identifier string, relativePath string) (string, error) {
	return adapter.service.ReadModule(identifier, relativePath)
}

// SaveCollectionVariable writes a collection variable, as
// bru.setCollectionVar does.
func (adapter collectionsForSending) SaveCollectionVariable(identifier string, name string, value string, remove bool) error {
	collection, err := adapter.service.ReadCollection(identifier)
	if err != nil {
		return err
	}
	variables := []domain.Variable{}
	found := false
	for _, variable := range collection.Defaults.Variables.BeforeRequest {
		if variable.Name == name {
			found = true
			if remove {
				continue
			}
			variable.Value = value
			variable.Disabled = false
		}
		variables = append(variables, variable)
	}
	if !found && !remove {
		variables = append(variables, domain.Variable{Name: name, Value: value, Type: domain.ValueString})
	}
	collection.Defaults.Variables.BeforeRequest = variables
	return adapter.service.SaveCollection(identifier, collection)
}

// networkForSending adapts the network service.
type networkForSending struct{ service *network.Service }

func (adapter networkForSending) Settings() sending.NetworkSettings {
	requests := adapter.service.RequestSettings()
	scripts := adapter.service.ScriptSettings()
	return sending.NetworkSettings{
		TimeoutMilliseconds: requests.TimeoutMilliseconds, FollowRedirects: requests.FollowRedirects, MaximumRedirects: requests.MaximumRedirects,
		ForwardAuthorization: requests.ForwardAuthorization, EncodeURL: requests.EncodeURL, UserAgent: requests.UserAgent,
		SendNoCache: requests.SendNoCache, BodyLimitBytes: requests.BodyLimitBytes,
		ScriptTimeout: time.Duration(scripts.TimeoutMilliseconds) * time.Millisecond, ScriptRequests: scripts.AllowRequests,
	}
}

func (adapter networkForSending) Configuration(collection *domain.Collection) transport.Configuration {
	return adapter.service.Configuration(collection, adapter.service.CollectionProxyPassword)
}

func (adapter networkForSending) Trust(host string, port int, fingerprint string, subject string) error {
	return adapter.service.Trust(host, port, fingerprint, subject)
}

// oauthForSending adapts the OAuth service.
type oauthForSending struct{ service *oauth.Service }

func (adapter oauthForSending) Obtain(ctx context.Context, collectionIdentifier string, configuration domain.OAuth2Auth, do func(context.Context, transport.Request) (transport.Outcome, error), ask func(context.Context, string, string) (string, error), forceNew bool) (string, []domain.Exchange, error) {
	result, err := adapter.service.Obtain(ctx, collectionIdentifier, configuration, do, ask, forceNew)
	return result.Value, result.Exchanges, err
}

func (adapter oauthForSending) Credential(collectionIdentifier string, reference string) (string, bool) {
	return adapter.service.Credential(collectionIdentifier, reference)
}

func (adapter oauthForSending) ResetToken(collectionIdentifier string, identifier string) {
	adapter.service.ResetToken(collectionIdentifier, identifier)
}

// historyForSending adapts the history service.
type historyForSending struct{ service *history.Service }

func (adapter historyForSending) BodyFile(sendIdentifier string, at time.Time) (string, error) {
	return adapter.service.BodyFile(sendIdentifier, at)
}

func (adapter historyForSending) Add(record sending.HistoryRecord) error {
	return adapter.service.Add(history.Record{
		Result: record.Result, CollectionIdentifier: record.CollectionIdentifier, CollectionName: record.CollectionName,
		RelativePath: record.RelativePath, RequestName: record.RequestName, EnvironmentName: record.EnvironmentName,
		RequestType: record.RequestType, RunIdentifier: record.RunIdentifier,
	})
}

func (adapter historyForSending) StoredBodyFile(sendIdentifier string) string {
	return adapter.service.StoredBodyFile(sendIdentifier)
}

// notifier gives sending and the runner the notifications.
type notifier struct{ services *services }

func (adapter notifier) Notify(kind string, title string, body string, target string) {
	adapter.services.Notifications.Notify(kind, title, body, target)
}

func (adapter notifier) WindowFocused() bool {
	return adapter.services.Notifications.WindowFocused()
}

func (adapter notifier) LongRequestSeconds() int {
	return adapter.services.General.LongRequestSeconds()
}

// collectionsForRunner adapts the collections service to the runner.
type collectionsForRunner struct {
	service      *collections.Service
	environments *environments.Service
}

func (adapter collectionsForRunner) RequestsIn(identifier string, scope string, includeSubfolders bool) ([]domain.Item, error) {
	return adapter.service.RequestsIn(identifier, scope, includeSubfolders)
}

func (adapter collectionsForRunner) ReadRequest(identifier string, relativePath string) (domain.Request, error) {
	file, err := adapter.service.ReadRequest(identifier, relativePath)
	return file.Request, err
}

func (adapter collectionsForRunner) Name(identifier string) string {
	return adapter.service.Name(identifier)
}

func (adapter collectionsForRunner) EnvironmentInUse() domain.EnvironmentReference {
	return adapter.environments.InUse()
}

// executeForRunner sends one request of a run.
func (featureServices *services) executeForRunner(ctx context.Context, execution runner.Execution) runner.Outcome {
	result, flow := featureServices.Sending.Execute(ctx, sending.Execution{
		CollectionIdentifier: execution.CollectionIdentifier, RelativePath: execution.RelativePath, Request: execution.Request,
		Environment: &execution.Environment, IterationData: execution.IterationData, IterationIndex: execution.IterationIndex,
		TotalIterations: execution.TotalIterations, RunIdentifier: execution.RunIdentifier, KeepBody: execution.KeepBody,
	})
	return runner.Outcome{Result: result, NextRequestSet: flow.NextRequestSet, NextRequest: flow.NextRequest, Stop: flow.Stop || result.StopRun}
}

// collectionsForImporting adapts the collections service to the importer.
type collectionsForImporting struct{ service *collections.Service }

func (adapter collectionsForImporting) CreateCollection(name string, parent string) (string, error) {
	summary, err := adapter.service.Create(name, parent)
	return summary.Identifier, err
}

func (adapter collectionsForImporting) CollectionName(identifier string) string {
	return adapter.service.Name(identifier)
}

func (adapter collectionsForImporting) SaveCollectionDefaults(identifier string, defaults domain.Defaults) error {
	collection, err := adapter.service.ReadCollection(identifier)
	if err != nil {
		return err
	}
	if defaults.Auth.Mode == "" {
		defaults.Auth.Mode = domain.AuthNone
	}
	collection.Defaults = defaults
	return adapter.service.SaveCollection(identifier, collection)
}

func (adapter collectionsForImporting) CreateFolder(identifier string, parentPath string, name string, defaults domain.Defaults) (string, error) {
	path, err := adapter.service.CreateFolder(identifier, parentPath, name)
	if err != nil {
		return "", err
	}
	folder, err := adapter.service.ReadFolder(identifier, path)
	if err != nil {
		return path, err
	}
	if defaults.Auth.Mode == "" {
		defaults.Auth.Mode = domain.AuthInherit
	}
	folder.Defaults = defaults
	return path, adapter.service.SaveFolder(identifier, folder)
}

func (adapter collectionsForImporting) CreateRequest(identifier string, folderPath string, request domain.Request) (string, error) {
	return adapter.service.CreateRequest(identifier, folderPath, request)
}

func (adapter collectionsForImporting) Batch(identifier string, work func() error) error {
	return adapter.service.Batch(identifier, work)
}

// collectionsForExporting adapts the collections service to exporting.
type collectionsForExporting struct{ service *collections.Service }

func (adapter collectionsForExporting) Folder(identifier string) (string, bool) {
	return adapter.service.Folder(identifier)
}

func (adapter collectionsForExporting) Name(identifier string) string {
	return adapter.service.Name(identifier)
}

func (adapter collectionsForExporting) Ignored(identifier string) []string {
	collection, err := adapter.service.ReadCollection(identifier)
	if err != nil {
		return nil
	}
	return collection.Ignore
}

// introspect sends the introspection query with a request's headers and
// auth, through the whole pipeline but without its scripts and tests.
func (featureServices *services) introspect(collectionIdentifier string, relativePath string, requestJSON string) (string, error) {
	request := domain.Request{}
	if err := json.Unmarshal([]byte(requestJSON), &request); err != nil {
		return "", failures.New(failures.KindInvalidInput, "The request could not be read.")
	}
	request.Type = domain.RequestGraphQL
	request.Method = "POST"
	request.Body = domain.Body{Type: domain.BodyGraphQL, Query: graphql.IntrospectionQuery, Variables: "{}"}
	request.Scripts = domain.Scripts{}
	request.Assertions = nil
	request.Variables.FromResponse = nil
	result, _ := featureServices.Sending.Execute(context.Background(), sending.Execution{
		CollectionIdentifier: collectionIdentifier, RelativePath: relativePath, Request: request, Interactive: true, KeepBody: true, SkipHistory: true,
	})
	if result.Response == nil {
		if result.Failure != nil {
			return "", failures.New(failures.Kind(result.Failure.Kind), result.Failure.Message)
		}
		return "", failures.New(failures.KindNetwork, "The introspection query got no answer.")
	}
	page, err := featureServices.Sending.ResponseBody(result.Identifier, sending.ViewText, 0, 64*1024*1024)
	if err != nil {
		return "", err
	}
	return page.Text, nil
}

// openInBrowser opens an address in the default browser.
func openInBrowser(address string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", address).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start()
	}
	return exec.Command("xdg-open", address).Start()
}

// showFolder opens a folder in the Finder, or the file manager elsewhere.
func showFolder(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", path).Run()
	}
	return openInBrowser(path)
}
