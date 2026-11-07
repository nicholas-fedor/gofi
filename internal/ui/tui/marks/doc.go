// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package marks keeps the favorite marks the views and the player draw. It knows which of the
// rows the views show are favorites, as the favorites last answered for them. It also knows
// whether the current item is one. The answers stay while the favorites change, until the
// answers asked for after the change replace them. It asks the favorites in generations, so an
// answer asked for before a change is dropped. A queued radio stream is marked as its station,
// under the key [favorites.StreamKey] gives it. Its [Favorites] marks and unmarks rows, as the favorite key and a view's
// unmark ask do, and sets the marks each change makes.
package marks
