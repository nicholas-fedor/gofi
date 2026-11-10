// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Episode is one episode of a podcast, with how far the user played it.
type Episode struct {
	// Published is when the episode came out, or the zero time when the feed does not say.
	Published time.Time
	// GUID identifies the episode in its feed: the feed's own GUID, or the enclosure address
	// when the feed gives none.
	GUID string
	// Title is the episode's title.
	Title string
	// EnclosureURL is the address of the episode's audio.
	EnclosureURL string
	// EnclosureType is the media type the feed gives the audio, such as audio/mpeg, or "".
	EnclosureType string
	// Description is the episode's description as plain text, or "".
	Description string
	// ID identifies the episode.
	ID int64
	// PodcastID is the ID of the episode's podcast.
	PodcastID int64
	// Size is the audio's size in bytes, or 0 when the feed does not say.
	Size int64
	// Duration is the episode's length, or 0 when the feed does not say.
	Duration time.Duration
	// Position is how far the user played the episode, or 0.
	Position time.Duration
	// Finished reports whether the user played the episode to its end.
	Finished bool
}

// episodeColumns are the columns of an episode row, in the order a scan reads them.
const episodeColumns = `e.id, e.podcast_id, e.guid, e.title, e.published, e.duration_ms, e.enclosure_url,
	e.enclosure_type, e.size, e.description, e.position_ms, e.finished`

// newestFirst orders episodes from the newest, with the ones the feed gives no date last.
const newestFirst = `ORDER BY e.published DESC, e.id DESC`

// likeEscape escapes the wildcards of a LIKE pattern.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// EpisodeByID returns the episode with id.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - id: the episode's ID.
//
// Returns:
//   - Episode: the episode.
//   - error: [ErrNoEpisode], or the query failure.
func EpisodeByID(ctx context.Context, db *store.Store, id int64) (Episode, error) {
	found, err := queryEpisodes(ctx, db, `WHERE e.id = ?`, id)
	if err != nil {
		return Episode{}, err
	}

	if len(found) == 0 {
		return Episode{}, fmt.Errorf("%w: %d", ErrNoEpisode, id)
	}

	return found[0], nil
}

// Kept returns which of a set of episodes gofi keeps, by the refs their queue items have. It makes
// one query however many there are. A ref that names no episode is kept by none.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - refs: the refs, as [Ref] makes them.
//
// Returns:
//   - map[string]bool: true for the ref of each episode gofi keeps.
//   - error: the query failure.
func Kept(ctx context.Context, db *store.Store, refs []string) (map[string]bool, error) {
	ids := make([]string, 0, len(refs))

	for _, ref := range refs {
		id, err := ParseRef(ref)
		if err == nil {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}

	kept := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return kept, nil
	}

	// One JSON array holds every ID, however many there are.
	found, err := store.Rows(ctx, db.Read(), func(rows *sql.Rows) (int64, error) {
		var id int64

		scanErr := rows.Scan(&id)
		if scanErr != nil {
			return 0, fmt.Errorf("read episode: %w", scanErr)
		}

		return id, nil
	}, `SELECT id FROM episodes WHERE id IN (SELECT value FROM json_each(?))`, "["+strings.Join(ids, ",")+"]")
	if err != nil {
		return nil, fmt.Errorf("find episodes: %w", err)
	}

	for _, id := range found {
		kept[Ref(id)] = true
	}

	return kept, nil
}

// Episodes returns a podcast's episodes, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - podcastID: the podcast's ID.
//   - limit: the most episodes to return, or 0 or less for all of them.
//
// Returns:
//   - []Episode: the episodes.
//   - error: the query failure.
func Episodes(ctx context.Context, db *store.Store, podcastID int64, limit int) ([]Episode, error) {
	if limit <= 0 {
		limit = -1
	}

	return queryEpisodes(ctx, db, `WHERE e.podcast_id = ? `+newestFirst+` LIMIT ?`, podcastID, limit)
}

// MarkFinished records that the user played an episode to its end, so it starts over next
// time.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the episode's ID.
//
// Returns:
//   - error: the write failure.
func MarkFinished(ctx context.Context, db *store.Store, id int64) error {
	return updateEpisode(ctx, db, `UPDATE episodes SET position_ms = 0, finished = 1 WHERE id = ?`, id)
}

// PickEpisode returns the episode of a podcast a command names. With no name it is the first of
// these:
//   - the newest episode the user stopped partway through.
//   - the newest episode not finished.
//   - the newest episode.
//
// A number counts episodes from the newest, which is 1. Anything else is a title, matched as
// [Find] matches a podcast's.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - podcast: the podcast.
//   - name: what the command names, or "".
//
// Returns:
//   - Episode: the episode.
//   - error: [ErrNoEpisode], [ErrAmbiguous] naming the episodes that match, or the query
//     failure.
func PickEpisode(ctx context.Context, db *store.Store, podcast *Podcast, name string) (Episode, error) {
	all, err := Episodes(ctx, db, podcast.ID, 0)
	if err != nil {
		return Episode{}, err
	}

	if len(all) == 0 {
		return Episode{}, fmt.Errorf("%w: %s has no episodes", ErrNoEpisode, podcast.Title)
	}

	name = strings.TrimSpace(name)

	if name == "" {
		return nextEpisode(all), nil
	}

	number, convErr := strconv.Atoi(name)
	if convErr == nil {
		if number < 1 || number > len(all) {
			return Episode{}, fmt.Errorf("%w: %s has %d episodes", ErrNoEpisode, podcast.Title, len(all))
		}

		return all[number-1], nil
	}

	return pick(all, name, func(e *Episode) string { return e.Title }, ErrNoEpisode)
}

