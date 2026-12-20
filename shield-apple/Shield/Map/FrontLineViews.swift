import ShieldCore
import SwiftUI

// Front line changes (Ukraine), ADR 43: the key and the day slider, the web's (FrontLegend,
// DaySlider; VIEWS.md build item 12) in the app's own controls.

/// The layer's key, with the map's other keys while it is on (spec §6.2): what each look means,
/// the line that it shows places and runs a day behind, and VIINA's licence notice.
struct FrontLegend: View {
    /// The layer's glyph, in the key and on its switch.
    static let symbol = "square.grid.3x3.square"
    let front: FrontLineModel
    /// The server's present: the age line never rests on this device's clock.
    var now: () -> Date

    var body: some View {
        TimelineView(.periodic(from: .now, by: 3600)) { _ in
            VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                HStack(spacing: ShieldSpace.s2) {
                    Image(systemName: Self.symbol)
                        .font(.system(size: 11, weight: .semibold))
                        .accessibilityHidden(true)
                    Text(title)
                        .font(ShieldFont.meta.weight(.semibold))
                }
                .foregroundStyle(front.failed ? Color.warning : Color.ink)
                if front.failed {
                    Button(FrontLineWords.retry, action: front.retry)
                        .font(ShieldFont.meta.weight(.semibold))
                        .foregroundStyle(Color.accent)
                        .buttonStyle(.plain)
                        .frame(minHeight: 44, alignment: .leading)
                }
                Grid(alignment: .leading, horizontalSpacing: ShieldSpace.s3, verticalSpacing: ShieldSpace.s1) {
                    GridRow {
                        FrontSwatch(style: .held, label: FrontLineWords.heldLabel)
                        FrontSwatch(style: .contested, label: FrontLineWords.contestedLabel)
                    }
                    GridRow {
                        FrontSwatch(style: .toRussia, label: FrontLineWords.toRussiaLabel)
                        FrontSwatch(style: .toUkraine, label: FrontLineWords.toUkraineLabel)
                    }
                }
                Text(FrontLineWords.ageLine(front.week, now: now(), stale: front.stale))
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
                    .fixedSize(horizontal: false, vertical: true)
                if let attribution = front.week?.attribution {
                    Link(destination: attribution.licenseURL) {
                        Text(attribution.notice)
                            .font(ShieldFont.micro.weight(.regular))
                            .underline()
                            .foregroundStyle(Color.muted)
                            .multilineTextAlignment(.leading)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.vertical, ShieldSpace.s2)
            .frame(maxWidth: 360, alignment: .leading)
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
            .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
            .accessibilityElement(children: .contain)
        }
        // A failure is read out once; the rest stays quiet.
        .onChange(of: front.failed) { _, failed in
            if failed { AccessibilityNotification.Announcement(title).post() }
        }
    }

    private var title: String {
        FrontLineWords.keyTitle(failed: front.failed, notYet: front.notYet, loading: front.loading, stale: front.stale)
    }
}

/// A place as the map draws it, at the layer's tokens.
private struct FrontSwatch: View {
    let style: FrontStyle
    let label: String

