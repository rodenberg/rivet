package domain

// RequestType is the protocol of a request.
type RequestType string

// Request types. WebSocket and gRPC arrive in v1.1; a file of those types is
// listed and left untouched.
const (
	RequestHTTP      RequestType = "http"
	RequestGraphQL   RequestType = "graphql"
	RequestWebSocket RequestType = "ws"
	RequestGRPC      RequestType = "grpc"
)

// Supported tells whether Rivet can open and send this type in v1.
func (requestType RequestType) Supported() bool {
	return requestType == RequestHTTP || requestType == RequestGraphQL
}

// ItemKind tells a folder from a request in the tree.
type ItemKind string

// Item kinds.
const (
	ItemFolder  ItemKind = "folder"
	ItemRequest ItemKind = "request"
)

// ScriptFlow is the order scripts run in.
type ScriptFlow string

// Script flows, Bruno's names.
const (
	ScriptFlowSandwich   ScriptFlow = "sandwich"
	ScriptFlowSequential ScriptFlow = "sequential"
)

// Collection is a folder on disk with an opencollection.yml at its root.
type Collection struct {
	Identifier         string              `json:"identifier"`
	Name               string              `json:"name"`
	Path               string              `json:"path"`
	Defaults           Defaults            `json:"defaults"`
	DefaultEnvironment string              `json:"defaultEnvironment"`
	ScriptFlow         ScriptFlow          `json:"scriptFlow"`
	Ignore             []string            `json:"ignore"`
	Presets            Presets             `json:"presets"`
	Proxy              *ProxyOverride      `json:"proxy"`
	ClientCertificates []ClientCertificate `json:"clientCertificates"`
	ReadOnly           bool                `json:"readOnly"`
}

// Presets are defaults for new requests in a collection.
type Presets struct {
	RequestType RequestType `json:"requestType"`
	BaseURL     string      `json:"baseUrl"`
}

// ProxyOverride is a collection's own proxy choice.
type ProxyOverride struct {
	Mode     string `json:"mode"` // inherit, off, manual
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Bypass   string `json:"bypass"`
}

// ClientCertificate is presented to hosts that match its pattern.
type ClientCertificate struct {
	Identifier      string `json:"identifier"`
	HostPattern     string `json:"hostPattern"`
	Kind            string `json:"kind"` // pem or pfx
	CertificatePath string `json:"certificatePath"`
	KeyPath         string `json:"keyPath"`
	PFXPath         string `json:"pfxPath"`
	Enabled         bool   `json:"enabled"`
}

// Defaults are what a collection or folder hands down to the requests inside.
type Defaults struct {
	Headers    []KeyValue  `json:"headers"`
	Auth       Auth        `json:"auth"`
	Variables  Variables   `json:"variables"`
	Scripts    Scripts     `json:"scripts"`
	Tags       []string    `json:"tags"`
	Docs       string      `json:"docs"`
	Assertions []Assertion `json:"assertions"`
}

// Folder is a sub-folder of a collection with its optional folder.yml.
type Folder struct {
	RelativePath string   `json:"relativePath"`
	Name         string   `json:"name"`
	Sequence     int      `json:"sequence"`
	Defaults     Defaults `json:"defaults"`
}

// Item is one node of the sidebar tree, all the index keeps per file.
type Item struct {
	RelativePath string      `json:"relativePath"`
	Kind         ItemKind    `json:"kind"`
	Name         string      `json:"name"`
	Type         RequestType `json:"type"`
	Method       string      `json:"method"`
	Sequence     int         `json:"sequence"`
	Tags         []string    `json:"tags"`
	Broken       bool        `json:"broken"`
	Problem      string      `json:"problem"`
	Unsupported  bool        `json:"unsupported"`
	HasScripts   bool        `json:"hasScripts"`
	Expanded     bool        `json:"expanded"`
	URL          string      `json:"url"`
	Children     []Item      `json:"children"`
}

// Request is one request file.
type Request struct {
	RelativePath string          `json:"relativePath"`
	Name         string          `json:"name"`
	Type         RequestType     `json:"type"`
	Sequence     int             `json:"sequence"`
	Tags         []string        `json:"tags"`
	Method       string          `json:"method"`
	URL          string          `json:"url"`
	Parameters   []Parameter     `json:"parameters"`
	Headers      []KeyValue      `json:"headers"`
	Body         Body            `json:"body"`
	Auth         Auth            `json:"auth"`
	Variables    Variables       `json:"variables"`
	Scripts      Scripts         `json:"scripts"`
	Assertions   []Assertion     `json:"assertions"`
	Settings     RequestSettings `json:"settings"`
	Docs         string          `json:"docs"`
}

