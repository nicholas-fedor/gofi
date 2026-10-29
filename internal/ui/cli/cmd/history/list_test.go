// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestList covers listing the newest plays up to a limit, which says how many it left out. It
// also covers an empty history.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)
	require.NoError(t, listPlays(ctx, &out, sess, 0))
	require.NoError(t, sess.Close())
	assert.Equal(t, "No plays yet.\n", out.String())

	played(t, data, 3)

	sess, err = session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	out.Reset()
	require.NoError(t, listPlays(ctx, &out, sess, 2))

	line := "  Bonus  Gofi Radio    1:00:00\n"
	assert.Equal(t, time.Unix(120, 0).Format(startedLayout)+line+time.Unix(60, 0).Format(startedLayout)+line+
		"The 2 newest of 3 plays.\n", out.String())
}

// TestListFails covers a listing whose output fails, and one of a database that is closed.
func TestListFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	played(t, data, 2)

	sess, err := session.OpenReadOnly(ctx, data)
	require.NoError(t, err)

	err = listPlays(ctx, failingWriter{}, sess, 1)
	require.ErrorIs(t, err, errFull)

	require.NoError(t, sess.Close())

	err = listPlays(ctx, io.Discard, sess, 0)
	require.Error(t, err)
}

// TestLength covers the lengths a listing shows, and the dash for one that is not known.
func TestLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "-", length(0))
	assert.Equal(t, "6:19", length(6*time.Minute+19*time.Second))
	assert.Equal(t, "1:02:03", length(time.Hour+2*time.Minute+3*time.Second))
}
