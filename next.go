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

		if !incl && next.Format(FullDateFormat) == start.Format(FullDateFormat) {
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

	switch pos {
	case 0:
		ref = ref.Add(time.Second)
	case 1:
		minTime := ref.Add(time.Minute)
		next := time.Date(minTime.Year(), minTime.Month(), minTime.Day(), minTime.Hour(), minTime.Minute(), 0, 0, loc)
		if !next.After(ref) {
			next = next.Add(time.Hour)
		}
		ref = next
	case 2:
		hTime := ref.Add(time.Hour)
		next := time.Date(hTime.Year(), hTime.Month(), hTime.Day(), hTime.Hour(), 0, 0, 0, loc)
		if !next.After(ref) {
			next = next.Add(time.Hour)
		}
		// An offset change inside the hour moves the wall clock by less than a
		// whole hour (Lord Howe shifts by 30 minutes), so the next hour begins at
		// a minute other than :00 and truncating to the hour boundary steps over
		// it. The transition instant is the first instant of the new wall clock,
		// so it is the candidate the truncation misses.
		if transition, changed := offsetChange(ref, next); changed {
			return transition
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

// offsetChange gives the first instant after from, up to and including to, at
// which the zone offset differs from the offset at from. It reports false when
// the offset is the same at both ends.
func offsetChange(from, to time.Time) (time.Time, bool) {
	_, base := from.Zone()
	if _, end := to.Zone(); base == end {
		return from, false
	}
	lo, hi := from.Unix(), to.Unix()
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if _, off := time.Unix(mid, 0).In(from.Location()).Zone(); off == base {
			lo = mid
		} else {
			hi = mid
		}
	}
	return time.Unix(hi, 0).In(from.Location()), true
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
