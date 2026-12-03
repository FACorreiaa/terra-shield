import ShieldCore
import SwiftUI

/// The Watched-country widget's face (docs/widgets.md, W1), shared with the app's component
/// gallery so its states can be checked without a Home Screen. Severity is its shape and its
/// word, never colour alone (DESIGN.md §4); every figure carries its age (§2).
struct CountryWidgetView: View {
    let content: CountryWidgetContent
    let isMedium: Bool

    var body: some View {
        switch content {
        case .glance(let glance, let refreshFailed):
            if isMedium {
                medium(glance, refreshFailed: refreshFailed)
            } else {
                small(glance, refreshFailed: refreshFailed)
            }
        case .chooseCountry:
            #if os(macOS)
            message("Watched country", "Choose a country: Control-click the widget, then Edit “Watched country”.")
            #else
            message("Watched country", "Choose a country: touch and hold the widget, then Edit Widget.")
            #endif
        case .noAPI:
            message("No live data", "This build of Aegis Terra has no server to read from.")
        case .unknownCountry:
            message("Not covered", "Aegis Terra has no data for this country.")
        case .unavailable:
            message("Can’t reach Aegis Terra", "It will try again later.")
        }
    }

    // MARK: Glance

    private func small(_ glance: CountryGlance, refreshFailed: Bool) -> some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s1) {
            countryName(glance)
            Spacer(minLength: 0)
            lead(glance)
            Text(glance.detailLine)
                .font(ShieldFont.body)
                .foregroundStyle(Color.ink)
                .lineLimit(2)
                .minimumScaleFactor(0.8)
            Spacer(minLength: 0)
            age(glance, refreshFailed: refreshFailed)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }

    private func medium(_ glance: CountryGlance, refreshFailed: Bool) -> some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            HStack(alignment: .firstTextBaseline) {
                countryName(glance)
                Spacer(minLength: ShieldSpace.s2)
                if glance.highest != nil {
                    Text(glance.headline)
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                        .lineLimit(1)
                }
            }
            if glance.highest == nil {
                Text("Nothing active from covered sources")
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.ink)
            }
            ForEach(Array(glance.top.enumerated()), id: \.offset) { _, line in
                HStack(alignment: .firstTextBaseline, spacing: ShieldSpace.s2) {
                    Image(systemName: line.severity.sfSymbol)
                        .foregroundStyle(line.severity.color)
                    Text(line.title)
                        .font(ShieldFont.body)
                        .foregroundStyle(Color.ink)
                        .lineLimit(1)
                    Spacer(minLength: 0)
                    Text(line.kind.label)
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                        .lineLimit(1)
                        .layoutPriority(1)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(line.spoken)
            }
            Spacer(minLength: 0)
            Text(glance.coverageLine)
                .font(ShieldFont.meta)
                .foregroundStyle(glance.officialWarnings ? Color.muted : Color.warning)
                .lineLimit(1)
            age(glance, refreshFailed: refreshFailed)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }

    private func countryName(_ glance: CountryGlance) -> some View {
        Text(glance.name)
            .textCase(.uppercase)
            .font(ShieldFont.micro)
            .tracking(ShieldTracking.micro)
            .foregroundStyle(Color.faint)
            .lineLimit(1)
    }

    @ViewBuilder private func lead(_ glance: CountryGlance) -> some View {
        if let highest = glance.highest {
            Label {
                Text(highest.label)
            } icon: {
                Image(systemName: highest.sfSymbol)
            }
            .font(ShieldFont.headline)
            .foregroundStyle(highest.color)
        } else {
            Text("Nothing active")
                .font(ShieldFont.headline)
                .foregroundStyle(Color.ink)
        }
    }

    /// "Updated 12 min ago", counting from the last check that got an answer, so it stays true between
    /// reloads; "Couldn't refresh" in front when this is the last good answer.
    private func age(_ glance: CountryGlance, refreshFailed: Bool) -> some View {
        Text("\(refreshFailed ? "Couldn’t refresh · " : "")Updated \(Text(glance.checkedAt, style: .relative)) ago")
            .font(ShieldFont.meta)
            .foregroundStyle(refreshFailed ? Color.warning : Color.muted)
            .lineLimit(2)
            .minimumScaleFactor(0.8)
    }

    private func message(_ title: String, _ detail: String) -> some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s1) {
            Text(title)
                .font(ShieldFont.headline)
                .foregroundStyle(Color.ink)
            Text(detail)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}
