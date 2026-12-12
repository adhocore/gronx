package gronx

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type Case struct {
	Expr   string `json:"expr"`
	Ref    string `json:"ref"`
	Expect bool   `json:"expect"`
	Next   string `json:"next"`
}

func (test Case) run(t *testing.T, gron *Gronx) (bool, error) {
	if test.Ref == "" {
		return gron.IsDue(test.Expr)
	}

	ref, err := time.Parse(FullDateFormat, test.Ref)
	if err != nil {
		t.Errorf("can't parse date: %s", test.Ref)
		t.Fail()
	}

	return gron.IsDue(test.Expr, ref)
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"*   *  *\t*\n*":        "* * * * *",
		"* * * * * 2021":        "* * * * * 2021",
		"@hourly":               "0 * * * *",
		"0 0 JAN,feb * sun,MON": "0 0 1,2 * 0,1",
	}

	for expr, expect := range tests {
		t.Run("normalize "+expr, func(t *testing.T) {
			actual := strings.Join(normalize(expr), " ")

			if expect != actual {
				t.Errorf("expected %v, got %v", expect, actual)
			}
		})
	}
}

func TestIsValid(t *testing.T) {
	gron := New()

	t.Run("is valid", func(t *testing.T) {
		if !gron.IsValid("5,10-20/4,55 * * * *") {
			t.Errorf("expected true, got false")
		}
		if !gron.IsValid("00 * * * *") {
			t.Errorf("expected true, got false")
		}
		if !gron.IsValid("* 00 * * *") {
			t.Errorf("expected true, got false")
		}
		if !gron.IsValid("* * * * 7#1") {
			t.Errorf("expected true, got false")
		}
		if !gron.IsValid("* * 31W * *") {
			t.Errorf("expected true, got false")
		}
		if expr := "* * * * *"; IsValid(expr) != gron.IsValid(expr) {
			t.Error("IsValid func and method must return same")
		}
	})

	t.Run("is not valid", func(t *testing.T) {
		if gron.IsValid("A-B * * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("60 * * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* 30 * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * 99 * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * 13 *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * * 8") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * * 8#1") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * * 8L") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * * 1#6") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * 32W * *") {
			t.Errorf("expected false, got true")
		}

		if gron.IsValid("60-65 * * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* 24-28/2 * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("* * * *") {
			t.Errorf("expected false, got true")
		}
		if gron.IsValid("0-0/-005 * * * *") {
			t.Errorf("expected true, got false")
		}
	})

	t.Run("step and range bounds", func(t *testing.T) {
		valid := []string{
			"0/5 * * * *",
			"5/20 * * * *",
			"* 0/2 * * *",
			"* * 1/5 * *",
			"* * * 1/3 *",
			"* * * * 0/2",
			"* * * * 7/2",
			"0 0 * * * * 0/5",
		}
		for _, expr := range valid {
			if !gron.IsValid(expr) {
				t.Errorf("%s: expected true, got false", expr)
			}
		}

		invalid := []string{
			// step start above the field maximum
			"70/5 * * * *",
			"* 24/2 * * *",
			"* * 32/2 * *",
			"* * * 13/2 *",
			"* * * * 9/2",
			// 0/ start below the field minimum, same as a plain 0
			"0 0 0/5 * *",
			"* * * 0/2 *",
			// more than one dash in a range
			"1-3-5 * * * *",
			"1-3-5/2 * * * *",
		}
		for _, expr := range invalid {
			if gron.IsValid(expr) {
				t.Errorf("%s: expected false, got true", expr)
			}
		}
	})

	t.Run("sensitivity to reference time", func(t *testing.T) {
		originalRef := checker.ref
		defer func() { checker.ref = originalRef }()

		expr := "*/15, * * * *"
		moments := []time.Time{
			time.Date(2025, 4, 29, 12, 13, 0, 0, time.UTC),
			time.Date(2025, 4, 29, 12, 14, 0, 0, time.UTC),
			time.Date(2025, 4, 29, 12, 15, 0, 0, time.UTC),
			time.Date(2025, 4, 29, 12, 16, 0, 0, time.UTC),
			time.Date(2025, 4, 29, 12, 17, 0, 0, time.UTC),
		}

		for _, moment := range moments {
			checker.ref = moment

			if gron.IsValid(expr) {
				t.Errorf("expected false, got true at %v", moment)
			}
		}

		// A list item that is due at the reference time must not hide a bad item after it.
		checker.ref = time.Date(2025, 4, 29, 12, 15, 30, 0, time.UTC) // a Tuesday
		for _, expr := range []string{
			"30,60 * * * * *",
			"15,60 * * * *",
			"* 12,24 * * *",
			"* * 29,32 * *",
			"* * 29,32W * *",
			"* * * 4,13 *",
			"* * * * 2,8",
			"* * * * 2,1#6",
		} {
			if gron.IsValid(expr) {
				t.Errorf("%s: expected false, got true at %v", expr, checker.ref)
			}
		}
	})
}

