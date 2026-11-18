// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestHeaderRows covers the rows of a form under a header with two fields.
//
// The status line follows the fields. The buttons follow it right after while the line is blank, or
// two rows lower while it says something. The blank rows follow the buttons.
func TestHeaderRows(t *testing.T) {
	t.Parallel()

	blank := form.Status{Text: "", Tone: form.ToneNone}
	failed := form.Status{Text: "Wrong client ID or client secret", Tone: form.ToneFailed}

	assert.Equal(t, 11, headerStatusRow(2))
	assert.Equal(t, 12, headerButtonsRow(2, &blank))
	assert.Equal(t, 11+form.StatusToButtons, headerButtonsRow(2, &failed))
	assert.Equal(t, []int{1, 4, 13}, HeaderGaps(2, &blank))
}
