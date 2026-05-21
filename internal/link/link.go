// Package link is the core domain for Linklytics: short links and the click
// events they record. The Store contract lives here; backends implement it.
package link

import "time"

// Link is a persisted short link, owned by a user (OwnerID).
type Link struct {
	ID        string
	OwnerID   string
	Slug      string
	Target    string
	CreatedAt time.Time
}

// Click is one recorded redirect hit — the unit of analytics. Milestone 1
// captures timestamp and referrer; device/browser/country land in milestone 3.
type Click struct {
	LinkID   string
	TS       time.Time
	Referrer string
}
