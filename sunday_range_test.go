package gronx

import (
	"testing"
	"time"
)

// A range of weekday names ending in SUN used to be rejected, because SUN was
// always 0 and MON-SUN became 1-0.
func TestWeekdayNameRangeEndingInSunday(t *testing.T) {
	monday := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)

	// due days are listed from Monday to Sunday
	for expr, want := range map[string]string{
		"0 0 * * MON-SUN":     "1111111",
		"0 0 * * fri-sun":     "0000111",
		"0 0 * * SAT-SUN":     "0000011",
		"0 0 * * 6-SUN":       "0000011",
		"0 0 * * WED,SAT-SUN": "0010011",
		"0 0 * * MON-SUN/2":   "1010101",
		"0 0 * * SUN-SUN":     "0000001",
		"0 0 * * 0-SUN":       "0000001",
		"0 0 * * SUN-TUE":     "1100001",
		"0 0 * * SUN":         "0000001",
	} {
		t.Run(expr, func(t *testing.T) {
			if !IsValid(expr) {
				t.Fatal("expected the expression to be valid")
			}

			gron, got := New(), ""
			for i := 0; i < 7; i++ {
				due, err := gron.IsDue(expr, monday.AddDate(0, 0, i))
				if err != nil {
					t.Fatal(err)
				}
				if due {
					got += "1"
				} else {
					got += "0"
				}
			}
			if got != want {
				t.Errorf("due days %s, want %s", got, want)
			}
		})
	}
}
