# Ask: the Shield agent (ADR 40)

This is the contract for the backend, web and Apple sessions. The API is in `api/openapi.yaml`, and the generated
Swift and TypeScript clients have it. Nothing here is live: Ask is off until a provider key is set on the server.

## Endpoints

| Method and path | What it does |
|---|---|
| `GET /v1/agent` | The providers that are on (`id`, `model`, `label`), the default provider, the limits and the disclaimer text. A 503 means no provider is on. |
| `POST /v1/agent/messages` | One turn. Returns `text/event-stream`. |
| `DELETE /v1/agent/conversations/{id}` | Clears a conversation now, instead of after 24 hours, with everything it continued from. Stop a running turn first: the first turn of a new conversation is saved only when it ends. |

### Request body (`POST /v1/agent/messages`, JSON)

```jsonc
{
  "conversationId": "…",          // omit to start a new conversation
  "provider": "anthropic",        // optional; omitted means the server default (AGENT_DEFAULT_PROVIDER)
  "message": "What is happening near Lisbon?",   // 1–2,000 characters
  "context": {                    // the UI state, sent with every message
    "bbox": [-10.2, 38.4, -8.4, 39.2], "zoom": 8, "projection": "globe",
    "filters": { "types": ["earthquake"], "minimumSeverity": "moderate", "kinds": null, "window": "24h", "includeResolved": false },
    "layers": { "detections": true, "conflicts": false, "flights": false, "bases": false, "historic": false },
    "selection": { "eventId": null, "aircraftHex": null },
    "page": { "country": "PT", "region": null },
    "regions": [ { "name": "Home", "bbox": [-9.3, 38.6, -9.0, 38.8] } ],   // name and bbox only, never geometry
    "location": null              // only after the user pressed Locate: [lon, lat]
  },
  "capabilities": ["map.fit", "map.flyTo", "filters.set", "layer.set:detections", "layer.set:conflicts",
                   "layer.set:flights", "event.open", "country.open", "events.highlight"]
}
```

- A conversation keeps the provider of its first turn. To change provider, start a new conversation.
- The body must be `application/json` (415 otherwise). `context` is at most 16 KB, and capabilities the server does not know are
  ignored.
- Agent streams do not count against `/v1/stream`'s cap of 8 streams per IP.

### Errors before the stream

These come as the usual JSON error envelope, before any event is sent.

| Status | `code` | When |
|---|---|---|
| 400 | `bad_request` | A malformed body or field; the reason names it. The body is one JSON object and nothing after it. |
| 400 | `provider_off` | `provider` names a provider that is not on. |
| 409 | `conversation_busy` | A turn is still running on this conversation. |
| 415 | `unsupported_media_type` | The body is not `application/json`. |
| 429 | `turn_running` | This IP already has a turn running. Wait for it, or stop it. |
| 429 | `turn_limit` | This IP's hourly or daily turns are spent. `Retry-After` says when. |
| 503 | `agent_off` | No provider is on. Hide Ask. |
| 503 | `agent_resting` | The day's budget is spent, until 00:00 UTC. |

A conversation that expired or was cleared is not an error: the turn starts a new one, and its `conversation` event
carries the new id.

### Stream events

Each event is an SSE `event:` name with a JSON `data:` line. A comment heartbeat is sent every 15 seconds.

| Event | Data | Client does |
|---|---|---|
| `conversation` | `{id, provider, model}` | Keeps the id for the next message. It can arrive again after a failover. |
| `text` | `{delta}` | Appends the delta to the answer. |
| `tool` | `{name, status: "started" \| "done" \| "error"}` | Optional progress line ("Looking up earthquakes…"). |
| `action` | `{type, …}` (see below) | Applies the action. Ignores an unknown `type`. |
| `notice` | `{kind: "failover", provider}` | Shows "Answered by …". |
| `reset` | `{}` | Discards the partial answer text: a failover happened mid-answer, or the model was asked again after an empty reply. More text may follow. |
| `done` | `{citations: [eventId], provider}` | Ends the turn. Citations become taps to the event (`?event=<id>` on web). |
| `error` | `{code, message}` | Ends the turn with the message. `code` is `unavailable` (every provider failed), `steps` (too many lookups), `timeout` (90 s) or `internal`. |

