package gronx

import (
	"strings"
	"testing"
	"time"
)

// An invalid segment must be reported whatever the reference time is. Before,
// SegmentsDue stopped at the first segment that was not due, so the month, day,
// hour and minute segments were never range-checked when the day of week did
// not match the reference time.
func TestIsDueReportsInvalidSegmentAtAnyReferenceTime(t *testing.T) {
	sunday := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)
	monday := time.Date(2026, 3, 16, 10, 30, 0, 0, time.UTC)

	cases := []struct {
		expr string
		want string
	}{
		{"* * * 13 0", "segment#4: '13' out of bounds(1, 12)"},
		{"* * * 13 MON", "segment#4: '13' out of bounds(1, 12)"},
		{"60 * * * 0", "segment#1: '60' out of bounds(0, 59)"},
		{"* * 0 5 *", "segment#3: '0' out of bounds(1, 31)"},
		// A day-of-month / day-of-week match used to short circuit the other one.
		{"* * * 1,13 0", "segment#4: '13' out of bounds(1, 12)"},
	}

	gron := New()
	for _, c := range cases {
		for _, ref := range []time.Time{sunday, monday} {
			_, err := gron.IsDue(c.expr, ref)
			if err == nil {
				t.Errorf("IsDue(%q) at %s: expected an error, got nil", c.expr, ref.Weekday())
				continue
			}
			if err.Error() != c.want {
				t.Errorf("IsDue(%q) at %s: error %q, want %q", c.expr, ref.Weekday(), err.Error(), c.want)
			}
		}
	}
}

func TestNextTickAfterReportsInvalidSegment(t *testing.T) {
	sunday := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)

	_, err := NextTickAfter("* * * 13 1", sunday, false)
	if err == nil {
		t.Fatal("NextTickAfter with an invalid month: expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "out of bounds") {
		t.Errorf("NextTickAfter error %q, want the segment error", err.Error())
	}
}

func TestBatchDueReportsInvalidSegment(t *testing.T) {
	sundayMidnight := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	batch := New().BatchDue([]string{"* * * 13 1", "0 0 * * 0"}, sundayMidnight)
	if batch[0].Err == nil {
		t.Error("BatchDue with an invalid month: expected an error, got nil")
	}
	if batch[1].Err != nil {
		t.Errorf("BatchDue with a valid expression: unexpected error %v", batch[1].Err)
	}
	if batch[1].Due != true {
		t.Errorf("BatchDue(%q) at Sunday midnight: due = %v, want true", "0 0 * * 0", batch[1].Due)
	}
}

// Valid expressions must keep working, including the day-of-month / day-of-week
// union that skips the month day check.
func TestSegmentsDueKeepsValidExpressions(t *testing.T) {
	sunday := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		expr string
		want bool
	}{
		{"* * * * *", true},
		{"0 0 * * 0", true},
		{"0 0 * * 1", false},
		{"0 0 1 * 1", false},
		{"0 0 15 * *", true},
		{"0 0 L * *", false},
		{"* * ? * *", true},
		{"0 0 1 * *", false},
	}

	gron := New()
	for _, c := range cases {
		due, err := gron.IsDue(c.expr, sunday)
		if err != nil {
			t.Errorf("IsDue(%q): unexpected error %v", c.expr, err)
			continue
		}
		if due != c.want {
			t.Errorf("IsDue(%q) at Sunday = %v, want %v", c.expr, due, c.want)
		}
	}
}

// A range whose start and end are equal is still a range: "5-5/2" is the single
// value 5 with a step, and cron accepts it. Only an inverted range is invalid.
func TestEqualRangeWithStepIsValid(t *testing.T) {
	for _, expr := range []string{
		"5-5/2 * * * *",
		"0-0/2 * * * *",
		"* * * * 1-1/2",
	} {
		if !IsValid(expr) {
			t.Errorf("IsValid(%q) = false, want true", expr)
		}
	}

	if IsValid("5-4/2 * * * *") {
		t.Errorf(`IsValid("5-4/2 * * * *") = true, want false for an inverted range`)
	}
}
