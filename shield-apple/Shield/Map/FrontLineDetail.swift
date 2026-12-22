import ShieldCore
import SwiftUI

// Front line changes (Ukraine), ADR 43: the day's headline and its detail, the web's
// (FrontHeadline, FrontDetail; DESIGN.md §10.10) in the app's own controls.

/// Where VoiceOver goes when a front line day closes.
enum FrontFocus: Hashable { case headline, layers }

/// The chosen day's headline (spec §6.1): places that changed hands, never area. In the iPhone
/// sheet's header from half height, and under the stat strip in the sidebar. Nothing while the
/// layer is off or the week has no day.
struct FrontHeadline: View {
    let front: FrontLineModel
    var focus: AccessibilityFocusState<FrontFocus?>.Binding
    /// Opens the day's detail, by its date.
    var open: (String) -> Void

    var body: some View {
        if front.isShown, let day = front.chosenDay {
            let words = FrontLineWords.headline(day)
            Button { open(day.date) } label: {
                HStack(spacing: ShieldSpace.s3) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(words.title)
                            .font(ShieldFont.body)
                            .foregroundStyle(Color.ink)
                        if let detail = words.detail {
                            Text(detail)
                                .font(ShieldFont.meta)
                                .foregroundStyle(Color.muted)
                        }
                    }
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    Image(systemName: "chevron.right")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Color.muted)
                        .accessibilityHidden(true)
                }
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityFocused(focus, equals: .headline)
        }
    }
}

/// One day's changes in the sheet (iPhone) or the inspector (Mac, iPad), spec §6.4: the places
/// that changed hands by direction, the rough area with its note, and the credits.
struct FrontDetailView: View {
    let front: FrontLineModel
    let day: FrontDay
    var close: () -> Void
    /// Frames a place's cell on the map.
    var centre: (GeoBox) -> Void

    @AccessibilityFocusState private var titleHasFocus: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s5) {
            header
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                note(FrontLineWords.sourceLine)
                if let uses = front.week?.attribution.uses { note(uses) }
            }
            groups
            roughArea
            if let attribution = front.week?.attribution { credits(attribution) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        // VoiceOver's two-finger scrub closes it, as Esc does with a keyboard.
        .accessibilityAction(.escape, close)
        // The headline it opened from is gone on an iPhone: start at the title. A turn later,
        // once the title is on screen.
        .task(id: day.date) {
            try? await Task.sleep(for: .milliseconds(300))
            if !Task.isCancelled { titleHasFocus = true }
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: ShieldSpace.s2) {
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                eyebrow(FrontLineWords.section)
                Text(FrontLineWords.detailTitle(day))
                    .font(ShieldFont.title)
                    .tracking(ShieldTracking.title)
                    .foregroundStyle(Color.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityFocused($titleHasFocus)
            }
            Spacer(minLength: ShieldSpace.s2)
            Button(action: close) {
                Image(systemName: "xmark")
                    .font(.system(size: 13, weight: .bold))
                    .foregroundStyle(Color.muted)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Close")
            // The glyph lines up with the text's edge, the target reaches past it.
            .padding(.top, -ShieldSpace.s3)
            .padding(.trailing, -ShieldSpace.s3)
        }
    }

    @ViewBuilder
    private var groups: some View {
        let shown = FrontDirection.allCases.filter { !day.places($0).isEmpty }
        if shown.isEmpty {
            Text(FrontLineWords.quietDay)
                .font(ShieldFont.body)
                .foregroundStyle(Color.muted)
        }
        ForEach(shown, id: \.self) { direction in
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                eyebrow(FrontLineWords.groupHeading(direction, count: day.places(direction).count))
                    .accessibilityAddTraits(.isHeader)
                if let places = front.detailPlaces(direction, on: day) {
                    // Lazy: a bad day can list hundreds.
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(places) { row($0) }
                    }
                } else {
                    // Names come with the cells: until then every row would read "Unnamed place".
                    note(FrontLineWords.loadingPlaceNames)
                }
            }
        }
    }

    @ViewBuilder
    private func row(_ place: FrontDetailPlace) -> some View {
        let name = Text(place.displayName)
            .font(ShieldFont.body)
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
        if let frame = place.frame {
            Button { centre(frame) } label: {
                name.foregroundStyle(Color.ink).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Shows it on the map")
        } else {
            // Nothing to frame: a plain row, not a button that does nothing.
            name.foregroundStyle(Color.muted)
        }
    }

    /// Only for a day with some, its note always directly under the rows (spec §6.5).
    @ViewBuilder
    private var roughArea: some View {
        let rows = FrontLineWords.areaRows(day)
        if !rows.isEmpty {
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                eyebrow(FrontLineWords.roughArea)
                    .accessibilityAddTraits(.isHeader)
                ForEach(rows, id: \.self) { row in
                    Text(row)
                        .font(ShieldFont.body.monospacedDigit())
                        .foregroundStyle(Color.ink)
                }
                note(FrontLineWords.areaNote)
            }
        }
    }

    private func credits(_ attribution: FrontAttribution) -> some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1)
                .padding(.bottom, ShieldSpace.s2)
            note(FrontLineWords.revisionNote)
            link(attribution.notice, to: attribution.licenseURL)
            link(FrontLineWords.sourceLink, to: attribution.sourceURL)
            if let credit = attribution.namesCredit { note(credit) }
        }
    }

    private func link(_ words: String, to url: URL) -> some View {
        Link(destination: url) {
            Text(words)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.accent)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
                .frame(minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func note(_ words: String) -> some View {
        Text(words)
            .font(ShieldFont.meta)
            .foregroundStyle(Color.muted)
            .fixedSize(horizontal: false, vertical: true)
    }

    private func eyebrow(_ words: String) -> some View {
        Text(words)
            .font(ShieldFont.micro)
            .tracking(ShieldTracking.micro)
            .textCase(.uppercase)
            .foregroundStyle(Color.muted)
    }
}
