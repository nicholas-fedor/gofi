// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParse covers Def.Parse for each kind: trimming, choice checks, int and bool
// normalization, path expansion and de-duplication, and the inputs it rejects with
// ErrInvalidValue. It also covers Lookup of an unknown key.
func TestParse(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	cwd, err := os.Getwd()
	require.NoError(t, err)

	reg := testRegistry()

	// tests lists each key and arguments with the canonical text Parse returns, or ok
	// false when Parse rejects them.
	tests := []struct {
		key  string
		want string
		args []string
		ok   bool
	}{
		{key: "audio.rate", args: []string{"48000"}, want: "48000", ok: true},
		{key: "audio.rate", args: []string{" 44100 "}, want: "44100", ok: true},
		{key: "audio.rate", args: []string{"22050"}},
		{key: "audio.rate", args: []string{"fast"}},
		{key: "audio.rate", args: []string{"44100", "48000"}},
		{key: "audio.rate"},
		{key: "audio.level", args: []string{"007"}, want: "7", ok: true},
		{key: "ui.mouse", args: []string{"FALSE"}, want: "false", ok: true},
		{key: "ui.mouse", args: []string{"yes"}},
		{key: "ui.theme", args: []string{"Nord"}, want: "Nord", ok: true},
		{
			key:  "library.paths",
			args: []string{"~/Music", "~/Music", "rel/dir", "/mnt/a b"},
			want: `["` + filepath.Join(home, "Music") + `","` + filepath.Join(cwd, "rel", "dir") +
				`","/mnt/a b"]`,
			ok: true,
		},
		{key: "library.paths", want: "[]", ok: true},
		{key: "library.paths", args: []string{" "}},
	}

	for _, tt := range tests {
		def, lookupErr := reg.Lookup(tt.key)
		require.NoError(t, lookupErr)

		got, parseErr := def.Parse(tt.args)
		if !tt.ok {
			require.ErrorIs(t, parseErr, ErrInvalidValue, "%s %q", tt.key, tt.args)

			continue
		}

		require.NoError(t, parseErr, "%s %q", tt.key, tt.args)
		assert.Equal(t, tt.want, got, "%s %q", tt.key, tt.args)
	}

	_, err = reg.Lookup("nope")
	require.ErrorIs(t, err, ErrUnknownKey)
}

// TestBuiltinDefaultsAreValid covers every built-in setting, whose default must
// decode and, when choices exist, be one of them.
func TestBuiltinDefaultsAreValid(t *testing.T) {
	t.Parallel()

	for _, def := range Builtin().Defs() {
		_, err := def.Decode(def.Default)
		require.NoError(t, err, def.Key)

		if len(def.Choices) > 0 {
			assert.Contains(t, def.Choices, def.Default, def.Key)
		}
	}
}

// TestBuiltinHoldsNoSecrets covers every built-in setting naming no credential. gofi config list
// prints the settings, export writes them to a file and the running gofi sends them to commands
// over its socket, so a credential belongs in the secrets store and never in a setting. A new
// setting whose key names one fails here.
func TestBuiltinHoldsNoSecrets(t *testing.T) {
	t.Parallel()

	credentials := []string{"password", "passphrase", "token", "secret", "apikey", "api_key", "salt", "credential"}

	for _, def := range Builtin().Defs() {
		parts := strings.Split(def.Key, ".")
		name := strings.ToLower(parts[len(parts)-1])

		for _, word := range credentials {
			assert.NotContains(t, name, word, "%s names a credential", def.Key)
		}
	}
}
