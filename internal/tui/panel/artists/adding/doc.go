// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package adding is the Artists view's add of an artist's albums to the queue.
//
// The albums join one at a time, each once its tracks load, and each add runs under its own
// context, which a source switch or a stop ends. The panel's top border shows how far the add has
// come. A toast tells where an add stopped before its last album joined.
package adding
