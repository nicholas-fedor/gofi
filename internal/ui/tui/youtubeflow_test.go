// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestProbeStatus covers the status line of each thing the check of yt-dlp can find: yt-dlp and
// the runtime it uses, QuickJS without a version, a runtime too new, none or none supported, and
// yt-dlp missing or not running.
func TestProbeStatus(t *testing.T) {
	t.Parallel()

	found := ytdlp.Tool{Err: nil, Path: "/usr/bin/yt-dlp", Version: "2026.08.19"}
	old := ytdlp.Runtime{Name: "node", Path: "/usr/bin/node", Version: "20.1.0", Min: "22.0.0"}
	broken := ytdlp.Runtime{Err: errors.New("exit 1"), Name: "deno", Path: "/usr/bin/deno", Min: "2.3.0"}

	tests := []struct {
		name  string
		tools ytdlp.Toolchain
		want  form.Status
	}{
		{
			name: "deno", tools: boardToolchain(),
			want: form.Status{Text: "yt-dlp 2026.08.19 · deno 2.9.7", Tone: form.ToneDone},
		},
		{
			name: "after one too old", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{
				broken, old, {Name: "quickjs", Path: "/usr/bin/qjs", Min: "2023.12.9"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · quickjs", Tone: form.ToneDone},
		},
		{
			name: "too new", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{
				{Name: "bun", Path: "/usr/bin/bun", Version: "1.4.2", Min: "1.2.11", Max: "1.3.14"},
			}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · bun 1.4.2 too new · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none", tools: ytdlp.Toolchain{Ytdlp: found},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "none supported", tools: ytdlp.Toolchain{Ytdlp: found, Runtimes: []ytdlp.Runtime{old}},
			want: form.Status{Text: "yt-dlp 2026.08.19 · no JS runtime · see gofi doctor", Tone: form.ToneWarn},
		},
		{
			name: "missing", tools: ytdlp.Toolchain{Ytdlp: ytdlp.Tool{Err: ytdlp.ErrNoYtdlp}},
			want: form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed},
		},
		{
			name: "broken", tools: ytdlp.Toolchain{Ytdlp: ytdlp.Tool{Err: errors.New("exit 2"), Path: "/usr/bin/yt-dlp"}},
			want: form.Status{Text: "yt-dlp does not run · see gofi doctor", Tone: form.ToneFailed},
		},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, probeStatus(&tt.tools), tt.name)
	}
}

// TestYouTubeFailedStatus covers the status line of each failure the dialog names in its own
// words, and of any other as the flows name it.
func TestYouTubeFailedStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("add YouTube: %w", ytdlp.ErrNoYtdlp), want: "yt-dlp not found · see gofi doctor"},
		{err: browsers.ErrBadProfile, want: badProfileCopy},
		{err: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient), want: badClientCopy},
		{err: google.ErrDenied, want: deniedCopy},
		{err: google.ErrCodeExpired, want: codeExpiredCopy},
		{err: google.ErrAPIDisabled, want: apiDisabledCopy},
		{err: google.ErrQuota, want: quotaCopy},
		{err: secrets.ErrUnavailable, want: noSecretsCopy},
		{err: errors.New("dial tcp: no route"), want: "Dial tcp: no route"},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, youtubeFailedStatus(tt.err), "%v", tt.err)
	}

	for _, text := range []string{badProfileCopy, badClientCopy, deniedCopy, apiDisabledCopy, quotaCopy} {
		assert.LessOrEqual(t, len([]rune(text)), youtubeWidth-dialog.Insets-style.BorderCells, "%q fits the line", text)
	}
}

// youtubeRig returns a flow rig whose model adds YouTube sources through a fake adder.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *fakeYouTube: the adder.
func youtubeRig(t *testing.T) (*flowRig, *fakeYouTube) {
	t.Helper()

	rig := newFlowRig(t, false)
	adder := newFakeYouTube(t)
	rig.model.opts.YouTube = adder

	return rig, adder
}

// TestAddYouTubeFlow covers adding YouTube from the Sources view: the add source menu's YouTube
// entry opens the dialog, which checks yt-dlp, Add source adds the source with no account, the
// dialog closes, and the source joins the sources and is tested at once.
func TestAddYouTubeFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	tested := &testedServer{err: nil, tests: 0}
	adder.src.Searcher = tested

	rig.send(t, tabPress(tabSources))
	rig.send(t, keyRune('n'))

	for range 4 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.Equal(t, form.ToneDone, dialog.probe.Tone, "the check landed")

	dialog.focus = youtubeAddControl
	rig.send(t, keyCode(tea.KeyEnter))

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok, "the source joined the sources")
	assert.Equal(t, youtubeDisplay, src.Name)
	assert.Equal(t, StatusConnected, src.Status, "the test answered")
	assert.Equal(t, 1, tested.tests)
	assert.Equal(t, "probe\nanonymous", adder.called())
}

