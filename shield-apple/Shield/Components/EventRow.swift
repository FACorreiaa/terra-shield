import ShieldCore
import SwiftUI

/// One event in a list (VIEWS.md catalog; DESIGN.md §10.1): the type glyph in its severity
/// shape, the title, then kind, source and freshness. A stale row fades like its marker and
/// says so in words; a resolved one says "Resolved · ended 3 h ago" instead of its freshness.
struct EventRow: View {
    let event: HazardEvent
    /// From `/v1/sources`; `nil` until they load, and the row then shows the source id.
    var source: Source?
    var isStale = false
    /// A row of a past frame (ADR 39): that its source is quiet today says nothing about then.
    var isReplayed = false
    var isSelected = false
    /// Where it is, when the list around it doesn't say: "Near Chile, 38 km offshore" in Chile's
    /// overview (ADR 4).
    var place: String? = nil

    var body: some View {
        HStack(alignment: .top, spacing: ShieldSpace.s3) {
            HazardMarker(type: event.type, severity: event.severity, kind: event.kind,
                         isStale: isStale, isResolved: event.isResolved, baseSize: 22, pulses: false)
                .frame(width: 32, height: 32)
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                Text(event.title)
                    .font(ShieldFont.headline)
                    .foregroundStyle(isStale || event.isResolved ? Color.muted : Color.ink)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                if let place {
                    Label(place, systemImage: "location")
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                        .labelStyle(.titleAndIcon)
                }
                if event.type == .conflict {
                    // A monthly estimate: deaths and its dates, never "updated N ago" (attrs.md).
                    if let deaths = event.sourceSeverity {
                        Text(deaths).font(ShieldFont.meta).foregroundStyle(Color.ink)
                    }
                    Text(event.conflictDateLine)
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: ShieldSpace.s2) { kindAndSource }
                        VStack(alignment: .leading, spacing: ShieldSpace.s1) { kindAndSource }
                    }
                }
                if event.type == .conflict {
                    EmptyView()
                } else if event.isResolved {
                    ResolvedLabel(event: event)
                } else {
                    FreshnessLabel(updatedAt: event.updatedAt, fetchedAt: lastFetch,
                                   pollInterval: pollInterval, observedAt: event.observedAt)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, ShieldSpace.s1)
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityText)
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }

    @ViewBuilder private var kindAndSource: some View {
        KindChip(kind: event.kind)
        if let source {
            SourceBadge(source: source)
        } else {
            Text(event.source.uppercased())
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
                .lineLimit(1)
        }
    }

    /// The same clock the marker's stale rule reads: the source's last successful poll.
    private var lastFetch: Date { source?.lastSuccessAt ?? event.fetchedAt }
    private var pollInterval: TimeInterval { isReplayed ? .infinity : source?.pollInterval ?? 600 }

    /// Like the marker's label, plus what a list can add (DESIGN.md §14): "M6.1 earthquake off
    /// Coquimbo. Severe earthquake, observed, updated 12 min ago, source USGS."
    private var accessibilityText: String {
        if event.type == .conflict {
            return "\(event.title). " + EventMarkerView.spoken(event, isStale: false)
        }
        var parts = [
            "\(event.severity.label) \(event.type.label.lowercased())",
            event.kind.label.lowercased(),
            event.resolvedWords()?.lowercased()
                ?? (isStale ? "stale, last update \(Freshness.relative(lastFetch))"
                            : "updated \(Freshness.relative(event.updatedAt))"),
        ]
        parts.append("source \(source?.name ?? event.source)")
        if let place { parts.insert(place, at: 0) }
        return "\(event.title). " + parts.joined(separator: ", ")
    }
}

#Preview("EventRow", traits: .sizeThatFitsLayout) {
    let events = SampleData.events()
    let sources = Dictionary(uniqueKeysWithValues: SampleData.sources().map { ($0.id, $0) })
    return VStack(alignment: .leading, spacing: ShieldSpace.s2) {
        SampleDataBadge()
        ForEach(events.prefix(3)) { event in
            EventRow(event: event, source: sources[event.source])
        }
        if let event = events.last {
            EventRow(event: event, source: nil, isStale: true)
        }
    }
    .padding(ShieldSpace.s5)
    .frame(width: 360)
    .background(Color.panel)
}
