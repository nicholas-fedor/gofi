// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Library adds, refreshes and removes the podcasts of a database, fetching their feeds. The
// running gofi holds one, and so does a command that runs without it, under the instance lock.
type Library struct {
	// db is the database.
	db *store.Store
	// client fetches the feeds.
	client *http.Client
	// now tells the time of a refresh.
	now func() time.Time
}

// Refreshed is what refreshing one podcast's feed did.
type Refreshed struct {
	// Err is why the refresh failed, or nil.
	Err error
	// Podcast is the podcast as the refresh left it.
	Podcast Podcast
	// New is how many episodes the refresh added.
	New int
	// Changed reports whether the server sent the feed, rather than saying it had not changed.
	Changed bool
}

// NewLibrary returns a library of the podcasts in db, which fetches their feeds with client.
//
// Parameters:
//   - db: the database.
//   - client: the HTTP client, usually [httpx.NewClient].
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store, client *http.Client) *Library {
	return &Library{db: db, client: client, now: time.Now}
}

// Add subscribes to the podcast whose feed is at rawURL: it fetches the feed and records the
// podcast with its episodes.
//
// Parameters:
//   - ctx: bounds the fetch and the write.
//   - rawURL: the feed's address.
//
// Returns:
//   - Podcast: the podcast added.
//   - error: [ErrBadURL], [ErrExists], [ErrFeedRefused], [ErrNotFeed], or the fetch or write
//     failure.
func (l *Library) Add(ctx context.Context, rawURL string) (Podcast, error) {
	rawURL = strings.TrimSpace(rawURL)

	err := CheckURL(rawURL)
	if err != nil {
		return Podcast{}, err
	}

	err = l.checkNew(ctx, rawURL)
	if err != nil {
		return Podcast{}, err
	}

	got, err := fetchFeed(ctx, l.client, rawURL, Validators{ETag: "", LastModified: ""})
	if err != nil {
		return Podcast{}, err
	}

	var id int64

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		insertErr := tx.QueryRowContext(ctx, `INSERT INTO podcasts (feed_url, title, added) VALUES (?, '', ?)
			ON CONFLICT (feed_url) DO NOTHING RETURNING id`, rawURL, l.now().Unix()).Scan(&id)
		if errors.Is(insertErr, sql.ErrNoRows) {
			return ErrExists
		}

		if insertErr != nil {
			return fmt.Errorf("insert: %w", insertErr)
		}

		_, saveErr := l.save(ctx, tx, id, got.feed, got.validators, rawURL)

		return saveErr
	})
	if err != nil {
		return Podcast{}, fmt.Errorf("add podcast: %w", err)
	}

	return Get(ctx, l.db, id)
}

// Pick returns the podcast a command names and the episode of it the command names, or the one
// to play next, as [PickEpisode] picks it.
//
// Parameters:
//   - ctx: bounds the queries.
//   - name: the podcast, as [Find] takes it.
//   - episode: the episode, as [PickEpisode] takes it, or "".
//
// Returns:
//   - Podcast: the podcast.
//   - Episode: the episode.
//   - error: [ErrNoPodcast], [ErrNoEpisode], [ErrAmbiguous], or the query failure.
func (l *Library) Pick(ctx context.Context, name, episode string) (Podcast, Episode, error) {
	podcast, err := Find(ctx, l.db, name)
	if err != nil {
		return Podcast{}, Episode{}, err
	}

	chosen, err := PickEpisode(ctx, l.db, &podcast, episode)
	if err != nil {
		return Podcast{}, Episode{}, err
	}

	return podcast, chosen, nil
}

// Refresh fetches the feed of the podcast a command names, or of every podcast when name is "",
// asking each server for its feed only when it changed. Several feeds are fetched at once.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - name: the podcast, as [Find] takes it, or "" for every podcast.
//
// Returns:
//   - []Refreshed: what each refresh did, by title, with its failure.
//   - error: [ErrNoPodcast], [ErrAmbiguous], or the lookup failure.
func (l *Library) Refresh(ctx context.Context, name string) ([]Refreshed, error) {
	if strings.TrimSpace(name) != "" {
		podcast, err := Find(ctx, l.db, name)
		if err != nil {
			return nil, err
		}

		return []Refreshed{l.refreshOne(ctx, &podcast)}, nil
	}

	all, err := List(ctx, l.db)
	if err != nil {
		return nil, err
	}

	return l.refreshAll(ctx, all), nil
}

// Remove unsubscribes from the podcast a command names, removing its episodes.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: the podcast, as [Find] takes it.
//
// Returns:
//   - Podcast: the podcast removed.
//   - error: [ErrNoPodcast], [ErrAmbiguous], or the write failure.
func (l *Library) Remove(ctx context.Context, name string) (Podcast, error) {
	return Remove(ctx, l.db, name)
}

