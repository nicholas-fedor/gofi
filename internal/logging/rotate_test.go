// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRotatingFile covers a log that grows past the limit while gofi runs: the line that takes
// it over is kept in the old file, which moves aside, and the next line starts a new one.
func TestRotatingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("x"), maxSize-10), 0o600))

	file, err := openRotating(path)
	require.NoError(t, err)

	_, err = file.Write([]byte("over the limit\n"))
	require.NoError(t, err)

	_, err = file.Write([]byte("fresh\n"))
	require.NoError(t, err)
	require.NoError(t, file.Close())

	old, err := os.ReadFile(path + ".1")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(string(old), "over the limit\n"))

	fresh, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "fresh\n", string(fresh))
}

// TestRotatingFileConcurrent covers lines written from many goroutines across rotations, each
// line landing whole in one of the two files, which the race detector checks too.
func TestRotatingFileConcurrent(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "gofi.log")
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("x"), maxSize-100), 0o600))

	file, err := openRotating(path)
	require.NoError(t, err)

	line := []byte(strings.Repeat("y", 63) + "\n")

	var wg sync.WaitGroup

	for range 8 {
		wg.Go(func() {
			for range 50 {
				_, _ = file.Write(line)
			}
		})
	}

	wg.Wait()
	require.NoError(t, file.Close())

	fresh, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 0, len(fresh)%len(line), "whole lines only")
	assert.Less(t, len(fresh), maxSize)
}

// TestRotatingFileMissingDir covers a log whose folder does not exist.
func TestRotatingFileMissingDir(t *testing.T) {
	t.Parallel()

	_, err := openRotating(filepath.Join(t.TempDir(), "gone", "gofi.log"))
	require.Error(t, err)
}
