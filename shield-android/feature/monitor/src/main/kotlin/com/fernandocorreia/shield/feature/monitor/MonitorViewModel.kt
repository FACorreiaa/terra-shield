package com.fernandocorreia.shield.feature.monitor

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.fernandocorreia.shield.core.data.EventRepository
import com.fernandocorreia.shield.feature.monitor.state.MonitorAction
import com.fernandocorreia.shield.feature.monitor.state.MonitorModel
import com.fernandocorreia.shield.feature.monitor.state.MonitorState
import dagger.hilt.android.lifecycle.HiltViewModel
import java.time.Clock
import javax.inject.Inject
import kotlin.random.Random
import kotlinx.coroutines.flow.StateFlow

/** Keeps the monitor's model while the activity is made again. */
@HiltViewModel
class MonitorViewModel @Inject constructor(repository: EventRepository, clock: Clock) : ViewModel() {
    private val model = MonitorModel(repository, viewModelScope, clock::instant, Random.Default)

    internal val state: StateFlow<MonitorState> = model.state

    internal fun onAction(action: MonitorAction) = model.onAction(action)

    internal fun setVisible(visible: Boolean) = model.setVisible(visible)
}
