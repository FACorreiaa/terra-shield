// Package mcp serves Ask's data tools to any MCP client (ADR 40, phase 2):
// POST /v1/mcp, Streamable HTTP. Read-only, public and anonymous like the
// rest of the API: the same tools, the same validation and the same caps
// as Ask, minus the client actions and anything that spends a third-party
// quota. No model runs here, so a call costs a database query, not tokens.
package mcp

import (
	"context"
	"net/http"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labstack/echo/v5"

	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
	"shield/internal/httpx"
	"shield/internal/server"
)

// Tools is what the server serves. *tools.Registry is one.
type Tools interface {
	DataSpecs() []llm.ToolSpec
	Run(ctx context.Context, t *tools.Turn, call llm.ToolCall) llm.ToolResult
}

// Route is the endpoint, under /v1 so the API's rate limit and request
// timeout hold for it too.
const Route = "/mcp"

// Instructions reach the client at initialization; the model that uses
// the tools reads them. They carry Ask's rules for wording what Shield
// shows, without the parts about Shield's own map.
const Instructions = `Shield is a live map of natural hazards and armed conflicts drawn from official and scientific sources (USGS, GDACS, national weather services, tropical cyclone warning centers, NASA FIRMS and others). These tools read its data. They explain official sources; they do not replace them: for safety decisions, people must follow their local authorities.

- Never invent events, numbers, times or places. If the tools return nothing, say so.
- Conflicts and volcanic ash are opt-in: search them only when asked about them.
- Shield shows two severities: its own level (minor, moderate, severe, extreme) and the source's own value. Never merge them; say which one you mean.
- Use the kind words as they are: observed, warning, forecast, detection. A forecast is not an observation, and a warning is not a confirmed impact.
- Never say "no threats" or "safe", and never judge that a hazard is not a concern. Say what the sources show, for which area and time, and that local authorities have the final word.
- NASA FIRMS points are "satellite heat detections", never "fires".
- Copy dates and times exactly as the data gives them, with the time zone. A warning's startedAt is when it takes effect.
- Name the source behind every claim, and give the attribution the results carry.`

// Feature mounts POST /v1/mcp.
type Feature struct {
	handler http.Handler // nil when there is no database (routes command)
}

// New builds the feature; nil tools answer 503. callTimeout bounds each
// tool call (the API's request timeout; 0 for none).
func New(t Tools, version string, callTimeout time.Duration) *Feature {
	if t == nil {
		return &Feature{}
	}
	srv := sdk.NewServer(&sdk.Implementation{Name: "shield", Title: "Shield", Version: version},
		&sdk.ServerOptions{Instructions: Instructions})
	specs := t.DataSpecs()
	for i := range specs {
		spec := &specs[i]
		srv.AddTool(&sdk.Tool{
			Name:        spec.Name,
			Description: spec.Description,
			InputSchema: spec.Input.Plain(),
			Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false)},
		}, call(t, spec.Name, callTimeout))
	}
	// Stateless with JSON answers: every POST stands alone, so any pod can
	// take it and nothing is held between calls. GET and DELETE, which
	// only sessions use, answer 405. The SDK ties a call to its request
	// only on the 2026-07-28 protocol, and only when asked; older clients'
	// calls are bounded by callTimeout alone.
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true, PropagateRequestCancellation: true})
	return &Feature{handler: h}
}

// call runs one tool as Ask would, in a turn of its own: there is no
// conversation to cite into and no client to act on.
func call(t Tools, name string, timeout time.Duration) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		res := t.Run(ctx, tools.NewTurn(nil, nil), llm.ToolCall{ID: "mcp", Name: name, Input: req.Params.Arguments})
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: res.Content}}, IsError: res.IsError}, nil
	}
}

// Name implements server.Feature.
func (*Feature) Name() string { return "mcp" }

// Register implements server.Feature.
func (f *Feature) Register(r *server.Routes) error {
	r.V1.POST(Route, f.serve)
	return nil
}

func (f *Feature) serve(c *echo.Context) error {
	if f.handler == nil {
		return httpx.Abort(http.StatusServiceUnavailable, "database not configured")
	}
	f.handler.ServeHTTP(c.Response(), c.Request())
	return nil
}
