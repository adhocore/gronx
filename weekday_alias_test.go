package gronx

import (
	"testing"
	"time"
)

// 7 is an alias for Sunday in the weekday field, including when the field is a
// step: "7/2" must pick the same days as "0/2", and a range that ends at 7
// ("7-7/2") stays Sunday only.
func TestWeekdaySevenAliasInStep(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	dueDays := func(expr string) string {
		out := ""
		for d := 0; d < 14; d++ {
			ref := start.AddDate(0, 0, d)
			due, err := New().IsDue(expr, ref)
			if err != nil {
				t.Fatalf("IsDue(%q): %v", expr, err)
			}
			if due {
				out += ref.Format("Mon")
			}
		}
		return out
	}

	if got, want := dueDays("* * * * 7/2"), dueDays("* * * * 0/2"); got != want {
		t.Errorf("weekday step 7/2 is due on %q, 0/2 on %q, want the same days", got, want)
	}
	if got, want := dueDays("* * * * 7-7/2"), "SunSun"; got != want {
		t.Errorf("weekday step 7-7/2 is due on %q, want %q", got, want)
	}
}
