package com.fernandocorreia.shield.core.model

import java.util.Locale

/** "Chile" for "CL": in English, as everything on screen. An unknown code stays as it is. */
public fun countryName(iso2: String): String =
    Locale.forLanguageTag("und-$iso2").getDisplayCountry(Locale.ENGLISH).ifEmpty { iso2 }
