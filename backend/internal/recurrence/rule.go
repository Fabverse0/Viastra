package recurrence

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// ErrorKind identifies why a rule or query was rejected.
type ErrorKind string

const (
	InvalidRule       ErrorKind = "invalid_rule"
	UnsupportedRule   ErrorKind = "unsupported_rule"
	RuleTooLong       ErrorKind = "rule_too_long"
	InvalidDate       ErrorKind = "invalid_date"
	InvalidRange      ErrorKind = "invalid_range"
	RangeTooLarge     ErrorKind = "range_too_large"
	TooManyResults    ErrorKind = "too_many_results"
	ScanLimitExceeded ErrorKind = "scan_limit_exceeded"
)

// Error describes a validation or expansion failure. Part names the relevant
// rule component or query argument when applicable.
type Error struct {
	Kind   ErrorKind
	Part   string
	Reason string
}

func (e *Error) Error() string {
	if e.Part == "" {
		return "recurrence: " + e.Reason
	}
	return "recurrence " + e.Part + ": " + e.Reason
}

const (
	// MaxRuleBytes is the maximum length of the original input, including any prefix.
	MaxRuleBytes   = 1024
	maxRuleInteger = math.MaxInt32
	untilLayout    = "20060102"
)

type frequency string

const (
	daily   frequency = "DAILY"
	weekly  frequency = "WEEKLY"
	monthly frequency = "MONTHLY"
	yearly  frequency = "YEARLY"
)

var weekdayNames = [...]string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

type weekday struct {
	index   int // Monday is 0.
	ordinal int // 0 means any occurrence of the weekday.
}

// Rule is an immutable recurrence rule returned by Parse.
type Rule struct {
	freq      frequency
	interval  int
	count     int
	until     Date
	weekdays  []weekday
	monthDays []int
	months    []int
}

// Parse reads a single case-insensitive RRULE, with an optional RRULE: prefix.
// UNTIL must be a date in YYYYMMDD form. The week starts on Monday.
func Parse(input string) (Rule, error) {
	if len(input) > MaxRuleBytes {
		return Rule{}, &Error{Kind: RuleTooLong, Reason: "rule exceeds 1024 bytes"}
	}
	for i := range len(input) {
		if input[i] <= ' ' || input[i] >= 127 {
			return Rule{}, &Error{Kind: InvalidRule, Reason: "rule must contain printable ASCII without spaces"}
		}
	}

	r := Rule{interval: 1}
	seen := make(map[string]bool)
	input = strings.TrimPrefix(strings.ToUpper(input), "RRULE:")
	for part := range strings.SplitSeq(input, ";") {
		key, value, found := strings.Cut(part, "=")
		if !found || key == "" || value == "" {
			return Rule{}, &Error{Kind: InvalidRule, Reason: "expected KEY=VALUE rule parts"}
		}
		if seen[key] {
			return Rule{}, &Error{Kind: InvalidRule, Part: key, Reason: "duplicate rule part"}
		}
		seen[key] = true
		if err := r.parsePart(key, value); err != nil {
			return Rule{}, err
		}
	}

	if r.freq == "" {
		return Rule{}, &Error{Kind: InvalidRule, Part: "FREQ", Reason: "required"}
	}
	if r.count != 0 && r.until.ordinal != 0 {
		return Rule{}, &Error{Kind: InvalidRule, Part: "COUNT", Reason: "cannot be combined with UNTIL"}
	}
	if r.freq == weekly && len(r.monthDays) > 0 {
		return Rule{}, &Error{Kind: InvalidRule, Part: "BYMONTHDAY", Reason: "cannot be used with WEEKLY"}
	}
	if r.freq == daily || r.freq == weekly {
		for _, day := range r.weekdays {
			if day.ordinal != 0 {
				return Rule{}, &Error{Kind: InvalidRule, Part: "BYDAY", Reason: "ordinal weekdays require MONTHLY or YEARLY"}
			}
		}
	}
	return r, nil
}

