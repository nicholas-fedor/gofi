// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strconv"
	"time"
)

// Relative times, from the 200x50 Albums board and the Recently played board.
const (
	// hoursPerDay is the hours in a day.
	hoursPerDay = 24
	// daysPerWeek is the days in a week.
	daysPerWeek = 7
	// monthsPerYear is the months in a year.
	monthsPerYear = 12
	// daysPerYear is the days in a year, which months divide into twelve equal parts.
	daysPerYear = 365
	// agoCopy follows the count and unit of a relative time, as in 3 d ago.
	agoCopy = " ago"
	// yesterdayCopy is a time the day before.
	yesterdayCopy = "yesterday"
	// justNowCopy is an added time less than an hour ago, or past the clock's.
	justNowCopy = "just now"
	// nowCopy is a play that started under a minute ago.
	nowCopy = "now"
	// minutesAgoCopy follows the minutes of a play that started under an hour ago.
	minutesAgoCopy = " min" + agoCopy
	// hoursAgoCopy follows the hours of a time earlier the same day.
	hoursAgoCopy = " h" + agoCopy
	// thisYearLayout is the date of a play of this year, as in "2 Oct".
	thisYearLayout = "2 Jan"
	// otherYearLayout is the date of a play of another year, as in "14 Aug 2025".
	otherYearLayout = "2 Jan 2006"
	// weekdayLayout is the day of a play of the last week, as in "Sun".
	weekdayLayout = "Mon"
)

// AddedAgo describes how long ago something was added in whole units, as the Albums table's
// added time column shows it:
//   - "just now" under an hour.
//   - then hours (2 h ago).
//   - "yesterday" from a day.
//   - days (3 d ago) from two.
//   - weeks (1 wk ago) from seven.
//   - months (1 mo ago) from a twelfth of a year.
//   - years (1 yr ago) from a year.
//
// An added time later than the time to count from reads "just now". Each unit is a fixed length of
// time. The text is the same in every time zone.
//
// Parameters:
//   - added: when it was added, or the zero time when unknown.
//   - now: the time to count from, or the zero time where the column does not show.
//
// Returns:
//   - string: the text, or "" when either time is the zero time.
func AddedAgo(added, now time.Time) string {
	if added.IsZero() || now.IsZero() {
		return ""
	}

	age := now.Sub(added)
	days := int(age / (hoursPerDay * time.Hour))

	switch {
	case age < time.Hour:
		return justNowCopy
	case days < 1:
		return strconv.Itoa(int(age/time.Hour)) + hoursAgoCopy
	case days == 1:
		return yesterdayCopy
	case days < daysPerWeek:
		return strconv.Itoa(days) + " d" + agoCopy
	case days*monthsPerYear < daysPerYear:
		return strconv.Itoa(days/daysPerWeek) + " wk" + agoCopy
	case days < daysPerYear:
		return strconv.Itoa(days*monthsPerYear/daysPerYear) + " mo" + agoCopy
	default:
		return strconv.Itoa(days/daysPerYear) + " yr" + agoCopy
	}
}

// PlayedAgo says when a play started, as the Recently played detail's Played column shows it.
// It reads the first of these that fits:
//   - now under a minute ago.
//   - the minutes under an hour ago.
//   - the hours earlier the same day.
//   - yesterday.
//   - the weekday within the last week.
//   - the day and month this year.
//   - the day, month and year before.
//
// The days count by the dates in the time zone of the time now. A play in the last hour of
// yesterday is a day before one in the first hour of today.
//
// Parameters:
//   - started: when the play started.
//   - now: the time now.
//
// Returns:
//   - string: the text, such as "2 min ago", "Sun", "2 Oct" or "14 Aug 2025".
func PlayedAgo(started, now time.Time) string {
	started = started.In(now.Location())

	age := now.Sub(started)
	days := calendarDays(started, now)

	switch {
	case age < time.Minute:
		return nowCopy
	case age < time.Hour:
		return strconv.Itoa(int(age/time.Minute)) + minutesAgoCopy
	case days == 0:
		return strconv.Itoa(int(age/time.Hour)) + hoursAgoCopy
	case days == 1:
		return yesterdayCopy
	case days < daysPerWeek:
		return started.Format(weekdayLayout)
	case started.Year() == now.Year():
		return started.Format(thisYearLayout)
	default:
		return started.Format(otherYearLayout)
	}
}

// calendarDays counts the days from the date of one time to the date of a later one. A time in
// the last hour of yesterday is a day before one in the first hour of today.
//
// Parameters:
//   - from: the earlier time.
//   - to: the later time, in the zone the dates are counted in.
//
// Returns:
//   - int: the days between their dates.
func calendarDays(from, to time.Time) int {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)

	return int(end.Sub(start) / (hoursPerDay * time.Hour))
}
