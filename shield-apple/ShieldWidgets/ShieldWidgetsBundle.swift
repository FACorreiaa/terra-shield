import SwiftUI
import WidgetKit

/// Aegis Terra's widgets (docs/widgets.md). W1, Watched country, is built into Debug only until
/// the API has a host (ADR 22).
@main
struct ShieldWidgetsBundle: WidgetBundle {
    var body: some Widget {
        CountryWidget()
    }
}
