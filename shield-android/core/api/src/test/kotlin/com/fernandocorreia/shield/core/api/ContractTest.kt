package com.fernandocorreia.shield.core.api

import com.fernandocorreia.shield.core.api.model.AgentInfoDto
import com.fernandocorreia.shield.core.api.model.AircraftListDto
import com.fernandocorreia.shield.core.api.model.BaseListDto
import com.fernandocorreia.shield.core.api.model.CountrySummaryDto
import com.fernandocorreia.shield.core.api.model.EventDetailDto
import com.fernandocorreia.shield.core.api.model.EventListDto
import com.fernandocorreia.shield.core.api.model.FireCellDto
import com.fernandocorreia.shield.core.api.model.FireDetectionDto
import com.fernandocorreia.shield.core.api.model.FireFeatureCollectionDto
import com.fernandocorreia.shield.core.api.model.FrontLineDto
import com.fernandocorreia.shield.core.api.model.HistoricFeatureCollectionDto
import com.fernandocorreia.shield.core.api.model.ListCountries200ResponseDto
import com.fernandocorreia.shield.core.api.model.ListSources200ResponseDto
import com.fernandocorreia.shield.core.api.model.SeverityDto
import java.io.File
import java.time.Instant
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class ContractTest {
    private val folder = File(System.getProperty("fixtures"))

    private fun read(name: String) = folder.resolve(name).readText()

    private fun events(json: String) = ApiJson.tolerant.decodeFromString(EventListDto.serializer(), json).events

    private val answers: Map<String, KSerializer<*>> =
        mapOf(
            "events.json" to EventListDto.serializer(),
            "events-clusters.json" to EventListDto.serializer(),
            "events-conflicts.json" to EventListDto.serializer(),
            "replay.json" to EventListDto.serializer(),
            "sources.json" to ListSources200ResponseDto.serializer(),
            "event-detail-cyclone.json" to EventDetailDto.serializer(),
            "event-detail-revisions.json" to EventDetailDto.serializer(),
            "event-detail-dora.json" to EventDetailDto.serializer(),
            "countries.json" to ListCountries200ResponseDto.serializer(),
            "country-summary.json" to CountrySummaryDto.serializer(),
            "aircraft.json" to AircraftListDto.serializer(),
            "bases.json" to BaseListDto.serializer(),
            "fires-grid.json" to FireFeatureCollectionDto.serializer(),
            "fires-points.json" to FireFeatureCollectionDto.serializer(),
            "historic-grid.json" to HistoricFeatureCollectionDto.serializer(),
            "historic-points.json" to HistoricFeatureCollectionDto.serializer(),
            "front-line.json" to FrontLineDto.serializer(),
            "agent.json" to AgentInfoDto.serializer(),
        )

    /** Read as plain GeoJSON by the map, not as a generated type. */
    private val notGenerated = setOf("front-line-shapes.json")

    @Test
    fun `every fixture decodes`() {
        val files = folder.list { _, name -> name.endsWith(".json") }.orEmpty().toSet()
        assertEquals(files, answers.keys + notGenerated)
        answers.forEach { (name, serializer) -> ApiJson.tolerant.decodeFromString(serializer, read(name)) }
    }

    @Test
    fun `nanoseconds survive`() {
        assertEquals(Instant.parse("2026-11-16T13:34:00.123456789Z"), events(read("events.json")).first().updatedAt)
    }

    @Test
    fun `an unknown event type is kept`() {
        assertEquals("landslide", events(read("events.json").replace("\"earthquake\"", "\"landslide\"")).first().type)
    }

    @Test
    fun `an unknown severity is UNKNOWN`() {
        val changed = read("events.json").replace("\"severe\"", "\"apocalyptic\"")
        assertEquals(SeverityDto.UNKNOWN, events(changed).first().severity)
    }

    @Test
    fun `an unknown field is ignored`() {
        assertEquals(2, events(read("events.json").replaceFirst("\"source\"", "\"future\": 1, \"source\"")).size)
    }

    @Test
    fun `a grid cell and a single fire both decode`() {
        fun fires(name: String) = ApiJson.tolerant.decodeFromString(FireFeatureCollectionDto.serializer(), read(name))
        val cell =
            ApiJson.tolerant.decodeFromJsonElement(
                FireCellDto.serializer(),
                fires("fires-grid.json").features.first().properties,
            )
        val fire =
            ApiJson.tolerant.decodeFromJsonElement(
                FireDetectionDto.serializer(),
                fires("fires-points.json").features.first().properties,
            )
        assertEquals(12, cell.count)
        assertEquals("NOAA-20", fire.satellite)
    }

    @Test
    fun `deaths come with the conflicts`() {
        val deaths = ApiJson.tolerant.decodeFromString(EventListDto.serializer(), read("events-conflicts.json"))
        assertEquals(1196, deaths.conflictDeaths?.placed?.toInt())
        assertEquals(listOf("UA"), deaths.conflictDeaths?.unplaced?.map { it.iso2 })
    }

    @Test
    fun `attrs keep nested values`() {
        val nested = events(read("events.json")).first().attrs.getValue("nested").jsonObject
        assertEquals("b", nested.getValue("a").jsonArray[1].jsonPrimitive.content)
    }
}
