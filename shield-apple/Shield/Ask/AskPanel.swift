import ShieldCore
import SwiftUI

/// Ask (DESIGN.md §10.9): header, turns, composer and the disclaimer. The iPhone sheet and the
/// Mac/iPad inspector host it alike.
struct AskPanel: View {
    let ask: AskController
    /// The open country's code, sent as context.
    var country: String?
    /// A citation was tapped: open its event (it stacks over the panel).
    var openEvent: (UUID) -> Void
    var close: () -> Void
    /// The composer gained or lost focus (iPhone: the sheet makes room for the keyboard).
    var editingChanged: (Bool) -> Void = { _ in }
    /// A question went out (iPhone: the sheet goes back down, so Ask's map moves are seen).
    var sent: () -> Void = {}

    @FocusState private var composerFocused: Bool

    private var text: String {
        get { ask.draft }
        nonmutating set { ask.draft = newValue }
    }

    private var model: AskModel { ask.model }

    var body: some View {
        VStack(spacing: 0) {
            header
            Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1)
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(alignment: .leading, spacing: ShieldSpace.s5) {
                        stateNotice
                        if model.turns.isEmpty, ask.waiting == nil, case .on = model.status {
                            examples
                        }
                        ForEach(model.turns) { turn in
                            // Equatable: a streamed piece redraws only the turn it belongs to.
                            AskTurnView(turn: turn,
                                        citations: turn.uniqueCitations.reduce(into: [:]) { states, id in
                                            states[id] = ask.citations.states[id]
                                        },
                                        sources: ask.map.sources,
                                        isStale: ask.map.isStale,
                                        providerLabel: label(for:),
                                        openEvent: openCitation)
                                .equatable()
                                .id(turn.id)
                                .task(id: turn.citations) {
                                    await ask.citations.resolve(turn.citations, known: ask.map.event(id:))
                                }
                        }
                        openingNotice
                        permissionNotice
                        Color.clear.frame(height: 1).id(Self.bottom)
                    }
                    .padding(ShieldSpace.s4)
                }
                .scrollDismissesKeyboard(.interactively)
                // Back from something stacked: the conversation as it was, at its latest turn.
                .onAppear { proxy.scrollTo(Self.bottom, anchor: .bottom) }
                // Follow the answer as it streams, and each new question.
                .onChange(of: model.turns.last?.answer) { proxy.scrollTo(Self.bottom, anchor: .bottom) }
                .onChange(of: model.turns.count) { proxy.scrollTo(Self.bottom, anchor: .bottom) }
                .onChange(of: model.turns.last?.outcome) { proxy.scrollTo(Self.bottom, anchor: .bottom) }
                .onChange(of: ask.waiting) { proxy.scrollTo(Self.bottom, anchor: .bottom) }
            }
            Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1)
            AskComposer(text: Bindable(ask).draft, limit: model.info?.messageLimit,
                        isRunning: model.isRunning,
                        isEnabled: { if case .on = model.status { true } else { false } }(),
                        canSend: model.canSend,
                        focused: $composerFocused,
                        send: send, stop: model.stop)
            if let disclaimer = model.disclaimer {
                Text(disclaimer)
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, ShieldSpace.s4)
                    .padding(.bottom, ShieldSpace.s3)
            }
        }
        .frame(maxHeight: .infinity, alignment: .top)
        // `GET /v1/agent` each time the panel opens: providers, limit and disclaimer may have changed.
        .onChange(of: composerFocused) { _, focused in editingChanged(focused) }
        #if DEBUG
        // Automation: `SHIELD_ASK_FOCUS=1` puts the cursor in the composer (keyboard checks).
        .task {
            guard ProcessInfo.processInfo.environment["SHIELD_ASK_FOCUS"] == "1" else { return }
            try? await Task.sleep(for: .seconds(2))
            composerFocused = true
        }
        #endif
    }

    private static let bottom = "bottom"

    // MARK: Header

    private var header: some View {
        HStack(spacing: ShieldSpace.s2) {
            Text("Ask")
                .font(ShieldFont.title)
                .tracking(ShieldTracking.title)
                .foregroundStyle(Color.ink)
                .accessibilityAddTraits(.isHeader)
            if let info = model.info, info.providers.count > 1 {
                providerMenu(info)
            }
            Spacer(minLength: ShieldSpace.s2)
            Button {
                Task { await ask.startOver() }
            } label: {
                Image(systemName: "square.and.pencil")
                    .font(ShieldFont.body.weight(.semibold))
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(model.turns.isEmpty ? Color.muted : Color.accent)
            .disabled(model.turns.isEmpty)
            .accessibilityLabel("New conversation")
            .help("New conversation")
            Button(action: close) {
                Image(systemName: "xmark")
                    .font(ShieldFont.body.weight(.semibold))
                    .foregroundStyle(Color.muted)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Close Ask")
            .help("Close Ask")
        }
        .padding(.leading, ShieldSpace.s4)
        .padding(.trailing, ShieldSpace.s2)
        .padding(.vertical, ShieldSpace.s1)
    }

    private func providerMenu(_ info: AskInfo) -> some View {
        let current = model.providerInUse ?? info.defaultProvider
        return Menu {
            if !model.turns.isEmpty {
                Text("Changing it starts a new conversation")
            }
            Section {
                ForEach(info.providers) { provider in
                    Button {
                        Task { await ask.choose(provider: provider.id) }
                    } label: {
                        if provider.id == current {
                            Label(provider.label, systemImage: "checkmark")
                        } else {
                            Text(provider.label)
                        }
                    }
                }
            }
        } label: {
            HStack(spacing: ShieldSpace.s1) {
                Text(label(for: current))
                Image(systemName: "chevron.down").font(ShieldFont.micro)
            }
            .font(ShieldFont.body.weight(.semibold))
            .foregroundStyle(Color.accent)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .menuStyle(.button)
        .buttonStyle(.plain)
        .fixedSize()
        .accessibilityLabel("Assistant: \(label(for: current))")
    }

    private func label(for provider: String) -> String {
        model.info?.providers.first { $0.id == provider }?.label ?? provider.capitalized
    }

    // MARK: States

    @ViewBuilder
    private var stateNotice: some View {
        switch model.status {
        case .resting:
            AskNotice(text: AskRefusal(reason: .resting).userMessage)
        case .unreachable:
            AskNotice(text: "Ask can’t be reached right now.", action: ("Retry", { Task { await model.refresh() } }))
        case .off:
            AskNotice(text: AskRefusal(reason: .off).userMessage)
        case .unknown:
            if model.turns.isEmpty {
                ProgressView().frame(maxWidth: .infinity).padding(.vertical, ShieldSpace.s6)
            }
        case .on:
            EmptyView()
        }
    }

    /// Empty: three questions to start from (draft copy, owner to confirm).
    private var examples: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            Text("Ask about what’s happening, and the map follows.")
                .font(ShieldFont.body)
                .foregroundStyle(Color.muted)
            ForEach(Self.examples, id: \.self) { question in
                Button { send(question) } label: {
                    Text(question)
                        .font(ShieldFont.body)
                        .foregroundStyle(Color.ink)
                        .multilineTextAlignment(.leading)
                        .padding(.horizontal, ShieldSpace.s3)
                        .padding(.vertical, ShieldSpace.s2)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                        .background(Color.raised, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
    }

    static let examples = ["What’s erupting right now?", "Any strong earthquakes today?", "Zoom to the biggest storm"]

    private func send() { send(text) }

    private func send(_ question: String) {
        guard model.canSend(question) else { return }
        // Not agreed yet: the notice asks, and what was typed stays in the field until it is sent.
        let went = ask.send(question, country: country)
        if went, question == text { text = "" }
        composerFocused = false
        if went { sent() }
    }

    /// Before the first question: what is sent and to whom, and a choice (guideline 5.1.2(i)).
    @ViewBuilder
    private var permissionNotice: some View {
        if let waiting = ask.waiting {
            AskPermissionNotice(text: AskPermission.notice(for: waiting.providers),
                                agree: {
                                    ask.agree(to: waiting)
                                    send(waiting.question)
                                },
                                decline: ask.declinePermission)
                .id(waiting.id)
        }
    }

    private func openCitation(_ id: UUID) {
        ask.opening = id
        openEvent(id)
    }

    /// A citation or `event.open` that is still loading, or didn't open: said here, since its
    /// detail never comes up over the panel. Only for the event Ask was opening.
    @ViewBuilder
    private var openingNotice: some View {
        switch ask.map.relatedOpening.flatMap({ $0.id == ask.opening ? $0 : nil }) {
        case .loading?:
            HStack(spacing: ShieldSpace.s2) {
                ProgressView().controlSize(.small)
                Text("Opening the event…").font(ShieldFont.meta).foregroundStyle(Color.muted)
            }
        case .failed?:
            AskNotice(text: "That event didn’t open. Try again.")
        case .gone?:
            AskNotice(text: "Its source no longer lists that event.")
        case nil:
            EmptyView()
        }
    }
}

// MARK: - A turn

/// One question and its answer as it streams (DESIGN.md §10.9 "Turns").
struct AskTurnView: View, Equatable {
    let turn: AskTurn
    /// The states of this turn's citations only.
    let citations: [UUID: AskCitations.State]
    var sources: [String: Source]
    var isStale: (HazardEvent) -> Bool
    var providerLabel: (String) -> String
    var openEvent: (UUID) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s3) {
            Text(turn.question)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.ink)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, ShieldSpace.s3)
                .padding(.vertical, ShieldSpace.s2)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.raised, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
                .accessibilityLabel("You asked: \(turn.question)")
            if !turn.answer.isEmpty {
                Text(Self.markdown(turn.answer))
                    .font(ShieldFont.body)
                    .foregroundStyle(Color.ink)
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    // Read once finished (the panel announces it), not piece by piece.
                    .accessibilityHidden(turn.outcome == nil)
            } else if turn.outcome == .answered {
                // Never an empty bubble: what the answer did instead.
                ending(Self.done(turn), systemImage: "checkmark.circle", color: .muted)
            }
            if turn.outcome == nil {
                HStack(spacing: ShieldSpace.s2) {
                    ProgressView().controlSize(.small)
                    Text(Self.progress(turn.lookingUp))
                        .font(ShieldFont.meta)
                        .foregroundStyle(Color.muted)
                }
                .accessibilityElement(children: .combine)
            }
            if turn.outcome == .answered, !turn.citations.isEmpty {
                VStack(alignment: .leading, spacing: ShieldSpace.s1) {
                    ForEach(turn.uniqueCitations, id: \.self) { id in
                        citation(id)
                    }
                }
            }
            if let answeredBy = turn.answeredBy {
                Text("Answered by \(providerLabel(answeredBy))")
                    .font(ShieldFont.meta)
                    .foregroundStyle(Color.muted)
            }
            outcome
        }
    }

    /// Closures aside, a turn redraws only when what it shows changed.
    nonisolated static func == (a: Self, b: Self) -> Bool {
        a.turn == b.turn && a.citations == b.citations && a.sources == b.sources
    }

    /// An answer with no text: what Ask did instead, the camera first.
    static func done(_ turn: AskTurn) -> String {
        func did(_ match: (AskAction) -> Bool) -> Bool { turn.actions.contains(where: match) }
        if did({ if case .fit = $0 { true } else if case .flyTo = $0 { true } else { false } }) { return "Map moved" }
        if did({ if case .setFilters = $0 { true } else { false } }) { return "Filters changed" }
        if did({ if case .setLayer = $0 { true } else { false } }) { return "Layers changed" }
        if did({ if case .openEvent = $0 { true } else if case .openCountry = $0 { true } else { false } }) { return "Opened" }
        return "Done"
    }

    @ViewBuilder
    private func citation(_ id: UUID) -> some View {
        switch citations[id] {
        case .loaded(let event)?:
            Button { openEvent(id) } label: {
                EventRow(event: event, source: sources[event.source], isStale: isStale(event))
                    .padding(.vertical, ShieldSpace.s1)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens the event")
        case .gone?:
            Text("An event its source no longer lists")
                .font(ShieldFont.meta).foregroundStyle(Color.muted)
        case .failed?:
            Text("An event that didn’t load")
                .font(ShieldFont.meta).foregroundStyle(Color.muted)
        case .loading?, nil:
            ProgressView().controlSize(.small).padding(.vertical, ShieldSpace.s1)
        }
    }

    @ViewBuilder
    private var outcome: some View {
        switch turn.outcome {
        case .stopped?:
            ending("Stopped", systemImage: "stop.circle", color: .muted)
        case .interrupted?:
            ending("The answer was cut off. Ask again.", systemImage: "exclamationmark.circle", color: .warning)
        case .failed(let message)?:
            ending(message, systemImage: "exclamationmark.triangle", color: .danger)
        case .refused(let refusal)?:
            ending(refusal.userMessage, systemImage: "hand.raised", color: .warning)
        case .unreachable(let failure)?:
            switch failure {
            case .offline: ending("You’re offline.", systemImage: "wifi.slash", color: .warning)
            case .unreachable: ending("Ask can’t be reached right now.", systemImage: "exclamationmark.triangle", color: .warning)
            }
        case .answered?, nil:
            EmptyView()
        }
    }

    private func ending(_ text: String, systemImage: String, color: Color) -> some View {
        Label(text, systemImage: systemImage)
            .font(ShieldFont.meta)
            .foregroundStyle(color)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// What VoiceOver reads once a turn ends: the answer as plain text, else what it did or how it ended.
    static func spoken(_ turn: AskTurn) -> String? {
        switch turn.outcome {
        case .answered?:
            return turn.answer.isEmpty ? done(turn) + "." : String(markdown(turn.answer).characters)
        case .stopped?: return "Stopped."
        case .interrupted?: return "The answer was cut off. Ask again."
        case .failed(let message)?: return message
        case .refused(let refusal)?: return refusal.userMessage
        case .unreachable(.offline)?: return "You’re offline."
        case .unreachable?: return "Ask can’t be reached right now."
        case nil: return nil
        }
    }

    /// Inline Markdown (bold, links) as models write it; plain text if it doesn't parse. Only https
    /// links stay tappable: citations are the designed way back to sources.
    static func markdown(_ text: String) -> AttributedString {
        guard var parsed = try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))
        else { return AttributedString(text) }
        for run in parsed.runs where run.link != nil && run.link?.scheme?.lowercased() != "https" {
            parsed[run.range].link = nil
        }
        return parsed
    }

    /// The progress line, from the tool running now.
    static func progress(_ tool: String?) -> String {
        switch tool {
        case "search_events": "Looking up events…"
        case "get_event": "Reading the event…"
        case "country_summary": "Looking at the country…"
        case "list_countries": "Looking up countries…"
        case "what_changed": "Checking what changed…"
        case "heat_detections": "Looking up heat detections…"
        case "aircraft_in_view": "Looking up flights…"
        case "military_bases": "Looking up military bases…"
        case "historic_sites": "Looking up historic sites…"
        case "data_sources": "Checking the sources…"
        case nil: "Writing…"
        default: "Looking it up…"
        }
    }
}

