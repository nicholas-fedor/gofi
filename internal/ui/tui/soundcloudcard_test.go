// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// summarizingServer is a SoundCloud source whose test reads its account's summary.
type summarizingServer struct {
	testedServer

	// summary is what Summary returns.
	summary soundcloud.Summary
	// summaries counts the calls to Summary.
	summaries int
}

// The fake tells its card what to show.
var _ summarizer = (*summarizingServer)(nil)

// Summary returns summary, or the test's failure.
//
// Parameters:
//   - _: the context.
//
// Returns:
//   - soundcloud.Summary: summary.
//   - error: err.
func (s *summarizingServer) Summary(context.Context) (soundcloud.Summary, error) {
	s.summaries++

	return s.summary, s.err
}

// TestSoundCloudCards covers the card of a SoundCloud source: the title names SoundCloud as its
// kind, the details read the host, the user and the playlists its last test counted, falling
// back on the account's user and the listing's count before a test, the credentials live where
// the settings say, unless the store lost them, and Test, Sign in, Edit and Remove follow.
func TestSoundCloudCards(t *testing.T) {
	t.Parallel()

	s := soundcloudSourcesBoard(t)
	src, ok := s.lineup.byKey(boardSoundCloudKey)
	require.True(t, ok)

	card := s.soundcloudCard(&src)
	assert.Equal(t, "SoundCloud", card.kind)
	assert.Equal(t, "soundcloud.com · nick · 6 playlists · in search", card.details)
	assert.Equal(t, keyringCopy, card.stored)
	assert.Equal(t, []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy}, card.buttons)

	delete(s.summaries, boardSoundCloudKey)
	assert.Equal(t, "soundcloud.com · nick · in search", s.soundcloudCard(&src).details, "nothing counted yet")

	s.lineup.tallied(boardSoundCloudKey, kindPlaylists, 4)
	assert.Equal(t, "soundcloud.com · nick · 4 playlists · in search", s.soundcloudCard(&src).details)

	src.Err = fmt.Errorf("%w: %w", sources.ErrSignIn, secrets.ErrNotFound)
	assert.Equal(t, noCredentialsCopy, s.soundcloudCard(&src).stored)

	cards := s.cards()
	assert.Equal(t, "SoundCloud", cards[len(cards)-1].kind, "the cards list SoundCloud's own card")
}

// TestSoundCloudTest covers testing a SoundCloud source: the test reads the account's summary,
// whose username and count the card shows from then on, and a failed test keeps the summary it
// had.
func TestSoundCloudTest(t *testing.T) {
	t.Parallel()

	server := &summarizingServer{summary: soundcloud.Summary{User: "sarah", Playlists: 1}}
	src := boardSoundCloudSource()
	src.Searcher = server

	s := testSources(t, []Source{src})

	msg, ok := s.testKey(boardSoundCloudKey)().(sourceTestedMsg)
	require.True(t, ok)
	s.landTest(&msg)

	assert.Equal(t, 1, server.summaries)
	assert.Zero(t, server.tests, "the summary is the test")
	assert.Equal(t, "soundcloud.com · sarah · 1 playlist · in search", s.soundcloudCard(&src).details)

	server.err = sources.ErrSignIn
	msg, _ = s.testKey(boardSoundCloudKey)().(sourceTestedMsg)
	s.landTest(&msg)
	assert.Equal(t, soundcloud.Summary{User: "sarah", Playlists: 1}, s.summaries[boardSoundCloudKey])

	s.lineup.add(Source{Key: "soundcloud:7", Name: "Other", Kind: accounts.KindSoundCloud})
	s.landRemoval(&sourceRemovedMsg{err: nil, key: boardSoundCloudKey})
	assert.NotContains(t, s.summaries, boardSoundCloudKey, "a removed source's summary goes")
}