    var body: some View {
        HStack(spacing: ShieldSpace.s2) {
            swatch
                .frame(width: 12, height: 12)
                .accessibilityHidden(true)
            Text(label)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    @ViewBuilder private var swatch: some View {
        let shape = RoundedRectangle(cornerRadius: 2)
        switch style {
        case .held:
            shape.fill(Color.frontHeld.opacity(ShieldAlpha.frontHeld)).overlay(shape.strokeBorder(Color.frontBorder, lineWidth: 1))
        case .contested:
            shape.fill(.clear)
                .overlay(Hatch().stroke(Color.frontContested.opacity(ShieldAlpha.frontContested), lineWidth: 1.5).clipShape(shape))
                .overlay(shape.strokeBorder(Color.frontBorder, lineWidth: 1))
        case .toRussia:
            shape.fill(Color.frontToRussia.opacity(ShieldAlpha.frontChanged)).overlay(shape.strokeBorder(Color.frontToRussia, lineWidth: 1))
        case .toUkraine:
            shape.fill(Color.frontToUkraine.opacity(ShieldAlpha.frontChanged)).overlay(shape.strokeBorder(Color.frontToUkraine, lineWidth: 1))
        }
    }

    /// The map's diagonal stripes, every 4 pt.
    private struct Hatch: Shape {
        func path(in rect: CGRect) -> Path {
            var path = Path()
            var x = -rect.height
            while x < rect.width {
                path.move(to: CGPoint(x: x, y: rect.maxY))
                path.addLine(to: CGPoint(x: x + rect.height, y: rect.minY))
                x += 4
            }
            return path
        }
    }
}

/// The front line's day slider (spec §6.2), in the Replay bar's place while the layer is on: it
/// steps over the days VIINA published, not calendar days, the newest chosen by default. Moving it
/// only restyles the map. `isCompact` keeps one row, for an iPhone whose sheet is up.
struct DaySlider: View {
    let front: FrontLineModel
    var isCompact = false

    var body: some View {
        if front.slides, let week = front.week, let day = front.dayIndex {
            Group {
                if isCompact {
                    compact(week.days, day)
                } else {
                    full(week.days, day)
                }
            }
            .frame(maxWidth: 480)
            .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
            .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
            .accessibilityElement(children: .contain)
            .accessibilityLabel(FrontLineWords.sliderGroup)
        }
    }

    private func full(_ days: [FrontDay], _ day: Int) -> some View {
        VStack(spacing: 0) {
            HStack(spacing: 0) {
                step(days, day, by: -1)
                Slider(value: Binding(get: { Double(day) }, set: { front.chooseDay(Int($0.rounded())) }),
                       in: 0...Double(days.count - 1), step: 1) { Text(FrontLineWords.sliderLabel) }
                    .labelsHidden()
                    .tint(Color.accent)
                    .frame(minHeight: 44)
                    .accessibilityLabel(FrontLineWords.sliderLabel)
                    .accessibilityValue(FrontLineWords.dayLabel(days[day].date))
                    .accessibilityAdjustableAction { adjust($0, days, day) }
                step(days, day, by: 1)
            }
            HStack {
                Text(FrontLineWords.dayLabel(days[0].date)).foregroundStyle(Color.muted)
                Spacer()
                Text(FrontLineWords.dayLabel(days[day].date)).foregroundStyle(Color.ink).monospacedDigit()
                Spacer()
                Text(FrontLineWords.dayLabel(days[days.count - 1].date)).foregroundStyle(Color.muted)
            }
            .font(ShieldFont.meta)
            .accessibilityHidden(true) // the slider's own value
            .padding(.horizontal, ShieldSpace.s3)
            .padding(.bottom, ShieldSpace.s2)
        }
        .padding(.horizontal, ShieldSpace.s1)
    }

    private func compact(_ days: [FrontDay], _ day: Int) -> some View {
        HStack(spacing: 0) {
            step(days, day, by: -1)
            Text(FrontLineWords.dayLabel(days[day].date))
                .font(ShieldFont.meta.weight(.semibold))
                .monospacedDigit()
                .foregroundStyle(Color.ink)
                .frame(maxWidth: .infinity)
                .accessibilityLabel(FrontLineWords.sliderLabel)
                .accessibilityValue(FrontLineWords.dayLabel(days[day].date))
                // A swipe steps a day, as the full slider's does.
                .accessibilityAdjustableAction { adjust($0, days, day) }
            step(days, day, by: 1)
        }
        .padding(ShieldSpace.s1)
    }

    private func step(_ days: [FrontDay], _ day: Int, by step: Int) -> some View {
        let words = step < 0 ? FrontLineWords.earlier : FrontLineWords.later
        let isAtEnd = step < 0 ? day == 0 : day == days.count - 1
        return Button {
            let next = min(max(day + step, 0), days.count - 1)
            front.chooseDay(next)
            // Read when a step moves it: focus stays on the button, not the slider.
            AccessibilityNotification.Announcement(FrontLineWords.dayLabel(days[next].date)).post()
        } label: {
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

    /// One day either way, by VoiceOver's swipe.
    private func adjust(_ direction: AccessibilityAdjustmentDirection, _ days: [FrontDay], _ day: Int) {
        switch direction {
        case .increment: front.chooseDay(min(day + 1, days.count - 1))
        case .decrement: front.chooseDay(max(day - 1, 0))
        @unknown default: break
        }
    }
}
