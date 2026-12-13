package gronx

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestNextTick(t *testing.T) {
	exp := "* * * * * *"
	t.Run("next tick incl "+exp, func(t *testing.T) {
		now := time.Now().Format(FullDateFormat)
		next, _ := NextTick(exp, true)
		tick := next.Format(FullDateFormat)
		if now != tick {
			t.Errorf("expected %v, got %v", now, tick)
		}
	})
	t.Run("next tick excl "+exp, func(t *testing.T) {
		expect := time.Now().Add(time.Second).Format(FullDateFormat)
		next, _ := NextTick(exp, false)
		tick := next.Format(FullDateFormat)
		if expect != tick {
			t.Errorf("expected %v, got %v", expect, tick)
		}
	})
}

func TestNextTickAfter(t *testing.T) {
	t.Run("next run after", func(t *testing.T) {
		t.Run("seconds precision", func(t *testing.T) {
			ref, _ := time.Parse(FullDateFormat, "2020-02-02 02:02:02")
			next, _ := NextTickAfter("*/5 * * * * *", ref, false)
			if next.Format(FullDateFormat) != "2020-02-02 02:02:05" {
				t.Errorf("2020-02-02 02:02:02 next tick should be 2020-02-02 02:02:05")
			}
		})

		t.Run("day of month skips months without that day", func(t *testing.T) {
			// After Jan 31 the next 31st is Mar 31, not an overflow of February.
			ref, _ := time.Parse(FullDateFormat, "2021-01-31 00:00:00")
			next, err := NextTickAfter("0 0 31 * *", ref, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := next.Format("2006-01-02"); got != "2021-03-31" {
				t.Errorf("next 31st after 2021-01-31 should be 2021-03-31, got %s", got)
			}
		})

		t.Run("weekday step range ending in 7 matches Sunday", func(t *testing.T) {
			// 4-7/3 in the weekday field is {Thu, Sun}. 7 is an alias for Sunday,
			// whose time.Weekday() value is 0, so Sun 2032-05-02 must not be skipped.
			ref, _ := time.Parse(FullDateFormat, "2032-05-01 00:00:00")
			next, err := NextTickAfter("0 0 * * 4-7/3", ref, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := next.Format("2006-01-02"); got != "2032-05-02" {
				t.Errorf("next 4-7/3 weekday after 2032-05-01 should be Sun 2032-05-02, got %s", got)
			}
		})

		t.Run("weekday step without range end runs to 7 and matches Sunday", func(t *testing.T) {
			// 1/2 in the weekday field is 1-7/2, {Mon, Wed, Fri, Sun}, the same way
			// 5/20 in the minute field is 5-59/20. Sun 2032-05-02 must not be skipped.
			ref, _ := time.Parse(FullDateFormat, "2032-05-01 00:00:00")
			for expr, want := range map[string]string{
				"0 0 * * 1/2": "2032-05-02",
				"0 0 * * 3/2": "2032-05-02",
				"0 0 * * 1/6": "2032-05-02",
				"0 0 * * 2/2": "2032-05-04",
				"0 0 * * 7/3": "2032-05-02",
			} {
				next, err := NextTickAfter(expr, ref, false)
				if err != nil {
					t.Fatalf("%s: unexpected error: %v", expr, err)
				}
				if got := next.Format("2006-01-02"); got != want {
					t.Errorf("next %s after 2032-05-01 should be %s, got %s", expr, want, got)
				}
			}
		})

		for i, test := range testcases() {
			t.Run(fmt.Sprintf("next run after incl #%d: %s", i, test.Expr), func(t *testing.T) {
				ref, _ := time.Parse(FullDateFormat, test.Ref)
				if next, err := NextTickAfter(test.Expr, ref, true); err == nil {
					actual := next.Format(FullDateFormat)
					if test.Expect != (test.Ref == actual) {
						t.Errorf("[incl] expected %v, got %v", test.Ref, actual)
					}
				}
			})
		}

		gron := New()
		for i, test := range testcases() {
			t.Run(fmt.Sprintf("next run after excl #%d: %s", i, test.Expr), func(t *testing.T) {
				ref, _ := time.Parse(FullDateFormat, test.Ref)
				next, err := NextTickAfter(test.Expr, ref, false)
				if err == nil {
					expect := test.Next
					if expect == "" {
						expect = test.Ref
					}
					actual := next.Format(FullDateFormat)
					if due, _ := gron.IsDue(test.Expr, next); !due {
						t.Errorf("[%s][%s] should be due on %v", test.Expr, test.Ref, next.Format(FullDateFormat))
					}
					if expect != actual {
						t.Errorf("[%s][%s] expected %v, got %v", test.Expr, test.Ref, expect, actual)
					}
				} else {
					fmt.Println(test.Expr+" failed", err)
				}
			})
		}
	})
}

func TestIsUnreachableYearPrevTickBefore(t *testing.T) {
	now := time.Date(2024, time.November, 8, 22, 18, 16, 0, time.UTC)
	tests := []struct {
		name         string
		cronExpr     string
		expectedTime time.Time
		expectError  bool
	}{
		{
			// https://github.com/adhocore/gronx/issues/51
			name:         "Current Year - Previous Tick",
			cronExpr:     "30 15 4 11 * 2024",
			expectedTime: time.Date(2024, time.November, 4, 15, 30, 0, 0, time.UTC),
			expectError:  false,
		},
		{
			name:         "Next Year - Previous Tick (Unreachable Year)",
			cronExpr:     "30 15 4 11 * 2025",
			expectedTime: time.Time{}, // Error expected
			expectError:  true,
		},
		{
			name:         "Previous Year - Previous Tick",
			cronExpr:     "30 15 4 11 * 2023",
			expectedTime: time.Date(2023, time.November, 4, 15, 30, 0, 0, time.UTC),
			expectError:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actualTime, err := PrevTickBefore(tc.cronExpr, now, true)
			if tc.expectError {
				if err == nil || !strings.Contains(err.Error(), "unreachable year segment") {
					t.Errorf("expected unreachable year error, got: %v", err)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				} else if !actualTime.Equal(tc.expectedTime) {
					t.Errorf("expected previous tick to be %v, got %v", tc.expectedTime, actualTime)
				}
			}
		})
	}
}

func TestIsUnreachableYearNextTickAfter(t *testing.T) {
	now := time.Date(2024, time.November, 8, 22, 18, 16, 0, time.UTC)
	tests := []struct {
		name         string
		cronExpr     string
		expectedTime time.Time
		expectError  bool
	}{
		{
			// https://github.com/adhocore/gronx/issues/53
			name:         "Current Year - Next Tick",
			cronExpr:     "30 15 31 12 * 2024",
			expectedTime: time.Date(2024, time.December, 31, 15, 30, 0, 0, time.UTC),
			expectError:  false,
		},
		{
			name:         "Next Year - Next Tick",
			cronExpr:     "30 15 31 12 * 2025",
			expectedTime: time.Date(2025, time.December, 31, 15, 30, 0, 0, time.UTC),
			expectError:  false,
		},
		{
			name:         "Previous Year - Next Tick (Unreachable Year)",
			cronExpr:     "30 15 31 12 * 2023",
			expectedTime: time.Time{}, // Error expected
			expectError:  true,
		},
		{
			name:         "Open-ended year step starting before the reference year",
			cronExpr:     "0 0 0 1 1 * 2022/2",
			expectedTime: time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:        "Bounded year step ending before the reference year",
			cronExpr:    "0 0 0 1 1 * 2020-2022/2",
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actualTime, err := NextTickAfter(tc.cronExpr, now, false)
			if tc.expectError {
				if err == nil || !strings.Contains(err.Error(), "unreachable year segment") {
					t.Errorf("expected unreachable year error, got: %v", err)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				} else if !actualTime.Equal(tc.expectedTime) {
					t.Errorf("expected next tick to be %v, got %v", tc.expectedTime, actualTime)
				}
			}
		})
	}
}

