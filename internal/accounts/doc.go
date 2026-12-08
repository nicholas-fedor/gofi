// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package accounts keeps the remote sources the user added, such as a Navidrome server. The
// database stores what identifies each one. Its credentials go to the secrets store, one item
// per field. They are removed with the source.
package accounts
