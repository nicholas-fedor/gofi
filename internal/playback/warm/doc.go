// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warm readies the item the listener is likely to play next, so it starts sooner. It
// warms the row that rests under the cursor for 400 ms, and the first entry of a playlist as its
// detail opens, through the sources that warm their items. A warm plays nothing. Its waits and
// warms come out as steps, which the caller runs outside its own loop.
package warm
