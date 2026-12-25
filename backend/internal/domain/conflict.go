package domain

import "time"

// CountryDeaths is one conflict record its source places only in a country,
// such as a month of a war's losses added up (ADR 46). It has no spot to
// draw, so it is never an event; the conflicts layer counts it beside the
// events it shows.
type CountryDeaths struct {
	SourceEventID string
	// Lon and Lat are the source's reference point for the country. They
	// only say which country it is.
	Lon, Lat float64
	Deaths   int
	// Forces is the country whose government's own forces ForcesDeaths of
	// Deaths were, when that is not the country they died in: 4,152 of
	// Russia's, in Ukraine. Empty when the source names no such side.
	Forces       string
	ForcesDeaths int
	ExpiresAt    time.Time
}

// ConflictDeaths adds up the best estimates behind a view of the conflicts
// layer. Placed and Unplaced never hold the same record.
type ConflictDeaths struct {
	// Placed is the deaths of every event that matched, listed or not.
	Placed int64
	// Unplaced is the deaths known only by country, for the countries in
	// view, most first.
	Unplaced []CountryDeathTotal
}

// CountryDeathTotal is one country's deaths with no exact place.
type CountryDeathTotal struct {
	ISO2   string
	Deaths int64
	// Forces is the other country whose government's forces most of Deaths
	// were, ForcesDeaths of them; empty when there is none.
	Forces       string
	ForcesDeaths int64
}
