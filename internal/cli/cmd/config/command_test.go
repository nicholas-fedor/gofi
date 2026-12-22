// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestFirstOr covers the fallback for empty arguments and the first argument otherwise.
func TestFirstOr(t *testing.T) {
	t.Parallel()

	// tests lists slices of arguments and what each yields with a fallback of "fallback".
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "nil", args: nil, want: "fallback"},
		{name: "empty", args: []string{}, want: "fallback"},
		{name: "first", args: []string{"a", "b"}, want: "a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, firstOr(tt.args, "fallback"))
		})
	}
}

// brokenWriter is an output that refuses every write.
type brokenWriter struct{}

var (
	// errRefused is the failure the mocks return.
	errRefused = errors.New("refused")
	// errBroken is the failure brokenWriter returns.
	errBroken = errors.New("output closed")
)

// newSettings returns settings with the builtin registry, backed by a store in a temporary
// directory that is closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// Write refuses the bytes.
//
// Returns:
//   - int: always 0.
//   - error: always the failure of closed output.
func (brokenWriter) Write([]byte) (int, error) {
	return 0, errBroken
}
