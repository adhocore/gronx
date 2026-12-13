package gronx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronDateFormat is Y-m-d H:i (seconds are not significant)
const CronDateFormat = "2006-01-02 15:04"

// FullDateFormat is Y-m-d H:i:s (with seconds)
const FullDateFormat = "2006-01-02 15:04:05"

// NextTick gives next run time from now
func NextTick(expr string, inclRefTime bool) (time.Time, error) {
	return NextTickAfter(expr, time.Now(), inclRefTime)
}

// NextTickAfter gives next run time from the provided time.Time
func NextTickAfter(expr string, start time.Time, inclRefTime bool) (time.Time, error) {
	gron, next := New(), start.Truncate(time.Second)
	due, err := gron.IsDue(expr, start)
	if err != nil || (due && inclRefTime) {
		return start, err
	}

	segments, _ := Segments(expr)
	if len(segments) > 6 && isUnreachableYear(segments[6], next, false) {
		return next, fmt.Errorf("unreachable year segment: %s", segments[6])
	}

	return loop(gron, segments, next, inclRefTime, false)
}

func loop(gron *Gronx, segments []string, start time.Time, incl bool, reverse bool) (next time.Time, err error) {
	iter, next, bumped := 500, start, false
over:
	for iter > 0 {
		iter--
		skipMonthDayForIter := false
		for i := 0; i < len(segments); i++ {
			pos := len(segments) - 1 - i
			seg := segments[pos]
			isMonthDay, isWeekday := pos == 3, pos == 5

			if seg == "*" || seg == "?" {
				continue
			}

			if !isWeekday {
				if isMonthDay && skipMonthDayForIter {
					continue
				}
				if next, bumped, err = bumpUntilDue(gron.C, seg, pos, next, reverse); bumped {
					goto over
				}
				continue
			}
			// From here we process the weekday segment in case it is neither * nor ?

			monthDaySeg := segments[3]
			intersect := strings.Index(seg, "*/") == 0 || strings.Index(monthDaySeg, "*") == 0 || monthDaySeg == "?"

			nextForWeekDay := next
			nextForWeekDay, bumped, err = bumpUntilDue(gron.C, seg, pos, nextForWeekDay, reverse)
			if !bumped {
				// Weekday seg is specific and next is already at right weekday, so no need to process month day if union case
				next = nextForWeekDay
				if !intersect {
					skipMonthDayForIter = true
				}
				continue
			}
			// Weekday was bumped, so we need to check for month day

			if intersect {
				// We need intersection so we keep bumped weekday and go over
				next = nextForWeekDay
				goto over
			}
			// Month day seg is specific and a number/list/range, so we need to check and keep the closest to next

			nextForMonthDay := next
			nextForMonthDay, bumped, err = bumpUntilDue(gron.C, monthDaySeg, 3, nextForMonthDay, reverse)

			monthDayIsClosestToNextThanWeekDay := reverse && nextForMonthDay.After(nextForWeekDay) ||
				!reverse && nextForMonthDay.Before(nextForWeekDay)

			if monthDayIsClosestToNextThanWeekDay {
				next = nextForMonthDay
				if !bumped {
					// Month day seg is specific and next is already at right month day, we can continue
					skipMonthDayForIter = true
					continue
				}
			} else {
				next = nextForWeekDay
			}
			goto over
		}

		// Compare instants: when clocks go back, a repeated wall clock time is not the start
		if !incl && next.Equal(start) {
			delta := time.Second
			if reverse {
				delta = -time.Second
			}
			next = next.Add(delta)
			continue
		}
		return next, nil
	}
	return start, errors.New("tried so hard")
}

