// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// TestSignInWarningShowsAtOnce covers the warning of a source that needs signing in to showing on
// the frame the refused load lands on.
//
// The local files' first page fails with refused credentials. The frame that load leaves holds the
// warning toast before any other message comes.
func TestSignInWarningShowsAtOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 5, 5)
		files.Err = fmt.Errorf("list albums: %w", source.ErrSignIn)

		r := rig.New(t, &rig.Config{Sources: rig.Over(files), HoldTimers: true})
		r.Size(120, 36)

		assert.Contains(t, r.Frame(), toast.SignInTitle(source.LocalKey, "Local"))
	})
}
