package gronx

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

var literals = strings.NewReplacer(
	// Sunday is 0 at the start of a range and 7 at its end, so MON-SUN is 1-7
	// and not the invalid 1-0. A range of Sunday alone stays 0-0.
	"SUN-SUN", "0-0", "0-SUN", "0-0", "-SUN", "-7",
	"SUN", "0", "MON", "1", "TUE", "2", "WED", "3", "THU", "4", "FRI", "5", "SAT", "6",
	"JAN", "1", "FEB", "2", "MAR", "3", "APR", "4", "MAY", "5", "JUN", "6", "JUL", "7",
	"AUG", "8", "SEP", "9", "OCT", "10", "NOV", "11", "DEC", "12",
)

var expressionsMu sync.RWMutex

var expressions = map[string]string{
	"@yearly":    "0 0 1 1 *",
	"@annually":  "0 0 1 1 *",
	"@monthly":   "0 0 1 * *",
	"@weekly":    "0 0 * * 0",
	"@daily":     "0 0 * * *",
	"@hourly":    "0 * * * *",
	"@always":    "* * * * *",
	"@5minutes":  "*/5 * * * *",
	"@10minutes": "*/10 * * * *",
	"@15minutes": "*/15 * * * *",
	"@30minutes": "0,30 * * * *",

	"@everysecond": "* * * * * *",

	"@everyothersecond": "*/2 * * * * *",
	"@everyotherminute": "*/2 * * * *",
	"@everyotherhour":   "0 */2 * * *",
	"@everyotherday":    "0 0 */2 * *",
	"@everyothermonth":  "0 0 1 */2 *",
	"@everyotheryear":   "0 0 0 1 1 * */2",
}

// AddTag adds a new custom tag representing given expr
// Tag names are case-insensitive.
func AddTag(tag, expr string) error {
	tag = strings.ToLower(tag)
	if _, ok := lookupTag(tag); ok {
		return errors.New("conflict tag")
	}

	// Segments reads the tag map too, so it runs before the write lock is
	// taken. The tag is checked again under the lock because another caller
	// may have added it in the meantime.
	segs, err := Segments(expr)
	if err != nil {
		return err
	}
	if isMinutePrecision(expr) {
		segs = segs[1:]
	}

	expressionsMu.Lock()
	defer expressionsMu.Unlock()
	if _, ok := expressions[tag]; ok {
		return errors.New("conflict tag")
	}
	expressions[tag] = strings.Join(segs, " ")
	return nil
}

// lookupTag returns the expression a tag stands for. AddTag writes the same
// map, and a program may add tags while other goroutines evaluate expressions,
// so every access goes through this lock.
func lookupTag(tag string) (string, bool) {
	expressionsMu.RLock()
	expr, ok := expressions[tag]
	expressionsMu.RUnlock()
	return expr, ok
}

// SpaceRe is regex for whitespace.
var SpaceRe = regexp.MustCompile(`\s+`)
var yearRe = regexp.MustCompile(`\d{4}`)

func normalize(expr string) []string {
	expr = strings.Trim(expr, " \t")
	if e, ok := lookupTag(strings.ToLower(expr)); ok {
		expr = e
	}

	expr = SpaceRe.ReplaceAllString(expr, " ")
	expr = literals.Replace(strings.ToUpper(expr))

	return strings.Split(strings.ReplaceAll(expr, "  ", " "), " ")
}

// Gronx is the main program.
type Gronx struct {
	C Checker
}

// New initializes Gronx with factory defaults.
func New() *Gronx {
	return &Gronx{&SegmentChecker{}}
}

// IsDue checks if cron expression is due for given reference time (or now).
// It returns bool or error if any.
func (g *Gronx) IsDue(expr string, ref ...time.Time) (bool, error) {
	if len(ref) == 0 {
		ref = append(ref, time.Now())
	}
	g.C.SetRef(ref[0])

	segs, err := Segments(expr)
	if err != nil {
		return false, err
	}

	if isMinutePrecision(expr) {
		segs[0] = "*"
	}

	return g.SegmentsDue(segs)
}

func isMinutePrecision(expr string) bool {
	segs := normalize(expr)
	slen := len(segs)
	return slen == 5 || (slen == 6 && yearRe.MatchString(segs[5]))
}