func isUnreachableYear(year string, ref time.Time, reverse bool) bool {
	if year == "*" || year == "?" {
		return false
	}

	edge := ref.Year()
	for _, offset := range strings.Split(year, ",") {
		if strings.Index(offset, "*/") == 0 || strings.Index(offset, "0/") == 0 {
			return false
		}
		stepParts := strings.SplitN(offset, "/", 2)
		years := strings.Split(stepParts[0], "-")
		if !reverse && len(stepParts) == 2 && len(years) == 1 && edge <= boundsByPos(6)[1] {
			// A step with no explicit end can match through the end of the year field.
			return false
		}
		for _, part := range years {
			val, err := strconv.Atoi(part)
			if err != nil || (!reverse && val >= edge) || (reverse && val <= edge) {
				return false
			}
		}
	}
	return true
}

// The day-of-month bump advances one day at a time, so its limit must be large
// enough to cross a short month and still reach a high day like the 31st: two
// consecutive occurrences of the 31st are up to 61 days apart (e.g. Aug 31 to
// Oct 31), so 31 was too small and left the search on an overflow date.
var limit = map[int]int{0: 60, 1: 60, 2: 24, 3: 62, 4: 12, 5: 366, 6: 100}

func bumpUntilDue(c Checker, segment string, pos int, ref time.Time, reverse bool) (time.Time, bool, error) {
	// <second> <minute> <hour> <day> <month> <weekday> <year>
	iter := limit[pos]
	for iter > 0 {
		c.SetRef(ref)
		if ok, _ := c.CheckDue(segment, pos); ok {
			return ref, iter != limit[pos], nil
		}
		if reverse {
			ref = bumpReverse(ref, pos)
		} else {
			ref = bump(ref, pos)
		}
		iter--
	}
	// The search advanced even if this field is not due; recheck earlier fields.
	return ref, true, errors.New("tried so hard")
}

func bump(ref time.Time, pos int) time.Time {
	loc := ref.Location()

	// Minute and hour steps add the time left in the current minute or hour.
	// Adding a whole hour and rebuilding the wall clock time with time.Date
	// skipped real times: when clocks go back it can give the later of the two
	// repeated times (it does in Europe), and it jumped over the half hour left
	// after a 30 minute change (Australia/Lord_Howe).
	sec := time.Duration(ref.Second())*time.Second + time.Duration(ref.Nanosecond())
	switch pos {
	case 0:
		ref = ref.Add(time.Second)
	case 1:
		ref = ref.Add(time.Minute - sec)
	case 2:
		next := ref.Add(time.Hour - time.Duration(ref.Minute())*time.Minute - sec)
		_, before := ref.Zone()
		if _, after := next.Zone(); after != before {
			// the clocks change inside this hour, so the hour can change before :00
			next = ref.Add(time.Minute - sec)
			for next.Hour() == ref.Hour() && next.Day() == ref.Day() {
				next = next.Add(time.Minute)
			}
		}
		ref = next
	case 3, 5:
		ref = startOfDay(ref.Year(), ref.Month(), ref.Day()+1, loc)
	case 4:
		ref = startOfDay(ref.Year(), ref.Month()+1, 1, loc)
	case 6:
		yTime := ref.AddDate(1, 0, 0)
		ref = time.Date(yTime.Year(), 1, 1, 0, 0, 0, 0, loc)
	}
	return ref
}

// startOfDay gives the first instant of the given day (day and month may
// overflow, as with time.Date). In zones that change clocks at midnight (e.g.
// America/Santiago, America/Asuncion) midnight can be skipped: time.Date and
// AddDate then give 23:00 of the day before, and a search that bumps to the
// next day never gets past it. Dates are worked out at noon, and a skipped
// midnight is moved forward by the offset change to the first real instant.
func startOfDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	noon := time.Date(year, month, day, 12, 0, 0, 0, loc)
	ref := time.Date(noon.Year(), noon.Month(), noon.Day(), 0, 0, 0, 0, loc)
	if ref.Day() != noon.Day() {
		_, before := ref.Zone()
		_, after := noon.Zone()
		ref = ref.Add(time.Duration(after-before) * time.Second)
	}
	return ref
}
