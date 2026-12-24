# S3: Live stream reader

- **Date:** 2026-12-24
- **Device:** none; runs on the JVM, against MockWebServer and a local API.
- **Libraries:** OkHttp 5.5.1, coroutines 1.11.0.

## Question

Does our own reader see the 20 s heartbeat, keep its cursor, and notice a dead connection?

## What was tried

`EventStreamDecoder` (`spikes/logic`) is a port of `ServerSentEvents.swift`. `EventStream` (`spikes/client`) puts it on an OkHttp call with a 45 s read timeout. Then two minutes against a local API:

```
./gradlew :client:probeStream -Pbase=http://localhost:<port>
```

## Result

**Pass.** 11 decoder tests and 9 connection tests. From the local API:

```
   0.3 s  ready 164800 (2 characters)
  20.3 s  cursor 164800
  40.3 s  cursor 164800
  60.3 s  cursor 164800
  80.3 s  cursor 164800
 100.3 s  cursor 164800
```

- Silence longer than the timeout ends the stream; heartbeats keep it open; cancelling closes the connection within a second.
- A stream cut in the middle of a block leaves the cursor at the last complete one, so nothing is lost on reconnecting. An unexpected error ends the stream instead of leaving it silent.
- `okhttp sse misses the heartbeat` proves why OkHttp's own reader won't do: it reports nothing for the heartbeat.

Not checked: a live `event.updated` (the local data was not changing), the 45 s timeout itself (tests use 200 ms), and Android's own network changes.

## Decision

Keep both classes for Phase 1: the decoder in `core:model`, the connection in `core:network`. The server's `retry:` line is ignored, as the iPhone app does in practice. Reconnecting and backoff belong to `LiveConnection` (Phase 2).

## Follow-ups

- Android 9 lacks some newer Java methods that compile without complaint in a plain Kotlin module, such as `ByteArrayOutputStream.toString(Charset)`. Phase 1 needs a check for that in `core:model`, since Android Lint only sees Android modules.
