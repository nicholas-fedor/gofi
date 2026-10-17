// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// TestYouTubeClicks covers clicks on the form and the code step: a click on a row checks or
// unchecks it and focuses it, one on a dimmed field checks its row and focuses the field, one on
// a picker opens its menu, Cancel closes the dialog, and on the code step, Copy link copies and
// other places do nothing.
func TestYouTubeClicks(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)

	_, closed := d.Click(cookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, d.Mode())
	assert.Equal(t, cookiesControl, d.focus)

	_, closed = d.Click(secretControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeBoth, d.Mode())
	assert.Equal(t, secretControl, d.focus)

	_, closed = d.Click(cookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeGoogle, d.Mode(), "a second click unchecks the row")

	_, closed = d.Click(profileControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeBoth, d.Mode())
	assert.Equal(t, profileControl, d.focus)
	assert.True(t, d.menu.open)

	cmd, closed := d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.False(t, d.menu.open)

	_, closed = d.Click(googleControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, d.Mode())

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)

	code := youtubeCodeBoard(t)

	copied, closed := code.Click(copyControl)
	assert.False(t, closed)
	assert.NotNil(t, copied)

	cmd, closed = code.Click(addControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = code.Click(codeCancelControl)
	assert.True(t, closed)
}
