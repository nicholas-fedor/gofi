// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/fake/podcasttest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddPodcast subscribes the sandbox to host's podcast, with gofi podcast add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - host: the fake host.
//
// Returns:
//   - error: the command failure.
func AddPodcast(ctx context.Context, sb *harness.Sandbox, host *podcasttest.Host) error {
	_, err := sb.Run(ctx, "", "podcast", "add", host.URL())

	return err
}
