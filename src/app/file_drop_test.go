package app

import (
	"reflect"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestFilesDroppedNamesTheArea(t *testing.T) {
	event := filesDropped([]string{"/tmp/a.json"}, &application.DropTargetDetails{Attributes: map[string]string{dropTargetAttribute: "environments"}})
	if event.Target != "environments" || !reflect.DeepEqual(event.Paths, []string{"/tmp/a.json"}) {
		t.Fatalf("event = %+v", event)
	}
	if event := filesDropped(nil, nil); event.Target != "" || event.Paths == nil {
		t.Fatalf("without details: %+v", event)
	}
}
