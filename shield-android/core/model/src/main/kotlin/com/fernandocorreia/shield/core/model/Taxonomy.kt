package com.fernandocorreia.shield.core.model

/** What happened. [wire] is the API's value. */
public enum class HazardType(public val wire: String, public val label: String) {
    Earthquake("earthquake", "Earthquake"),
    Wildfire("wildfire", "Wildfire"),
    Flood("flood", "Flood"),
    Storm("storm", "Storm"),
    TropicalCyclone("tropical_cyclone", "Tropical cyclone"),
    Volcano("volcano", "Volcano"),
    Drought("drought", "Drought"),
    Heat("heat", "Extreme heat"),
    Cold("cold", "Extreme cold"),
    HeavyRain("heavy_rain", "Heavy rain"),
    Wind("wind", "Wind"),
    SnowIce("snow_ice", "Snow and ice"),
    Tsunami("tsunami", "Tsunami"),
    Other("other", "Other hazard"),

    /** An armed-conflict event (UCDP, ADR 27): its own layer, never a hazard. */
    Conflict("conflict", "Armed conflict"),

    /** An ash cloud from a volcanic ash advisory (ADR 38): aviation information on its own layer, never a hazard. */
    VolcanicAsh("volcanic_ash", "Volcanic ash");

    public companion object {
        /** What the hazard filters offer, and what "all types" means. */
        public val hazards: List<HazardType> = entries - setOf(Conflict, VolcanicAsh)
    }
}

/** The type is open on the wire (ADR 18): one this build doesn't know is [HazardType.Other]. */
public fun HazardType.Companion.fromWire(value: String): HazardType =
    HazardType.entries.find { it.wire == value } ?: HazardType.Other

/**
 * Our own severity, from least to most severe (DECISIONS #2). The source's is [HazardEvent.sourceSeverity]; the two are
 * never merged. [wire] is the API's value.
 */
public enum class Severity(public val wire: String, public val label: String) {
    Minor("minor", "Minor"),
    Moderate("moderate", "Moderate"),
    Severe("severe", "Severe"),
    Extreme("extreme", "Extreme"),
}

/**
 * What sort of statement a record is (DECISIONS #3). The words are fixed by DESIGN.md §2. [wire] is the API's value.
 */
public enum class EventKind(public val wire: String, public val label: String, internal val pluralLabel: String) {
    Observed("observed", "Observed", "observed"),
    Warning("warning", "Official warning", "warnings"),
    Forecast("forecast", "Forecast", "forecasts"),
    Detection("detection", "Satellite heat detection", "heat detections"),
}

public enum class EventStatus {
    Active,
    Resolved,
}
