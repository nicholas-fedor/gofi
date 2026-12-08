// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Podcast is a podcast the user subscribed to, as its feed last described it.
type Podcast struct {
	// Added is when the user added the podcast.
	Added time.Time
	// Refreshed is when its feed was last fetched.
	Refreshed time.Time
	// FeedURL is the feed's address as the database keeps it. A public feed's is its full
	// address. It is shown through [private.Shown], since it can still carry something private. A
	// private feed's is what [private.Shown] shows of its full address, with a fragment that tells it
	// apart. Only the secrets store keeps the full address.
	FeedURL string
	// Title is the podcast's title.
	Title string
	// Author is who makes the podcast, or "" when the feed does not say.
	Author string
	// ImageURL is the address of the podcast's cover art, or "" when the feed gives none or the
	// feed is private.
	ImageURL string
	// ETag is the validator the server sent with the feed last, or "".
	ETag string
	// LastModified is the Last-Modified time the server sent with the feed last, or "".
	LastModified string
	// ID identifies the podcast.
	ID int64
	// Episodes is how many episodes gofi keeps of the podcast.
	Episodes int
	// Private reports whether the feed's full address is in the secrets store. The database then
	// keeps no address from the feed.
	Private bool
}

// podcastColumns are the columns of a podcast row, its episode count last, in the order a scan
// reads them.
const podcastColumns = `p.id, p.feed_url, p.title, p.author, p.image_url, p.added, p.refreshed, p.etag,
	p.last_modified, p.private, (SELECT count(*) FROM episodes e WHERE e.podcast_id = p.id)`

// Errors about which podcast or episode a command names, each the caller's mistake.
var (
	// ErrExists is returned for a feed the user already added.
	ErrExists = refusal.New("that podcast is already added")
	// ErrNoPodcast is returned for a name no podcast has.
	ErrNoPodcast = refusal.New("no podcast matches")
	// ErrNoEpisode is returned for an episode no episode of the podcast is.
	ErrNoEpisode = refusal.New("no episode matches")
	// errAmbiguous is returned for a name that more than one podcast or episode matches.
	errAmbiguous = refusal.New("more than one matches")
)

// Find returns the podcast a command names: the one whose title is name, ignoring case, else
// the only one whose title holds name. A name that is a feed address finds the podcast of that
// feed. That holds for a private feed too, whose full address only the secrets store keeps. A
// failure shows only the address's scheme and host, since the rest can be a private feed's
// token.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - name: the title, part of it, or the feed address.
//
// Returns:
//   - Podcast: the podcast.
//   - error: [ErrNoPodcast], a refusal that lists the podcasts that match when more than one
//     does, or the query failure.
func Find(ctx context.Context, db *store.Store, name string) (Podcast, error) {
	name = strings.TrimSpace(name)

	all, err := List(ctx, db)
	if err != nil {
		return Podcast{}, err
	}

	if feed.CheckURL(name) != nil {
		return pick(all, name, func(p *Podcast) string { return p.Title }, ErrNoPodcast)
	}

	kept := private.Kept(name)

	for _, podcast := range all {
		if podcast.FeedURL == name || podcast.FeedURL == kept {
			return podcast, nil
		}
	}

	return Podcast{}, fmt.Errorf("%w: no feed at %s", ErrNoPodcast, private.OriginOf(name))
}

// Get returns the podcast with id.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - id: the podcast's ID.
//
// Returns:
//   - Podcast: the podcast.
//   - error: [ErrNoPodcast], or the query failure.
func Get(ctx context.Context, db *store.Store, id int64) (Podcast, error) {
	found, err := queryPodcasts(ctx, db, `WHERE p.id = ?`, id)
	if err != nil {
		return Podcast{}, err
	}

	if len(found) == 0 {
		return Podcast{}, fmt.Errorf("%w: %d", ErrNoPodcast, id)
	}

	return found[0], nil
}

// List returns every podcast, by title.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - []Podcast: the podcasts, with their episode counts.
//   - error: the query failure.
func List(ctx context.Context, db *store.Store) ([]Podcast, error) {
	return queryPodcasts(ctx, db, `ORDER BY p.title COLLATE NOCASE, p.id`)
}

// remove deletes a podcast's row, with its episodes.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the podcast's ID.
//
// Returns:
//   - error: the write failure.
func remove(ctx context.Context, db *store.Store, id int64) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `DELETE FROM podcasts WHERE id = ?`, id)
		if execErr != nil {
			return fmt.Errorf("delete: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove podcast: %w", err)
	}

	return nil
}