- **Citations** are the events the answer is about. Answers never contain event ids; a client shows the citations under
  the answer.
  - They are the events the model pointed at: highlighted (`events_highlight`), opened (`event_open`) or read in full
    (`get_event`).
  - When it pointed at none, the server cites the events the answer names, by place or by their times. This is a match on
    text, so it can include a neighboring event. It sends no `events.highlight` action: ring the citations only if the
    user taps one.
  - Only events a data tool returned in this conversation can be cited, from this turn or an earlier one. An answer may
    have none.

- **An answer can have no text.** "Zoom to Lisbon" may come back as a `map.fit` action and `done`. Show the turn as
  done (for example "Map moved"), not as an empty answer or an error.
- Stop is the client closing the request (`AbortController` on web, cancelling the task on Apple).
- An interrupted turn is rolled back: the next message continues from the last completed answer.

### Client actions

The model calls these as tools named in `snake_case`. The stream carries them with dotted names. They never
round-trip: the client applies them and the server assumes they were applied. Before calling one, the model checks
`capabilities`; an action the client didn't list is answered "not available in this app".

| `action.type` | Fields | Notes |
|---|---|---|
| `map.fit` | `bbox: [w, s, e, n]` | Preferred framing. Clients already handle ±180° and the room the panel takes. |
| `map.flyTo` | `lon, lat, zoom` (zoom may be null) | |
| `filters.set` | `types, minimumSeverity, kinds, window ("1h"\|"6h"\|"24h"\|"7d"), includeResolved` (each may be null = unchanged) | Web shows "Filters changed · Undo". Filters persist as the client's own do. |
| `layer.set` | `layer ("detections"\|"conflicts"\|"flights"\|"bases"\|"historic"), on` | Flights show only when the view is small enough; the client says so otherwise. |
| `event.open` | `id` | Always an event a tool returned in this conversation. Same as opening `?event=<id>`. A gone event shows its 404 state. |
| `country.open` | `iso2` | |
| `events.highlight` | `ids` | Likewise only events a tool returned. A ring like the selection ring; cleared on the next turn or any map tap. |

## Local development

Build the panels against a scripted model: no key, no cost. It runs the real server, loop and tools on your local data;
only the model's words are scripted (`internal/agent/messages/stub`).

```sh
cd backend
make ask-stub        # terminal 1: the scripted model on 127.0.0.1:18092
make run-ask-stub    # terminal 2: Shield on :8080, with Ask on
```

Migrate the local database first (`make migrate`): Ask's tables are migration 00020.

| The message contains | What streams back |
|---|---|
| anything else | `tool` events, an `events.highlight` action, a short answer listing up to three events, `done` with their citations |
| a hazard word (`quake`, `flood`, `storm`, `hurricane`, `volcano`, …) | the same, for that hazard |
| `zoom`, `fly` or `show` | a `map.fit` action to Lisbon and `done`, with **no text** |
| `error` | `error` with code `unavailable` |
| `slow` | the default, ten times slower (for Stop and the heartbeat) |

Every scripted answer starts with "(Ask stub, no model.)". Like Claude Haiku 5.5, the stub refuses sampling parameters
and an assistant prefill.

## Tools (server side)

The data tools call the same repositories as the HTTP API, in-process, with the API's validation and defaults.
Results are compact JSON (about 12 KB at most, flagged when cut short) and carry each source's credit.