// SetPosition records how far the user played an episode, which plays on from there next time.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the episode's ID.
//   - position: how far it played.
//
// Returns:
//   - error: the write failure.
func SetPosition(ctx context.Context, db *store.Store, id int64, position time.Duration) error {
	return updateEpisode(ctx, db, `UPDATE episodes SET position_ms = ?, finished = 0 WHERE id = ?`,
		max(position, 0).Milliseconds(), id)
}

// nextEpisode returns the episode to play when a command names none. It is the newest one the
// user stopped partway through. Without one, it is the newest one not finished. Without that, it
// is the newest.
//
// Parameters:
//   - all: the podcast's episodes, newest first, at least one.
//
// Returns:
//   - Episode: the episode.
func nextEpisode(all []Episode) Episode {
	for _, episode := range all {
		if episode.Position > 0 && !episode.Finished {
			return episode
		}
	}

	for _, episode := range all {
		if !episode.Finished {
			return episode
		}
	}

	return all[0]
}

// queryEpisodes reads episodes matching a WHERE clause.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - clause: the SQL after FROM, a constant.
//   - args: the clause's arguments.
//
// Returns:
//   - []Episode: the episodes.
//   - error: the query failure.
func queryEpisodes(ctx context.Context, db *store.Store, clause string, args ...any) ([]Episode, error) {
	found, err := store.Rows(ctx, db.Read(), scanEpisode, `SELECT `+episodeColumns+` FROM episodes e `+clause, args...)
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}

	return found, nil
}

// scanEpisode reads one row of an episodes query.
//
// Parameters:
//   - rows: the rows, at the row to read.
//
// Returns:
//   - Episode: the episode.
//   - error: the scan failure.
func scanEpisode(rows *sql.Rows) (Episode, error) {
	var (
		episode                       Episode
		published, duration, position int64
	)

	err := rows.Scan(&episode.ID, &episode.PodcastID, &episode.GUID, &episode.Title, &published, &duration,
		&episode.EnclosureURL, &episode.EnclosureType, &episode.Size, &episode.Description, &position,
		&episode.Finished)
	if err != nil {
		return Episode{}, fmt.Errorf("read episode: %w", err)
	}

	episode.Published = unixTime(published)
	episode.Duration = time.Duration(duration) * time.Millisecond
	episode.Position = time.Duration(position) * time.Millisecond

	return episode, nil
}

// updateEpisode runs one UPDATE of an episode's playback columns.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - statement: the UPDATE, a constant.
//   - args: its arguments.
//
// Returns:
//   - error: the write failure.
func updateEpisode(ctx context.Context, db *store.Store, statement string, args ...any) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, statement, args...)
		if execErr != nil {
			return fmt.Errorf("update: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("save episode progress: %w", err)
	}

	return nil
}

// SearchEpisodes returns up to limit episodes whose titles hold every word of query, ignoring
// case, newest first.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - query: the words to match.
//   - limit: the most episodes to return.
//
// Returns:
//   - []Episode: the episodes.
//   - error: the query failure.
func SearchEpisodes(ctx context.Context, db *store.Store, query string, limit int) ([]Episode, error) {
	match, args := likeAll(strings.Fields(query), "e.title")
	if match == "" || limit < 1 {
		return nil, nil
	}

	return queryEpisodes(ctx, db, `WHERE `+match+` `+newestFirst+` LIMIT ?`, append(args, limit)...)
}

// SearchPodcasts returns up to limit podcasts whose title or author holds every word of query,
// ignoring case, by title.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - query: the words to match.
//   - limit: the most podcasts to return.
//
// Returns:
//   - []Podcast: the podcasts.
//   - error: the query failure.
func SearchPodcasts(ctx context.Context, db *store.Store, query string, limit int) ([]Podcast, error) {
	match, args := likeAll(strings.Fields(query), "p.title", "p.author")
	if match == "" || limit < 1 {
		return nil, nil
	}

	return queryPodcasts(ctx, db, `WHERE `+match+` ORDER BY p.title COLLATE NOCASE, p.id LIMIT ?`,
		append(args, limit)...)
}

// likeAll builds a condition that every word appears in one of the columns, ignoring case.
//
// Parameters:
//   - words: the words.
//   - columns: the columns, constants.
//
// Returns:
//   - string: the condition, or "" for no words.
//   - []any: its arguments.
func likeAll(words []string, columns ...string) (string, []any) {
	conditions := make([]string, 0, len(words))
	args := make([]any, 0, len(words)*len(columns))

	for _, word := range words {
		pattern := "%" + likeEscape.Replace(strings.ToLower(word)) + "%"
		alternatives := make([]string, 0, len(columns))

		for _, column := range columns {
			alternatives = append(alternatives, `lower(`+column+`) LIKE ? ESCAPE '\'`)
			args = append(args, pattern)
		}

		conditions = append(conditions, "("+strings.Join(alternatives, " OR ")+")")
	}

	return strings.Join(conditions, " AND "), args
}
