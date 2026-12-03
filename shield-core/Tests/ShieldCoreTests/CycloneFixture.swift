import Foundation

/// NHC storms as `/v1/events` sends them (ADR 32, docs/attrs.md "NHC cyclone forecasts"), from
/// the backend's recorded advisories (`backend/internal/sources/nhc/testdata`): Franklin 2023,
/// advisory 6, and Dora 2023, advisory 40, whose track crosses 180°. Times are the advisories'.
enum CycloneFixture {
    static let franklin = #"""
{
 "id": "f2f29a6a-2a49-4984-b6e7-0a68648d0313",
 "source": "nhc",
 "type": "tropical_cyclone",
 "category": "weather",
 "kind": "forecast",
 "status": "active",
 "severity": "moderate",
 "sourceSeverity": "45 kt now, Cat 1 forecast",
 "title": "Tropical Storm Franklin",
 "summary": "Maximum sustained winds 45 kt (83 km/h); central pressure 1002 mb; moving toward 335° at 5 mph. Forecast to peak at 70 kt (130 km/h).",
 "centroid": {
  "latitude": 14.5,
  "longitude": -70.2
 },
 "countries": [
  {
   "iso2": "DO",
   "relation": "within"
  }
 ],
 "startedAt": "2023-08-22T03:00:00Z",
 "observedAt": "2023-08-22T03:00:00Z",
 "updatedAt": "2023-08-22T03:00:00Z",
 "fetchedAt": "2023-08-22T03:00:00Z",
 "url": "https://www.nhc.noaa.gov/graphics_at3.shtml",
 "attrs": {
  "advisory": "006",
  "basin": "AL",
  "classification": "TS",
  "forecast": [
   {
    "at": "2023-08-22T00:00:00Z",
    "gustKt": 55,
    "lat": 14.5,
    "lon": -70.2,
    "pressureMb": 1002,
    "stormType": "TS",
    "tau": 0,
    "windKt": 45
   },
   {
    "at": "2023-08-22T12:00:00Z",
    "gustKt": 60,
    "lat": 14.9,
    "lon": -70.6,
    "stormType": "TS",
    "tau": 12,
    "windKt": 50
   },
   {
    "at": "2023-08-23T00:00:00Z",
    "gustKt": 65,
    "lat": 16.3,
    "lon": -70.7,
    "stormType": "TS",
    "tau": 24,
    "windKt": 55
   },
   {
    "at": "2023-08-23T12:00:00Z",
    "gustKt": 65,
    "lat": 18.1,
    "lon": -70.6,
    "stormType": "TS",
    "tau": 36,
    "windKt": 55
   },
   {
    "at": "2023-08-24T00:00:00Z",
    "gustKt": 55,
    "lat": 20.1,
    "lon": -70,
    "stormType": "TS",
    "tau": 48,
    "windKt": 45
   },
   {
    "at": "2023-08-24T12:00:00Z",
    "gustKt": 60,
    "lat": 21.6,
    "lon": -69,
    "stormType": "TS",
    "tau": 60,
    "windKt": 50
   },
   {
    "at": "2023-08-25T00:00:00Z",
    "gustKt": 65,
    "lat": 22.6,
    "lon": -67.8,
    "stormType": "TS",
    "tau": 72,
    "windKt": 55
   },
   {
    "at": "2023-08-26T00:00:00Z",
    "gustKt": 75,
    "lat": 23.7,
    "lon": -65.7,
    "stormType": "TS",
    "tau": 96,
    "windKt": 60
   },
   {
    "at": "2023-08-27T00:00:00Z",
    "gustKt": 85,
    "lat": 25.9,
    "lon": -65.8,
    "stormType": "HU",
    "tau": 120,
    "windKt": 70
   }
  ],
  "forecastAdvisory": "006",
  "forecastIssuedAt": "2023-08-22T03:00:00Z",
  "movementDeg": 335,
  "movementMph": 5,
  "peakWindKt": 70,
  "position": [
   -70.2,
   14.5
  ],
  "pressureMb": 1002,
  "stormId": "al082023",
  "windKt": 45
 }
}
"""#

    static let dora = #"""
{
 "id": "8e8045fd-3b39-4bea-9a1b-8b15144f82b6",
 "source": "nhc",
 "type": "tropical_cyclone",
 "category": "weather",
 "kind": "forecast",
 "status": "active",
 "severity": "severe",
 "sourceSeverity": "Cat 4",
 "title": "Hurricane Dora",
 "summary": "Maximum sustained winds 120 kt (222 km/h).",
 "centroid": {
  "latitude": 12.1,
  "longitude": -169.8
 },
 "countries": [],
 "startedAt": "2023-08-10T09:00:00Z",
 "observedAt": "2023-08-10T09:00:00Z",
 "updatedAt": "2023-08-10T09:00:00Z",
 "fetchedAt": "2023-08-10T09:00:00Z",
 "url": "https://www.nhc.noaa.gov/",
 "attrs": {
  "basin": "EP",
  "classification": "HU",
  "forecast": [
   {
    "at": "2023-08-10T06:00:00Z",
    "gustKt": 145,
    "lat": 12.1,
    "lon": -169.8,
    "pressureMb": 950,
    "stormType": "MH",
    "tau": 0,
    "windKt": 120
   },
   {
    "at": "2023-08-10T18:00:00Z",
    "gustKt": 140,
    "lat": 12.6,
    "lon": -172.4,
    "stormType": "MH",
    "tau": 12,
    "windKt": 115
   },
   {
    "at": "2023-08-11T06:00:00Z",
    "gustKt": 135,
    "lat": 13.7,
    "lon": -175.8,
    "stormType": "MH",
    "tau": 24,
    "windKt": 110
   },
   {
    "at": "2023-08-11T18:00:00Z",
    "gustKt": 135,
    "lat": 14.9,
    "lon": -178.8,
    "stormType": "MH",
    "tau": 36,
    "windKt": 110
   },
   {
    "at": "2023-08-12T06:00:00Z",
    "gustKt": 130,
    "lat": 16.1,
    "lon": 178.2,
    "stormType": "MH",
    "tau": 48,
    "windKt": 105
   },
   {
    "at": "2023-08-12T18:00:00Z",
    "gustKt": 115,
    "lat": 16.9,
    "lon": 175.5,
    "stormType": "HU",
    "tau": 60,
    "windKt": 95
   },
   {
    "at": "2023-08-13T06:00:00Z",
    "gustKt": 105,
    "lat": 17.4,
    "lon": 173.1,
    "stormType": "HU",
    "tau": 72,
    "windKt": 85
   },
   {
    "at": "2023-08-14T06:00:00Z",
    "gustKt": 75,
    "lat": 18.3,
    "lon": 168.3,
    "stormType": "TS",
    "tau": 96,
    "windKt": 60
   },
   {
    "at": "2023-08-15T06:00:00Z",
    "gustKt": 45,
    "lat": 20,
    "lon": 164,
    "stormType": "TS",
    "tau": 120,
    "windKt": 35
   }
  ],
  "forecastAdvisory": "040",
  "forecastIssuedAt": "2023-08-10T09:00:00Z",
  "peakWindKt": 120,
  "position": [
   -169.8,
   12.1
  ],
  "stormId": "ep052023",
  "windKt": 120
 }
}
"""#
}
