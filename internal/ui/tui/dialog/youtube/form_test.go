// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestYouTubeForm covers what the form keeps as it hands over to the secrets store: the cookies
// row, its browser and profile and the client ID, never the client secret, and what it fills
// back in, with the focus and the status line on the client secret.
func TestYouTubeForm(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeBoth)
	d.keepCookies(browsers.Cookies{Browser: "vivaldi", Profile: "Work"})
	d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

	held := d.form()
	assert.Equal(t, &Form{
		clientID: secrets.New(designtest.BoardClientID), choice: browsers.Cookies{Browser: "vivaldi", Profile: "Work"}, cookies: true,
	}, held)

	again := New(deps(t, newFakeYouTube(t)), youtube.ModeGoogle)
	again.Restore(held)

	assert.True(t, again.cookies)
	assert.True(t, again.picked, "the browsers found later keep the choice")
	assert.Equal(t, "vivaldi", again.browserName())
	assert.Equal(t, "Work", again.profileName())
	assert.Equal(t, designtest.BoardClientID, again.clientID.Text())
	assert.True(t, again.clientSecret.Empty())
	assert.Equal(t, secretControl, again.focus)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}, again.status)
}

// TestYouTubeRestoreUnchecked covers a form held with the Browser cookies row unchecked, which
// opens again with the row unchecked and its browser kept, and the Google account row checked.
func TestYouTubeRestoreUnchecked(t *testing.T) {
	t.Parallel()

	held := &Form{
		clientID: secrets.New(designtest.BoardClientID), choice: browsers.Cookies{Browser: "brave", Profile: ""}, cookies: false,
	}

	again := New(deps(t, newFakeYouTube(t)), youtube.ModeGoogle)
	again.Restore(held)

	assert.Equal(t, youtube.ModeGoogle, again.Mode())
	assert.Equal(t, "brave", again.browserName())
	assert.Empty(t, again.profileName())
}
