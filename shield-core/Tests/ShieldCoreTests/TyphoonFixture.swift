import Foundation

/// A JMA typhoon as `/v1/events` sends it (ADR 37, docs/attrs.md "JMA typhoon forecasts"): Talim
/// 2017, report 55, from JMA's official sample (`backend/internal/sources/jma/testdata`) through
/// the backend's adapter. Winds are 10-minute means; hour 1 is an estimate (推定).
enum TyphoonFixture {
    static let talim = #"""
{
 "id": "2b7d7a10-0000-4000-8000-000000001725",
 "source": "jma",
 "type": "tropical_cyclone",
 "category": "weather",
 "kind": "forecast",
 "status": "active",
 "severity": "severe",
 "sourceSeverity": "Very strong typhoon",
 "title": "Typhoon Talim (1718)",
 "summary": "Maximum sustained winds 85 kt (157 km/h), 10-minute mean; gusts 120 kt; central pressure 950 hPa; moving NNW at 6 kt. Forecast to peak at 90 kt (167 km/h). Forecast by the Japan Meteorological Agency.",
 "centroid": {
  "latitude": 25.5,
  "longitude": 125.5
 },
 "countries": [
  {
   "iso2": "JP",
   "relation": "within"
  }
 ],
 "startedAt": "2017-09-13T12:00:00Z",
 "observedAt": "2017-09-13T12:00:00Z",
 "updatedAt": "2017-09-13T12:45:00Z",
 "fetchedAt": "2017-09-13T12:45:00Z",
 "url": "https://www.jma.go.jp/bosai/map.html#contents=typhoon&lang=en",
 "attrs": {
  "forecast": [
   {"at": "2017-09-13T12:00:00Z", "gustKt": 120, "lat": 25.5, "lon": 125.5, "pressureMb": 950, "stormType": "TY", "tau": 0, "windKt": 85},
   {"at": "2017-09-13T13:00:00Z", "estimate": true, "gustKt": 120, "lat": 25.6, "lon": 125.4, "pressureMb": 950, "stormType": "TY", "stormWarningKm": 150, "tau": 1, "windKt": 85},
   {"at": "2017-09-13T15:00:00Z", "gustKt": 120, "lat": 25.7, "lon": 125.1, "pressureMb": 945, "radiusKm": 30, "stormType": "TY", "stormWarningKm": 190, "tau": 3, "windKt": 85},
   {"at": "2017-09-13T18:00:00Z", "gustKt": 130, "lat": 25.9, "lon": 124.9, "pressureMb": 945, "radiusKm": 40, "stormType": "TY", "stormWarningKm": 190, "tau": 6, "windKt": 90},
   {"at": "2017-09-13T21:00:00Z", "gustKt": 130, "lat": 26.1, "lon": 124.7, "pressureMb": 940, "radiusKm": 60, "stormType": "TY", "stormWarningKm": 220, "tau": 9, "windKt": 90},
   {"at": "2017-09-14T00:00:00Z", "gustKt": 130, "lat": 26.4, "lon": 124.4, "pressureMb": 940, "radiusKm": 70, "stormType": "TY", "stormWarningKm": 240, "tau": 12, "windKt": 90},
   {"at": "2017-09-14T03:00:00Z", "gustKt": 130, "lat": 26.7, "lon": 124.2, "pressureMb": 940, "radiusKm": 80, "stormType": "TY", "stormWarningKm": 240, "tau": 15, "windKt": 90},
   {"at": "2017-09-14T06:00:00Z", "gustKt": 130, "lat": 26.9, "lon": 124.1, "pressureMb": 940, "radiusKm": 90, "stormType": "TY", "stormWarningKm": 260, "tau": 18, "windKt": 90},
   {"at": "2017-09-14T09:00:00Z", "gustKt": 130, "lat": 27.2, "lon": 124.1, "pressureMb": 940, "radiusKm": 100, "stormType": "TY", "stormWarningKm": 260, "tau": 21, "windKt": 90},
   {"at": "2017-09-14T12:00:00Z", "gustKt": 130, "lat": 27.5, "lon": 124.1, "pressureMb": 940, "radiusKm": 110, "stormType": "TY", "stormWarningKm": 280, "tau": 24, "windKt": 90},
   {"at": "2017-09-15T12:00:00Z", "gustKt": 130, "lat": 29, "lon": 125.2, "pressureMb": 940, "radiusKm": 200, "stormType": "TY", "stormWarningKm": 370, "tau": 48, "windKt": 90},
   {"at": "2017-09-16T12:00:00Z", "gustKt": 115, "lat": 30.6, "lon": 128.8, "pressureMb": 960, "radiusKm": 310, "stormType": "TY", "stormWarningKm": 440, "tau": 72, "windKt": 80},
   {"at": "2017-09-17T12:00:00Z", "gustKt": 85, "lat": 35.9, "lon": 136.1, "pressureMb": 975, "radiusKm": 480, "stormType": "STS", "stormWarningKm": 650, "tau": 96, "windKt": 60},
   {"at": "2017-09-18T12:00:00Z", "gustKt": 80, "lat": 43.9, "lon": 146.3, "pressureMb": 976, "radiusKm": 650, "stormType": "LOW", "stormWarningKm": 800, "tau": 120, "windKt": 55}
  ],
  "analysisAt": "2017-09-13T12:00:00Z",
  "class": "TY",
  "eventId": "TC1725",
  "galeRadiusKm": 390,
  "gustKt": 120,
  "intensityClass": "非常に強い",
  "issuedAt": "2017-09-13T12:45:00Z",
  "location": "宮古島の北約80km",
  "movementDir": "NNW",
  "movementKt": 6,
  "name": "TALIM",
  "number": "1718",
  "peakWindKt": 90,
  "position": [
   125.5,
   25.5
  ],
  "pressureMb": 950,
  "serial": 55,
  "stormRadiusKm": 150,
  "windAveraging": "10-minute",
  "windKt": 85
 }
}
"""#
}