// checkNew reports whether a feed is not yet added, so a feed already added is not fetched.
//
// Parameters:
//   - ctx: bounds the query.
//   - rawURL: the feed's address.
//
// Returns:
//   - error: [ErrExists], or the query failure.
func (l *Library) checkNew(ctx context.Context, rawURL string) error {
	var count int

	err := l.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM podcasts WHERE feed_url = ?`, rawURL).Scan(&count)
	if err != nil {
		return fmt.Errorf("check podcast: %w", err)
	}

	if count > 0 {
		return ErrExists
	}

	return nil
}

// refreshOne fetches one podcast's feed and records what changed.
//
// Parameters:
//   - ctx: bounds the fetch and the write.
//   - podcast: the podcast.
//
// Returns:
//   - Refreshed: what the refresh did.
func (l *Library) refreshOne(ctx context.Context, podcast *Podcast) Refreshed {
	result := Refreshed{Err: nil, Podcast: *podcast, New: 0, Changed: false}

	known := Validators{ETag: podcast.ETag, LastModified: podcast.LastModified}

	got, err := fetchFeed(ctx, l.client, podcast.FeedURL, known)
	if err != nil {
		result.Err = err

		return result
	}

	err = l.db.Write(ctx, func(tx *sql.Tx) error {
		if got.feed == nil {
			_, execErr := tx.ExecContext(ctx, `UPDATE podcasts SET refreshed = ? WHERE id = ?`, l.now().Unix(),
				podcast.ID)
			if execErr != nil {
				return fmt.Errorf("update: %w", execErr)
			}

			return nil
		}

		added, saveErr := l.save(ctx, tx, podcast.ID, got.feed, got.validators, podcast.FeedURL)

		result.New, result.Changed = added, true

		return saveErr
	})
	if err != nil {
		result.Err = fmt.Errorf("save podcast: %w", err)

		return result
	}

	updated, err := Get(ctx, l.db, podcast.ID)
	if err == nil {
		result.Podcast = updated
	}

	return result
}

// save records what a podcast's feed says: the podcast's details, the validators to send next
// time, and its episodes, adding the new ones and updating the others while keeping how far the
// user played them. Episodes that left the feed stay.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - id: the podcast's ID.
//   - got: what the feed says.
//   - validators: what the server sent with it.
//   - rawURL: the feed's address, whose host titles a podcast whose feed gives no title.
//
// Returns:
//   - int: how many episodes were added.
//   - error: the write failure.
func (l *Library) save(
	ctx context.Context, tx *sql.Tx, id int64, got *feed, validators Validators, rawURL string,
) (int, error) {
	title := got.title
	if title == "" {
		title = hostOf(rawURL)
	}

	_, err := tx.ExecContext(ctx, `UPDATE podcasts SET title = ?, author = ?, image_url = ?, refreshed = ?,
		etag = ?, last_modified = ? WHERE id = ?`, title, got.author, got.image, l.now().Unix(), validators.ETag,
		validators.LastModified, id)
	if err != nil {
		return 0, fmt.Errorf("update podcast: %w", err)
	}

	var before, after int

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM episodes WHERE podcast_id = ?`, id).Scan(&before)
	if err != nil {
		return 0, fmt.Errorf("count episodes: %w", err)
	}

	for i := range got.episodes {
		err = upsertEpisode(ctx, tx, id, &got.episodes[i])
		if err != nil {
			return 0, err
		}
	}

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM episodes WHERE podcast_id = ?`, id).Scan(&after)
	if err != nil {
		return 0, fmt.Errorf("count episodes: %w", err)
	}

	return after - before, nil
}

// upsertEpisode adds an episode, or updates the one with its GUID, keeping how far the user
// played it.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - podcastID: the podcast's ID.
//   - episode: the episode, as the feed describes it.
//
// Returns:
//   - error: the write failure.
func upsertEpisode(ctx context.Context, tx *sql.Tx, podcastID int64, episode *Episode) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO episodes (podcast_id, guid, title, published, duration_ms, enclosure_url, enclosure_type, size,
			description)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (podcast_id, guid) DO UPDATE SET title = excluded.title, published = excluded.published,
			duration_ms = excluded.duration_ms, enclosure_url = excluded.enclosure_url,
			enclosure_type = excluded.enclosure_type, size = excluded.size, description = excluded.description`,
		podcastID, episode.GUID, episode.Title, unixSeconds(episode.Published), episode.Duration.Milliseconds(),
		episode.EnclosureURL, episode.EnclosureType, episode.Size, episode.Description)
	if err != nil {
		return fmt.Errorf("save episode: %w", err)
	}

	return nil
}

// hostOf returns the host of an address, which titles a podcast whose feed gives no title.
//
// Parameters:
//   - raw: the address.
//
// Returns:
//   - string: the host, or the address itself when it has none.
func hostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}

	return parsed.Host
}
