// Package i18n is for the text that the backend writes itself and sends outside
// the app. Text that the app shows lives in frontend/messages.
package i18n

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const english = "en"

// Text is one message in both languages.
type Text struct{ ID, EN string }

// In formats the message in locale. Anything but "en" gets Indonesian.
func (t Text) In(locale string, args ...any) string {
	format := t.ID
	if locale == english {
		format = t.EN
	}
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// Count formats one for a count of 1 and other for any other count.
func Count(locale string, n int, one, other Text) string {
	if n == 1 {
		return one.In(locale, n)
	}
	return other.In(locale, n)
}

var weekdays = [...]Text{
	{"Minggu", "Sunday"}, {"Senin", "Monday"}, {"Selasa", "Tuesday"}, {"Rabu", "Wednesday"},
	{"Kamis", "Thursday"}, {"Jumat", "Friday"}, {"Sabtu", "Saturday"},
}

var months = [...]struct{ full, short Text }{
	{Text{"Januari", "January"}, Text{"Jan", "Jan"}},
	{Text{"Februari", "February"}, Text{"Feb", "Feb"}},
	{Text{"Maret", "March"}, Text{"Mar", "Mar"}},
	{Text{"April", "April"}, Text{"Apr", "Apr"}},
	{Text{"Mei", "May"}, Text{"Mei", "May"}},
	{Text{"Juni", "June"}, Text{"Jun", "Jun"}},
	{Text{"Juli", "July"}, Text{"Jul", "Jul"}},
	{Text{"Agustus", "August"}, Text{"Agu", "Aug"}},
	{Text{"September", "September"}, Text{"Sep", "Sep"}},
	{Text{"Oktober", "October"}, Text{"Okt", "Oct"}},
	{Text{"November", "November"}, Text{"Nov", "Nov"}},
	{Text{"Desember", "December"}, Text{"Des", "Dec"}},
}

// Date is a date with its weekday, without the year.
func Date(locale string, date time.Time) string {
	return fmt.Sprintf("%s, %d %s", weekdays[date.Weekday()].In(locale), date.Day(), months[date.Month()-1].full.In(locale))
}

// ShortDate is a day and an abbreviated month.
func ShortDate(locale string, date time.Time) string {
	return fmt.Sprintf("%d %s", date.Day(), months[date.Month()-1].short.In(locale))
}

// Decimal writes a number with one decimal.
func Decimal(locale string, value float64) string {
	text := strconv.FormatFloat(value, 'f', 1, 64)
	if locale == english {
		return text
	}
	return strings.Replace(text, ".", ",", 1)
}