// pick finds what a command names among items: the one whose text is name, ignoring case, else
// the only one whose text holds name, ignoring case.
//
// Parameters:
//   - items: the candidates.
//   - name: what the command names.
//   - text: returns an item's text, such as its title.
//   - none: the error when none matches, such as [ErrNoPodcast].
//
// Returns:
//   - T: the item.
//   - error: none when no item matches, or a refusal that lists the items that match when more
//     than one does.
//
//nolint:ireturn // T is the caller's own element type.
func pick[T any](items []T, name string, text func(item *T) string, none error) (T, error) {
	var (
		zero    T
		matches []int
	)

	lower := strings.ToLower(name)

	for i := range items {
		title := strings.ToLower(text(&items[i]))

		if title == lower {
			return items[i], nil
		}

		if lower != "" && strings.Contains(title, lower) {
			matches = append(matches, i)
		}
	}

	switch len(matches) {
	case 0:
		return zero, fmt.Errorf("%w: %s", none, name)
	case 1:
		return items[matches[0]], nil
	default:
		names := make([]string, 0, len(matches))
		for _, i := range matches {
			names = append(names, text(&items[i]))
		}

		return zero, fmt.Errorf("%w: %s", errAmbiguous, strings.Join(names, ", "))
	}
}

// queryPodcasts reads podcasts matching a WHERE or ORDER BY clause.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - clause: the SQL after FROM, a constant.
//   - args: the clause's arguments.
//
// Returns:
//   - []Podcast: the podcasts.
//   - error: the query failure.
func queryPodcasts(ctx context.Context, db *store.Store, clause string, args ...any) ([]Podcast, error) {
	found, err := store.Rows(ctx, db.Read(), scanPodcast, `SELECT `+podcastColumns+` FROM podcasts p `+clause, args...)
	if err != nil {
		return nil, fmt.Errorf("list podcasts: %w", err)
	}

	return found, nil
}

// scanPodcast reads one row of a podcasts query.
//
// Parameters:
//   - rows: the rows, at the row to read.
//
// Returns:
//   - Podcast: the podcast.
//   - error: the scan failure.
func scanPodcast(rows *sql.Rows) (Podcast, error) {
	var (
		podcast          Podcast
		added, refreshed int64
	)

	err := rows.Scan(&podcast.ID, &podcast.FeedURL, &podcast.Title, &podcast.Author, &podcast.ImageURL,
		&added, &refreshed, &podcast.ETag, &podcast.LastModified, &podcast.Private, &podcast.Episodes)
	if err != nil {
		return Podcast{}, fmt.Errorf("read podcast: %w", err)
	}

	podcast.Added, podcast.Refreshed = time.Unix(added, 0), unixTime(refreshed)

	return podcast, nil
}

// unixTime turns Unix seconds into a time, with 0 for the zero time.
//
// Parameters:
//   - seconds: the Unix seconds, or 0 when unknown.
//
// Returns:
//   - [time.Time]: the time, or the zero time.
func unixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}

	return time.Unix(seconds, 0)
}

// unixSeconds turns a time into Unix seconds, with 0 for the zero time.
//
// Parameters:
//   - at: the time.
//
// Returns:
//   - int64: the Unix seconds, or 0.
func unixSeconds(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}

	return at.Unix()
}

// Shareable returns the feeds a subscription list has by default, which are the public ones. A
// private feed's address is either in the secrets store or still has its credentials in it, and
// the list leaves it out.
//
// Parameters:
//   - all: the podcasts.
//
// Returns:
//   - []feed.Outline: the public podcasts' feeds, in the order of all.
//   - int: how many private ones were left out.
func Shareable(all []Podcast) ([]feed.Outline, int) {
	public := make([]feed.Outline, 0, len(all))

	for i := range all {
		if !all[i].Private && !private.Is(all[i].FeedURL) {
			public = append(public, feed.Outline{Title: all[i].Title, URL: all[i].FeedURL})
		}
	}

	return public, len(all) - len(public)
}

// Revealed returns the feeds of the podcasts with each private feed's full address from the
// secrets store. It serves a subscription list the user asks to hold those addresses.
//
// Parameters:
//   - ctx: bounds the store's calls.
//   - creds: the secrets store.
//   - all: the podcasts.
//
// Returns:
//   - []feed.Outline: the feeds, in the order of all.
//   - error: the store failure, which gives the podcast's title.
func Revealed(ctx context.Context, creds secrets.Store, all []Podcast) ([]feed.Outline, error) {
	revealed := make([]feed.Outline, 0, len(all))

	for i := range all {
		address := all[i].FeedURL

		if all[i].Private {
			full, err := creds.Get(ctx, private.FeedItem(all[i].ID))
			if err != nil {
				return nil, fmt.Errorf("read the feed's address of %s: %w", all[i].Title, err)
			}

			address = full.Reveal()
		}

		revealed = append(revealed, feed.Outline{Title: all[i].Title, URL: address})
	}

	return revealed, nil
}
