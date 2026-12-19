package domain

import "time"

// Notification kinds the user can turn off.
const (
	NotificationRunFinished     = "runFinished"
	NotificationRequestFinished = "requestFinished"
)

// NotificationKinds lists the kinds in display order.
var NotificationKinds = []string{NotificationRunFinished, NotificationRequestFinished}

// Notification is an entry of the notification history.
type Notification struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Target    string    `json:"target"` // run:<id> | tab:<id>
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
}
