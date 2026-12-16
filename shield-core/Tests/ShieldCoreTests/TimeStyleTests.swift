import Foundation
import Testing
@testable import ShieldCore

/// Times on the device's clock (owner, 2026-12-16). Pinned to half-hour zones: a test that ran in
/// UTC would pass whichever way the code formatted, and this Mac is at UTC+0 all winter.
struct TimeStyleTests {
    let kolkata = TimeStyle.local(TimeZone(identifier: "Asia/Kolkata")!) // UTC+5:30
    let stJohns = TimeStyle.local(TimeZone(identifier: "America/St_Johns")!) // UTC−3:30 in December

    private func utc(_ s: String) -> Date { ISO8601DateFormatter().date(from: s)! }

    @Test func localTimesHaveNoSuffixAndUTCKeepsIt() {
        let at = utc("2026-12-01T09:32:00Z")
        #expect(Freshness.clock(at, style: kolkata) == "15:02")
        #expect(Freshness.clock(at, style: .utc) == "09:32 UTC")
        #expect(Freshness.label(at, now: at.addingTimeInterval(720), style: kolkata) == "12 min ago · 15:02")
        #expect(Freshness.label(at, now: at.addingTimeInterval(720), style: .utc) == "12 min ago · 09:32 UTC")
    }

    /// Near midnight the local day differs from UTC's: the day goes with the clock it sits beside.
    @Test func theDayIsTheClocksDay() {
        let late = utc("2026-12-01T20:00:00Z") // 01:30 on 2 Dec in Kolkata
        #expect(Freshness.dayAndClock(late, style: kolkata) == "2 Dec, 01:30")
        #expect(Freshness.dayAndClock(late, style: .utc) == "1 Dec, 20:00 UTC")
        let early = utc("2026-12-02T01:00:00Z") // 21:30 on 1 Dec in St John's
        #expect(Freshness.dayAndClock(early, style: stJohns) == "1 Dec, 21:30")
        #expect(Freshness.stamp(early, now: early.addingTimeInterval(3 * 86_400), style: stJohns)
                == "3 d ago · 1 Dec, 21:30")
        #expect(ReplayWords.time(late, style: kolkata) == "2 Dec, 01:30")
        #expect(ReplayWords.noRecordBefore(late, style: kolkata) == "No record before 2 Dec, 01:30.")
        #expect(ReplayWords.noRecord(at: early, since: late, style: stJohns)
                == "Aegis Terra has no record of 1 Dec, 21:30. It began recording on 1 Dec, 16:30.")
    }

    /// Dates without a time stay as the source gives them, whatever the clock.
    @Test func dateOnlyDaysStayInUTC() {
        #expect(HazardEvent.utcDay(utc("2026-12-01T20:00:00Z")) == "1 Dec")
    }

    @Test func theStoredChoiceIsLocalUnlessUTC() {
        #expect(ClockZone(rawValue: "utc")?.style == .utc)
        #expect(ClockZone.local.style.showsUTC == false)
        #expect(ClockZone.allCases.map(\.label) == ["Local time", "UTC"])
    }
}
