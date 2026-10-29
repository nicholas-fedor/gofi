// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package notify

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/desktop/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// sender shows a notification.
type sender interface {
	// send shows a notification with summary and body.
	send(ctx context.Context, summary, body string) error
}

// track names what a notification shows: an entry, and the live stream title it had.
type track struct {
	// title is the live stream title, or "".
	title string
	// id is the entry ID, or 0 for nothing.
	id uint64
}

// watcher turns snapshots into notifications, at most one per track and one every 2 seconds.
type watcher struct {
	// sentAt is when the last notification was sent.
	sentAt time.Time
	// out shows the notifications.
	out sender
	// cfg holds the setting that turns notifications on and off.
	cfg settings.Reader
	// log receives the failures.
	log *zerolog.Logger
	// shown is the track last shown, or the one on when the watch began.
	shown track
	// failed reports whether a failed send was already logged at Info.
	failed bool
}

const (
	// minGap is the least time between two notifications.
	minGap = 2 * time.Second
	// separator joins the parts of a line, as the TUI does.
	separator = " · "
)

// newWatcher returns a watcher that shows notifications through out.
//
// Parameters:
//   - out: shows the notifications.
//   - cfg: holds the setting that turns notifications on and off.
//   - log: receives the failures.
//
// Returns:
//   - *watcher: the watcher.
func newWatcher(out sender, cfg settings.Reader, log *zerolog.Logger) *watcher {
	return &watcher{sentAt: time.Time{}, out: out, cfg: cfg, log: log, shown: track{title: "", id: 0}, failed: false}
}

// offer shows the current track of st at once when it plays a track not yet shown and the
// 2-second gap since the last notification has passed. When the gap has not passed, it returns
// when the gap ends, for the watch to look at the latest snapshot again then.
//
// Parameters:
//   - ctx: bounds the setting read and the send.
//   - st: the snapshot.
//
// Returns:
//   - <-chan [time.Time]: receives when the gap ends, or nil when the track showed or is not due.
func (w *watcher) offer(ctx context.Context, st *playback.State) <-chan time.Time {
	if !w.wanted(st) {
		return nil
	}

	wait := time.Until(w.sentAt.Add(minGap))
	if wait > 0 {
		return time.After(wait)
	}

	w.show(ctx, st)

	return nil
}

// show shows the current track of st, when the setting is on. Either way, the track counts as
// shown, so it is not looked at again.
//
// Parameters:
//   - ctx: bounds the setting read and the send.
//   - st: the snapshot.
func (w *watcher) show(ctx context.Context, st *playback.State) {
	w.shown = trackOf(st)

	on, err := settings.Get(ctx, w.cfg, settings.Notifications)
	if err != nil {
		w.log.Debug().Err(err).Msg("could not read whether notifications are on")

		return
	}

	if !on {
		return
	}

	w.sentAt = time.Now()

	summary, body := message(st)

	err = w.out.send(ctx, summary, body)
	if err == nil {
		return
	}

	// A desktop without a notification service fails every send, so only the first is news.
	if w.failed {
		w.log.Debug().Err(err).Msg("could not show a notification")

		return
	}

	w.failed = true

	w.log.Info().Err(err).Msg("could not show a notification")
}

// wanted reports whether st plays a track not yet shown. A track that is opening is not playing
// yet, so it shows once it starts.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - bool: whether a notification is due for st.
func (w *watcher) wanted(st *playback.State) bool {
	return st.Heard() && st.Index() >= 0 && trackOf(st) != w.shown
}

// watch shows notifications for the snapshots of states until it closes or ctx ends. It also
// stops once the bus connection closes. The first snapshot only sets what is on. A track that
// turns up within 2 seconds after a notification waits for that gap to end. Then it shows only
// if it is still playing.
//
// Parameters:
//   - ctx: cancellation for the watch.
//   - states: the subscription.
//   - lost: closed once the bus connection closes.
//
// Returns:
//   - error: [sessionbus.ErrLost] when the connection closed first.
func (w *watcher) watch(ctx context.Context, states <-chan playback.State, lost <-chan struct{}) error {
	first, ok := <-states
	if !ok {
		return nil
	}

	w.shown = trackOf(&first)

	var (
		latest playback.State
		due    <-chan time.Time
	)

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-lost:
			return sessionbus.ErrLost
		case st, open := <-states:
			if !open {
				return nil
			}

			latest = st

			if due == nil {
				due = w.offer(ctx, &latest)
			}
		case <-due:
			due = nil

			if w.wanted(&latest) {
				w.show(ctx, &latest)
			}
		}
	}
}

// message returns the notification for the current entry of st: the title and the artist as the
// summary, and the album and the year as the body. A live stream's title is the title and the
// station is the artist, as the TUI shows it.
//
// Parameters:
//   - st: a snapshot with a current entry.
//
// Returns:
//   - summary: the title line.
//   - body: the album line, or "" when neither is known.
func message(st *playback.State) (summary, body string) { //nolint:nonamedreturns // Same-type returns need names.
	item := st.Queue[st.Index()].Item

	title, artist := item.Title, item.Artist
	if st.StreamTitle != "" {
		title, artist = st.StreamTitle, item.Title
	}

	year := ""
	if item.Year > 0 {
		year = strconv.Itoa(item.Year)
	}

	return join(title, artist), join(item.Album, year)
}

// join joins the parts that are known with the separator.
//
// Parameters:
//   - parts: the parts, with "" for unknown ones.
//
// Returns:
//   - string: the joined parts.
func join(parts ...string) string {
	known := make([]string, 0, len(parts))

	for _, part := range parts {
		if part != "" {
			known = append(known, part)
		}
	}

	return strings.Join(known, separator)
}

// trackOf returns the track st has on.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - track: the current entry and its live stream title, or the zero track when none is
//     current.
func trackOf(st *playback.State) track {
	if st.Index() < 0 {
		return track{title: "", id: 0}
	}

	return track{title: st.StreamTitle, id: st.Current}
}