func TestAddTag(t *testing.T) {
	t.Run("add good tag", func(t *testing.T) {
		err := AddTag("@2s", "*/2 * * * * *")
		if err != nil {
			t.Error("expected nil, got err")
		}

		expr, ok := expressions["@2s"]
		if !ok {
			t.Error("expected true, got false")
		}

		if expr != "*/2 * * * * *" {
			t.Error("expected */2 * * * * *")
		}
	})

	t.Run("add conflict tag", func(t *testing.T) {
		err := AddTag("@2s", "*/2 * * * * *")
		if err == nil {
			t.Error("expected err, got nil")
		}
	})

	t.Run("add wrong tag", func(t *testing.T) {
		err := AddTag("@3s", "* * * *")
		if err == nil {
			t.Error("expected err, got nil")
		}
	})
}

func TestAddTagCaseInsensitive(t *testing.T) {
	tag := "@CustomEveryOtherSecond"
	defer delete(expressions, tag)
	defer delete(expressions, strings.ToLower(tag))
	if err := AddTag(tag, "*/2 * * * * *"); err != nil {
		t.Fatal(err)
	}

	ref := time.Date(2026, time.January, 1, 0, 0, 2, 0, time.UTC)
	for _, name := range []string{tag, strings.ToLower(tag), strings.ToUpper(tag)} {
		t.Run(name, func(t *testing.T) {
			gron := New()
			if due, err := gron.IsDue(name, ref); err != nil || !due {
				t.Errorf("expected tag to be due, got (%v, %v)", due, err)
			}
			if due, err := gron.IsDue(name, ref.Add(time.Second)); err != nil || due {
				t.Errorf("expected tag not to be due, got (%v, %v)", due, err)
			}
		})
	}

	t.Run("custom tag conflict", func(t *testing.T) {
		if err := AddTag(strings.ToLower(tag), "* * * * * *"); err == nil {
			t.Error("expected conflict for another spelling of the same tag")
		}
		if due, err := New().IsDue(tag, ref.Add(time.Second)); err != nil || due {
			t.Errorf("expected original schedule to remain, got (%v, %v)", due, err)
		}
	})
}

func TestAddTagBuiltinCaseConflict(t *testing.T) {
	original := expressions["@daily"]
	defer func() { expressions["@daily"] = original }()
	defer delete(expressions, "@DAILY")
	if err := AddTag("@DAILY", "* * * * * *"); err == nil {
		t.Error("expected conflict with the built-in daily tag")
	}

	gron := New()
	ref := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if due, err := gron.IsDue("@daily", ref); err != nil || !due {
		t.Errorf("expected daily tag to remain due at midnight, got (%v, %v)", due, err)
	}
	if due, err := gron.IsDue("@daily", ref.Add(time.Hour)); err != nil || due {
		t.Errorf("expected daily tag to remain not due at 01:00, got (%v, %v)", due, err)
	}
}

