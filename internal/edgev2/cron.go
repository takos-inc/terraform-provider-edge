package edgev2

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var cronStepRE = regexp.MustCompile(`^[1-9][0-9]*$`)
var cronNumRE = regexp.MustCompile(`^(?:0|[1-9][0-9]*)$`)

var cronRanges = [...]struct {
	min   int
	max   int
	names map[string]int
}{
	{0, 59, nil},
	{0, 23, nil},
	{1, 31, nil},
	{1, 12, map[string]int{
		"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
		"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
	}},
	{0, 6, map[string]int{
		"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
	}},
}

func parseCronAtom(token string, fieldIdx int) (int, bool) {
	spec := cronRanges[fieldIdx]
	if spec.names != nil {
		if val, ok := spec.names[token]; ok {
			return val, true
		}
	}
	if !cronNumRE.MatchString(token) {
		return 0, false
	}
	val, err := strconv.Atoi(token)
	if err != nil || val < spec.min || val > spec.max {
		return 0, false
	}
	return val, true
}

// isEdgeCron validates the 5-field UTC cron grammar for CronTrigger/2.0.0:
// minute (0-59), hour (0-23), day-of-month (1-31), month (1-12 or JAN-DEC),
// day-of-week (0-6 or SUN-SAT), separated by single ASCII spaces.
// Non-standard extensions (@ aliases, L, W, #, ?, 7 for Sunday) are rejected.
// When matchingMinute is non-nil, it evaluates Vixie cron union semantics in UTC.
func isEdgeCron(value string, matchingMinute *time.Time) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	parts := strings.Split(value, " ")
	if len(parts) != len(cronRanges) {
		return false
	}

	minute := [5]int{}
	if matchingMinute != nil {
		utc := matchingMinute.UTC()
		minute = [5]int{utc.Minute(), utc.Hour(), utc.Day(), int(utc.Month()), int(utc.Weekday())}
	}
	var matches [5]bool

	for i, field := range parts {
		if field == "" {
			return false
		}
		spec := cronRanges[i]
		selected := make([]bool, spec.max+1)
		for _, term := range strings.Split(field, ",") {
			if term == "" {
				return false
			}
			base, stepStr, hasStep := strings.Cut(term, "/")
			if hasStep && (stepStr == "" || strings.Contains(stepStr, "/") || !cronStepRE.MatchString(stepStr)) {
				return false
			}
			step := 1
			if hasStep {
				var err error
				step, err = strconv.Atoi(stepStr)
				if err != nil || step > spec.max-spec.min+1 {
					return false
				}
			}

			var lo, hi int
			if base == "*" {
				lo, hi = spec.min, spec.max
			} else if left, right, hasRange := strings.Cut(base, "-"); hasRange {
				if strings.Contains(right, "-") {
					return false
				}
				var okL, okR bool
				lo, okL = parseCronAtom(left, i)
				hi, okR = parseCronAtom(right, i)
				if !okL || !okR || lo > hi {
					return false
				}
			} else {
				if hasStep {
					return false
				}
				var ok bool
				lo, ok = parseCronAtom(base, i)
				if !ok {
					return false
				}
				hi = lo
			}

			for n := lo; n <= hi; n += step {
				if selected[n] {
					return false
				}
				selected[n] = true
			}
		}
		if matchingMinute != nil {
			matches[i] = selected[minute[i]]
		}
	}

	if matchingMinute == nil {
		return true
	}
	dayMatches := matches[2] && matches[4]
	if parts[2] != "*" && parts[4] != "*" {
		dayMatches = matches[2] || matches[4]
	}
	return matches[0] && matches[1] && dayMatches && matches[3]
}
