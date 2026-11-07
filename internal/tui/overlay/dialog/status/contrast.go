// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Status lines of a theme's contrast check, which the Import theme dialog and the theme editor
// share.
const (
	// ReadableCopy starts the status line of a theme that meets the contrast policy.
	ReadableCopy = "Readable"
	// hardToReadCopy starts the status line of a theme with pairs below the contrast policy.
	hardToReadCopy = "Hard to read"
	// belowPolicyCopy follows the count of the pairs below the policy.
	belowPolicyCopy = " below the contrast policy"
)

// HardToRead returns the status line of a theme with pairs below the contrast policy, such as
// "Hard to read · 2 pairs below the contrast policy".
//
// Parameters:
//   - pairs: how many pairs fall short of the policy.
//
// Returns:
//   - form.Status: the status line.
func HardToRead(pairs int) form.Status {
	text := hardToReadCopy + style.Separator + format.Count(pairs, "pair", "pairs") + belowPolicyCopy

	return form.Status{Text: text, Tone: form.ToneFailed}
}
