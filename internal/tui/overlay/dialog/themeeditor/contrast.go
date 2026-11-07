// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// contrastStatus returns the status line of the contrast check. The line says readable, or hard
// to read with how many pairs fall short. It also returns the pairs below the contrast policy,
// joined by a dot, for the line below it. A refused or failed save shows its own status line,
// with no pairs, until the next edit.
//
// Returns:
//   - form.Status: the status line.
//   - string: the pairs, such as accent on bg 1.8 < 4.5:1, or "".
func (d *Dialog) contrastStatus() (form.Status, string) {
	if d.status.Tone != form.ToneNone {
		return d.status, ""
	}

	unmet := theme.Unmet(d.draft)
	if len(unmet) == 0 {
		return form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, ""
	}

	pairs := make([]string, 0, len(unmet))
	for _, rule := range unmet {
		pairs = append(pairs, theme.Shortfall(d.draft, rule))
	}

	return status.HardToRead(len(unmet)), strings.Join(pairs, style.Separator)
}

// failing reports whether a token is drawn on another in a pair below the contrast policy.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - bool: whether the token is in a pair that falls short.
func (d *Dialog) failing(tok theme.Token) bool {
	for _, rule := range theme.Unmet(d.draft) {
		if rule.FG == tok {
			return true
		}
	}

	return false
}
