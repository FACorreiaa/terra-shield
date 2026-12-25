# S2: Client generated from our API contract

- **Date:** 2026-12-24
- **Device:** none; runs on the JVM.
- **Libraries:** OpenAPI Generator 7.27.0 (`kotlin`, `jvm-retrofit2`), kotlinx.serialization 1.13.0, Retrofit 3.0.0.

## Question

Can North's generator setup read `backend/api/openapi.yaml`, with its open enums (`anyOf`), and do the results decode what the server sends?

## What was tried

`spikes/client`: `normalizeSpec` rewrites the contract, `generateClient` generates from it, and `ContractTest` decodes the JSON files in `fixtures/api/`, which come from the Swift tests.

## Result

**Pass.** 15 operations, 7 tests. All 16 fixtures with a type in the contract decode. The 17th, the front line's shapes, is GeoJSON for the map.

- Nanoseconds in dates survive. An unknown event type stays as text, an unknown severity becomes `UNKNOWN`, and unknown fields are ignored.
- The build stops if the number of operations changes or a new kind of `anyOf` appears. The first was checked by changing the expected number: `normalizeSpec: 15 operations, expected 14`. The second was not.

The generator got three things wrong. The build works around each:

| Problem | What the build does |
|---|---|
| A `number` parameter with a default becomes `Double(100)`, which does not compile | Drops defaults from parameters; the server applies them |
| An object with named and free fields (`AgentAction`) becomes a broken class | Makes it a free-form object |
| Classes of schemas that no longer exist stay in the output | `cleanupOutput` |

Not checked: calls through the generated Retrofit interfaces. Only decoding was tested.

## Decision

Keep this setup for `core:api` in Phase 1. An event's `type` and `category` are text in the DTOs, and the mapper turns unknown ones into `other`.

## Follow-ups

- Phase 1: one test per interface against a stub server, starting with `listEvents` and its dates in the query.
- Phase 1: test the `UNKNOWN` fallback for every enum the server sends, not only severity, and count the `anyOf` and free-form sites as the operations are counted.
- The fixtures are copies. When the contract changes, change them and the Swift tests together (`fixtures/api/README.md`).
