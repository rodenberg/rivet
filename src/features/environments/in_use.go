package environments

import (
	"encoding/json"
	"sort"
	"strings"

	"rivet/src/domain"
	"rivet/src/shared/preferences"
)

// inUseKey remembers the environment in use, as JSON. It is empty until the
// user chooses one, or chooses to use none.
const inUseKey = "environments.in_use"

// Listed is an environment of the one list the window shows, wherever its
// file is.
type Listed struct {
	Summary
	CollectionIdentifier string `json:"collectionIdentifier"`
	CollectionName       string `json:"collectionName"`
}

// All returns every environment there is: the app's own and those in the
// folders of the open collections. Any of them can be used with any request.
func (service *Service) All() ([]Listed, error) {
	listed := []Listed{}
	for _, collection := range append([]string{GlobalScope}, service.collections.Identifiers()...) {
		summaries, err := service.List(collection)
		if err != nil {
			if collection == GlobalScope {
				return nil, err
			}
			// A collection whose folder is gone has none to offer.
			continue
		}
		name := ""
		if collection != GlobalScope {
			name = service.collections.Name(collection)
		}
		for _, summary := range summaries {
			listed = append(listed, Listed{Summary: summary, CollectionIdentifier: collection, CollectionName: name})
		}
	}
	sort.SliceStable(listed, func(left, right int) bool {
		return strings.ToLower(listed[left].Name) < strings.ToLower(listed[right].Name)
	})
	return listed, nil
}

// InUse returns the one environment every request uses, or an empty
// reference. One whose file is gone for now is not in use, but is
// remembered for when it comes back.
func (service *Service) InUse() domain.EnvironmentReference {
	reference := service.chosen()
	if reference.Name == "" {
		return domain.EnvironmentReference{}
	}
	if _, _, err := service.find(reference.CollectionIdentifier, reference.Name); err != nil {
		return domain.EnvironmentReference{}
	}
	return reference
}

// Use chooses the environment every request uses; an empty name uses none.
func (service *Service) Use(collectionIdentifier string, name string) error {
	reference := domain.EnvironmentReference{CollectionIdentifier: collectionIdentifier, Name: name}
	if name == "" {
		reference = domain.EnvironmentReference{}
	} else if _, _, err := service.find(collectionIdentifier, name); err != nil {
		return err
	}
	encoded, err := json.Marshal(reference)
	if err != nil {
		return err
	}
	if err := service.settings.Set(inUseKey, string(encoded)); err != nil {
		return err
	}
	service.publisher.Publish(domain.EventEnvironmentsChanged, domain.EnvironmentsChangedEvent{CollectionIdentifier: collectionIdentifier, Name: name})
	return nil
}

// chosen is the stored choice. Before the first one, it is what earlier
// versions had active, or the default environment of a collection.
func (service *Service) chosen() domain.EnvironmentReference {
	reference := domain.EnvironmentReference{}
	if stored := preferences.Text(service.settings, inUseKey, ""); stored != "" {
		_ = json.Unmarshal([]byte(stored), &reference)
		return reference
	}
	if name := preferences.Text(service.settings, activeGlobalKey, ""); name != "" {
		return domain.EnvironmentReference{Name: name}
	}
	for _, collection := range service.collections.Identifiers() {
		if name := service.collections.ActiveEnvironment(collection); name != "" {
			return domain.EnvironmentReference{CollectionIdentifier: collection, Name: name}
		}
	}
	return reference
}
