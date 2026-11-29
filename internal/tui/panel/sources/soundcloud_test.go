// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// soundcloudSource returns the SoundCloud source of the SoundCloud card board, connected and in
// search. Its tests go to test, and it has no test when test is nil.
func soundcloudSource(test func(ctx context.Context) (source.Tested, error)) sourcecard.Source {
	return sourcecard.Source{
		Test: test, Err: nil, Key: accountstest.SoundCloudKey, Name: "SoundCloud",
		Kind: accounts.KindSoundCloud, Label: "SoundCloud", Host: "soundcloud.com", Status: source.StatusConnected, InSearch: true, Local: false,
	}
}

// TestSoundCloudCards covers the card of a SoundCloud source:
//   - the title names SoundCloud as its kind.
//   - the details read the host, the user and the playlists its last test counted.
//   - before a test, the details fall back on the account's user and the listing's count.
//   - the credentials live where the settings say, unless the store lost them.
//   - Test, Sign in, Edit and Remove follow.
func TestSoundCloudCards(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)
	lineup.list = append(lineup.list, soundcloudSource(nil))
	s.details.servers[accountstest.SoundCloudKey] = serverAccount{URL: "https://soundcloud.com", User: "nick", Method: ""}
	s.summaries[accountstest.SoundCloudKey] = source.Tested{User: "nick", Playlists: accountstest.SoundCloudPlaylists, Counted: true}

	src, ok := s.byKey(accountstest.SoundCloudKey)
	require.True(t, ok)

	shown := s.soundcloudCard(&src)
	assert.Equal(t, "SoundCloud", shown.Kind)
	assert.Equal(t, "soundcloud.com · nick · 6 playlists · in search", shown.Details)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), shown.Stored)
	assert.Equal(t, []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, shown.Buttons)

	delete(s.summaries, accountstest.SoundCloudKey)
	assert.Equal(t, "soundcloud.com · nick · in search", s.soundcloudCard(&src).Details, "nothing counted yet")

	lineup.playlists[accountstest.SoundCloudKey] = 4
	assert.Equal(t, "soundcloud.com · nick · 4 playlists · in search", s.soundcloudCard(&src).Details)

	src.Err = fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound)
	assert.Equal(t, noCredentialsCopy, s.soundcloudCard(&src).Stored)

	cards := s.cards()
	assert.Equal(t, "SoundCloud", cards[len(cards)-1].Kind, "the cards list SoundCloud's own card")
}

// TestSoundCloudTest covers testing a SoundCloud source. The test reads the account's summary,
// whose username and count the card shows from then on. A failed test keeps the summary it had.
func TestSoundCloudTest(t *testing.T) {
	t.Parallel()

	server := &accountstest.SummarizingServer{
		Err: nil, Tests: 0, Account: source.Tested{User: "sarah", Playlists: 1, Counted: true},
		Summaries: 0,
	}
	src := soundcloudSource(server.Test)

	s, lineup, _, _ := newTestState(t, []sourcecard.Source{src})

	msg, ok := s.test(accountstest.SoundCloudKey)().(testedMsg)
	require.True(t, ok)
	s.landTest(&msg)

	assert.Equal(t, 1, server.Summaries)
	assert.Zero(t, server.Tests, "the summary is the test")
	assert.Equal(t, "soundcloud.com · sarah · 1 playlist · in search", s.soundcloudCard(&src).Details)

	server.Err = source.ErrSignIn
	msg, _ = s.test(accountstest.SoundCloudKey)().(testedMsg)
	s.landTest(&msg)
	assert.Equal(t, source.Tested{User: "sarah", Playlists: 1, Counted: true}, s.summaries[accountstest.SoundCloudKey])

	other := soundcloudSource(nil)
	other.Key, other.Name = "soundcloud:7", "Other"
	lineup.list = append(lineup.list, other)
	s.landRemoval(&removedMsg{err: nil, key: accountstest.SoundCloudKey})
	assert.NotContains(t, s.summaries, accountstest.SoundCloudKey, "a removed source's summary goes")
}
