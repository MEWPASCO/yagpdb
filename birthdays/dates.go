package birthdays

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var monthNames = map[string]time.Month{
	"jan": 1, "januar": 1, "january": 1, "jän": 1, "jänner": 1,
	"feb": 2, "februar": 2, "february": 2,
	"mar": 3, "march": 3, "mär": 3, "märz": 3, "maerz": 3, "mrz": 3,
	"apr": 4, "april": 4,
	"may": 5, "mai": 5,
	"jun": 6, "june": 6, "juni": 6,
	"jul": 7, "july": 7, "juli": 7,
	"aug": 8, "august": 8,
	"sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10, "okt": 10, "oktober": 10,
	"nov": 11, "november": 11,
	"dec": 12, "december": 12, "dez": 12, "dezember": 12,
}

var dateParts = regexp.MustCompile(`\d+|\p{L}+`)

type dateError string

func (e dateError) Error() string { return string(e) }

const errUnclear = dateError("I can't read that date")

// parseDate understands "24 March", "March 24th 1999", "24.3.", "24/03/1999" and "1999-03-24".
// Numbers alone are always day first.
func parseDate(s string, now time.Time) (Birthday, error) {
	var numbers []int
	var b Birthday
	for _, part := range dateParts.FindAllString(strings.ToLower(s), -1) {
		if n, err := strconv.Atoi(part); err == nil {
			numbers = append(numbers, n)
			continue
		}
		switch part {
		case "st", "nd", "rd", "th", "of", "the", "am", "der", "den":
			continue
		}
		m, ok := monthNames[part]
		if !ok || b.Month != 0 {
			return b, errUnclear
		}
		b.Month = m
	}

	if len(numbers) > 1 && numbers[0] > 31 { // year first
		if b.Month == 0 && len(numbers) == 3 {
			numbers[0], numbers[2] = numbers[2], numbers[0]
		} else {
			numbers = append(numbers[1:], numbers[0])
		}
	}
	want := 2
	if b.Month != 0 {
		want = 1
	}
	if len(numbers) != want && len(numbers) != want+1 {
		return b, errUnclear
	}
	b.Day = numbers[0]
	if b.Month == 0 {
		b.Month = time.Month(numbers[1])
	}
	if len(numbers) == want+1 {
		b.Year = numbers[want]
		if b.Year < 1900 || b.Year > now.Year() {
			return b, dateError("That year can't be right, please write all 4 digits")
		}
	}

	if b.Month < 1 || b.Month > 12 {
		return b, dateError("There are only 12 months. The day comes first, like 24.3.")
	}
	checkYear := b.Year
	if checkYear == 0 {
		checkYear = 2000 // a leap year
	}
	date := time.Date(checkYear, b.Month, b.Day, 0, 0, 0, 0, now.Location())
	if b.Day < 1 || date.Day() != b.Day {
		return b, dateError("That day doesn't exist")
	}
	if b.Year != 0 && now.AddDate(-13, 0, 0).Before(date) {
		return b, dateError("Discord is only for people from 13 up, so that year can't be right")
	}
	return b, nil
}

func (b Birthday) dateText() string { return fmt.Sprintf("%d %s", b.Day, b.Month) }

// in returns the day it is celebrated in a year.
func (b Birthday) in(year int, loc *time.Location) time.Time {
	if b.Month == time.February && b.Day == 29 && !leapYear(year) {
		return time.Date(year, b.Month, 28, 0, 0, 0, 0, loc)
	}
	return time.Date(year, b.Month, b.Day, 0, 0, 0, 0, loc)
}

// next returns the next celebration (today counts) and the age they turn then, 0 if unknown.
func (b Birthday) next(now time.Time) (day time.Time, age int) {
	today := midnight(now)
	day = b.in(today.Year(), today.Location())
	if day.Before(today) {
		day = b.in(today.Year()+1, today.Location())
	}
	if b.Year != 0 {
		age = day.Year() - b.Year
	}
	return day, age
}

// daysUntil counts calendar days, not hours, so summer time doesn't matter.
func daysUntil(now, day time.Time) int {
	utc := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(utc(day).Sub(utc(now)).Hours() / 24)
}

// daysToCelebrate: one day, plus 29 February on the 28th if there is no 29th this year.
func daysToCelebrate(today time.Time) []Birthday {
	days := []Birthday{{Day: today.Day(), Month: today.Month()}}
	if today.Month() == time.February && today.Day() == 28 && !leapYear(today.Year()) {
		days = append(days, Birthday{Day: 29, Month: time.February})
	}
	return days
}

func sortByNext(list []Birthday, now time.Time) {
	slices.SortFunc(list, func(a, b Birthday) int {
		x, _ := a.next(now)
		y, _ := b.next(now)
		if c := x.Compare(y); c != 0 {
			return c
		}
		return int(a.UserID>>22 - b.UserID>>22)
	})
}

func leapYear(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
