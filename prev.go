package gronx

import (
	"fmt"
	"time"
)

// PrevTick gives previous run time before now
func PrevTick(expr string, inclRefTime bool) (time.Time, error) {
	return PrevTickBefore(expr, time.Now(), inclRefTime)
}

// PrevTickBefore gives previous run time before given reference time
func PrevTickBefore(expr string, start time.Time, inclRefTime bool) (time.Time, error) {
	gron, prev := New(), start.Truncate(time.Second)
	due, err := gron.IsDue(expr, start)
	if err != nil || (due && inclRefTime) {
		return prev, err
	}

	segments, _ := Segments(expr)
	if len(segments) > 6 && isUnreachableYear(segments[6], prev, true) {
		return prev, fmt.Errorf("unreachable year segment: %s", segments[6])
	}

	return loop(gron, segments, prev, inclRefTime, true)
}

func bumpReverse(ref time.Time, pos int) time.Time {
	loc := ref.Location()

	switch pos {
	case 0:
		ref = ref.Add(-time.Second)
	case 1:
		ref = ref.Add(-time.Duration(ref.Second()+1) * time.Second)
	case 2:
		prev := ref.Add(-time.Duration(ref.Minute()*60+ref.Second()+1) * time.Second)
		_, before := ref.Zone()
		if _, after := prev.Zone(); after != before {
			// A clock change occurred inside this hour, so the hour may not
			// have started at :00; step back by minutes until the hour changes.
			prev = ref.Add(-time.Duration(ref.Second()+1) * time.Second)
			for prev.Hour() == ref.Hour() && prev.Day() == ref.Day() {
				prev = prev.Add(-time.Minute)
			}
		}
		ref = prev
	case 3, 5:
		// the last second of the day before; unlike AddDate + time.Date this stays right when
		// midnight is skipped or 23:00-24:00 repeats (zones that change clocks at midnight)
		ref = startOfDay(ref.Year(), ref.Month(), ref.Day(), loc).Add(-time.Second)
	case 4:
		ref = startOfDay(ref.Year(), ref.Month(), 1, loc).Add(-time.Second)
	case 6:
		yTime := ref.AddDate(-1, 0, 0)
		ref = time.Date(yTime.Year(), 12, 31, 23, 59, 59, 0, loc)
	}
	return ref
}
