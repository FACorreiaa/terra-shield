import Foundation

/// The volcanic-ash layer's words (ADR 38), the web's word for word (VIEWS.md W11). Advisories are
/// aviation guidance about ash in the air, read only from the Washington VAAC, so the layer says
/// so every time it is on.
public enum AshLayer {
    /// Always under the key's headline, whatever its state.
    public static let note =
        "Aviation advisories from the Washington VAAC (the Americas): ash in the air, not a hazard on the ground."
    /// The list section's header and the line under it.
    public static let section = "Volcanic ash · aviation advisories"
    public static let sectionNote =
        "Ash in the air, from the Washington VAAC. The volcano itself is listed with the hazards."

    /// VAACs grade nothing: every ash event is moderate by rule (docs/severity.md).
    static let severityNote =
        "Advice for aviation about ash in the air. Advisories carry no severity; every one is shown as moderate."

    /// "Volcanic ash · 2 advisories in this view", or how it is loading or failed. `count` is nil
    /// before the first answer since the layer was turned on.
    /// `noData`: the server has never read the VAAC, so none here would be a claim it can't make.
    public static func headline(count: Int?, failed: Bool, noData: Bool = false) -> String {
        if failed { return "Volcanic ash didn’t load" }
        return switch count {
        case nil: "Volcanic ash · loading…"
        case 0? where noData: "Volcanic ash · no data yet"
        case 0?: "Volcanic ash · none in this view"
        case 1?: "Volcanic ash · 1 advisory in this view"
        case let n?: "Volcanic ash · \(n) advisories in this view"
        }
    }
}

// MARK: - The advisory's facts (docs/attrs.md "Volcanic ash")

extension HazardEvent {
    /// How high the ash reaches and where it is going, from the latest advisory.
    var ashFigures: [KeyFigure] {
        var out: [KeyFigure] = []
        func add(_ label: String, _ value: String?, lead: Bool = false) {
            guard let value, !value.isEmpty else { return }
            out.append(KeyFigure(label: label, value: value, isLead: lead && out.isEmpty))
        }
        add("Ash top", ashHeight("topFL"), lead: true)
        add("Ash base", ashHeight("baseFL"))
        add("Moving", ashMotion)
        if attrs["identifiable"]?.boolValue == false { add("Ash", "None identifiable in the latest advisory") }
        add("Volcano", attrs["volcano"]?.stringValue)
        add("Advisory", attrs["advisoryNumber"]?.stringValue)
        return out
    }

    /// When the next advisory is due; a final one names none.
    var nextAshAdvisory: Date? {
        attrs["nextAdvisoryAt"]?.stringValue.flatMap { try? Date($0, strategy: .iso8601) }
    }

    /// "13,000 ft" for FL130 (a flight level is hundreds of feet); 0 is the surface. The badge's
    /// line keeps the levels as issued.
    private func ashHeight(_ key: String) -> String? {
        guard let level = attrs[key]?.doubleValue else { return nil }
        return level == 0 ? "Surface" : "\(Figures.number(level * 100)) ft"
    }

    /// "SW at 10 kt": where the cloud is going.
    private var ashMotion: String? {
        guard let degrees = attrs["motionDeg"]?.doubleValue, let knots = attrs["motionKt"]?.doubleValue,
              (0...360).contains(degrees) else { return nil }
        let points = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"]
        return "\(points[Int((degrees / 45).rounded()) % points.count]) at \(Figures.number(knots)) kt"
    }
}
