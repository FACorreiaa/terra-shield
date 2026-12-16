import ShieldCore
import SwiftUI

extension EnvironmentValues {
    /// Whose clock times are shown in, from Settings (`ClockZone.key`); set once at the root, so
    /// every view that writes a time redraws when the choice changes.
    @Entry var timeStyle: TimeStyle = .local()
}