func TestAddTagPreservesPrecision(t *testing.T) {
	ref := time.Date(2026, time.January, 1, 0, 0, 15, 0, time.UTC)
	for _, test := range []struct {
		name, expr string
		want       bool
	}{
		{"five-fields", "0 0 * * *", true},
		{"year", "0 0 * * * 2026", true},
		{"builtin-alias", "@daily", true},
		{"explicit-second", "0 0 0 * * *", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			tag := "@precision-" + test.name
			defer delete(expressions, tag)
			if err := AddTag(tag, test.expr); err != nil {
				t.Fatal(err)
			}

			g := New()
			if due, err := g.IsDue(test.expr, ref); err != nil || due != test.want {
				t.Fatalf("source expression: IsDue = (%v, %v), want (%v, nil)", due, err, test.want)
			}
			if due, err := g.IsDue(tag, ref); err != nil || due != test.want {
				t.Errorf("custom tag: IsDue = (%v, %v), want (%v, nil)", due, err, test.want)
			}
			batch := g.BatchDue([]string{test.expr, tag}, ref)
			for _, result := range batch {
				if result.Err != nil || result.Due != test.want {
					t.Errorf("BatchDue(%q) = (%v, %v), want (%v, nil)", result.Expr, result.Due, result.Err, test.want)
				}
			}
		})
	}
}

func TestEveryOtherTags(t *testing.T) {
	tests := []struct {
		name, tag, expr, previous, ref, next string
	}{
		{"second", "@everyothersecond", "*/2 * * * * *", "2026-01-01 00:00:58", "2026-01-01 00:00:59", "2026-01-01 00:01:00"},
		{"minute", "@everyotherminute", "*/2 * * * *", "2026-01-01 00:58:00", "2026-01-01 00:59:00", "2026-01-01 01:00:00"},
		{"hour", "@everyotherhour", "0 */2 * * *", "2026-01-01 22:00:00", "2026-01-01 23:00:00", "2026-01-02 00:00:00"},
		{"day", "@everyotherday", "0 0 */2 * *", "2026-01-29 00:00:00", "2026-01-30 00:00:00", "2026-01-31 00:00:00"},
		{"day across month", "@everyotherday", "0 0 */2 * *", "2026-01-31 00:00:00", "2026-01-31 12:00:00", "2026-02-01 00:00:00"},
		{"month", "@everyothermonth", "0 0 1 */2 *", "2026-11-01 00:00:00", "2026-12-01 00:00:00", "2027-01-01 00:00:00"},
		{"year", "@everyotheryear", "0 0 0 1 1 * */2", "2026-01-01 00:00:00", "2027-01-01 00:00:00", "2028-01-01 00:00:00"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parse := func(value string) time.Time {
				t.Helper()
				ref, err := time.Parse(FullDateFormat, value)
				if err != nil {
					t.Fatal(err)
				}
				return ref
			}
			got, err := Segments(test.tag)
			if err != nil {
				t.Fatal(err)
			}
			want, err := Segments(test.expr)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("expected %s to expand to %s, got %v", test.tag, test.expr, got)
			}
			if !IsValid(test.tag) {
				t.Errorf("expected %s to be valid", test.tag)
			}

			gron := New()
			for _, check := range []struct {
				ref string
				due bool
			}{{test.previous, true}, {test.ref, false}, {test.next, true}} {
				if due, err := gron.IsDue(strings.ToUpper(test.tag), parse(check.ref)); err != nil || due != check.due {
					t.Errorf("IsDue(%s, %s): expected %v, got (%v, %v)", test.tag, check.ref, check.due, due, err)
				}
			}
			next, err := NextTickAfter(test.tag, parse(test.ref), false)
			if err != nil || !next.Equal(parse(test.next)) {
				t.Errorf("NextTickAfter(%s): expected %s, got (%v, %v)", test.tag, test.next, next, err)
			}
			previous, err := PrevTickBefore(test.tag, parse(test.ref), false)
			if err != nil || !previous.Equal(parse(test.previous)) {
				t.Errorf("PrevTickBefore(%s): expected %s, got (%v, %v)", test.tag, test.previous, previous, err)
			}
		})
	}
}

