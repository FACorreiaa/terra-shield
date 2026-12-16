import ShieldCore
import SwiftUI

/// The time bar (ADR 39; VIEWS.md W10, part 3), while the map replays: the range, a slider with a
/// step each way, the time it stands at, and the way back to live. `isCompact` keeps one row of it,
/// for an iPhone whose sheet is up and leaves little map.
struct ReplayBar: View {
    @Environment(\.timeStyle) private var timeStyle
    let model: LiveMapModel
    var isCompact = false
    var backToLive: () -> Void

    var body: some View {
        if let replay = model.replay {
            // "3 h ago" keeps up while the bar rests.
            TimelineView(.periodic(from: .now, by: 30)) { _ in
                let time = ReplayWords.time(replay.at, style: timeStyle)
                // Before Shield's record the time's age matters less than that there is nothing.
                let ago = model.replayBarIsBeforeRecord ? ReplayWords.noRecordShort
                    : Freshness.relative(replay.at, now: model.replayNow)
                Group {
                    if isCompact {
                        compact(replay, time: time, ago: ago)
                    } else {
                        full(replay, time: time, ago: ago)
                    }
                }
            }
            .frame(maxWidth: 480)
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
            .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md)
                .strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
            .accessibilityElement(children: .contain)
            .accessibilityLabel("Replay controls")
        }
    }

    private func full(_ replay: ReplayPosition, time: String, ago: String) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 0) {
                ForEach(ReplayRange.allCases) { range in
                    rangeButton(range, isSelected: range == replay.range)
                }
                Spacer(minLength: ShieldSpace.s2)
                liveButton
            }
            HStack(spacing: 0) {
                stepButton(replay, by: -1)
                slider(replay, words: "\(time), \(ago)")
                stepButton(replay, by: 1)
            }
            VStack(spacing: 2) {
                Text("\(time) · \(ago)")
                    .font(ShieldFont.meta.weight(.semibold))
                    .foregroundStyle(Color.ink)
                    .accessibilityHidden(true) // the slider's own value
                if model.replayBarIsBeforeRecord, let since = model.recordedSince {
                    Text(ReplayWords.noRecordBefore(since, style: timeStyle))
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.warning)
                } else {
                    Text(ReplayWords.areasNote)
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                }
            }
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.bottom, ShieldSpace.s3)
        }
        .padding(.horizontal, ShieldSpace.s1)
        .padding(.top, ShieldSpace.s1)
    }

    /// One row; on a narrow screen or in large type "Back to live" goes under it, so the time is
    /// never cut.
    private func compact(_ replay: ReplayPosition, time: String, ago: String) -> some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 0) {
                compactTime(replay, time: time, ago: ago)
                liveButton
            }
            // 390 pt: a few points short of the row above.
            HStack(spacing: 0) {
                compactTime(replay, time: time, ago: ago)
                liveButton(ShieldFont.meta)
            }
            VStack(spacing: 0) {
                HStack(spacing: 0) { compactTime(replay, time: time, ago: ago) }
                liveButton
            }
        }
        .padding(ShieldSpace.s1)
    }

    @ViewBuilder
    private func compactTime(_ replay: ReplayPosition, time: String, ago: String) -> some View {
        stepButton(replay, by: -1)
        VStack(spacing: 0) {
            ZStack {
                // The room any time needs, so a step never changes the bar's shape.
                Text(timeStyle.showsUTC ? "30 Nov, 00:00 UTC" : "30 Nov, 00:00").hidden()
                Text(time).foregroundStyle(Color.ink)
            }
            .font(ShieldFont.meta.weight(.semibold))
            .monospacedDigit()
            Text(ago)
                .font(ShieldFont.meta)
                .foregroundStyle(model.replayBarIsBeforeRecord ? Color.warning : Color.muted)
        }
        .lineLimit(1)
        .minimumScaleFactor(0.7)
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .combine)
        stepButton(replay, by: 1)
    }

    private func rangeButton(_ range: ReplayRange, isSelected: Bool) -> some View {
        Button { model.setReplayRange(range) } label: {
            Text(range.label)
                .font(ShieldFont.meta.weight(isSelected ? .semibold : .regular))
                .foregroundStyle(isSelected ? Color.ink : Color.muted)
                .lineLimit(1)
                .fixedSize()
                .padding(.horizontal, ShieldSpace.s2)
                .frame(minWidth: 44, minHeight: 32)
                .background(isSelected ? Color.ink.opacity(0.12) : .clear, in: RoundedRectangle(cornerRadius: ShieldRadius.sm))
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Replay range, \(range.label)")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private var liveButton: some View { liveButton(ShieldFont.body) }

    private func liveButton(_ font: Font) -> some View {
        Button(action: backToLive) {
            Text("Back to live")
                .font(font.weight(.semibold))
                .foregroundStyle(Color.accent)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .padding(.horizontal, ShieldSpace.s2)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .layoutPriority(1)
    }

    private func stepButton(_ replay: ReplayPosition, by step: Int) -> some View {
        let words = "\(replay.range.stepWords) \(step < 0 ? "earlier" : "later")"
        let isAtEnd = step < 0 ? replay.isOldest : replay.isNewest
        return Button { model.moveReplay(to: replay.position + step) } label: {
            Image(systemName: step < 0 ? "chevron.left" : "chevron.right")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(isAtEnd ? Color.faint : Color.ink)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isAtEnd)
        .accessibilityLabel(words)
        .help(words)
    }

    /// Without the slider's own `step`: the Mac would draw 358 ticks.
    private func slider(_ replay: ReplayPosition, words: String) -> some View {
        Slider(value: Binding(get: { Double(replay.position) },
                              set: { model.moveReplay(to: Int($0.rounded())) }),
               in: 0...Double(replay.range.steps)) { Text("Replay time") }
            .labelsHidden()
            .tint(Color.warning)
            .frame(minHeight: 44)
            .accessibilityValue(words)
            .accessibilityAdjustableAction { direction in
                switch direction {
                case .increment: model.moveReplay(to: replay.position + 1)
                case .decrement: model.moveReplay(to: replay.position - 1)
                @unknown default: break
                }
            }
    }
}

/// At the top of an event's page while the map replays: its severity at that minute, and that the
/// page below is today's.
struct ReplayNote: View {
    @Environment(\.timeStyle) private var timeStyle
    let replayed: ReplayedEvent

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            Text("Replay · \(ReplayWords.time(replayed.asOf, style: timeStyle))")
                .font(ShieldFont.micro)
                .tracking(ShieldTracking.micro)
                .textCase(.uppercase)
                .foregroundStyle(Color.warning)
            if let event = replayed.event {
                SeverityBadge(severity: event.severity, sourceSeverity: event.sourceSeverity,
                              isProvisional: event.showsProvisional)
            }
            Text(words)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(ShieldSpace.s3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.raised.opacity(0.5), in: RoundedRectangle(cornerRadius: ShieldRadius.sm))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.sm)
            .strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
        .accessibilityElement(children: .combine)
    }

    private var words: String {
        if replayed.pageIsThen { return ReplayWords.pageIsThen }
        return replayed.event == nil ? ReplayWords.pageIsToday : ReplayWords.severityThen
    }
}
