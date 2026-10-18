// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// heardPlays are the plays of the history, newest first, each with whether it can still play.
type heardPlays struct {
	// plays are the plays.
	plays []history.Play
	// found tells whether each play can still play, one per play.
	found []playlists.Availability
}

// Copy and layout of the Recently played detail, from its board.
const (
	// playedTitle heads the column of when each play started.
	playedTitle = "Played"
	// playedWidth is the width of the Played column, which holds 14 Aug 2025.
	playedWidth = 11
	// playsNoun counts the plays in the detail's meta row, as in 1,204 plays.
	playsNoun = "play"
	// nowCopy is when a play that started under a minute ago started.
	nowCopy = "now"
	// minutesAgoCopy follows the minutes of a play that started under an hour ago.
	minutesAgoCopy = " min" + agoCopy
	// hoursAgoCopy follows the hours of a play that started earlier the same day.
	hoursAgoCopy = " h" + agoCopy
	// thisYearLayout is the date of a play of this year, as in 2 Oct.
	thisYearLayout = "2 Jan"
	// otherYearLayout is the date of a play of another year, as in 14 Aug 2025.
	otherYearLayout = "2 Jan 2006"
	// weekdayLayout is the day of a play of the last week, as in Sun.
	weekdayLayout = "Mon"
	// noPlaysCopy is the one row of a history with no plays. No board shows it.
	noPlaysCopy = "No plays yet"
	// yesterdayCopy is when a play that started the day before started.
	yesterdayCopy = "yesterday"
	// agoCopy follows the count and unit of a play that started earlier today, as in 3 h ago.
	agoCopy = " ago"
	// hoursPerDay is the hours in a day.
	hoursPerDay = 24
	// daysPerWeek is the days in a week, within which a play shows its weekday.
	daysPerWeek = 7
)

// playsAvailable tells whether each play can still play: a track as gofi's own playlists tell it
// of their entries, each one checked once however many times it played, and a station's play
// while it names a station the user added.
//
// Parameters:
//   - ctx: bounds the check.
//   - checker: tells which tracks can still play, or nil to take every track as playable.
//   - plays: the plays.
//
// Returns:
//   - []playlists.Availability: one per play.
//   - error: the check failure.
func playsAvailable(
	ctx context.Context, checker playlists.Checker, plays []history.Play,
) ([]playlists.Availability, error) {
	items, places := playedTracks(plays)

	checked, err := checkTracks(ctx, checker, items)
	if err != nil {
		return nil, err
	}

	found := make([]playlists.Availability, 0, len(plays))

	for i := range plays {
		play := &plays[i]

		switch {
		case play.Source == sources.RadioKey && play.Ref == "":
			found = append(found, playlists.SourceGone)
		case play.Source == sources.RadioKey:
			found = append(found, playlists.Available)
		default:
			found = append(found, checked[places[history.Key{Source: play.Source, Ref: play.Ref}]])
		}
	}

	return found, nil
}

// playedTracks returns the tracks the plays played, each once, and where each sits among them.
// The plays of stations are left out.
//
// Parameters:
//   - plays: the plays.
//
// Returns:
//   - []playback.Item: the tracks, in the order they first show.
//   - map[history.Key]int: the place of each track among them, by its source and ref.
func playedTracks(plays []history.Play) ([]playback.Item, map[history.Key]int) {
	places := map[history.Key]int{}

	var items []playback.Item

	for i := range plays {
		key := history.Key{Source: plays[i].Source, Ref: plays[i].Ref}

		if _, ok := places[key]; ok || plays[i].Source == sources.RadioKey {
			continue
		}

		places[key] = len(items)
		items = append(items, playItem(&plays[i]))
	}

	return items, places
}

// checkTracks tells whether each track can still play.
//
// Parameters:
//   - ctx: bounds the check.
//   - checker: tells which tracks can still play, or nil to take every track as playable.
//   - items: the tracks.
//
// Returns:
//   - []playlists.Availability: one per track, any the checker did not answer for taken as
//     playable.
//   - error: the check failure.
func checkTracks(
	ctx context.Context, checker playlists.Checker, items []playback.Item,
) ([]playlists.Availability, error) {
	var answer []playlists.Availability

	if checker != nil && len(items) > 0 {
		var err error

		answer, err = checker.Check(ctx, items)
		if err != nil {
			return nil, fmt.Errorf("check plays: %w", err)
		}
	}

	checked := make([]playlists.Availability, 0, len(items))
	for i := range items {
		found := playlists.Available
		if i < len(answer) {
			found = answer[i]
		}

		checked = append(checked, found)
	}

	return checked, nil
}

// playItem returns the queue item that plays a play's track again, under its own source and ref.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - playback.Item: the item.
func playItem(play *history.Play) playback.Item {
	return playback.Item{
		Source: play.Source, Ref: play.Ref, Title: play.Title, Artist: play.Artist, Album: play.Album,
		AlbumRef: play.AlbumRef, From: playback.Origin{Source: "", Ref: ""}, Format: playback.Format{},
		Gain: playback.Gain{}, Year: play.Year, Disc: 0, Number: 0, TrackCount: 0, Duration: play.Duration,
	}
}

// playTracks returns the tracks of the plays of tracks that can still play, in order, as the
// Recently played detail's Play button queues them.
//
// Parameters:
//   - plays: the plays.
//   - found: whether each play can still play.
//
// Returns:
//   - []sources.Track: the tracks.
func playTracks(plays []history.Play, found []playlists.Availability) []sources.Track {
	tracks := make([]sources.Track, 0, len(plays))

	for i := range plays {
		if plays[i].Source != sources.RadioKey && i < len(found) && found[i] == playlists.Available {
			tracks = append(tracks, playTrack(&plays[i]))
		}
	}

	return tracks
}

// playTrack returns the track a play shows as: a track's title and artist, or a station's stream
// title in the title's place and its name in the artist's, with the station's name as the title
// when its stream named nothing.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - sources.Track: the track, under the play's source and ref.
func playTrack(play *history.Play) sources.Track {
	title, artist := play.Title, play.Artist
	if play.Source == sources.RadioKey && play.StreamTitle != "" {
		title, artist = play.StreamTitle, play.Title
	}

	return sources.Track{
		Source: play.Source, Ref: play.Ref, Title: title, Artist: artist, Album: play.Album, AlbumRef: play.AlbumRef,
		Genre: "", Format: playback.Format{}, Gain: playback.Gain{}, Year: play.Year, Disc: 0, Number: 0,
		Duration: play.Duration,
	}
}

// playedText says when a play started, by the model's clock, the first that fits: now under a
// minute ago, the minutes under an hour ago, the hours earlier the same day, yesterday, the
// weekday within the last week, the day and month this year, and the day, month and year before.
//
// Parameters:
//   - started: when the play started.
//   - now: the time now.
//
// Returns:
//   - string: the text, such as 2 min ago, Sun, 2 Oct or 14 Aug 2025.
func playedText(started, now time.Time) string {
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

// calendarDays counts the days from the date of one time to the date of a later one, so a time
// late yesterday is a day before one early today.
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
