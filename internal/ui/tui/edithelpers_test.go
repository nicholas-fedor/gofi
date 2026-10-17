// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
)

// The browsers the boards find, with their profiles.
const (
	// boardBraveProfile is the profile the boards find in Brave.
	boardBraveProfile = "Default"
	// boardZenProfile is the profile the boards find in Zen.
	boardZenProfile = "Default (release)"
)

// EditYouTube records the call with the key, the name and the sign-in, and returns src, or err.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//   - login: the new sign-in.
//
// Returns:
//   - Source: src.
//   - error: err.
func (f *fakeYouTube) EditYouTube(_ context.Context, key, name string, login youtube.Login) (Source, error) {
	f.record("edit " + key + " " + name + " " + login.Summary())

	return f.src, f.err
}

// EditYouTubeGoogle records the call with the key, the name and the cookies beside the Google
// account, and waits while held, then returns src, or err.
//
// Parameters:
//   - ctx: ends a held wait.
//   - key: the source's key.
//   - name: the new name.
//   - cookies: the browser and profile, or nil.
//
// Returns:
//   - Source: src.
//   - error: err, or the end of a held wait.
func (f *fakeYouTube) EditYouTubeGoogle(
	ctx context.Context, key, name string, _ *youtube.GoogleLink, cookies *browsers.Cookies,
) (Source, error) {
	return f.finish(ctx, "edit google "+key+" "+name+cookiesCall(cookies))
}

// FoundBrowsers returns the boards' browsers, as boardBrowsers lists them. It records nothing,
// since every dialog that checks yt-dlp asks for them too.
//
// Returns:
//   - []browsers.Found: the browsers.
//   - error: nil.
func (*fakeYouTube) FoundBrowsers(context.Context) ([]browsers.Found, error) {
	return boardBrowsers(), nil
}

// boardBrowsers returns the browsers the boards find on the computer: Brave and Zen with a
// profile each, then every other browser gofi reads cookies from, not found, in the order
// [browsers.Find] lists them.
//
// Returns:
//   - []browsers.Found: the browsers.
func boardBrowsers() []browsers.Found {
	found := []browsers.Found{
		{Browser: "brave", Profiles: []string{boardBraveProfile}, Found: true},
		{Browser: "zen", Profiles: []string{boardZenProfile}, Found: true},
	}

	for _, name := range slices.Concat(browsers.Names(), browsers.Forks()) {
		if name != "brave" && name != "zen" {
			found = append(found, browsers.Found{Browser: name, Profiles: nil, Found: false})
		}
	}

	return found
}

// landOpen runs what a YouTube dialog starts as it opens, the check of yt-dlp and the search for
// the browsers, and hands the dialog their outcomes, which it must take.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
func landOpen(t *testing.T, d *youtubeDialog) {
	t.Helper()

	cmd := d.open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			msgs = append(msgs, each())
		}
	}

	for _, msg := range msgs {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}
