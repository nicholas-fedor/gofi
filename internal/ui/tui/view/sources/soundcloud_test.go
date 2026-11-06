// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// soundcloudSource returns the SoundCloud source of the SoundCloud card board, connected and in
// search. Its tests go to test, and it has no test when test is nil.
func soundcloudSource(test func(ctx context.Context) (source.Tested, error)) sourcecard.Source {
	return sourcecard.Source{
		Test: test, Err: nil, Key: designtest.SoundCloudKey, Name: soundcloudkind.Name,
		Kind: accounts.KindSoundCloud, Host: "soundcloud.com", Status: source.StatusConnected, InSearch: true, Local: false,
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
	s.details.servers[designtest.SoundCloudKey] = Server{URL: soundcloudkind.Home, User: "nick", Method: ""}
	s.summaries[designtest.SoundCloudKey] = source.Tested{User: "nick", Playlists: designtest.SoundCloudPlaylists, Counted: true}

	src, ok := s.byKey(designtest.SoundCloudKey)
	require.True(t, ok)

	shown := s.soundcloudCard(&src)
	assert.Equal(t, "SoundCloud", shown.kind)
	assert.Equal(t, "soundcloud.com · nick · 6 playlists · in search", shown.details)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), shown.stored)
	assert.Equal(t, []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy}, shown.buttons)

	delete(s.summaries, designtest.SoundCloudKey)
	assert.Equal(t, "soundcloud.com · nick · in search", s.soundcloudCard(&src).details, "nothing counted yet")

	lineup.playlists[designtest.SoundCloudKey] = 4
	assert.Equal(t, "soundcloud.com · nick · 4 playlists · in search", s.soundcloudCard(&src).details)

	src.Err = fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound)
	assert.Equal(t, noCredentialsCopy, s.soundcloudCard(&src).stored)

	cards := s.cards()
	assert.Equal(t, "SoundCloud", cards[len(cards)-1].kind, "the cards list SoundCloud's own card")
}

// TestSoundCloudTest covers testing a SoundCloud source. The test reads the account's summary,
// whose username and count the card shows from then on. A failed test keeps the summary it had.
func TestSoundCloudTest(t *testing.T) {
	t.Parallel()

	server := &designtest.SummarizingServer{
		Err: nil, Tests: 0, Account: source.Tested{User: "sarah", Playlists: 1, Counted: true},
		Summaries: 0,
	}
	src := soundcloudSource(server.Test)

	s, lineup, _, _ := newTestState(t, []sourcecard.Source{src})

	msg, ok := s.Test(designtest.SoundCloudKey)().(testedMsg)
	require.True(t, ok)
	s.landTest(&msg)

	assert.Equal(t, 1, server.Summaries)
	assert.Zero(t, server.Tests, "the summary is the test")
	assert.Equal(t, "soundcloud.com · sarah · 1 playlist · in search", s.soundcloudCard(&src).details)

	server.Err = source.ErrSignIn
	msg, _ = s.Test(designtest.SoundCloudKey)().(testedMsg)
	s.landTest(&msg)
	assert.Equal(t, source.Tested{User: "sarah", Playlists: 1, Counted: true}, s.summaries[designtest.SoundCloudKey])

	other := soundcloudSource(nil)
	other.Key, other.Name = "soundcloud:7", "Other"
	lineup.list = append(lineup.list, other)
	s.landRemoval(&removedMsg{err: nil, key: designtest.SoundCloudKey})
	assert.NotContains(t, s.summaries, designtest.SoundCloudKey, "a removed source's summary goes")
}
