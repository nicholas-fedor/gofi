// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddStation adds station to the sandbox's stations as name, with gofi radio add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - name: what the user calls the station.
//   - station: the fake station.
//
// Returns:
//   - error: the command failure.
func AddStation(ctx context.Context, sb *harness.Sandbox, name string, station *stationtest.Station) error {
	_, err := sb.Run(ctx, "", "radio", "add", name, station.URL())

	return err
}