// KeyValue is a row of a parameter, header or form table.
type KeyValue struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description"`
	Disabled    bool   `json:"disabled"`
}

// ParameterKind tells a query parameter from a path parameter.
type ParameterKind string

// Parameter kinds.
const (
	ParameterQuery ParameterKind = "query"
	ParameterPath  ParameterKind = "path"
)

// Parameter is a query or path parameter.
type Parameter struct {
	KeyValue
	Kind ParameterKind `json:"kind"`
}

// BodyType is the kind of body a request sends.
type BodyType string

// Body types, the names used in the files.
const (
	BodyNone           BodyType = "none"
	BodyJSON           BodyType = "json"
	BodyText           BodyType = "text"
	BodyXML            BodyType = "xml"
	BodySPARQL         BodyType = "sparql"
	BodyFormURLEncoded BodyType = "form-urlencoded"
	BodyMultipartForm  BodyType = "multipart-form"
	BodyBinaryFile     BodyType = "file"
	BodyGraphQL        BodyType = "graphql"
)

// Body is the body of a request.
type Body struct {
	Type      BodyType    `json:"type"`
	Text      string      `json:"text"`
	Form      []FormField `json:"form"`
	File      *BodyFile   `json:"file"`
	Query     string      `json:"query"`
	Variables string      `json:"variables"`
}

// FieldKind tells a text form field from a file field.
type FieldKind string

// Field kinds.
const (
	FieldText FieldKind = "text"
	FieldFile FieldKind = "file"
)

// FormField is a row of a form body.
type FormField struct {
	KeyValue
	Kind        FieldKind `json:"kind"`
	Files       []string  `json:"files"`
	ContentType string    `json:"contentType"`
}

// BodyFile is a file sent as the raw body.
type BodyFile struct {
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
}

// AuthMode is how a request authenticates.
type AuthMode string

// Auth modes, the names used in the files.
const (
	AuthInherit AuthMode = "inherit"
	AuthNone    AuthMode = "none"
	AuthBasic   AuthMode = "basic"
	AuthBearer  AuthMode = "bearer"
	AuthAPIKey  AuthMode = "apikey"
	AuthDigest  AuthMode = "digest"
	AuthOAuth2  AuthMode = "oauth2"
	AuthAWS     AuthMode = "awsv4"
	AuthNTLM    AuthMode = "ntlm"
	AuthWSSE    AuthMode = "wsse"
	AuthOAuth1  AuthMode = "oauth1"
)

// Auth is an auth mode and its fields.
type Auth struct {
	Mode   AuthMode    `json:"mode"`
	Basic  *BasicAuth  `json:"basic"`
	Bearer *BearerAuth `json:"bearer"`
	APIKey *APIKeyAuth `json:"apiKey"`
	Digest *BasicAuth  `json:"digest"`
	OAuth2 *OAuth2Auth `json:"oauth2"`
	AWS    *AWSAuth    `json:"aws"`
	NTLM   *NTLMAuth   `json:"ntlm"`
	WSSE   *BasicAuth  `json:"wsse"`
}

// BasicAuth holds a username and password; Digest and WSSE use it too.
type BasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// BearerAuth holds a token.
type BearerAuth struct {
	Token string `json:"token"`
}

// API key placements.
const (
	PlacementHeader = "header"
	PlacementQuery  = "query"
)

// APIKeyAuth adds a key to a header or the query.
type APIKeyAuth struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Placement string `json:"placement"`
}

// AWSAuth signs requests with AWS Signature version 4.
type AWSAuth struct {
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken"`
	Service         string `json:"service"`
	Region          string `json:"region"`
	ProfileName     string `json:"profileName"`
}

// NTLMAuth holds the NTLM credentials.
type NTLMAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Domain   string `json:"domain"`
}

// OAuth 2.0 grant types.
const (
	GrantAuthorizationCode = "authorization_code"
	GrantClientCredentials = "client_credentials"
	GrantPassword          = "password"
)

