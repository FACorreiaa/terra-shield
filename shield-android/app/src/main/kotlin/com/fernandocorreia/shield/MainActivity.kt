package com.fernandocorreia.shield

import android.graphics.Color
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.ui.graphics.toArgb
import com.fernandocorreia.shield.core.designsystem.ShieldColors
import com.fernandocorreia.shield.core.designsystem.ShieldTheme
import com.fernandocorreia.shield.core.map.MapSurface
import com.fernandocorreia.shield.feature.monitor.MonitorScreen
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    @Inject lateinit var map: MapSurface

    override fun onCreate(savedInstanceState: Bundle?) {
        // The app is dark whatever the phone's theme, so the bars' icons are always light. Android 9 has only buttons
        // down there, no gesture handle, so its bar gets a colour of its own.
        val below =
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) ShieldColors.canvas.toArgb() else Color.TRANSPARENT
        enableEdgeToEdge(SystemBarStyle.dark(Color.TRANSPARENT), SystemBarStyle.dark(below))
        super.onCreate(savedInstanceState)
        setContent { ShieldTheme { MonitorScreen(map) } }
    }
}
