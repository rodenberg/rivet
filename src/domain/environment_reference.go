package domain

// EnvironmentReference names an environment: its name and where its file
// is, a collection or, without one, the app's own data.
type EnvironmentReference struct {
	CollectionIdentifier string `json:"collectionIdentifier"`
	Name                 string `json:"name"`
}
