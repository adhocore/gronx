package gronx

import (
	"fmt"
	"testing"
	"time"
)

func TestBatch(t *testing.T) {
	gron := New()

	t.Run("batch no error", func(t *testing.T) {
		ref := time.Now()
		exprs := []string{"@everysecond", "* * * * * *", "*  *  *  *  *  *"}
		exprs = append(exprs, fmt.Sprintf("* %d * * * * %d", ref.Minute(), ref.Year()))
		exprs = append(exprs, fmt.Sprintf("* * * * * * %d-%d", ref.Year()-1, ref.Year()+1))

		for _, expr := range gron.BatchDue(exprs) {
			if expr.Err != nil {
				t.Errorf("%s error: %#v", expr.Expr, expr.Err)
			}
			if !expr.Due {
				t.Errorf("%s must be due", expr.Expr)
			}
		}
	})

	t.Run("batch error", func(t *testing.T) {
		exprs := []string{"* * * *", "A B C D E F"}
		ref, _ := time.Parse(FullDateFormat, "2022-02-02 02:02:02")
		for _, expr := range gron.BatchDue(exprs, ref) {
			if expr.Err == nil {
				t.Errorf("%s expected error", expr.Expr)
			}
			if expr.Due {
				t.Errorf("%s must not be due when there is error", expr.Expr)
			}
		}
	})
}

func TestBatchDueMatchesIsDueWhenDomAndDowSet(t *testing.T) {
	g := New()
	expr := "0 0 1 * 1"
	refs := []time.Time{
		time.Date(2026, 3, 16, 0, 0, 0, 0, time.UTC), // Monday, not 1st
		time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),  // 1st, Wednesday
		time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),  // 1st and Monday
	}
	for _, ref := range refs {
		due, err := g.IsDue(expr, ref)
		if err != nil {
			t.Fatalf("IsDue(%v): %v", ref, err)
		}
		b := g.BatchDue([]string{expr}, ref)[0]
		if b.Err != nil {
			t.Fatalf("BatchDue(%v): %v", ref, b.Err)
		}
		if b.Due != due {
			t.Fatalf("BatchDue/IsDue mismatch at %s: BatchDue=%v IsDue=%v",
				ref.Format("2006-01-02"), b.Due, due)
		}
	}
}

func TestBatchDueWorkdays(t *testing.T) {
	ref := time.Date(2024, time.May, 6, 0, 0, 0, 0, time.UTC) // Monday after Sunday the 5th
	exprs := []string{"0 0 *W * *", "0 0 5/3W,LW * *", "0 0 LW * *", "0 0 6,5/0W * *"}
	got := New().BatchDue(exprs, ref)
	for i, want := range []bool{true, true, false} {
		if got[i].Err != nil || got[i].Due != want {
			t.Errorf("%s: got (%v, %v), want (%v, nil)", exprs[i], got[i].Due, got[i].Err, want)
		}
	}
	if got[3].Err == nil {
		t.Errorf("%s: expected an error for the zero step", exprs[3])
	}
}

func TestBatchDueMinutePrecision(t *testing.T) {
	g := New()
	expr := "*/10 8-12 * * 1-5"
	ref, _ := time.Parse(FullDateFormat, "2026-10-01 12:10:15")
	b := g.BatchDue([]string{expr}, ref)[0]
	if b.Err != nil {
		t.Fatalf("unexpected error: %v", b.Err)
	}
	if !b.Due {
		t.Fatalf("expected Due=true for %s at %v", expr, ref)
	}
}

func TestBatchDueCacheKeepsPrecision(t *testing.T) {
	g := New()
	ref, _ := time.Parse(FullDateFormat, "2026-10-01 12:10:15")
	// "* * * * *" and "0 * * * * *" have the same segments once the second is
	// prepended, but only the 5-part one ignores seconds.
	for _, exprs := range [][]string{
		{"* * * * *", "0 * * * * *"},
		{"0 * * * * *", "* * * * *"},
		{"10 12 * * * 2026", "0 10 12 * * * 2026"},
	} {
		for _, b := range g.BatchDue(exprs, ref) {
			due, err := New().IsDue(b.Expr, ref)
			if err != nil || b.Err != nil {
				t.Fatalf("%s: unexpected error: %v, %v", b.Expr, err, b.Err)
			}
			if b.Due != due {
				t.Errorf("BatchDue(%q) of %q: expected Due=%v, got %v", b.Expr, exprs, due, b.Due)
			}
		}
	}
}
