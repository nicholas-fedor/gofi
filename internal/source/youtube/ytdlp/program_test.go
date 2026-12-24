// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTailBuffer covers keeping only the end of a long error stream.
func TestTailBuffer(t *testing.T) {
	t.Parallel()

	buf := &tailBuffer{data: nil, limit: 4}

	_, _ = buf.Write([]byte("abc"))
	_, _ = buf.Write([]byte("def"))

	assert.Equal(t, "cdef", buf.String())
}

// TestProgramStart covers a program that does not start, which is a failure of its own.
func TestProgramStart(t *testing.T) {
	t.Parallel()

	_, err := program{command: exec.CommandContext, path: "/no/such/yt-dlp"}.output(t.Context(), nil)
	require.ErrorIs(t, err, ErrFailed)
	assert.ErrorContains(t, err, "/no/such/yt-dlp")
}

// TestProgramCanceled covers a run whose caller gave up before the program started. The failure is the
// caller's and none of yt-dlp's.
func TestProgramCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := program{command: exec.CommandContext, path: "/no/such/yt-dlp"}.output(ctx, nil)
	require.EqualError(t, err, "yt-dlp: context canceled")
	assert.NotErrorIs(t, err, ErrFailed)
}
