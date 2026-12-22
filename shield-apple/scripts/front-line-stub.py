#!/usr/bin/env python3
"""A local API that lists VIINA, for the front line layer (ADR 43).

Production keeps the layer off and the backend needs VIINA's real files to fill it, so this serves
made-up places: a grid held by Russia, a contested column, and one large place, "Stubivka", that
goes to Russia on the newest day with an event's marker in its middle. Nothing here is real control
data.

    python3 -I shield-apple/scripts/front-line-stub.py            # Debug's http://localhost:8080
    TEST_RUNNER_FRONT_STUB=1 xcodebuild test … -only-testing:ShieldUITests/FrontLineTests
"""

import datetime
import hashlib
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

STUBIVKA, UNNAMED, NO_CELL, RETURNED = 1, 2, 3, 4
NOW = datetime.datetime.now(datetime.timezone.utc)
STAMP = NOW.strftime("%Y-%m-%dT%H:%M:%SZ")
DAYS = [(NOW.date() - datetime.timedelta(days=back)).isoformat() for back in range(7, 0, -1)]


def cell(place, name, west, south, width, height):
    east, north = west + width, south + height
    ring = [[west, south], [east, south], [east, north], [west, north], [west, south]]
    return {"type": "Feature", "id": place, "properties": {"name": name},
            "geometry": {"type": "Polygon", "coordinates": [ring]}}


def build():
    features = [
        cell(STUBIVKA, "Stubivka", 37.5, 47.7, 0.6, 0.4),
        cell(UNNAMED, "", 37.5, 48.1, 0.3, 0.2),
        cell(RETURNED, "Povernivka", 37.8, 48.1, 0.3, 0.2),
    ]
    holds = {STUBIVKA: "UUUUUUR", UNNAMED: "UUUUUUR", NO_CELL: "UUUUUUR", RETURNED: "RRRRRRU"}
    place = 100
    for column in range(38):
        for row in range(80):
            features.append(cell(place, f"Place {place}", 38.1 + column * 0.05, 46 + row * 0.05, 0.05, 0.05))
            holds[place] = ("C" if column == 0 else "R") * 7
            place += 1
    return json.dumps({"type": "FeatureCollection", "features": features}).encode(), holds


SHAPES, HOLDS = build()
SHAPES_PATH = f"/v1/front-line/shapes/{hashlib.sha256(SHAPES).hexdigest()}.geojson"


def day(date):
    newest = date == DAYS[-1]
    return {"date": date,
            "toRussia": [STUBIVKA, UNNAMED, NO_CELL] if newest else [],
            "toUkraine": [RETURNED] if newest else [],
            "areaKm2": {"toRussia": 41.3, "toUkraine": 6} if newest else {"toRussia": 0, "toUkraine": 0}}


ANSWERS = {
    "/v1/sources": {"sources": [{
        "id": "viina", "name": "VIINA", "url": "https://github.com/zhukovyuri/VIINA", "license": "ODbL 1.0",
        "attribution": "VIINA", "pollIntervalSeconds": 21600, "enabled": True, "lastSuccessAt": STAMP,
        "stale": False}]},
    "/v1/events": {"clusters": [], "truncated": False, "generatedAt": STAMP, "events": [{
        "id": "00000000-0000-4000-8000-000000000001", "source": "stub", "type": "flood", "kind": "observed",
        "status": "active", "severity": "moderate", "title": "Stub flood",
        "centroid": {"latitude": 47.9, "longitude": 37.8}, "countries": [], "observedAt": STAMP, "updatedAt": STAMP,
        "fetchedAt": STAMP, "attrs": {}}]},
    "/v1/front-line": {
        "version": "stub", "newestDate": DAYS[-1], "updatedAt": STAMP, "basis": "Made-up places.",
        "attribution": {
            "notice": "Contains information from VIINA, which is made available here under the Open Database "
                      "License (ODbL).",
            "licenseUrl": "https://opendatacommons.org/licenses/odbl/1-0/", "citation": "Stub.",
            "sourceUrl": "https://github.com/zhukovyuri/VIINA", "uses": "Built from DeepStateMap and UAControlMap",
            "namesCredit": "Place names: GeoNames (CC BY 4.0)"},
        "shapes": SHAPES_PATH, "days": [day(date) for date in DAYS],
        "holds": {str(place): codes for place, codes in HOLDS.items()}},
}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        path = self.path.split("?")[0]
        if path == SHAPES_PATH:
            self.answer(200, "application/geo+json", SHAPES)
        elif path in ANSWERS:
            self.answer(200, "application/json", json.dumps(ANSWERS[path]).encode())
        else:
            self.answer(404, "application/json", b'{"error":true,"code":"not_found","reason":"Not in the stub."}')

    def answer(self, status, kind, body):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, form, *args):
        print(self.command, self.path.split("?")[0], args[1] if len(args) > 1 else "", flush=True)


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 8080
    print(f"http://localhost:{port}, {len(HOLDS)} places, days {DAYS[0]} to {DAYS[-1]}", flush=True)
    ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