func TestIsDue(t *testing.T) {
	gron := New()

	t.Run("seconds precision", func(t *testing.T) {
		expr := "*/2 * * * * *"
		ref, _ := time.Parse(FullDateFormat, "2020-02-02 02:02:04")
		due, _ := gron.IsDue(expr, ref)
		if !due {
			t.Errorf("%s should be due on %s", expr, ref)
		}

		due, _ = gron.IsDue(expr, ref.Add(time.Second))
		if due {
			t.Errorf("%s should be due on %s", expr, ref)
		}
	})

	t.Run("minute precision", func(t *testing.T) {
		expr := "*/10 8-12 * * 1-5"
		// 2026-10-01 is a Thursday
		ref, _ := time.Parse(FullDateFormat, "2026-10-01 12:10:05")
		due, _ := gron.IsDue(expr, ref)
		if !due {
			t.Errorf("%s should be due on %s", expr, ref)
		}

		ref2, _ := time.Parse(FullDateFormat, "2026-10-01 12:10:30")
		due, _ = gron.IsDue(expr, ref2)
		if !due {
			t.Errorf("%s should be due on %s", expr, ref2)
		}

		refNotDue, _ := time.Parse(FullDateFormat, "2026-10-01 12:11:05")
		due, _ = gron.IsDue(expr, refNotDue)
		if due {
			t.Errorf("%s should not be due on %s", expr, refNotDue)
		}

		// When seconds are explicitly specified as 0, second precision applies
		exprSec := "0 */10 8-12 * * 1-5"
		due, _ = gron.IsDue(exprSec, ref)
		if due {
			t.Errorf("%s should not be due on %s with non-zero second", exprSec, ref)
		}
		refZeroSec, _ := time.Parse(FullDateFormat, "2026-10-01 12:10:00")
		due, _ = gron.IsDue(exprSec, refZeroSec)
		if !due {
			t.Errorf("%s should be due on %s", exprSec, refZeroSec)
		}
	})

	for i, test := range testcases() {
		t.Run(fmt.Sprintf("is due #%d=%s", i, test.Expr), func(t *testing.T) {
			actual, _ := test.run(t, gron)

			if actual != test.Expect {
				t.Errorf("expected %v, got %v", test.Expect, actual)
			}
		})
	}

	for i, test := range errcases() {
		t.Run(fmt.Sprintf("is due err #%d=%s", i, test.Expr), func(t *testing.T) {
			actual, err := test.run(t, gron)

			if actual != test.Expect {
				t.Errorf("expected %v, got %v", test.Expect, actual)
			}
			if err == nil {
				t.Errorf("expected error, got nil")
			}
		})
	}
}

func TestValueByPos(t *testing.T) {
	t.Run("valueByPos 7", func(t *testing.T) {
		if actual := valueByPos(time.Now(), 7); actual != 0 {
			t.Errorf("expected 0, got %v", actual)
		}
	})
}