// MARK: - Composer

/// One field, a count near the limit, and Send ⇄ Stop (DESIGN.md §10.9 "Composer").
struct AskComposer: View {
    @Binding var text: String
    var limit: Int?
    var isRunning: Bool
    var isEnabled: Bool
    /// Asked here, with the text as typed, so a keystroke redraws the composer only.
    var canSend: (String) -> Bool
    var focused: FocusState<Bool>.Binding
    var send: () -> Void
    var stop: () -> Void

    var body: some View {
        HStack(alignment: .bottom, spacing: ShieldSpace.s2) {
            VStack(alignment: .trailing, spacing: ShieldSpace.s1) {
                TextField("Ask about what’s on the map", text: $text, axis: .vertical)
                    .font(ShieldFont.body)
                    .lineLimit(1...5)
                    .textFieldStyle(.plain)
                    .focused(focused)
                    .disabled(!isEnabled)
                    .submitLabel(.send)
                    .onSubmit { if canSend(text) { send() } }
                    .padding(.horizontal, ShieldSpace.s3)
                    .padding(.vertical, ShieldSpace.s2)
                    .background(Color.raised, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
                if let remaining {
                    Text("\(remaining)")
                        .font(ShieldFont.meta)
                        .foregroundStyle(remaining < 0 ? Color.danger : Color.muted)
                        .accessibilityLabel(remaining < 0 ? "\(-remaining) characters over the limit"
                                            : "\(remaining) characters left")
                }
            }
            if isRunning {
                Button(action: stop) {
                    Image(systemName: "stop.circle.fill")
                        .font(.system(size: 30))
                        .foregroundStyle(Color.ink)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Stop")
                .keyboardShortcut(".", modifiers: .command)
            } else {
                Button(action: send) {
                    Image(systemName: "arrow.up.circle.fill")
                        .font(.system(size: 30))
                        .foregroundStyle(canSend(text) ? Color.accent : Color.muted)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!canSend(text))
                .accessibilityLabel("Send")
            }
        }
        .padding(.horizontal, ShieldSpace.s4)
        .padding(.vertical, ShieldSpace.s3)
    }

    /// Shown from the last 10 % of the limit, as the server counts (code points).
    private var remaining: Int? {
        guard let limit else { return nil }
        let left = limit - text.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars.count
        return left <= max(limit / 10, 20) ? left : nil
    }
}

// MARK: - Pieces

/// A state said inside the panel: resting, unreachable, off.
private struct AskNotice: View {
    var text: String
    var action: (String, () -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            Text(text)
                .font(ShieldFont.body)
                .foregroundStyle(Color.ink)
                .fixedSize(horizontal: false, vertical: true)
            if let action {
                Button(action.0, action: action.1)
                    .font(ShieldFont.body.weight(.semibold))
                    .buttonStyle(.plain)
                    .foregroundStyle(Color.accent)
                    .frame(minHeight: 44)
            }
        }
        .padding(ShieldSpace.s3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.raised, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
    }
}

/// Asked once, before the first question goes out: what Ask sends, to whom, and Continue or Not now.
struct AskPermissionNotice: View {
    var text: String
    var agree: () -> Void
    var decline: () -> Void

    @AccessibilityFocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: ShieldSpace.s2) {
            Text(text)
                .font(ShieldFont.body)
                .foregroundStyle(Color.ink)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityFocused($focused)
            Link("Privacy", destination: AppConfig.privacyURL)
                .font(ShieldFont.meta)
                .foregroundStyle(Color.accent)
                .frame(minHeight: 44)
            HStack(spacing: ShieldSpace.s5) {
                Button("Continue", action: agree)
                    .foregroundStyle(Color.accent)
                    .frame(minHeight: 44)
                Button("Not now", action: decline)
                    .foregroundStyle(Color.muted)
                    .frame(minHeight: 44)
            }
            .font(ShieldFont.body.weight(.semibold))
            .buttonStyle(.plain)
        }
        .padding(ShieldSpace.s3)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.raised, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
        // VoiceOver goes to the notice: the question it follows did not go out.
        .onAppear { focused = true }
    }
}

