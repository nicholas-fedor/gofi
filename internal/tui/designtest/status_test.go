// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
)

// TestStatusLine covers reading the status line in each tone, and a blank one. A failure mark in
// the warning color fails the test.
func TestStatusLine(t *testing.T) {
	t.Parallel()

	for _, want := range []form.Status{
		{Text: "Connecting…", Tone: form.ToneBusy},
		{Text: "Connected", Tone: form.ToneDone},
		{Text: "Refused", Tone: form.ToneFailed},
		{Text: "No JavaScript runtime", Tone: form.ToneWarn},
		{Text: "", Tone: form.ToneNone},
	} {
		assert.Equal(t, want, StatusLine(t, &formDialog{status: want}))
	}

	failed := &failing{}
	recolored := &formDialog{status: form.Status{Text: "Refused", Tone: form.ToneFailed}, recolor: true}
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, StatusLine(failed, recolored))
	assert.True(t, failed.stopped)
	require.Len(t, failed.errors, 1)
	assert.Contains(t, failed.errors[0], "the status line's mark shows in no tone")
}
