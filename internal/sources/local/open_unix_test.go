// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package local

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOpenRegularRefusesPipes covers a named pipe in a music folder, which an open that waits
// would hang on until something wrote to it: every way gofi opens a local file refuses it at
// once, while a regular file opens.
func TestOpenRegularRefusesPipes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pipe := filepath.Join(dir, "track.flac")
	require.NoError(t, syscall.Mkfifo(pipe, 0o600))

	plain := filepath.Join(dir, "plain.flac")
	require.NoError(t, os.WriteFile(plain, []byte("fLaC"), 0o600))

	root, err := os.OpenRoot(dir)
	require.NoError(t, err)

	t.Cleanup(func() { _ = root.Close() })

	done := make(chan struct{})

	go func() {
		defer close(done)

		_, pipeErr := openRegular(pipe)
		assert.ErrorIs(t, pipeErr, ErrNotRegular)

		_, pipeErr = openRegularIn(root, "track.flac")
		assert.ErrorIs(t, pipeErr, ErrNotRegular)

		_, pipeErr = (&Source{}).Open(t.Context(), pipe)
		assert.ErrorIs(t, pipeErr, ErrNotRegular)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("an open waited on the pipe")
	}

	file, err := openRegular(plain)
	require.NoError(t, err)

	read := make([]byte, 4)
	_, err = file.Read(read)
	require.NoError(t, err)
	assert.Equal(t, "fLaC", string(read))
	require.NoError(t, file.Close())
}
