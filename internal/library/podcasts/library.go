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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/feed"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts/private"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Library adds, refreshes and removes the podcasts of a database. It fetches their feeds. The
// running gofi holds one, and so does a command that runs without it, under the instance lock.
// It keeps the addresses of the private feeds in the secrets store. It keeps where their audio
// and cover art are in memory.
type Library struct {
	// db is the database.
	db *store.Store
	// client fetches the public feeds.
	client *http.Client
	// private fetches the private feeds, passing their addresses to no other server.
	private *http.Client
	// now tells the time of a refresh.
	now func() time.Time
	// open opens the secrets store, or is nil when the library has none.
	open func(ctx context.Context) (secrets.Store, error)
	// creds is the secrets store once it opened, or nil.
	creds secrets.Store
	// places are where the private feeds' audio and cover art are.
	places *memory
	// mu guards the function that opens the secrets store and the store it opened.
	mu sync.Mutex
}

// Refreshed is what refreshing one podcast's feed did.
type Refreshed struct {
	// Err is why the refresh failed, or nil.
	Err error
	// Podcast is the podcast as the refresh left it.
	Podcast Podcast
	// New is how many episodes the refresh added.
	New int
	// Changed reports whether the server sent the feed. It is false when the server answered that
	// the feed had not changed.
	Changed bool
}

// maxEpisodes is the most episodes a podcast keeps from its feed, which are the newest. Every
// episode the user started or finished is kept beside them.
const maxEpisodes = 5000

// NewLibrary returns a library of the podcasts in db, which fetches their feeds with client. It
// has no secrets store, so it refuses private feeds until [Library.UseSecrets] names one.
//
// Parameters:
//   - db: the database.
//   - client: the HTTP client, such as one from [httpx.NewClient].
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store, client *http.Client) *Library {
	return &Library{
		db: db, client: client, private: httpx.Private(client), now: time.Now, open: nil, creds: nil,
		places: newMemory(), mu: sync.Mutex{},
	}
}

// Add subscribes to the podcast whose feed is at rawURL: it fetches the feed and records the
// podcast with its episodes. A feed whose address has credentials in it, as [private.Is] reports,
// is added as [Library.AddPrivate] adds it.
//
// Parameters:
//   - ctx: bounds the fetch and the write.
//   - rawURL: the feed's address.
//
// Returns:
//   - Podcast: the podcast added.
//   - error: [feed.ErrBadURL], [ErrExists], [feed.ErrFeedRefused], [feed.ErrNotFeed], an error of
//     [Library.AddPrivate] for a private feed, or the fetch or write failure.
func (l *Library) Add(ctx context.Context, rawURL string) (Podcast, error) {
	rawURL = strings.TrimSpace(rawURL)

	if private.Is(rawURL) {
		return l.AddPrivate(ctx, rawURL)
	}

	err := feed.CheckURL(rawURL)
	if err != nil {
		return Podcast{}, err //nolint:wrapcheck // The feed package says what failed.
	}

	err = l.checkNew(ctx, rawURL)
	if err != nil {
		return Podcast{}, err
	}

	got, err := feed.Fetch(ctx, l.client, rawURL, feed.Validators{ETag: "", LastModified: ""}, httpx.Redact)
	if err != nil {
		return Podcast{}, err //nolint:wrapcheck // The feed package says what failed.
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

		_, saveErr := l.save(ctx, tx, id, got.Feed, got.Validators, rawURL)

		return saveErr
	})
	if err != nil {
		return Podcast{}, fmt.Errorf("add podcast: %w", err)
	}

	return Get(ctx, l.db, id)
}

// Refresh fetches the feed of the podcast a command names, or of every podcast when name is "".
// It asks each server for its feed only when it changed. Several feeds are fetched at once.
//
// Parameters:
//   - ctx: bounds the fetches and the writes.
//   - name: the podcast, as [Find] takes it, or "" for every podcast.
//
// Returns:
//   - []Refreshed: what each refresh did, by title, with its failure.
//   - error: [ErrNoPodcast], a refusal of a name that more than one matches, or the lookup failure.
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

