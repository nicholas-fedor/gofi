// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestHardToRead covers the status line of a theme with one pair and with several pairs below
// the contrast policy.
func TestHardToRead(t *testing.T) {
	t.Parallel()

	assert.Equal(t, form.Status{Text: "Hard to read · 1 pair below the contrast policy", Tone: form.ToneFailed},
		HardToRead(1))
	assert.Equal(t, form.Status{Text: "Hard to read · 3 pairs below the contrast policy", Tone: form.ToneFailed},
		HardToRead(3))
}
