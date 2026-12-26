# API answers for client tests

One JSON file per answer, copied from the Swift tests in `shield-api/Tests/ShieldAPITests` (most were recorded from the
local API). The Android tests read them. When the contract changes, change both.

`GET /v1/changes` has none: no client shows it yet.

`event-detail-dora.json` is NHC's real advisory 40 for Hurricane Dora (2023), whose track and cone cross ±180°. Its cone is
thinned, and cut in two there, as the server sends it.