func (r *Rule) parsePart(key, value string) error {
	var ok bool
	switch key {
	case "FREQ":
		switch frequency(value) {
		case daily, weekly, monthly, yearly:
			r.freq = frequency(value)
			return nil
		default:
			return &Error{Kind: UnsupportedRule, Part: key, Reason: "supported frequencies are DAILY, WEEKLY, MONTHLY and YEARLY"}
		}
	case "INTERVAL":
		r.interval, ok = parseNumber(value, maxRuleInteger, MaxRuleBytes, false)
	case "COUNT":
		r.count, ok = parseNumber(value, maxRuleInteger, MaxRuleBytes, false)
	case "UNTIL":
		r.until, ok = parseDate(value, untilLayout)
		if !ok {
			return &Error{Kind: InvalidRule, Part: key, Reason: "expected a valid YYYYMMDD date"}
		}
		return nil
	case "BYDAY":
		r.weekdays, ok = parseWeekdays(value)
	case "BYMONTHDAY":
		r.monthDays, ok = parseNumbers(value, 31, true)
	case "BYMONTH":
		r.months, ok = parseNumbers(value, 12, false)
	default:
		return &Error{Kind: UnsupportedRule, Part: key, Reason: "unsupported rule part"}
	}
	if !ok {
		return &Error{Kind: InvalidRule, Part: key, Reason: "value outside the allowed format or bounds"}
	}
	return nil
}

func parseNumber(value string, limit, maxDigits int, signed bool) (int, bool) {
	digits := value
	if signed && (strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+")) {
		digits = value[1:]
	}
	if len(digits) == 0 || len(digits) > maxDigits {
		return 0, false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(value, 10, 32)
	return int(n), err == nil && n != 0 && n >= -int64(limit) && n <= int64(limit)
}

func parseNumbers(value string, limit int, signed bool) ([]int, bool) {
	var numbers []int
	for item := range strings.SplitSeq(value, ",") {
		n, ok := parseNumber(item, limit, 2, signed)
		if !ok {
			return nil, false
		}
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	return slices.Compact(numbers), true
}

func parseWeekdays(value string) ([]weekday, bool) {
	var days []weekday
	for item := range strings.SplitSeq(value, ",") {
		if len(item) < 2 {
			return nil, false
		}
		prefix, name := item[:len(item)-2], item[len(item)-2:]
		index := slices.Index(weekdayNames[:], name)
		if index < 0 {
			return nil, false
		}
		day := weekday{index: index}
		if prefix != "" {
			n, ok := parseNumber(prefix, 53, 2, true)
			if !ok {
				return nil, false
			}
			day.ordinal = n
		}
		days = append(days, day)
	}
	slices.SortFunc(days, func(a, b weekday) int {
		if a.index != b.index {
			return cmp.Compare(a.index, b.index)
		}
		return cmp.Compare(a.ordinal, b.ordinal)
	})
	return slices.Compact(days), true
}

// String returns the normalized rule without the RRULE: prefix.
func (r Rule) String() string {
	if r.freq == "" {
		return ""
	}
	parts := []string{"FREQ=" + string(r.freq)}
	if r.interval != 1 {
		parts = append(parts, "INTERVAL="+strconv.Itoa(r.interval))
	}
	if len(r.weekdays) > 0 {
		days := make([]string, 0, len(r.weekdays))
		for _, day := range r.weekdays {
			name := weekdayNames[day.index]
			if day.ordinal != 0 {
				name = strconv.Itoa(day.ordinal) + name
			}
			days = append(days, name)
		}
		parts = append(parts, "BYDAY="+strings.Join(days, ","))
	}
	if len(r.monthDays) > 0 {
		parts = append(parts, "BYMONTHDAY="+joinNumbers(r.monthDays))
	}
	if len(r.months) > 0 {
		parts = append(parts, "BYMONTH="+joinNumbers(r.months))
	}
	if r.count != 0 {
		parts = append(parts, "COUNT="+strconv.Itoa(r.count))
	}
	if r.until.ordinal != 0 {
		parts = append(parts, "UNTIL="+r.until.utc().Format(untilLayout))
	}
	return strings.Join(parts, ";")
}

func joinNumbers(numbers []int) string {
	values := make([]string, 0, len(numbers))
	for _, n := range numbers {
		values = append(values, strconv.Itoa(n))
	}
	return strings.Join(values, ",")
}
