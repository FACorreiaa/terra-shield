package com.fernandocorreia.shield.feature.monitor.state

import com.fernandocorreia.shield.core.model.EventDetail
import com.fernandocorreia.shield.core.model.HazardEvent
import com.fernandocorreia.shield.core.model.LoadFailure
import com.fernandocorreia.shield.core.model.Outcome
import com.fernandocorreia.shield.core.model.RelatedEvent
import java.util.UUID

/** What the panel shows. A sheet and a column can both show each of them. */
internal sealed interface Panel {
    data object Events : Panel

    data class Area(val area: ClusterAreaState) : Panel

    data class Detail(
        val id: UUID,
        val detail: DetailState,
        /** Another source's report that was tapped here. */
        val opening: RelatedOpening?,
        /** It was opened from a link: TalkBack goes to its title, because the row it was on is gone. */
        val focusTitle: Boolean,
    ) : Panel
}

/** The selected event, and what its page can say about it. */
internal sealed interface DetailState {
    val event: HazardEvent

    data class Loading(override val event: HazardEvent) : DetailState

    data class Loaded(val detail: EventDetail) : DetailState {
        override val event: HazardEvent
            get() = detail.event
    }

    /** Its source no longer publishes it: this is how it was last seen. Other reports of it may still be published. */
    data class Gone(override val event: HazardEvent, val related: List<RelatedEvent>) : DetailState

    /** The first load failed. A failed refresh keeps what is shown. */
    data class Failed(override val event: HazardEvent, val failure: LoadFailure) : DetailState
}

/** Another source's report on its way, or why it didn't open. */
internal data class RelatedOpening(val id: UUID, val outcome: Outcome) {
    enum class Outcome {
        Loading,
        Failed,
        /** Its source no longer publishes it. */
        Gone,
    }
}

/** The same state with the event as it is now. One that is gone stays so until the server says otherwise. */
internal fun DetailState.with(event: HazardEvent): DetailState =
    when (this) {
        is DetailState.Loading -> copy(event = event)
        is DetailState.Loaded -> copy(detail = detail.copy(event = event))
        is DetailState.Failed -> copy(event = event)
        is DetailState.Gone -> this
    }

internal fun DetailState.gone(): DetailState.Gone =
    when (this) {
        is DetailState.Gone -> this
        is DetailState.Loaded -> DetailState.Gone(event, detail.related)
        is DetailState.Loading,
        is DetailState.Failed -> DetailState.Gone(event, emptyList())
    }

internal fun DetailState.after(answer: Outcome<EventDetail?>): DetailState =
    when (answer) {
        is Outcome.Ok -> answer.value?.let(DetailState::Loaded) ?: gone()
        is Outcome.Failed ->
            when (this) {
                is DetailState.Loaded,
                is DetailState.Gone -> this
                is DetailState.Loading,
                is DetailState.Failed -> DetailState.Failed(event, answer.failure)
            }
    }
