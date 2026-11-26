import AppIntents
import Foundation
import ShieldAPI
import ShieldCore

/// The API the widget reads, from the same Info.plist key as the app (`AppConfig`). `nil` in a
/// build without an API host (Beta and Release until the web launch, ADR 22): the widget then
/// says so and never shows sample data.
enum WidgetAPI {
    static var baseURL: URL? {
        guard let raw = Bundle.main.object(forInfoDictionaryKey: "ShieldAPIBaseURL") as? String,
              !raw.isEmpty else { return nil }
        return URL(string: raw)
    }

    static var provider: APIEventProvider? {
        baseURL.map { APIEventProvider(client: .shield(baseURL: $0)) }
    }
}

/// A country to watch, by its ISO 3166-1 alpha-2 code.
struct CountryEntity: AppEntity {
    static let typeDisplayRepresentation: TypeDisplayRepresentation = "Country"
    static let defaultQuery = CountryQuery()

    let id: String
    let name: String

    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)") }

    /// The name from the API when it answered, else the system's English name for the code, so a
    /// configured widget keeps its country when the API is down.
    init(iso2: String, name: String? = nil) {
        id = iso2
        self.name = name ?? Locale(identifier: "en_GB").localizedString(forRegionCode: iso2) ?? iso2
    }
}

struct CountryQuery: EntityStringQuery {
    /// Resolved offline: the widget keeps its configured country without the API.
    func entities(for identifiers: [String]) async throws -> [CountryEntity] {
        identifiers.map { CountryEntity(iso2: $0) }
    }

    /// The API's countries, by name; the system's list of regions when the API doesn't answer.
    func suggestedEntities() async throws -> [CountryEntity] {
        if let countries = try? await WidgetAPI.provider?.countries(), !countries.isEmpty {
            return countries.map { CountryEntity(iso2: $0.iso2, name: $0.name) }
                .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        }
        return Locale.Region.isoRegions
            .map(\.identifier)
            .filter { $0.count == 2 && $0.allSatisfy(\.isLetter) }
            .map { CountryEntity(iso2: $0) }
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
    }

    func entities(matching string: String) async throws -> [CountryEntity] {
        try await suggestedEntities().filter {
            $0.name.localizedCaseInsensitiveContains(string) || $0.id.caseInsensitiveCompare(string) == .orderedSame
        }
    }
}

struct SelectCountryIntent: WidgetConfigurationIntent {
    static let title: LocalizedStringResource = "Watched country"
    static let description = IntentDescription("What is active in one country, and how fresh it is.")

    @Parameter(title: "Country")
    var country: CountryEntity?
}
