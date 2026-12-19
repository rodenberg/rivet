package domain

import "time"

// Run states.
const (
	RunRunning = "running"
	RunPassed  = "passed"
	RunFailed  = "failed"
	RunStopped = "stopped"
)

// Run outcomes of one request.
const (
	OutcomePassed  = "passed"
	OutcomeFailed  = "failed"
	OutcomeError   = "error"
	OutcomeSkipped = "skipped"
)

// RunConfiguration is what the user chose for a run.
type RunConfiguration struct {
	CollectionIdentifier  string         `json:"collectionIdentifier"`
	ScopePath             string         `json:"scopePath"`
	EnvironmentName       string         `json:"environmentName"`
	EnvironmentCollection string         `json:"environmentCollection"`
	UseActiveEnvironment  bool           `json:"useActiveEnvironment"`
	Iterations            int            `json:"iterations"`
	DelayMilliseconds     int            `json:"delayMilliseconds"`
	DataFile              string         `json:"dataFile"`
	IncludeTags           []string       `json:"includeTags"`
	ExcludeTags           []string       `json:"excludeTags"`
	StopOnFailure         bool           `json:"stopOnFailure"`
	KeepBodies            bool           `json:"keepBodies"`
	IncludeSubfolders     bool           `json:"includeSubfolders"`
	Order                 []RunOrderItem `json:"order"`
}

// RunOrderItem is one request of a custom order, with whether it runs.
type RunOrderItem struct {
	RelativePath string `json:"relativePath"`
	Enabled      bool   `json:"enabled"`
}

// Run is one execution of a collection or folder.
type Run struct {
	Identifier           string           `json:"identifier"`
	CollectionIdentifier string           `json:"collectionIdentifier"`
	CollectionName       string           `json:"collectionName"`
	ScopePath            string           `json:"scopePath"`
	EnvironmentName      string           `json:"environmentName"`
	Configuration        RunConfiguration `json:"configuration"`
	State                string           `json:"state"`
	StartedAt            time.Time        `json:"startedAt"`
	FinishedAt           *time.Time       `json:"finishedAt"`
	RequestsTotal        int              `json:"requestsTotal"`
	RequestsFailed       int              `json:"requestsFailed"`
	TestsPassed          int              `json:"testsPassed"`
	TestsFailed          int              `json:"testsFailed"`
	DurationMs           int64            `json:"durationMs"`
	DataRows             int              `json:"dataRows"`
}

// RunResult is the outcome of one request of a run.
type RunResult struct {
	Iteration      int          `json:"iteration"`
	Position       int          `json:"position"`
	RelativePath   string       `json:"relativePath"`
	RequestName    string       `json:"requestName"`
	Method         string       `json:"method"`
	Type           RequestType  `json:"type"`
	Outcome        string       `json:"outcome"`
	SkippedReason  string       `json:"skippedReason"`
	SendIdentifier string       `json:"sendIdentifier"`
	Status         int          `json:"status"`
	StatusText     string       `json:"statusText"`
	DurationMs     int64        `json:"durationMs"`
	TestsPassed    int          `json:"testsPassed"`
	TestsFailed    int          `json:"testsFailed"`
	Failures       []TestResult `json:"failures"`
	Redirected     bool         `json:"redirected"`
	DataRow        string       `json:"dataRow"`
	ErrorMessage   string       `json:"errorMessage"`
}

// HistoryEntry is a summary row of the history list.
type HistoryEntry struct {
	Identifier           string    `json:"identifier"`
	SentAt               time.Time `json:"sentAt"`
	CollectionIdentifier string    `json:"collectionIdentifier"`
	CollectionName       string    `json:"collectionName"`
	RelativePath         string    `json:"relativePath"`
	RequestName          string    `json:"requestName"`
	EnvironmentName      string    `json:"environmentName"`
	RequestType          string    `json:"requestType"`
	Method               string    `json:"method"`
	URL                  string    `json:"url"`
	Host                 string    `json:"host"`
	Status               int       `json:"status"`
	StatusText           string    `json:"statusText"`
	FailureKind          string    `json:"failureKind"`
	DurationMs           int64     `json:"durationMs"`
	ResponseSize         int64     `json:"responseSize"`
	TestsPassed          int       `json:"testsPassed"`
	TestsFailed          int       `json:"testsFailed"`
}

// Cookie is one cookie of the jar.
type Cookie struct {
	Domain    string     `json:"domain"`
	HostOnly  bool       `json:"hostOnly"`
	Path      string     `json:"path"`
	Name      string     `json:"name"`
	Value     string     `json:"value"`
	ExpiresAt *time.Time `json:"expiresAt"`
	Secure    bool       `json:"secure"`
	HTTPOnly  bool       `json:"httpOnly"`
	SameSite  string     `json:"sameSite"`
	CreatedAt time.Time  `json:"createdAt"`
}