// Remove unsubscribes from the podcast a command names, removing its episodes. A private
// podcast's address leaves the secrets store first, and a private podcast whose address cannot
// leave it stays.
//
// Parameters:
//   - ctx: bounds the lookup, the store's call and the write.
//   - name: the podcast, as [Find] takes it.
//
// Returns:
//   - Podcast: the podcast removed.
//   - error: [ErrNoPodcast], a refusal of a name that more than one matches,
//     [private.ErrNoSecrets], or the store or write failure.
func (l *Library) Remove(ctx context.Context, name string) (Podcast, error) {
	podcast, err := Find(ctx, l.db, name)
	if err != nil {
		return Podcast{}, err
	}

	if podcast.Private {
		creds, openErr := l.secretsStore(ctx)
		if openErr != nil {
			return Podcast{}, fmt.Errorf("remove podcast: %w", openErr)
		}

		err = creds.Delete(ctx, private.FeedItem(podcast.ID))
		if err != nil {
			return Podcast{}, fmt.Errorf("remove podcast: forget the feed's address: %w", err)
		}
	}

	err = remove(ctx, l.db, podcast.ID)
	if err != nil {
		return Podcast{}, err
	}

	l.places.forget(podcast.ID)

	return podcast, nil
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

// pick returns the podcast a command names and an episode of it.
//
// The episode is the one the command names, by its number from the newest or by its title. With
// no name it is the one to play next.
//
// Parameters:
//   - ctx: bounds the queries.
//   - name: the podcast, as [Find] takes it.
//   - episode: the episode's number or title, or "".
//
// Returns:
//   - Podcast: the podcast.
//   - Episode: the episode.
//   - error: [ErrNoPodcast], [ErrNoEpisode], a refusal of a name that more than one matches, or the query failure.
func (l *Library) pick(ctx context.Context, name, episode string) (Podcast, Episode, error) {
	podcast, err := Find(ctx, l.db, name)
	if err != nil {
		return Podcast{}, Episode{}, err
	}

	chosen, err := pickEpisode(ctx, l.db, &podcast, episode)
	if err != nil {
		return Podcast{}, Episode{}, err
	}

	return podcast, chosen, nil
}

// save records what a podcast's feed says:
//   - the podcast's details.
//   - the validators to send next time.
//   - its episodes. It adds the new ones and updates the others, keeping how far the user played
//     them.
//
// Episodes that left the feed stay.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - id: the podcast's ID.
//   - got: what the feed says.
//   - validators: what the server sent with it.
//   - rawURL: the feed's address, or what [private.Shown] shows of it, whose host titles a podcast whose
//     feed gives no title.
//
// Returns:
//   - int: how many episodes were added.
//   - error: the write failure.
func (l *Library) save(
	ctx context.Context, tx *sql.Tx, id int64, got *feed.Feed, validators feed.Validators, rawURL string,
) (int, error) {
	title := got.Title
	if title == "" {
		title = hostOf(rawURL)
	}

	_, err := tx.ExecContext(ctx, `UPDATE podcasts SET title = ?, author = ?, image_url = ?, refreshed = ?,
		etag = ?, last_modified = ? WHERE id = ?`, title, got.Author, got.Image, l.now().Unix(), validators.ETag,
		validators.LastModified, id)
	if err != nil {
		return 0, fmt.Errorf("update podcast: %w", err)
	}

	var before, after int

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM episodes WHERE podcast_id = ?`, id).Scan(&before)
	if err != nil {
		return 0, fmt.Errorf("count episodes: %w", err)
	}

	episodes := newest(got.Items, maxEpisodes)
	for i := range episodes {
		err = upsertEpisode(ctx, tx, id, &episodes[i])
		if err != nil {
			return 0, err
		}
	}

	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM episodes WHERE podcast_id = ?`, id).Scan(&after)
	if err != nil {
		return 0, fmt.Errorf("count episodes: %w", err)
	}

	// A feed may change its episodes' GUIDs on every refresh, so only the newest are kept, with
	// every episode the user started or finished.
	_, err = tx.ExecContext(ctx, `DELETE FROM episodes WHERE podcast_id = ? AND position_ms = 0 AND finished = 0
		AND id NOT IN (SELECT id FROM episodes WHERE podcast_id = ? ORDER BY published DESC, id DESC LIMIT ?)`,
		id, id, maxEpisodes)
	if err != nil {
		return 0, fmt.Errorf("prune episodes: %w", err)
	}

	return after - before, nil
}

// newest returns the newest episodes of a feed up to a limit, by when they were published. It
// returns every episode when the feed has no more than the limit.
//
// Parameters:
//   - episodes: the episodes.
//   - limit: the most to return.
//
// Returns:
//   - []feed.Item: the newest episodes, in any order.
func newest(episodes []feed.Item, limit int) []feed.Item {
	if len(episodes) <= limit {
		return episodes
	}

	sorted := slices.Clone(episodes)
	slices.SortStableFunc(sorted, func(a, b feed.Item) int { return b.Published.Compare(a.Published) })

	return sorted[:limit]
}

// upsertEpisode adds an episode, or updates the one with its GUID. An update keeps how far the
// user played it.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the write transaction.
//   - podcastID: the podcast's ID.
//   - episode: the episode, as the feed describes it.
//
// Returns:
//   - error: the write failure.
func upsertEpisode(ctx context.Context, tx *sql.Tx, podcastID int64, episode *feed.Item) error {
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
