import ShieldCore
import SwiftUI
import WidgetKit

/// W1, Watched country (docs/widgets.md): the chosen country's highest severity, active count
/// and age; medium adds its two most severe events and whether official warnings cover it.
struct CountryWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: "CountryWidget", intent: SelectCountryIntent.self,
                               provider: CountryTimelineProvider()) { entry in
            CountryWidgetEntryView(entry: entry)
        }
        .configurationDisplayName("Watched country")
        .description("What is active in one country, and how fresh it is.")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}

struct CountryEntry: TimelineEntry {
    let date: Date
    let content: CountryWidgetContent
}

struct CountryTimelineProvider: AppIntentTimelineProvider {
    /// A new answer every 30 minutes, well inside WidgetKit's daily reload budget.
    static let refresh: TimeInterval = 30 * 60

    /// Drawn redacted by the system while loading; never presented as data.
    func placeholder(in context: Context) -> CountryEntry {
        CountryEntry(date: .now, content: .chooseCountry)
    }

    /// The widget gallery's preview has no country: it shows the "choose a country" state, never
    /// an invented one.
    func snapshot(for configuration: SelectCountryIntent, in context: Context) async -> CountryEntry {
        if context.isPreview { return CountryEntry(date: .now, content: .chooseCountry) }
        return await entry(for: configuration)
    }

    func timeline(for configuration: SelectCountryIntent, in context: Context) async -> Timeline<CountryEntry> {
        let entry = await entry(for: configuration)
        return Timeline(entries: [entry], policy: .after(entry.date.addingTimeInterval(Self.refresh)))
    }

    private func entry(for configuration: SelectCountryIntent) async -> CountryEntry {
        let iso2 = configuration.country?.id
        let api = WidgetAPI.provider
        var fetched: CountryWidgetContent.Fetch?
        if let iso2, let api {
            do {
                if let summary = try await api.countrySummary(iso2: iso2) {
                    let glance = CountryGlance(summary, checkedAt: .now)
                    LastGlance.save(glance)
                    fetched = .answered(glance)
                } else {
                    fetched = .unknownCountry
                }
            } catch {
                fetched = .failed
            }
        }
        let content = CountryWidgetContent.resolve(iso2: iso2, apiConfigured: api != nil, fetched: fetched,
                                                   lastGood: iso2.flatMap(LastGlance.load))
        return CountryEntry(date: .now, content: content)
    }
}

/// The last good answer per country, in the extension's own defaults: the provider keeps no
/// state between reloads, and a failed fetch shows this with its own age instead of a blank.
enum LastGlance {
    private static func key(_ iso2: String) -> String { "lastGlance.\(iso2)" }

    static func save(_ glance: CountryGlance) {
        guard let data = try? JSONEncoder().encode(glance) else { return }
        UserDefaults.standard.set(data, forKey: key(glance.iso2))
    }

    static func load(_ iso2: String) -> CountryGlance? {
        UserDefaults.standard.data(forKey: key(iso2)).flatMap { try? JSONDecoder().decode(CountryGlance.self, from: $0) }
    }
}

struct CountryWidgetEntryView: View {
    @Environment(\.widgetFamily) private var family
    let entry: CountryEntry

    var body: some View {
        CountryWidgetView(content: entry.content, isMedium: family == .systemMedium)
            .containerBackground(Color.canvas, for: .widget)
    }
}