// https://github.com/adhocore/gronx/issues/50
func TestNextTickAfterDSTFallBack(t *testing.T) {
	et, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}

	tests := []struct {
		name         string
		cronExpr     string
		ref          time.Time
		expectedTime time.Time
	}{
		{
			name:         "every 8h, ambiguous hour skipped by schedule",
			cronExpr:     "0 */8 * * *",
			ref:          time.Date(2024, time.November, 3, 0, 30, 0, 0, et),
			expectedTime: time.Date(2024, time.November, 3, 8, 0, 0, 0, et),
		},
		{
			name:         "daily 12:10 across fall-back",
			cronExpr:     "10 12 * * *",
			ref:          time.Date(2024, time.November, 2, 19, 39, 33, 0, et),
			expectedTime: time.Date(2024, time.November, 3, 12, 10, 0, 0, et),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actualTime, err := NextTickAfter(tc.cronExpr, tc.ref, false)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			} else if !actualTime.Equal(tc.expectedTime) {
				t.Errorf("expected next tick to be %v, got %v", tc.expectedTime, actualTime)
			}
		})
	}
}

func TestNextTickAfterRechecksFieldsAcrossDST(t *testing.T) {
	for _, test := range []struct {
		zone     string
		saturday string
	}{
		{"America/Chicago", "2026-03-07"},
		{"America/Chicago", "2026-10-31"},
		{"America/New_York", "2026-03-07"},
		{"America/New_York", "2026-10-31"},
		{"Europe/Amsterdam", "2026-03-28"},
		{"Europe/Amsterdam", "2026-10-24"},
	} {
		t.Run(test.zone+"/"+test.saturday, func(t *testing.T) {
			location, err := time.LoadLocation(test.zone)
			if err != nil {
				t.Fatal(err)
			}
			start, err := time.ParseInLocation(FullDateFormat, test.saturday+" 02:00:00", location)
			if err != nil {
				t.Fatal(err)
			}
			const expr = "0 2 * * 6"
			next, err := NextTickAfter(expr, start, false)
			if err != nil {
				t.Fatal(err)
			}
			expected := start.AddDate(0, 0, 7)
			if !next.Equal(expected) {
				t.Fatalf("expected %s, got %s", expected, next)
			}
			due, err := New().IsDue(expr, next)
			if err != nil || !due {
				t.Fatalf("next tick does not satisfy the expression: %s, %v", next, err)
			}
		})
	}
}

