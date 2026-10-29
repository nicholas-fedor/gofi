// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDialogClick covers three clicks:
//   - a click on the field focuses it.
//   - a click past the controls does nothing.
//   - a click on Cancel closes the dialog.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	d.focus.At = LinkControl

	_, closed := d.Click(TokenControl)
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, TokenControl, d.Focus())

	_, closed = d.Click(Controls)
	assert.False(t, closed)

	_, closed = d.Click(CancelControl)
	assert.True(t, closed)
}
