package i18n

import (
	"fmt"
	"time"
)

// Short month names as the browser's Intl.DateTimeFormat printed them inside a full date
// (day: 2-digit, month: short, year: numeric) in the Vue app.
var shortMonths = map[Locale][12]string{
	"pt-BR": {"jan.", "fev.", "mar.", "abr.", "mai.", "jun.", "jul.", "ago.", "set.", "out.", "nov.", "dez."},
	"en":    {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"es":    {"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
	"fr":    {"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
	"de":    {"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
}

func monthName(l Locale, m time.Month) string {
	names, ok := shortMonths[l]
	if !ok {
		names = shortMonths["en"]
	}
	return names[m-1]
}

// dayMonth renders "day + short month" in the locale's order.
func dayMonth(l Locale, t time.Time) string {
	d, m := fmt.Sprintf("%02d", t.Day()), monthName(l, t.Month())
	switch l {
	case "en":
		return m + " " + d
	case "pt-BR":
		return d + " de " + m
	case "de":
		return d + ". " + m
	default:
		return d + " " + m
	}
}

// FormatDate renders a timestamp in local time like the Vue formatDate helper; nil gives the
// "date unknown" label.
func FormatDate(l Locale, t *time.Time) string {
	if t == nil {
		return T(l, "time.date_unknown")
	}
	lt := t.In(time.Local)
	year := lt.Year()
	switch l {
	case "en":
		return fmt.Sprintf("%s, %d, %s", dayMonth(l, lt), year, lt.Format("03:04 PM"))
	case "pt-BR":
		return fmt.Sprintf("%s de %d, %s", dayMonth(l, lt), year, lt.Format("15:04"))
	default:
		return fmt.Sprintf("%s %d, %s", dayMonth(l, lt), year, lt.Format("15:04"))
	}
}

// FormatRelative renders "just now", "N min ago", "N h ago" or the day and month.
func FormatRelative(l Locale, t *time.Time, now time.Time) string {
	if t == nil {
		return T(l, "time.never")
	}
	diff := now.Sub(*t)
	switch {
	case diff < time.Minute:
		return T(l, "time.just_now")
	case diff < time.Hour:
		return T(l, "time.minutes_ago", "count", int(diff/time.Minute))
	case diff < 24*time.Hour:
		return T(l, "time.hours_ago", "count", int(diff/time.Hour))
	}
	return dayMonth(l, t.In(time.Local))
}
