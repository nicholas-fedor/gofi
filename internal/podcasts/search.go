// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// likeEscape escapes the wildcards of a LIKE pattern.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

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
