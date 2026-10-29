// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package open opens the controller's items. It looks each item's source up in the source
// registry and opens its stream. Then it decodes the stream by its codec. A track that cannot
// seek in place opens again partway through, with the frames before the offset decoded and
// dropped and its read-ahead filled before it plays. A live stream redials when its connection
// ends.
package open
