package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"rivet/src/domain"
)

// dropTargetAttribute marks the elements files can be dropped on; its value
// names the area.
const dropTargetAttribute = "data-file-drop-target"

// filesDropped tells the frontend what was dropped and on which area.
func filesDropped(paths []string, details *application.DropTargetDetails) domain.FilesDroppedEvent {
	event := domain.FilesDroppedEvent{Paths: append([]string{}, paths...)}
	if details != nil {
		event.Target = details.Attributes[dropTargetAttribute]
	}
	return event
}
