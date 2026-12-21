// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package help holds the help overlay:
//   - whether it shows, and the keys that open and close it.
//   - the table of the global, playback, and list keys it names.
//   - how its groups of keys fit columns in the area it centers in.
//   - its drawing over the dimmed screen, and the zone that closes it on a click.
//
// The groups of keys a view adds of its own are the view's.
package help
