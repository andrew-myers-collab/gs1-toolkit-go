package gs1

import (
	"fmt"
	"strconv"
	"time"
)

// Date is a GS1 YYMMDD date. Day is 0 when the label gives the month only.
type Date struct {
	Year, Month, Day int
}

func (d Date) String() string {
	if d.Day == 0 {
		return fmt.Sprintf("%04d-%02d (day not given, last day %02d)", d.Year, d.Month, DaysInMonth(d.Year, d.Month))
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

// IsLeap reports whether year is a Gregorian leap year.
func IsLeap(year int) bool {
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

// DaysInMonth gives the number of days in a month (1-12), or 0 for a bad month.
func DaysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if IsLeap(year) {
			return 29
		}
		return 28
	}
	return 0
}

// FullYear applies the GS1 century rule (General Specifications 7.12):
// YY minus the reference YY of 51 to 99 means the previous century,
// -99 to -50 the next century, else the same century.
func FullYear(yy, refYear int) int {
	century := refYear / 100 * 100
	diff := yy - refYear%100
	switch {
	case diff >= 51:
		return century - 100 + yy
	case diff <= -50:
		return century + 100 + yy
	}
	return century + yy
}

// ParseYYMMDD parses a six-digit YYMMDD value. Day "00" is allowed.
func ParseYYMMDD(s string, refYear int) (Date, error) {
	if len(s) != 6 || !AllDigits(s) {
		return Date{}, fmt.Errorf("date '%s' must be 6 digits (YYMMDD)", s)
	}
	yy, _ := strconv.Atoi(s[0:2])
	month, _ := strconv.Atoi(s[2:4])
	day, _ := strconv.Atoi(s[4:6])
	if month < 1 || month > 12 {
		return Date{}, fmt.Errorf("date '%s' has month %02d; use 01-12", s, month)
	}
	year := FullYear(yy, refYear)
	if maxDay := DaysInMonth(year, month); day > maxDay {
		return Date{}, fmt.Errorf("date '%s' has day %02d; %04d-%02d has %d days", s, day, year, month, maxDay)
	}
	return Date{year, month, day}, nil
}

// ParseYYMMDDhhmm parses a ten-digit YYMMDDhhmm value and returns the date,
// the hour and the minute. The day must be given, hour 00-23, minute 00-59.
func ParseYYMMDDhhmm(s string, refYear int) (Date, int, int, error) {
	if len(s) != 10 || !AllDigits(s) {
		return Date{}, 0, 0, fmt.Errorf("date and time '%s' must be 10 digits (YYMMDDhhmm)", s)
	}
	d, err := ParseYYMMDD(s[0:6], refYear)
	if err != nil {
		return Date{}, 0, 0, err
	}
	if d.Day == 0 {
		return Date{}, 0, 0, fmt.Errorf("date '%s' has day 00; this AI needs the day", s[0:6])
	}
	hour, _ := strconv.Atoi(s[6:8])
	minute, _ := strconv.Atoi(s[8:10])
	if hour > 23 {
		return Date{}, 0, 0, fmt.Errorf("time '%s' has hour %02d; use 00-23", s[6:10], hour)
	}
	if minute > 59 {
		return Date{}, 0, 0, fmt.Errorf("time '%s' has minute %02d; use 00-59", s[6:10], minute)
	}
	return d, hour, minute, nil
}

// CurrentYear is the current year from the system clock (UTC).
func CurrentYear() int {
	return time.Now().UTC().Year()
}
