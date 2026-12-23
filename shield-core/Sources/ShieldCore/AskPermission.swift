import Foundation

/// The reader's permission for Ask to send a question to the companies whose AI models answer
/// (App Store guideline 5.1.2(i)): asked once, before the first question, and again only when a
/// company they have not agreed to is switched on, since any provider that is on can answer
/// after a failover. Kept on this device.
public struct AskPermission: Sendable {
    /// `nil` for the standard defaults; tests pass their own suite.
    public let suiteName: String?
    public let key: String

    public init(suiteName: String? = nil, key: String = "ask.agreedProviders") {
        self.suiteName = suiteName
        self.key = key
    }

    private var defaults: UserDefaults { suiteName.flatMap(UserDefaults.init(suiteName:)) ?? .standard }

    /// The ids of the providers the reader agreed to.
    public var agreed: Set<String> { Set(defaults.stringArray(forKey: key) ?? []) }

    /// Remembers a yes to `providers`, beside any earlier one.
    public func agree(to providers: some Sequence<String>) {
        defaults.set(agreed.union(providers).sorted(), forKey: key)
    }

    // MARK: Words

    /// What is sent and to whom (owner, 2026-12-23), naming every company that can answer.
    public static func notice(for providers: [AskProvider]) -> String {
        var companies: [String] = []
        for provider in providers {
            let name = company(of: provider)
            if !companies.contains(name) { companies.append(name) }
        }
        let who = switch companies.count {
        case 0: "a company"
        case 1: companies[0]
        default: companies.dropLast().joined(separator: ", ") + " or " + companies[companies.count - 1]
        }
        return "Ask sends your question and what the map shows to our server and to \(who), "
            + "whose AI model writes the answer. Don’t include personal details."
    }

    /// Who runs a provider's model, as the privacy page names them (AskPrivacy.tsx); its label
    /// for a provider added later.
    static func company(of provider: AskProvider) -> String {
        switch provider.id {
        case "anthropic": "Anthropic"
        case "gemini": "Google"
        case "openai": "OpenAI"
        default: provider.label
        }
    }
}