func testcases() []Case {
	return []Case{
		{"@always", "2021-04-19 12:54:00", true, "2021-04-19 12:55:00"},
		{"* * * * * 2018", "2022-01-02 15:04:00", false, "err"},
		{"* * * * * 2018", "2021-04-19 12:54:00", false, "err"},
		{"@5minutes", "2017-05-10 02:30:00", true, "2017-05-10 02:35:00"},
		{"* * 7W * *", "2017-10-15 20:00:00", false, "2017-11-07 00:00:00"},
		{"*/2 */2 * * *", "2015-08-10 21:47:00", false, "2015-08-10 22:00:00"},
		{"* * * * *", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"* * * * * ", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"*  *  *  *  *", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"*	*	*	*	*", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"*		* *	* *", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"* 20,21,22 * * *", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"* 20,22 * * *", "2015-08-10 21:50:00", false, "2015-08-10 22:00:00"},
		{"* 5,21-22 * * *", "2015-08-10 21:50:00", true, "2015-08-10 21:51:00"},
		{"7-9 * */9 * *", "2015-08-10 22:02:00", false, "2015-08-10 22:07:00"},
		{"7-9 * */9 * *", "2015-08-11 22:02:00", false, "2015-08-19 00:07:00"},
		{"1 * * * 7", "2015-08-10 21:47:00", false, "2015-08-16 00:01:00"},
		{"47 21 * * *", "2015-08-10 21:47:00", true, "2015-08-11 21:47:00"},
		{"00 * * * *", "2023-07-21 12:30:00", false, "2023-07-21 13:00:00"},
		{"0 00 * * *", "2023-07-21 12:30:00", false, "2023-07-22 00:00:00"},
		{"0 000 * * *", "2023-07-21 12:30:00", false, "2023-07-22 00:00:00"},
		{"* * * * 0", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"* * * * 7", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"* * * * 1", "2011-06-15 23:09:00", false, "2011-06-20 00:00:00"},
		{"0 0 * * MON,SUN", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 * * 1,7", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 * * 0-4", "2011-06-15 23:09:00", false, "2011-06-16 00:00:00"},
		{"0 0 * * 7-4", "2011-06-15 23:09:00", false, "2011-06-16 00:00:00"},
		{"0 0 * * 4-7", "2011-06-15 23:09:00", false, "2011-06-16 00:00:00"},
		{"0 0 * * 7-3", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 * * 3-7", "2011-06-15 23:09:00", false, "2011-06-16 00:00:00"},
		{"0 0 * * 3-7", "2011-06-18 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 * * 2-7", "2011-06-20 23:09:00", false, "2011-06-21 00:00:00"},
		{"0 0 * * 0,2-6", "2011-06-20 23:09:00", false, "2011-06-21 00:00:00"},
		{"0 0 * * 2-7", "2011-06-18 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 * * 4-7", "2011-07-19 00:00:00", false, "2011-07-21 00:00:00"},
		{"0-12/4 * * * *", "2011-06-20 12:04:00", true, "2011-06-20 12:08:00"},
		{"0-10/2 * * * *", "2011-06-20 12:12:00", false, "2011-06-20 13:00:00"},
		{"4-59/2 * * * *", "2011-06-20 12:04:00", true, "2011-06-20 12:06:00"},
		{"4-59/2 * * * *", "2011-06-20 12:06:00", true, "2011-06-20 12:08:00"},
		{"4-59/3 * * * *", "2011-06-20 12:06:00", false, "2011-06-20 12:07:00"},
		{"0 0 * * 0,2-6", "2011-06-20 23:09:00", false, "2011-06-21 00:00:00"},
		{"0 0 1 1 0", "2011-06-15 23:09:00", false, "2012-01-01 00:00:00"},
		{"0 0 1 JAN 0", "2011-06-15 23:09:00", false, "2012-01-01 00:00:00"},
		{"0 0 1 * 0", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"0 0 L * *", "2011-07-15 00:00:00", false, "2011-07-31 00:00:00"},
		{"0 0 2W * *", "2011-07-01 00:00:00", true, "2011-08-02 00:00:00"},
		{"0 0 1W * *", "2011-05-01 00:00:00", false, "2011-05-02 00:00:00"},
		{"0 0 1W * *", "2011-07-01 00:00:00", true, "2011-08-01 00:00:00"},
		{"0 0 3W * *", "2011-07-01 00:00:00", false, "2011-07-04 00:00:00"},
		{"0 0 16W * *", "2011-07-01 00:00:00", false, "2011-07-15 00:00:00"},
		{"0 0 28W * *", "2011-07-01 00:00:00", false, "2011-07-28 00:00:00"},
		{"0 0 30W * *", "2011-07-01 00:00:00", false, "2011-07-29 00:00:00"},
		{"0 0 31W * *", "2011-07-01 00:00:00", false, "2011-07-29 00:00:00"},
		{"0 0 31W * *", "2011-09-01 00:00:00", false, "2011-10-31 00:00:00"},
		{"0 0 30W * *", "2011-02-01 00:00:00", false, "2011-03-30 00:00:00"},
		{"0 0 LW * *", "2024-02-29 00:00:00", true, "2024-03-29 00:00:00"},
		{"0 0 LW * *", "2024-08-29 00:00:00", false, "2024-08-30 00:00:00"},
		{"0 0 *W * *", "2024-03-29 00:00:00", true, "2024-04-01 00:00:00"},
		{"0 0 *W * *", "2024-03-31 00:00:00", false, "2024-04-01 00:00:00"},
		{"0 0 5/3W * *", "2024-04-05 00:00:00", true, "2024-04-10 00:00:00"},
		{"0 0 5/3W * *", "2024-04-17 00:00:00", false, "2024-04-18 00:00:00"},
		{"0 0 5/3W * *", "2024-04-30 00:00:00", false, "2024-05-06 00:00:00"},
		{"0 0 31/2W * *", "2024-03-31 00:00:00", false, "2024-05-31 00:00:00"},
		{"* * * * * 2012", "2011-05-01 00:00:00", false, "2012-01-01 00:00:00"},
		{"* * * * 5L", "2011-07-01 00:00:00", false, "2011-07-29 00:00:00"},
		{"* * * * 6L", "2011-07-01 00:00:00", false, "2011-07-30 00:00:00"},
		{"* * * * 7L", "2011-07-01 00:00:00", false, "2011-07-31 00:00:00"},
		{"* * * * 1L", "2011-07-24 00:00:00", false, "2011-07-25 00:00:00"},
		{"* * * * TUEL", "2011-07-24 00:00:00", false, "2011-07-26 00:00:00"},
		{"* * * 1 5L", "2011-12-25 00:00:00", false, "2012-01-27 00:00:00"},
		{"* * * * 5#2", "2011-07-01 00:00:00", false, "2011-07-08 00:00:00"},
		{"* * * * 5#1", "2011-07-01 00:00:00", true, "2011-07-01 00:01:00"},
		{"* * * * 3#4", "2011-07-01 00:00:00", false, "2011-07-27 00:00:00"},
		{"0 0 * * 1#1", "2009-10-23 00:00:00", false, "2009-11-02 00:00:00"},
		{"0 0 * * 1#1", "2009-11-23 00:00:00", false, "2009-12-07 00:00:00"},
		{"5/0 * * * *", "2021-04-19 12:54:00", false, "2018-08-13 00:25:00"},
		{"5/20 * * * *", "2018-08-13 00:24:00", false, "2018-08-13 00:25:00"},
		{"5/20 * * * *", "2018-08-13 00:45:00", true, "2018-08-13 01:05:00"},
		{"5-11/4 * * * *", "2018-08-13 00:03:00", false, "2018-08-13 00:05:00"},
		{"0 0 L * 0", "2011-06-15 23:09:00", false, "2011-06-19 00:00:00"},
		{"3-59/15 6-12 */15 1 2-5", "2017-01-08 00:00:00", false, "2017-01-31 06:03:00"},
		{"* * * * MON-FRI", "2017-01-08 00:00:00", false, "2017-01-09 00:00:00"},
		{"* * * * TUE", "2017-01-08 00:00:00", false, "2017-01-10 00:00:00"},
		{"0 1 15 JUL mon,Wed,FRi", "2019-11-14 00:00:00", false, "2020-07-01 01:00:00"},
		{"0 1 15 jul mon,Wed,FRi", "2019-11-14 00:00:00", false, "2020-07-01 01:00:00"},
		{"1 * 2 7 5-7", "2020-07-02 00:00:00", false, "2020-07-02 00:01:00"},
		{"@weekly", "2019-11-14 00:00:00", false, "2019-11-17 00:00:00"},
		{"@weekly", "2019-11-14 00:00:00", false, "2019-11-17 00:00:00"},
		{"@weekly", "2019-11-14 00:00:00", false, "2019-11-17 00:00:00"},
		{"0 12 * * ?", "2020-08-20 00:00:00", false, "2020-08-20 12:00:00"},
		{"0 12 ? * *", "2020-08-20 00:00:00", false, "2020-08-20 12:00:00"},
		{"* ? * ? * *", "2020-08-20 00:00:00", true, "2020-08-20 00:00:01"},
		{"* * ? * * * */2", "2021-08-20 00:00:00", false, "2022-01-01 00:00:00"},
		{"* * * * * * *", "2021-08-20 00:00:00", true, "2021-08-20 00:00:01"},
		{"* * * * * * 2023-2099", "2021-08-20 00:00:00", false, "2023-01-01 00:00:00"},
		{"30 9 L */3 *", "2023-04-23 09:30:00", false, "2023-04-30 09:30:00"},
		{"30 9 L */3 *", "2023-05-01 09:30:00", false, "2023-07-31 09:30:00"},
		{"0 * * * * * */2", "2019-05-01 09:30:00", false, "2020-01-01 00:00:00"},
		{"0/4 * * * *", "2019-05-01 09:31:00", false, "2019-05-01 09:32:00"},
	}
}

func errcases() []Case {
	return []Case{
		{"* * * *", "", false, ""},
		{"* * * * * * * *", "", false, ""},
		{"- * * * *", "2011-07-01 00:01:00", false, ""},
		{"/ * * * *", "2011-07-01 00:01:00", false, ""},
		{"Z/Z * * * *", "2011-07-01 00:01:00", false, ""},
		{"Z/0 * * * *", "2011-07-01 00:01:00", false, ""},
		{"Z-10 * * * *", "2011-07-01 00:01:00", false, ""},
		{"1-Z * * * *", "2011-07-01 00:01:00", false, ""},
		{"1-Z/2 * * * *", "2011-07-01 00:01:00", false, ""},
		{"Z-Z/2 * * * *", "2011-07-01 00:01:00", false, ""},
		{"* * 0 * *", "2011-07-01 00:01:00", false, ""},
		{"* * * W * *", "", false, ""},
		{"* * * ZW * *", "", false, ""},
		{"* * * * 4W", "2011-07-01 00:00:00", false, ""},
		{"* * * 1L *", "2011-07-01 00:00:00", false, ""},
		{"* * * * * ZL", "", false, ""},
		{"* * * * * Z#", "", false, ""},
		{"* * * * * 1#Z", "", false, ""},
		{"* * * * 8#1", "2026-09-28 12:00:00", false, ""},
		{"* * * * 8L", "2026-09-28 12:00:00", false, ""},
		{"* * * * 1#6", "2026-09-28 12:00:00", false, ""},
		{"* * 32W * *", "2026-09-28 12:00:00", false, ""},
		{"* * 0/3W * *", "2024-04-05 00:00:00", false, ""},
		{"* * 32/3W * *", "2024-04-05 00:00:00", false, ""},
		{"* * 5/0W * *", "2024-04-05 00:00:00", false, ""},
		{"* * W * L", "", false, ""},
		{"* * 15 * 1#Z", "", false, ""},
	}
}

// A program can add tags while other goroutines evaluate expressions. The tag
// map is shared, so a write through AddTag and a read through IsValid or
// NextTickAfter must be serialized; without the lock this test reports a data
// race under -race and can abort the process with "concurrent map read and map
// write".
func TestAddTagConcurrentWithEvaluation(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = AddTag(fmt.Sprintf("@concurrent%d_%d", i, j), "*/3 * * * *")
			}
		}(i)
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ref := time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC)
			for j := 0; j < 200; j++ {
				if !IsValid("@daily") {
					t.Error("IsValid(@daily) = false during concurrent AddTag")
					return
				}
				if _, err := NextTickAfter("@hourly", ref, false); err != nil {
					t.Errorf("NextTickAfter(@hourly) = %v during concurrent AddTag", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	// A tag added concurrently is still usable afterwards.
	if !IsValid("@concurrent0_0") {
		t.Error("IsValid(@concurrent0_0) = false after AddTag returned")
	}
}
