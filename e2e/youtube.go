// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
)

// AddYouTube turns YouTube on in the sandbox with gofi source add youtube, which runs the fake
// yt-dlp for its version.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox, whose PATH holds the fake.
//   - flags: the command's flags, such as --cookies-from-browser firefox, or none for no account.
//
// Returns:
//   - error: the command failure.
func AddYouTube(ctx context.Context, sb *Sandbox, flags ...string) error {
	_, err := sb.Run(ctx, "", append([]string{"source", "add", "youtube"}, flags...)...)

	return err
}