// Some zones change clocks at midnight, so a day can start at 01:00. The day
// and month steps used to land on 23:00 of the day before and never get past it.
func TestNextTickAfterSkippedMidnight(t *testing.T) {
	for _, test := range []struct {
		zone, expr, ref, expected string
	}{
		// 2022-09-11 00:00 does not exist in Santiago (clocks go to 01:00)
		{"America/Santiago", "0 2 12 * *", "2022-09-10 14:50:00", "2022-09-12 02:00:00"},
		{"America/Santiago", "0 2 * * 1", "2022-09-10 14:50:00", "2022-09-12 02:00:00"},
		{"America/Santiago", "0 2 11 * *", "2022-09-10 14:50:00", "2022-09-11 02:00:00"},
		// 2023-10-01 00:00 does not exist in Asuncion
		{"America/Asuncion", "0 2 1 * *", "2023-09-15 14:50:00", "2023-10-01 02:00:00"},
		{"America/Asuncion", "0 2 * 10 *", "2023-09-15 14:50:00", "2023-10-01 02:00:00"},
	} {
		t.Run(test.zone+" "+test.expr, func(t *testing.T) {
			location, err := time.LoadLocation(test.zone)
			if err != nil {
				t.Fatal(err)
			}
			ref, _ := time.ParseInLocation(FullDateFormat, test.ref, location)
			expected, _ := time.ParseInLocation(FullDateFormat, test.expected, location)
			next, err := NextTickAfter(test.expr, ref, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !next.Equal(expected) {
				t.Fatalf("expected %s, got %s", expected, next)
			}
		})
	}
}

// The minute and hour steps used to rebuild the wall clock time with time.Date.
// When clocks go back an hour repeats, and in zones like Europe/Berlin
// time.Date gives the later one, so the next tick came an hour late. A whole
// hour step also jumped over 02:30-02:59 when Lord Howe moves clocks 30 minutes.
func TestNextTickAfterClockChange(t *testing.T) {
	for _, test := range []struct {
		zone, expr, ref, expected string
	}{
		// Berlin 2026-10-25: 03:00 CEST becomes 02:00 CET
		{"Europe/Berlin", "0 * * * *", "2026-10-25T01:30:00+02:00", "2026-10-25T02:00:00+02:00"},
		{"Europe/Berlin", "30 2 * * *", "2026-10-24T12:00:00+02:00", "2026-10-25T02:30:00+02:00"},
		{"Europe/Berlin", "*/15 * * * *", "2026-10-25T02:50:00+02:00", "2026-10-25T02:00:00+01:00"},
		// from the first 02:00, the repeated 02:00 is an hour later
		{"Europe/Berlin", "0 * * * *", "2026-10-25T02:00:00+02:00", "2026-10-25T02:00:00+01:00"},
		// London 2026-10-25: 02:00 BST becomes 01:00 GMT
		{"Europe/London", "30 1 * * *", "2026-10-24T12:00:00+01:00", "2026-10-25T01:30:00+01:00"},
		{"Europe/London", "0 * * * *", "2026-10-25T01:00:00+01:00", "2026-10-25T01:00:00+00:00"},
		// Lord Howe 2026-10-04: 02:00 +10:30 becomes 02:30 +11:00, so 02:30 still exists
		{"Australia/Lord_Howe", "30 2 * * *", "2026-10-04T01:45:00+10:30", "2026-10-04T02:30:00+11:00"},
		// Chatham 2026-09-27: 02:45 +12:45 becomes 03:45 +13:45, in the middle of an hour
		{"Pacific/Chatham", "50 3 * * *", "2026-09-27T02:10:00+12:45", "2026-09-27T03:50:00+13:45"},
		// Chatham 2026-04-05: 03:45 +13:45 becomes 02:45 +12:45
		{"Pacific/Chatham", "* 2 * * *", "2026-04-05T03:01:00+13:45", "2026-04-05T02:45:00+12:45"},
	} {
		t.Run(test.zone+" "+test.expr, func(t *testing.T) {
			location, err := time.LoadLocation(test.zone)
			if err != nil {
				t.Fatal(err)
			}
			ref, _ := time.Parse(time.RFC3339, test.ref)
			expected, _ := time.Parse(time.RFC3339, test.expected)
			next, err := NextTickAfter(test.expr, ref.In(location), false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !next.Equal(expected) {
				t.Fatalf("expected %s, got %s", expected.In(location), next)
			}
		})
	}
}

func TestNextTickAfterNoFutureTickWhenRefIsDue(t *testing.T) {
	tests := []struct {
		name string
		expr string
		ref  time.Time
	}{
		{
			name: "single year at exact due time",
			expr: "0 0 1 1 * 2025",
			ref:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "single year with seconds precision at exact due time",
			expr: "0 0 0 1 1 * 2025",
			ref:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "single year within due minute",
			expr: "0 0 1 1 * 2025",
			ref:  time.Date(2025, 1, 1, 0, 0, 30, 0, time.UTC),
		},
		{
			name: "last year of range at exact due time",
			expr: "0 0 1 1 * 2020-2024,2026-2028",
			ref:  time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NextTickAfter(tc.expr, tc.ref, false)
			if err == nil {
				t.Fatalf("expected error when no future tick exists, got %v (err=nil)", got)
			}
		})
	}
}
