// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"testing"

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

	// tests lists argument slices and what firstOr returns for each with a fallback of
	// "fallback".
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
