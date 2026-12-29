package gronx

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPrevTick(t *testing.T) {
	exp := "* * * * * *"
	t.Run("prev tick "+exp, func(t *testing.T) {
		ref, _ := time.Parse(FullDateFormat, "2020-02-02 02:02:02")
		prev, _ := PrevTickBefore(exp, ref, true)
		if prev.Format(FullDateFormat) != "2020-02-02 02:02:02" {
			t.Errorf("[incl] expected %v, got %v", ref, prev)
		}

		expect := time.Now().Add(-time.Second).Format(FullDateFormat)
		prev, _ = PrevTick(exp, false)
		if expect != prev.Format(FullDateFormat) {
			t.Errorf("expected %v, got %v", expect, prev)
		}
	})

	t.Run("prev tick excl "+exp, func(t *testing.T) {
		ref, _ := time.Parse(FullDateFormat, "2020-02-02 02:02:02")
		prev, _ := PrevTickBefore(exp, ref, false)
		if prev.Format(FullDateFormat) != "2020-02-02 02:02:01" {
			t.Errorf("[excl] expected %v, got %v", ref, prev)
		}
	})
}

func TestPrevTickBefore(t *testing.T) {
	t.Run("prev tick before", func(t *testing.T) {
		t.Run("seconds precision", func(t *testing.T) {
			ref, _ := time.Parse(FullDateFormat, "2020-02-02 02:02:02")
			next, _ := NextTickAfter("*/5 * * * * *", ref, false)
			prev, _ := PrevTickBefore("*/5 * * * * *", next, false)
			if prev.Format(FullDateFormat) != "2020-02-02 02:02:00" {
				t.Errorf("next > prev should be %s, got %s", "2020-02-02 02:02:00", prev)
			}
		})

		for i, test := range testcases() {
			t.Run(fmt.Sprintf("prev tick #%d: %s", i, test.Expr), func(t *testing.T) {
				ref, _ := time.Parse(FullDateFormat, test.Ref)
				next1, err := NextTickAfter(test.Expr, ref, false)
				if err != nil {
					return
				}

				prev1, err := PrevTickBefore(test.Expr, next1, true)
				if err != nil {
					if strings.HasPrefix(err.Error(), "unreachable year") {
						return
					}
					t.Errorf("%v", err)
				}

				if next1.Format(FullDateFormat) != prev1.Format(FullDateFormat) {
					t.Errorf("next->prev expect %s, got %s", next1, prev1)
				}

				next2, _ := NextTickAfter(test.Expr, next1, false)
				prev2, err := PrevTickBefore(test.Expr, next2, false)
				if err != nil {
					if strings.HasPrefix(err.Error(), "unreachable year") {
						return
					}
					t.Errorf("%s", err)
				}

				if next1.Format(FullDateFormat) != prev2.Format(FullDateFormat) {
					t.Errorf("next->next->prev expect %s, got %s", next1, prev2)
				}
			})
		}
	})
}

// Some zones change clocks at midnight, so a day can start at 01:00. Stepping back
// a day or a month used to skip that day, or the last hour of the day before.
func TestPrevTickBeforeMidnightDST(t *testing.T) {
	for _, test := range []struct {
		zone, expr, ref string
		expected        time.Time
	}{
		// 2023-10-01 00:00 does not exist in Asuncion (clocks go to 01:00)
		{"America/Asuncion", "0 12 1 * *", "2023-10-02 00:30:00", time.Date(2023, 10, 1, 15, 0, 0, 0, time.UTC)},
		{"America/Asuncion", "30 23 * 9 *", "2023-10-15 12:00:00", time.Date(2023, 10, 1, 3, 30, 0, 0, time.UTC)},
	} {
		t.Run(test.zone+" "+test.expr, func(t *testing.T) {
			location, err := time.LoadLocation(test.zone)
			if err != nil {
				t.Fatal(err)
			}
			ref, _ := time.ParseInLocation(FullDateFormat, test.ref, location)
			prev, err := PrevTickBefore(test.expr, ref, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !prev.Equal(test.expected) {
				t.Fatalf("expected %s, got %s", test.expected.In(location), prev)
			}
		})
	}
}

func TestPrevTickBeforeNoPastTickWhenRefIsDue(t *testing.T) {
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
			name: "first year of range at exact due time",
			expr: "0 0 1 1 * 2025-2027",
			ref:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "first year of step at exact due time",
			expr: "0 0 1 1 * 2025/2",
			ref:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "seconds precision at exact due time",
			expr: "0 0 0 1 1 * 2025-2027",
			ref:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PrevTickBefore(tc.expr, tc.ref, false)
			if err == nil {
				t.Fatalf("expected error when no past tick exists, got %v (err=nil)", got)
			}
		})
	}
}