/// "‹ Ask" over something Ask opened (DESIGN.md §10.9 "stacks"): back returns to the conversation.
struct AskBackBar: View {
    var back: () -> Void

    var body: some View {
        HStack {
            Button(action: back) {
                HStack(spacing: ShieldSpace.s1) {
                    Image(systemName: "chevron.left")
                    Text("Ask")
                }
                .font(ShieldFont.body.weight(.semibold))
                .foregroundStyle(Color.accent)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Back to Ask")
            Spacer()
        }
        .padding(.horizontal, ShieldSpace.s4)
        .overlay(alignment: .bottom) {
            Rectangle().fill(Color.ink.opacity(ShieldAlpha.hairline)).frame(height: 1)
        }
    }
}

/// "Filters changed · Undo", over the map (DESIGN.md §10.9).
struct FiltersChangedToast: View {
    var undo: () -> Void
    var dismiss: () -> Void

    var body: some View {
        HStack(spacing: ShieldSpace.s3) {
            Text("Filters changed")
                .font(ShieldFont.body.weight(.semibold))
                .foregroundStyle(Color.ink)
            Button("Undo", action: undo)
                .font(ShieldFont.body.weight(.semibold))
                .buttonStyle(.plain)
                .foregroundStyle(Color.accent)
                .frame(minHeight: 44)
            Button(action: dismiss) {
                Image(systemName: "xmark")
                    .font(ShieldFont.meta.weight(.semibold))
                    .foregroundStyle(Color.muted)
                    .frame(width: 28, height: 28)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Dismiss")
        }
        .padding(.leading, ShieldSpace.s3)
        .padding(.trailing, ShieldSpace.s1)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: ShieldRadius.md))
        .overlay(RoundedRectangle(cornerRadius: ShieldRadius.md).strokeBorder(Color.ink.opacity(ShieldAlpha.hairline)))
    }
}

extension AskTurn {
    /// Its citations once each, in the order given.
    var uniqueCitations: [UUID] {
        var seen = Set<UUID>()
        return citations.filter { seen.insert($0).inserted }
    }
}

extension LiveMapModel.RelatedOpening {
    var id: UUID {
        switch self {
        case .loading(let id), .failed(let id), .gone(let id): id
        }
    }
}