| Tool | Reads |
|---|---|
| `search_events` | events, with every filter the API has. **Conflicts and volcanic ash are opt-in: the model must name them.** A search for conflicts alone also gives the map key's two death totals (ADR 46) |
| `get_event` | one event in full: attrs, forecast track, sources, why it has its severity |
| `list_countries`, `country_summary` | per-country counts and summaries |
| `what_changed` | new, escalated and ended events in the last 7 days |
| `heat_detections` | FIRMS, always called "satellite heat detections", never "fires" |
| `aircraft_in_view` | live flights, small boxes only (shares adsb.lol's quota) |
| `military_bases`, `historic_sites` | the static layers, by bbox, or near a point with each place's distance |
| `data_sources` | each source's freshness, coverage and licence |

## What the answers follow

The system prompt carries the copy rules the clients follow:
- two severities, never merged;
- kind words verbatim;
- never "No threats";
- FIRMS is a satellite heat detection;
- every claim cites events or names its source and time;
- answers in the user's language;
- off-topic requests are declined in one line.

The disclaimer ("Ask explains official sources; it does not replace them. Follow your local authorities.") stays next
to every answer in both apps.

## Providers

| Provider | On when | Model | Notes |
|---|---|---|---|
| `anthropic` | `ANTHROPIC_API_KEY` is set | `ANTHROPIC_MODEL`, default `claude-haiku-5-5` | Default provider. Effort `ANTHROPIC_EFFORT` (`low`), adaptive thinking. House rules: `platform/infra/docs/llm-haiku-trial.md`. |
| `gemini` | `GEMINI_API_KEY` is set | `GEMINI_MODEL` (required) | Paid tier only: the free tier lets Google use prompts, and Google's terms require paid services for users in the EEA, UK and Switzerland. The `generateContent` API (Google calls it legacy but fully supported, with no shutdown date; it is stateless). No sampling parameters, no prefill. Prices are required too (`GEMINI_PRICE_IN_PER_MTOK`, `GEMINI_PRICE_OUT_PER_MTOK`, `GEMINI_PRICE_CACHE_READ_PER_MTOK`). `GEMINI_THINKING_LEVEL` is sent only when set. `GEMINI_BASE_URL` is for local stub servers. |
| `openai` | `OPENAI_API_KEY` is set | `OPENAI_MODEL` (required) | Chat Completions, strict function tools, no sampling parameters. Prices are required too (`OPENAI_PRICE_IN_PER_MTOK`, `OPENAI_PRICE_OUT_PER_MTOK`, `OPENAI_PRICE_CACHE_READ_PER_MTOK`, `OPENAI_PRICE_CACHE_WRITE_PER_MTOK`): the server will not start with the key and without them. `OPENAI_REASONING_EFFORT` is sent only when set. `OPENAI_BASE_URL` can point at a compatible endpoint; a plain `http://` one must be on this machine. |

- **OpenAI status:** built and tested on stub servers only, which prove the adapter parses OpenAI's stream, not that
  OpenAI accepts what it sends. The owner chose a cheap model and no live check (2026-12-12): it goes on, untested,
  whenever a key is set. Watch the first turns' logs (`agent provider on`, then any `openai 400`, which does not fail
  over).
- **OpenAI config** (checked against OpenAI's model, pricing and prompt-caching pages on 2026-12-12; Standard tier,
  short context). `gpt-6-luna` is OpenAI's cheapest current model and the named replacement for the retired nano
  models.

  ```sh
  OPENAI_MODEL=gpt-6-luna
  OPENAI_REASONING_EFFORT=none           # required: on Chat Completions, luna calls functions only with effort none
  OPENAI_PRICE_IN_PER_MTOK=0.10
  OPENAI_PRICE_OUT_PER_MTOK=0.50
  OPENAI_PRICE_CACHE_READ_PER_MTOK=0.01
  OPENAI_PRICE_CACHE_WRITE_PER_MTOK=0.125 # the default 30-minute lifetime, 1.25x input
  ```

  Each input token is billed at one rate: uncached, cached read, or cache write. The adapter reads
  `cache_write_tokens` itself, since the SDK's stream accumulator drops it.
- **Gemini status:** built and tested on stub servers only, like OpenAI. Thought signatures are replayed exactly as
  received, each on its own part; the stubs prove the replay, not that Gemini accepts it. The owner chose no live check
  (2026-12-12): it goes on, untested, whenever a key is set. Watch the first turns' logs for `gemini 400` (does not
  fail over) and `MISSING_THOUGHT_SIGNATURE` (fails over, and means the replay is wrong).
- **Gemini config** (checked against Google's models, pricing, thinking and Gemini 3.6 pages on 2026-12-12; Standard
  tier). `gemini-3.5-flash-lite` is the cheapest current model with no shutdown date (`gemini-3.1-flash-lite` is
  cheaper but shuts down 2027-05-07).

  ```sh
  GEMINI_MODEL=gemini-3.5-flash-lite
  GEMINI_THINKING_LEVEL=medium            # Flash-Lite defaults to minimal; Google advises medium or more for tool use
  GEMINI_PRICE_IN_PER_MTOK=0.30
  GEMINI_PRICE_OUT_PER_MTOK=2.50          # thinking is billed as output
  GEMINI_PRICE_CACHE_READ_PER_MTOK=0.03   # implicit caching: no write charge
  ```