func TestPrevTickBeforeDST(t *testing.T) {
	tests := []struct {
		name     string
		zone     string
		expr     string
		refUTC   time.Time
		expected time.Time
	}{
		{
			// Europe/Berlin 2024-10-27: 02:59:59 CEST (+02:00) -> 02:00:00 CET (+01:00)
			name:     "Berlin daily across fall-back",
			zone:     "Europe/Berlin",
			expr:     "0 12 * * *",
			refUTC:   time.Date(2024, 10, 27, 9, 0, 0, 0, time.UTC),  // 10:00 CET
			expected: time.Date(2024, 10, 26, 10, 0, 0, 0, time.UTC), // 12:00 CEST
		},
		{
			name:     "Berlin midnight across fall-back late in day",
			zone:     "Europe/Berlin",
			expr:     "0 0 * * *",
			refUTC:   time.Date(2024, 10, 27, 22, 30, 0, 0, time.UTC), // 23:30 CET
			expected: time.Date(2024, 10, 26, 22, 0, 0, 0, time.UTC),  // 00:00 CEST
		},
		{
			name:     "Berlin minute step from second copy does not jump into future",
			zone:     "Europe/Berlin",
			expr:     "55 * * * *",
			refUTC:   time.Date(2024, 10, 27, 1, 10, 0, 0, time.UTC), // 02:10 CET
			expected: time.Date(2024, 10, 27, 0, 55, 0, 0, time.UTC), // 02:55 CEST
		},
		{
			name:     "Berlin minute step from first copy does not jump into future",
			zone:     "Europe/Berlin",
			expr:     "55 * * * *",
			refUTC:   time.Date(2024, 10, 27, 0, 10, 0, 0, time.UTC),  // 02:10 CEST
			expected: time.Date(2024, 10, 26, 23, 55, 0, 0, time.UTC), // 01:55 CEST
		},
		{
			name:     "Berlin hourly from exact start of second copy",
			zone:     "Europe/Berlin",
			expr:     "0 * * * *",
			refUTC:   time.Date(2024, 10, 27, 1, 0, 0, 0, time.UTC), // 02:00 CET
			expected: time.Date(2024, 10, 27, 0, 0, 0, 0, time.UTC), // 02:00 CEST
		},
		{
			// Europe/London 2024-10-27: 01:59:59 BST (+01:00) -> 01:00:00 GMT (+00:00)
			name:     "London daily across fall-back",
			zone:     "Europe/London",
			expr:     "0 12 * * *",
			refUTC:   time.Date(2024, 10, 27, 10, 0, 0, 0, time.UTC), // 10:00 GMT
			expected: time.Date(2024, 10, 26, 11, 0, 0, 0, time.UTC), // 12:00 BST
		},
		{
			// America/New_York 2024-11-03: 01:59:59 EDT (-04:00) -> 01:00:00 EST (-05:00)
			name:     "New York keeps second copy of repeated hour",
			zone:     "America/New_York",
			expr:     "20 1 * * *",
			refUTC:   time.Date(2024, 11, 3, 7, 10, 0, 0, time.UTC), // 02:10 EST
			expected: time.Date(2024, 11, 3, 6, 20, 0, 0, time.UTC), // 01:20 EST
		},
		{
			name:     "New York hourly from exact start of second copy",
			zone:     "America/New_York",
			expr:     "0 * * * *",
			refUTC:   time.Date(2024, 11, 3, 6, 0, 0, 0, time.UTC), // 01:00 EST
			expected: time.Date(2024, 11, 3, 5, 0, 0, 0, time.UTC), // 01:00 EDT
		},
		{
			// Australia/Sydney 2025-04-06: 02:59:59 AEDT (+11:00) -> 02:00:00 AEST (+10:00)
			name:     "Sydney daily across fall-back",
			zone:     "Australia/Sydney",
			expr:     "0 12 * * *",
			refUTC:   time.Date(2025, 4, 5, 18, 0, 0, 0, time.UTC), // 2025-04-06 04:00 AEST
			expected: time.Date(2025, 4, 5, 1, 0, 0, 0, time.UTC),  // 2025-04-05 12:00 AEDT
		},
		{
			// Australia/Lord_Howe 2026-04-05: 01:59:59 +11:00 -> 01:30:00 +10:30 (30m shift)
			name:     "Lord Howe daily across 30m fall-back",
			zone:     "Australia/Lord_Howe",
			expr:     "0 12 * * *",
			refUTC:   time.Date(2026, 4, 4, 23, 30, 0, 0, time.UTC), // 2026-04-05 10:00 +10:30
			expected: time.Date(2026, 4, 4, 1, 0, 0, 0, time.UTC),   // 2026-04-04 12:00 +11:00
		},
		{
			// Australia/Lord_Howe 2026-10-04: 01:59:59 +10:30 -> 02:30:00 +11:00 (30m gap)
			name:     "Lord Howe keeps tick before 30m spring-forward gap",
			zone:     "Australia/Lord_Howe",
			expr:     "45 1 * * *",
			refUTC:   time.Date(2026, 10, 3, 16, 10, 0, 0, time.UTC), // 2026-10-04 03:10 +11:00
			expected: time.Date(2026, 10, 3, 15, 15, 0, 0, time.UTC), // 2026-10-04 01:45 +10:30
		},
		{
			// Pacific/Chatham 2026-04-05: 03:44:59 +13:45 -> 02:45:00 +12:45
			name:     "Chatham keeps tick inside repeated hour at :45 fall-back",
			zone:     "Pacific/Chatham",
			expr:     "30 3 * * *",
			refUTC:   time.Date(2026, 4, 4, 14, 10, 0, 0, time.UTC), // 2026-04-05 02:55 +12:45
			expected: time.Date(2026, 4, 4, 13, 45, 0, 0, time.UTC), // 2026-04-05 03:30 +13:45
		},
		{
			// Pacific/Chatham 2026-09-27: 02:44:59 +12:45 -> 03:45:00 +13:45
			name:     "Chatham keeps tick before :45 spring-forward gap",
			zone:     "Pacific/Chatham",
			expr:     "30 2 * * *",
			refUTC:   time.Date(2026, 9, 26, 18, 0, 0, 0, time.UTC),  // 2026-09-27 07:45 +13:45
			expected: time.Date(2026, 9, 26, 13, 45, 0, 0, time.UTC), // 2026-09-27 02:30 +12:45
		},
	}

	gron := New()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatalf("load location %s: %v", tc.zone, err)
			}
			ref := tc.refUTC.In(loc)
			want := tc.expected.In(loc)

			got, err := PrevTickBefore(tc.expr, ref, false)
			if err != nil {
				t.Fatalf("PrevTickBefore(%q, %s): unexpected error: %v", tc.expr, ref, err)
			}
			if !got.Equal(want) {
				t.Fatalf("PrevTickBefore(%q, %s) = %s, want %s", tc.expr, ref, got, want)
			}
			if !got.Before(ref) {
				t.Fatalf("PrevTickBefore(%q, %s) = %s is not before ref", tc.expr, ref, got)
			}
			if due, err := gron.IsDue(tc.expr, got); err != nil || !due {
				t.Fatalf("IsDue(%q, %s) = (%v, %v), want (true, nil)", tc.expr, got, due, err)
			}
		})
	}
}