// TestYouTubeSignInFlow covers Sign in on a YouTube card of a Google account: the sign-in opens
// once the secrets store is open, asks Google for a code with the source's client, and the
// approved sign-in puts the source built anew in the old one's place and tests it.
func TestYouTubeSignInFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	// The source is connected, so no sign-in toast waits out its timer in the drain.
	old := Source{
		Key: boardYouTubeKey, Name: youtubeDisplay, Kind: accounts.KindYouTube, Status: StatusConnected, InSearch: true,
		Searcher: &testedServer{err: nil, tests: 0},
	}
	rig.model.lineup.add(old)

	renewed := &testedServer{err: nil, tests: 0}
	adder.src = Source{
		Key: boardYouTubeKey, Name: youtubeDisplay, Kind: accounts.KindYouTube, Status: StatusUnchecked,
		InSearch: true, Searcher: renewed,
	}

	_, cmd := rig.model.Update(signInMsg{key: boardYouTubeKey})

	dialog, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok, "Sign in opens the Google sign-in")
	assert.Equal(t, "Sign in to YouTube", dialog.title)

	drain(t, rig.model, cmd)

	assert.Nil(t, rig.model.view.dialog, "the sign-in closed the dialog")

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Same(t, renewed, src.Searcher, "the source built anew took the old one's place")
	assert.Equal(t, 1, renewed.tests)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.called())
}

// TestYouTubeKeyringFlow covers a Google account's add while no keyring answers: the No keyring
// available dialog opens in the dialog's place, and its retry, once a keyring answers, opens the
// dialog again with every field the user had, the Browser cookies row with its browser and
// profile, and the client ID, but the client secret, which it asks for again.
func TestYouTubeKeyringFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	adder.startErr = fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)

	drain(t, rig.model, rig.model.openYouTube(youtube.ModeBoth))

	dialog, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)

	zen := slices.IndexFunc(dialog.browsers, func(choice browserChoice) bool { return choice.name == "zen" })
	require.GreaterOrEqual(t, zen, 0)
	require.NotEmpty(t, dialog.browsers[zen].profiles)

	profile := dialog.browsers[zen].profiles[0]
	dialog.browser, dialog.profile, dialog.picked = zen, 1, true
	dialog.clientID, dialog.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)
	dialog.focus = youtubeAddControl

	rig.send(t, keyCode(tea.KeyEnter))

	keyring, ok := rig.model.view.dialog.(*keyringDialog)
	require.True(t, ok, "the keyring dialog takes the dialog's place")
	assert.Equal(t, flowYouTubeGoogle, keyring.flow.kind)
	assert.True(t, dialog.clientSecret.Empty(), "the closed dialog wiped the secret")
	require.NotNil(t, keyring.flow.form)
	assert.NotContains(t, fmt.Sprintf("%v %+v %#v", keyring.flow.form, *keyring.flow.form, keyring.flow.form),
		boardClientSecret, "the flow keeps no client secret")

	drain(t, rig.model, rig.model.openServerFlow(keyring.flow))

	again, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.Equal(t, youtube.ModeBoth, checks(again))
	assert.Equal(t, "zen", again.browserName())
	assert.Equal(t, profile, again.profileName(), "the profile stays once the browsers are found")
	assert.Equal(t, boardClientID, again.clientID.Text())
	assert.True(t, again.clientSecret.Empty())
	assert.Equal(t, youtubeSecretControl, again.focus)
	assert.Equal(t, form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}, again.status)
}

// TestLandYouTube covers the outcomes the model takes in whatever dialog shows: a failed add is
// logged, and a wait the dialog stopped is not.
func TestLandYouTube(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)

	assert.Nil(t, rig.model.landYouTube(&youtubeAddedMsg{err: context.Canceled}))
	assert.NotContains(t, rig.log.String(), "could not save the YouTube source")

	assert.Nil(t, rig.model.landYouTube(&youtubeAddedMsg{err: errors.New("disk full")}))
	assert.Contains(t, rig.log.String(), "could not save the YouTube source")

	none := &Model{opts: Options{YouTube: nil}}
	assert.Nil(t, none.openYouTube(youtube.ModeNone), "a model with nothing to add YouTube with opens nothing")
	assert.Nil(t, none.openYouTubeSignIn(&Source{}))
}