// OAuth2Auth is the OAuth 2.0 configuration of a request, folder or
// collection.
type OAuth2Auth struct {
	GrantType            string           `json:"grantType"`
	CallbackURL          string           `json:"callbackUrl"`
	AuthorizationURL     string           `json:"authorizationUrl"`
	AccessTokenURL       string           `json:"accessTokenUrl"`
	RefreshTokenURL      string           `json:"refreshTokenUrl"`
	ClientID             string           `json:"clientId"`
	ClientSecret         string           `json:"clientSecret"`
	Scope                string           `json:"scope"`
	State                string           `json:"state"`
	UsePKCE              bool             `json:"usePkce"`
	Username             string           `json:"username"`
	Password             string           `json:"password"`
	CredentialsPlacement string           `json:"credentialsPlacement"` // body or basic_auth_header
	TokenIdentifier      string           `json:"tokenIdentifier"`
	TokenSource          string           `json:"tokenSource"`    // access_token or id_token
	TokenPlacement       string           `json:"tokenPlacement"` // header or url
	TokenHeaderPrefix    string           `json:"tokenHeaderPrefix"`
	TokenQueryKey        string           `json:"tokenQueryKey"`
	AutoFetch            bool             `json:"autoFetch"`
	AutoRefresh          bool             `json:"autoRefresh"`
	AdditionalParameters OAuth2Parameters `json:"additionalParameters"`
}

// OAuth2Parameters are extra values sent with the token requests.
type OAuth2Parameters struct {
	Authorization []OAuth2Parameter `json:"authorization"`
	Token         []OAuth2Parameter `json:"token"`
	Refresh       []OAuth2Parameter `json:"refresh"`
}

// OAuth2Parameter is one extra header, query parameter or body field.
type OAuth2Parameter struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	SendIn   string `json:"sendIn"` // headers, queryparams, body
	Disabled bool   `json:"disabled"`
}

// Variables are the two variable tables of a request, folder or collection.
type Variables struct {
	BeforeRequest []Variable `json:"beforeRequest"`
	FromResponse  []Variable `json:"fromResponse"`
}

// ValueType is the type of a variable's value.
type ValueType string

// Value types.
const (
	ValueString  ValueType = "string"
	ValueNumber  ValueType = "number"
	ValueBoolean ValueType = "boolean"
	ValueObject  ValueType = "object"
)

// Variable is one row of a variables table. For "from the response" rows
// the value is an expression such as res.body.id.
type Variable struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Type     ValueType `json:"type"`
	Disabled bool      `json:"disabled"`
	Local    bool      `json:"local"`
}

// Scripts are the three scripts of a request, folder or collection.
type Scripts struct {
	BeforeRequest string `json:"beforeRequest"`
	AfterResponse string `json:"afterResponse"`
	Tests         string `json:"tests"`
}

// Empty tells whether no script is set.
func (scripts Scripts) Empty() bool {
	return scripts.BeforeRequest == "" && scripts.AfterResponse == "" && scripts.Tests == ""
}

// Assertion is one row of the assertion table.
type Assertion struct {
	Expression string `json:"expression"`
	Operator   string `json:"operator"`
	Value      string `json:"value"`
	Disabled   bool   `json:"disabled"`
}

// RequestSettings are per-request overrides. A nil field inherits.
type RequestSettings struct {
	EncodeURL            *bool `json:"encodeUrl"`
	FollowRedirects      *bool `json:"followRedirects"`
	MaximumRedirects     *int  `json:"maximumRedirects"`
	TimeoutMilliseconds  *int  `json:"timeoutMilliseconds"`
	ForwardAuthorization *bool `json:"forwardAuthorization"`
}

// Environment is a named set of variables of a collection, or a global one.
type Environment struct {
	Name                 string                `json:"name"`
	Extends              string                `json:"extends"`
	Color                string                `json:"color"`
	CollectionIdentifier string                `json:"collectionIdentifier"`
	Variables            []EnvironmentVariable `json:"variables"`
}

// EnvironmentVariable is a variable of an environment. A secret's value is
// in the Keychain; the file records only its name.
type EnvironmentVariable struct {
	Name        string    `json:"name"`
	Value       string    `json:"value"`
	Type        ValueType `json:"type"`
	Secret      bool      `json:"secret"`
	Disabled    bool      `json:"disabled"`
	Description string    `json:"description"`
	// SecretSet tells the window a secret has a value in the Keychain;
	// SecretChanged tells the service the window typed a new one.
	SecretSet     bool `json:"secretSet"`
	SecretChanged bool `json:"secretChanged"`
}
