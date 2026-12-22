package goals

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const maxWholeDigits = 12
const maxUnitRunes = 50

var decimalPattern = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]+))?$`)

// ParseAmount reads a positive JSON number with at most 12 digits before and 2
// after the point, without rounding. It converts the literal to a coefficient and
// base-ten exponent. Its bounds are checked before any zeroes are appended for scientific notation.
func ParseAmount(literal string) (pgtype.Numeric, bool) {
	parts := decimalPattern.FindStringSubmatch(literal)
	if parts == nil {
		return pgtype.Numeric{}, false
	}
	var shift int64
	if parts[3] != "" {
		var err error
		shift, err = strconv.ParseInt(parts[3], 10, 32)
		if err != nil {
			return pgtype.Numeric{}, false
		}
	}
	digits := strings.TrimLeft(parts[1]+parts[2], "0")
	scale := int64(len(parts[2])) - shift
	if digits == "" || scale > 2 || int64(len(digits))-scale > maxWholeDigits {
		return pgtype.Numeric{}, false
	}
	coefficient, ok := new(big.Int).SetString(digits+strings.Repeat("0", int(2-scale)), 10)
	return pgtype.Numeric{Int: coefficient, Exp: -2, Valid: ok}, ok
}

// ParseImportTarget accepts a plain positive decimal with a dot or comma separator.
// A three-digit fractional part could denote thousands and is rejected.
func ParseImportTarget(literal string) (pgtype.Numeric, bool) {
	if strings.ContainsAny(literal, "eE") {
		return pgtype.Numeric{}, false
	}
	return ParseAmount(strings.ReplaceAll(literal, ",", "."))
}
