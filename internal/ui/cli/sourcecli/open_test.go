// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestOpen covers opening the session of a source command: without a running gofi it opens,
// and while one holds the instance lock, a command that handles credentials gets its own plain
// refusal, which names no data directory, and any other gets the lock's error.
func TestOpen(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	sess, err := Open(t.Context(), data, ErrAddWhileRunning)
	require.NoError(t, err)

	_, err = Open(t.Context(), data, ErrAddWhileRunning)
	require.ErrorIs(t, err, ErrAddWhileRunning)
	assert.Equal(t, "already running: add sources from its Sources view, or quit it first", err.Error())

	_, err = Open(t.Context(), data, ErrRemoveWhileRunning)
	require.ErrorIs(t, err, ErrRemoveWhileRunning)
	assert.Equal(t, "already running: remove sources from its Sources view, or quit it first", err.Error())

	_, err = Open(t.Context(), data, nil)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	assert.Contains(t, err.Error(), "source: already running")

	require.NoError(t, sess.Close())

	other, err := session.Open(t.Context(), data)
	require.NoError(t, err, "the session closed with the lock")
	require.NoError(t, other.Close())
}
