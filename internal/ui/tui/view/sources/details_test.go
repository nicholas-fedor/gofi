// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestKeptGoogleDetails covers the Google sign-in a YouTube source keeps while it uses only its
// browser's cookies: the details record it by key, and a source that keeps none is left out.
func TestKeptGoogleDetails(t *testing.T) {
	t.Parallel()

	s, _, admin, _ := newTestState(t, boardList(&designtest.TestedServer{Err: nil, Tests: 0}))
	google := []string{youtubekind.FieldClientID, youtubekind.FieldClientSecret, youtubekind.FieldRefreshToken}
	cookies := map[string]string{"mode": "cookies", "browser": "firefox"}

	admin.Listed = []accounts.Account{
		{ID: 5, Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home, Extra: cookies, Fields: google},
		{ID: 6, Kind: accounts.KindYouTube, Name: "Other", URL: youtube.Home, Extra: cookies},
	}

	_, ok := s.Update(s.Open()())
	require.True(t, ok)
	assert.Equal(t, map[string]bool{"youtube:5": true}, s.details.googles)

	firefox := youtubekind.Login{Cookies: &browsers.Cookies{Browser: "firefox", Profile: ""}, Channel: "", Google: false}

	for key, kept := range map[string]bool{"youtube:5": true, "youtube:6": false} {
		login, keeps := s.YouTubeLogin(key)
		assert.Equal(t, firefox, login, key)
		assert.Equal(t, kept, keeps, key)
	}
}
