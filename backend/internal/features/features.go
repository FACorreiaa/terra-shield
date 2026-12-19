// Package features lists every API feature, in mount order, each built
// with the dependencies it declares.
package features

import (
	"log/slog"
	"time"

	"shield/internal/features/agent"
	"shield/internal/features/aircraft"
	"shield/internal/features/bases"
	"shield/internal/features/changes"
	"shield/internal/features/countries"
	"shield/internal/features/events"
	"shield/internal/features/fires"
	"shield/internal/features/frontline"
	"shield/internal/features/historic"
	"shield/internal/features/mcp"
	"shield/internal/features/ops"
	"shield/internal/features/sources"
	"shield/internal/features/stream"
	"shield/internal/features/visitors"
	"shield/internal/server"
)

// Deps is every repository a feature may need, as the narrow interface
// that feature declares. Nil fields are allowed: the routes command builds
// features without a database, and their handlers answer 503.
type Deps struct {
	Countries countries.Repository
	Changes   changes.Repository
	Events    events.Repository
	Fires     fires.Repository
	Sources   sources.Lister
	Stream    stream.Broker
	Aircraft  aircraft.Finder
	Bases     bases.Repository
	Historic  historic.Repository
	// Agent is Ask (ADR 40); nil answers 503.
	Agent       agent.Service
	AgentLimits agent.Limits
	// Tools are Ask's; the MCP server serves their data tools. Nil
	// answers 503.
	Tools   mcp.Tools
	Version string // the build, as MCP clients see it
	// RequestTimeout bounds each MCP tool call: the SDK does not end a call
	// when its request ends, for most protocol versions.
	RequestTimeout time.Duration
	Logger         *slog.Logger
	// Visitors is the visitor count, served to facorreia.com/apps with
	// MetricsSecret (ADR 42).
	Visitors      visitors.Visits
	MetricsSecret string
	// FrontLine is the front line layer (ADR 43), served only when
	// FrontLineOn.
	FrontLine   frontline.Repository
	FrontLineOn bool
}

// All returns every feature.
func All(d Deps) []server.Feature {
	return []server.Feature{
		ops.New(),
		events.New(d.Events),
		countries.New(d.Countries),
		changes.New(d.Changes),
		fires.New(d.Fires),
		sources.New(d.Sources),
		stream.New(d.Stream, d.Logger),
		aircraft.New(d.Aircraft),
		bases.New(d.Bases),
		historic.New(d.Historic),
		agent.New(d.Agent, d.AgentLimits, d.Logger),
		mcp.New(d.Tools, d.Version, d.RequestTimeout),
		visitors.New(d.Visitors, d.MetricsSecret),
		frontline.New(d.FrontLine, d.FrontLineOn),
	}
}