- **Failover:** when a provider fails (outage, spend cap, refusal), the next provider that's on in `AGENT_FAILOVER_ORDER`
  answers. It starts a new conversation carrying a plain-text summary of the earlier turns, and the stream sends
  `notice`.
- **Empty replies:** a model sometimes ends a step with nothing in it, often right after a lookup. It is asked once,
  in the same turn, to answer; that request stays in the transcript. Text already sent this turn is withdrawn with
  `reset` first, so a restated answer is not shown twice. A second empty reply, or one
  on the last step, counts as a failure and fails over.
- **Privacy:** the privacy policy and the App Store privacy label name every provider that's on. Requests carry the
  question and the map state, never an identity.

## Limits

| Limit | Value (config) |
|---|---|
| Message length | 2,000 characters |
| Turns per IP (an IPv6 /64 counts as one) | 1 at a time; about 20 an hour, about 60 a day (`AGENT_TURNS_PER_HOUR`, `AGENT_TURNS_PER_DAY`) |
| Tool steps per turn | 8 (`AGENT_MAX_STEPS`) |
| Tool calls per step | 8; the rest are refused, and the model is told |
| Turn deadline | 90 seconds; one model call gets 45 |
| Citable events | the last 200 the tools returned in the conversation |
| Conversation | kept 24 hours after its last turn; past about 30 turns or 80K tokens it continues in a new conversation with a summary, and the old one is deleted |
| Spend | `AGENT_DAILY_BUDGET_USD` across all providers; when reached, `GET /v1/agent` and new turns answer 503 until 00:00 UTC |

## MCP (phase 2)

`POST /v1/mcp` serves Ask's data tools to any MCP client (Streamable HTTP). It is public, anonymous and read-only, like
the rest of the API, and it is on whenever the API is: no model runs, so it needs no key and spends no budget.

- **Tools:** `search_events`, `get_event`, `list_countries`, `country_summary`, `what_changed`, `heat_detections`,
  `military_bases`, `historic_sites`, `data_sources`. They are Ask's own, with the same validation, caps and source
  attribution. Not served: the client actions, which only move Shield's map, and `aircraft_in_view`, whose calls
  spend adsb.lol's quota that the flights layer shares.
- **Instructions:** at initialization the server sends Ask's wording rules (two severities never merged, kind words
  as they are, never "safe", FIRMS points are satellite heat detections, name the source, opt-in conflicts and
  volcanic ash). The model behind the client reads them.
- **Stateless:** every POST stands alone, and the answer is JSON (no session id, no SSE), so any pod answers any call.
  `GET` and `DELETE` answer 405.
- **Limits:** the API's own per-IP rate limit and the 64 KB body limit. Each tool call has its own deadline, the API's
  request timeout (`REQUEST_TIMEOUT`, 10 s): the MCP SDK ends a call with its request only on the 2026-07-28 protocol.
- **Not in `openapi.yaml`:** it is JSON-RPC, not REST, so the generated app clients do not include it.

Connect a client (replace the host; locally it is `http://localhost:8080`):

| Client | How |
|---|---|
| Claude Code | `claude mcp add --transport http shield https://<api host>/v1/mcp` |
| Claude (claude.ai, Desktop) | Settings → Connectors → Add custom connector, with the URL above and no authentication. Claude reaches it from Anthropic's cloud, so a local server does not work there. |
| ChatGPT | Settings → Connectors → Advanced → Developer mode, then add a connector with the URL and "No authentication". Plan rules change; see OpenAI's "Developer mode and MCP connectors" help article. |
| Gemini CLI | `~/.gemini/settings.json`: `{"mcpServers": {"shield": {"httpUrl": "https://<api host>/v1/mcp"}}}` (`httpUrl` is Streamable HTTP; `url` would be SSE) |
| Hermes Agent | `~/.hermes/config.yaml`: `mcp_servers:` → `shield:` → `url: "https://<api host>/v1/mcp"`, then `/reload-mcp` |
| OpenClaw | `openclaw mcp add shield --url https://<api host>/v1/mcp --transport streamable-http` (without `--transport`, OpenClaw assumes SSE) |

Checked against each client's documentation on 2026-12-10.
