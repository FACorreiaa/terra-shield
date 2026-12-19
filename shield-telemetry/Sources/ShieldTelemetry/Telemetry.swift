import Foundation
import PostHog
import Sentry

/// Starts crash reports (Sentry) and app-open counts (PostHog), each only when the build carries
/// its key (`TelemetrySettings`). Call once, at launch.
///
/// Neither knows who the person is. There are no accounts, nothing is identified, and nothing
/// the person types, searches, asks or looks at on the map is sent.
public enum Telemetry {
    @MainActor public static func start(_ settings: TelemetrySettings) {
        if let dsn = settings.sentryDSN { startCrashReports(dsn: dsn, environment: settings.environment) }
        if let token = settings.postHogToken {
            startUsageCounts(token: token, host: settings.postHogHost)
        }
    }

    /// Crashes, app hangs and errors only: no performance tracing, no screenshots or view
    /// hierarchy, no breadcrumbs (they would carry request URLs and screen names), and nothing
    /// about the person. Pattern: apps/aaru/aaru-ios/Aaru/CrashReporting.swift.
    private static func startCrashReports(dsn: String, environment: String) {
        SentrySDK.start { options in
            options.dsn = dsn
            options.environment = environment
            options.sendDefaultPii = false
            options.tracesSampleRate = 0
            options.enableAutoPerformanceTracing = false
            options.enableAutoBreadcrumbTracking = false
            options.enableNetworkBreadcrumbs = false
            options.enableCaptureFailedRequests = false
            #if os(iOS)
            // UIKit-only options; the Mac never attaches either.
            options.attachScreenshot = false
            options.attachViewHierarchy = false
            #endif
            options.enableAppHangTracking = true
            options.beforeSend = { event in
                event.user = nil
                event.request = nil
                event.breadcrumbs = nil
                return event
            }
        }
    }

    /// PostHog's own app lifecycle events and nothing else: "Application Installed", "Updated",
    /// "Opened" and "Backgrounded", which count how many installs use the app (LAUNCH: the
    /// strangers count). Each carries the app's version and bundle id (".beta" for TestFlight),
    /// the device model ("iPhone", "MacBook Pro"; never the name the person gave it), the OS, the
    /// language, region and time zone, and a random ID the SDK makes on the device, which a
    /// reinstall replaces. Checked against a stub on 2026-12-19 (PostHog 4.6.1).
    ///
    /// Every option that could send more is set here rather than left to a default that a
    /// future SDK may change: no screen views, no autocapture (swizzling off, which also stops
    /// push-notification hooks), no feature flags, no person profiles, no GeoIP lookup. The
    /// project drops IP addresses too (PostHog project setting "anonymize IPs").
    private static func startUsageCounts(token: String, host: URL) {
        let config = PostHogConfig(projectToken: token, host: host.absoluteString)
        config.captureApplicationLifecycleEvents = true
        config.captureScreenViews = false
        config.enableSwizzling = false
        #if os(iOS)
        config.captureElementInteractions = false
        config.captureSwiftUIElementInteractions = false
        config.capturePushNotificationSubscriptions = false
        #endif
        config.capturePushNotificationOpened = false
        config.preloadFeatureFlags = false
        config.sendFeatureFlagEvent = false
        config.personProfiles = .never
        config.setDefaultPersonProperties = false
        config.disableGeoIp = true
        PostHogSDK.shared.setup(config)
    }
}
