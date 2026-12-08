// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package setup

import (
	"context"
	"fmt"
	"image/color"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// SeedCoverLibrary writes albums into the sandbox's music folder as MP3 files whose tags include
// a front cover in one color. It makes that folder the library folder and indexes it with gofi
// local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - albums: the albums. Their tracks are silent MP3 audio of about 17 kilobytes a second, so
//     tracks of a minute or two make small files.
//   - cover: the color of every album's cover.
//
// Returns:
//   - error: the write or command failure.
func SeedCoverLibrary(ctx context.Context, sb *harness.Sandbox, albums []fixture.Album, cover color.RGBA) error {
	err := fixture.WriteCoverLibrary(sb.Music, albums, cover)
	if err != nil {
		return fmt.Errorf("seed the library: %w", err)
	}

	return indexLibrary(ctx, sb)
}

// SeedLibrary writes albums into the sandbox's music folder. It makes that folder the library
// folder and indexes it with gofi local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - albums: the albums, such as [fixture.DefaultLibrary].
//
// Returns:
//   - error: the write or command failure.
func SeedLibrary(ctx context.Context, sb *harness.Sandbox, albums []fixture.Album) error {
	err := fixture.WriteLibrary(sb.Music, albums)
	if err != nil {
		return fmt.Errorf("seed the library: %w", err)
	}

	return indexLibrary(ctx, sb)
}

// indexLibrary makes the sandbox's music folder the library folder and indexes it with gofi
// local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//
// Returns:
//   - error: the command failure.
func indexLibrary(ctx context.Context, sb *harness.Sandbox) error {
	_, err := sb.Run(ctx, "", "config", "set", "local.paths", sb.Music)
	if err != nil {
		return fmt.Errorf("point gofi at the library: %w", err)
	}

	_, err = sb.Run(ctx, "", "local", "scan")
	if err != nil {
		return fmt.Errorf("scan the library: %w", err)
	}

	return nil
}