// Segments splits expr into an array of cron parts.
// If expression contains 5 parts or the 6th part is year-like, it prepends a second.
// It returns an error for an invalid segment count or expression syntax.
func Segments(expr string) ([]string, error) {
	segs := normalize(expr)
	slen := len(segs)
	if slen < 5 || slen > 7 {
		return []string{}, errors.New("expr should contain 5-7 segments separated by space")
	}

	// Prepend second if required
	prepend := slen == 5 || (slen == 6 && yearRe.MatchString(segs[5]))
	if prepend {
		segs = append([]string{"0"}, segs...)
	}
	if !isSyntaxValid(segs) {
		return []string{}, errors.New("invalid expression syntax")
	}

	return segs, nil
}

// SegmentsDue checks if all cron parts are due.
// It returns bool. You should use IsDue(expr) instead.
func (g *Gronx) SegmentsDue(segs []string) (bool, error) {
	// Validate every segment before matching. The loop below returns at the first
	// segment that is not due, and a day-of-month / day-of-week match short
	// circuits the other one, so without this an invalid segment would only be
	// reported at the reference times where the day of week happens to match and
	// silently ignored at all others.
	if err := validateSegments(segs); err != nil {
		return false, err
	}

	skipMonthDayCheck := false
	for i := 0; i < len(segs); i++ {
		pos := len(segs) - 1 - i
		seg := segs[pos]
		isMonthDay, isWeekday := pos == 3, pos == 5

		if seg == "*" || seg == "?" {
			continue
		}

		if isMonthDay && skipMonthDayCheck {
			continue
		}

		if isWeekday {
			monthDaySeg := segs[3]
			intersect := strings.Index(seg, "*/") == 0 || strings.Index(monthDaySeg, "*") == 0 || monthDaySeg == "?"

			if !intersect {
				due, err := g.C.CheckDue(seg, pos)
				if err != nil {
					return false, err
				}

				monthDayDue, err := g.C.CheckDue(monthDaySeg, 3)
				if due || monthDayDue {
					skipMonthDayCheck = true
					continue
				}

				if err != nil {
					return false, err
				}
			}
		}

		if due, err := g.C.CheckDue(seg, pos); !due {
			return due, err
		}
	}

	return true, nil
}

// IsValid checks if cron expression is valid.
// It returns bool.
func (g *Gronx) IsValid(expr string) bool { return IsValid(expr) }

// checker for validity
var checker = &SegmentChecker{ref: time.Now()}

// IsValid checks if cron expression is valid.
// It returns bool.
func IsValid(expr string) bool {
	segs, err := Segments(expr)
	if err != nil {
		return false
	}

	return validateSegments(segs) == nil
}

// validateSegments returns the first error found while checking the segments.
// Each list item is checked on its own: CheckDue stops at the first item that
// is due, so a bad item after it would only be caught at some reference times.
func validateSegments(segs []string) error {
	for pos, seg := range segs {
		if seg == "*" || seg == "?" {
			continue
		}

		if strings.IndexByte(seg, ',') < 0 {
			if _, err := checker.CheckDue(seg, pos); err != nil {
				return err
			}

			continue
		}

		for _, item := range strings.Split(seg, ",") {
			if _, err := checker.CheckDue(item, pos); err != nil {
				return err
			}
		}
	}

	return nil
}

// isSyntaxValid checks if the cron segments are syntactically valid without time dependency.
// It returns bool.
func isSyntaxValid(segs []string) bool {
	for pos, seg := range segs {
		// Check for empty segments
		if seg == "" {
			return false
		}

		// Split by comma to check each part
		parts := strings.Split(seg, ",")
		for _, part := range parts {
			// Check for empty parts
			if part == "" {
				return false
			}

			if !isModifierSyntaxValid(part, pos) {
				return false
			}

			// Check for invalid characters
			if strings.ContainsAny(part, "*/") {
				// If contains /, must have a number after it
				if strings.Contains(part, "/") {
					parts := strings.Split(part, "/")
					if len(parts) != 2 || parts[1] == "" {
						return false
					}
				}
			}
		}
	}
	return true
}

func isModifierSyntaxValid(part string, pos int) bool {
	if !strings.ContainsAny(part, "LW#") {
		return true
	}

	switch pos {
	case 3:
		return part == "L" ||
			(strings.Count(part, "W") == 1 && strings.HasSuffix(part, "W") &&
				isDigits(part[:len(part)-1]))
	case 5:
		if strings.Count(part, "L") == 1 && strings.HasSuffix(part, "L") &&
			isDigits(part[:len(part)-1]) {
			return true
		}
		if strings.Count(part, "#") != 1 {
			return false
		}
		parts := strings.SplitN(part, "#", 2)
		return isDigits(parts[0]) && isDigits(parts[1])
	default:
		return false
	}
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}
