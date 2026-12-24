// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// errLive stands for live streams a source cannot play.
var errLive = errors.New("live streams do not play")

// probed gives a view a yt-dlp in good health and counts the looks at it.
//
// Parameters:
//   - s: the view.
//
// Returns:
//   - *int: the looks so far.
func probed(s *State) *int {
	looks := new(int)

	s.deps.Ytdlp = func(context.Context) toolchain.Toolchain {
		*looks++

		return accountstest.BoardToolchain()
	}

	return looks
}

// youTubeSource returns a YouTube source.
//
// Parameters:
//   - test: tests it.
//
// Returns:
//   - sourcecard.Source: the source.
func youTubeSource(test func(ctx context.Context) (source.Tested, error)) sourcecard.Source {
	return sourcecard.Source{
		Test: test, Err: nil, Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
		Host: "youtube.com", Status: source.StatusConnected, InSearch: true, Local: false,
	}
}

// TestYtdlpParts covers how a YouTube card shows yt-dlp in each state of the yt-dlp board, and that
// it shows nothing before the first look.
func TestYtdlpParts(t *testing.T) {
	t.Parallel()

	cookies := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}

	tests := []struct {
		change func(tools *toolchain.Toolchain)
		name   string
		want   []card.Part
		login  youtubelogin.Login
	}{
		{
			name: "found", change: func(*toolchain.Toolchain) {},
			want: []card.Part{{Text: "2026.08.19", Tone: theme.TextMuted}},
		},
		{
			name: "a test played a video through it", change: func(tools *toolchain.Toolchain) { tools.Proved = true },
			want: []card.Part{{Text: "✓ ", Tone: theme.Success}, {Text: "2026.08.19", Tone: theme.TextMuted}},
		},
		{
			name: "not installed", change: func(tools *toolchain.Toolchain) { *tools = toolchain.Toolchain{} },
			want: []card.Part{{Text: "not found", Tone: theme.TextMuted}},
		},
		{
			name: "not installed with cookies", change: func(tools *toolchain.Toolchain) { *tools = toolchain.Toolchain{} },
			login: cookies, want: []card.Part{{Text: "▲ not found", Tone: theme.Warning}},
		},
		{
			name: "outdated", change: func(tools *toolchain.Toolchain) { tools.Outdated = true },
			want: []card.Part{{Text: "▲ out of date", Tone: theme.Warning}},
		},
		{
			name: "without a runtime", change: func(tools *toolchain.Toolchain) { tools.Runtimes = nil },
			want: []card.Part{{Text: "▲ no JS runtime", Tone: theme.Warning}},
		},
		{
			name: "a runtime too new", change: func(tools *toolchain.Toolchain) {
				tools.Runtimes = []toolchain.Runtime{{Name: "bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"}}
			},
			want: []card.Part{{Text: "▲ bun 1.4.2 too new", Tone: theme.Warning}},
		},
		{
			name: "failed", change: func(tools *toolchain.Toolchain) { tools.Failure = toolchain.ErrNoYtdlp },
			want: []card.Part{{Text: "× failed", Tone: theme.Error}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tools := accountstest.BoardToolchain()
			tt.change(&tools)

			want := append([]card.Part{{Text: "yt-dlp ", Tone: theme.TextDim}}, tt.want...)
			assert.Equal(t, want, ytdlpParts(&tools, &tt.login))
		})
	}

	assert.Empty(t, ytdlpParts(nil, &cookies))
}

// TestOpenLooksAtYtdlp covers opening the view, which looks at yt-dlp only while a YouTube source is
// listed, and shows what it found on that source's card alone. Reading the details again after a change
// leaves yt-dlp alone.
func TestOpenLooksAtYtdlp(t *testing.T) {
	t.Parallel()

	servers := boardList(&accountstest.TestedServer{Err: nil, Tests: 0})
	s := testState(t, servers)
	looks := probed(s)

	delivered(s.Open())
	assert.Zero(t, *looks, "no YouTube source shows it")

	s = testState(t, append(servers, youTubeSource(nil)))
	looks = probed(s)

	for _, msg := range delivered(s.Open()) {
		_, ok := s.Update(msg)
		require.True(t, ok)
	}

	delivered(s.Reread())
	assert.Equal(t, 1, *looks, "a change to a source does not change yt-dlp")

	cards := s.cards()
	assert.Equal(t, "2026.08.19", cards[len(cards)-1].Tool[1].Text)

	for _, shown := range cards[:len(cards)-1] {
		assert.Empty(t, shown.Tool, shown.Name)
	}
}

// TestTestLooksAtYtdlp covers testing a YouTube source, which looks at yt-dlp again whether the test
// passed or not. The test of another source leaves yt-dlp alone.
func TestTestLooksAtYtdlp(t *testing.T) {
	t.Parallel()

	server := &accountstest.TestedServer{Err: nil, Tests: 0}
	s, lineup, _, _ := newTestState(t, append(boardList(server), youTubeSource(server.Test)))
	looks := probed(s)

	for i, err := range []error{nil, source.ErrSignIn} {
		server.Err = err

		cmd, ok := s.Update(s.test(accountstest.YouTubeKey)())
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.IsType(t, ytdlpMsg{}, cmd())
		assert.Equal(t, i+1, *looks)
		require.ErrorIs(t, lineup.reported[accountstest.YouTubeKey], err)
	}

	cmd, ok := s.Update(s.test(accountstest.JellyfinKey)())
	require.True(t, ok)
	assert.Nil(t, cmd)
}

// TestTestLimits covers the test of a source that works in part, which logs what does not work and
// leaves the source connected.
func TestTestLimits(t *testing.T) {
	t.Parallel()

	limited := func(context.Context) (source.Tested, error) {
		return source.Tested{Limits: errLive, User: "", Playlists: 0, Counted: false}, nil
	}

	s, lineup, _, out := newTestState(t, []sourcecard.Source{youTubeSource(limited)})

	_, ok := s.Update(s.test(accountstest.YouTubeKey)())
	require.True(t, ok)
	require.NoError(t, lineup.reported[accountstest.YouTubeKey])
	assert.Contains(t, out.String(), "source test passed with limits")
	assert.Contains(t, out.String(), errLive.Error())
}
