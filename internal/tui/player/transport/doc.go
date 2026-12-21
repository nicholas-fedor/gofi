// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package transport draws the button row every player shares and handles its keys.
//
// The row has the transport controls with the shuffle and repeat icons, the favorite star, the
// times beside them, and the volume. A live stream shows its listening time and the LIVE badge
// there. The package marks the controls, the star, and the volume with its own zone tags, and
// [Keys] does what each control's key does.
package transport
