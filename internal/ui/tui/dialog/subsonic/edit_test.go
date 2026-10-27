// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestNewEdit covers the dialog as it opens: titled Edit and the server's name, its name,
// address and user filled in, the password empty, and the focus on the name.
func TestNewEdit(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)

	assert.Equal(t, "Edit Navidrome", d.title)
	assert.Equal(t, boardServerName, d.name.Text())
	assert.Equal(t, "https://music.home.lan", d.url.Text())
	assert.Equal(t, "nick", d.user.Text())
	assert.True(t, d.password.Empty())
	assert.True(t, d.password.Masked())
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, form.Gaps(editFields), d.Gaps())
}

// TestEditLand covers the outcomes the dialog takes in: an earlier save it no longer waits for,
// which is its own but changes nothing, another dialog's, and a saved edit, which closes it.
func TestEditLand(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, boardServerName, subsonic.MethodPassword, mock.Anything).
		Return(accounts.Connection{}, nil).Once()

	stale := d.save()

	_, closed, ok := d.Land(signindialog.SourceEditedMsg{Err: errors.New("late"), Owner: d, Conn: accounts.Connection{}, Gen: 0})
	assert.True(t, ok, "an old outcome is the dialog's")
	assert.False(t, closed)

	_, _, ok = d.Land(signindialog.SourceEditedMsg{Err: nil, Owner: nil, Conn: accounts.Connection{}, Gen: d.gen})
	assert.False(t, ok, "another dialog's outcome")

	assert.True(t, designtest.Landed(t, d, stale), "a saved edit closes the dialog")
}
