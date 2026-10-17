// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// TestKeptGoogleDetails covers the Google sign-in a YouTube source keeps while it uses only its
// browser's cookies: the details record it by key, the Edit dialog opens knowing it and reads
// the client ID it keeps, and a source that keeps none is left out and reads nothing.
func TestKeptGoogleDetails(t *testing.T) {
	t.Parallel()

	s, admin, _ := loggedSources(t, boardLineup(&testedServer{err: nil, tests: 0}))
	google := []string{youtube.FieldClientID, youtube.FieldClientSecret, youtube.FieldRefreshToken}
	cookies := map[string]string{"mode": "cookies", "browser": "firefox"}

	admin.accounts = []accounts.Account{
		{ID: 5, Kind: accounts.KindYouTube, Name: "YouTube", URL: youtube.Home, Extra: cookies, Fields: google},
		{ID: 6, Kind: accounts.KindYouTube, Name: "Other", URL: youtube.Home, Extra: cookies},
	}

	_, ok := s.update(s.open()())
	require.True(t, ok)
	assert.Equal(t, map[string]bool{"youtube:5": true}, s.details.googles)

	for key, kept := range map[string]bool{"youtube:5": true, "youtube:6": false} {
		rig := newFlowRig(t, false)
		adder := newFakeYouTube(t)
		src := Source{Key: key, Name: youtubeDisplay}

		rig.model.opts.YouTube = adder
		rig.model.view.sources.details = s.details

		cmd := rig.model.openYouTubeEdit(&src)
		require.NotNil(t, cmd)

		_, open := rig.model.view.dialog.(*youtubedialog.Dialog[Source])
		require.True(t, open)

		batch, isBatch := cmd().(tea.BatchMsg)
		require.True(t, isBatch)

		for _, each := range batch {
			each()
		}

		assert.Equal(t, kept, strings.Contains(adder.Called(), "client "+key), key)

		rig.model.closeDialog()
	}
}
