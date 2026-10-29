// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCapitalized covers a first letter put in capitals, including one past ASCII. Empty text
// is left empty.
func TestCapitalized(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{"navidrome": "Navidrome", "élan vital": "Élan vital", "": "", "Up": "Up"} {
		assert.Equal(t, want, Capitalized(text), "%q", text)
	}
}
