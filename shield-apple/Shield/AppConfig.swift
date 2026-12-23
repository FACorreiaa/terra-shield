import Foundation

/// Build-time configuration from `Config/*.xcconfig`, read through Info.plist.
enum AppConfig {
    /// The Shield API: the local server in Debug, https://shield-api.facorreia.com in Beta and
    /// Release. `nil` when a build sets none, in which case the app runs on sample data.
    static var apiBaseURL: URL? {
        guard let raw = Bundle.main.object(forInfoDictionaryKey: "ShieldAPIBaseURL") as? String,
              !raw.isEmpty else { return nil }
        return URL(string: raw)
    }

    /// The site's pages, the same in every build.
    static let privacyURL = URL(string: "https://evenwatch.facorreia.com/privacy")!
    static let supportURL = URL(string: "https://evenwatch.facorreia.com/support")!
}
