// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuiltinDefaultsAreValid covers the default of each built-in setting. It must decode and,
// when choices exist, be one of them.
func TestBuiltinDefaultsAreValid(t *testing.T) {
	t.Parallel()

	for _, def := range Builtin().Defs() {
		_, err := def.decode(def.Default)
		require.NoError(t, err, def.Key)

		if len(def.Choices) > 0 {
			assert.Contains(t, def.Choices, def.Default, def.Key)
		}
	}
}

// TestBuiltinHoldsNoSecrets covers the keys of the built-in settings, which must not contain a
// word for a credential. A credential belongs in the secrets store and never in a setting. gofi
// config list prints the settings, and export writes them to a file. The running gofi sends them
// to commands over its socket. A new setting with such a key fails here.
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
