// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debugplay

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

// TestRunWithoutFiles covers Run rejecting options that name no files with ErrNoFiles.
func TestRunWithoutFiles(t *testing.T) {
	t.Parallel()

	err := Run(t.Context(), Options{Out: &bytes.Buffer{}})
	require.ErrorIs(t, err, ErrNoFiles)
}

// TestWithFDKeepsDeadlines guards against File.Fd, which switches a descriptor to blocking mode
// and leaves the key reader stuck in read until the next key press.
func TestWithFDKeepsDeadlines(t *testing.T) {
	t.Parallel()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	defer r.Close()
	defer w.Close()

	_, err = withFD(r, func(int) (*term.State, error) { return &term.State{}, nil })
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- readKeys(ctx, r, make(chan key)) }()

	// Let the reader block in Read before canceling.
	time.Sleep(3 * pollInterval)
	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("the reader is blocked in read")
	}
}
