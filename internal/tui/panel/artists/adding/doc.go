// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package adding is the Artists view's add of an artist's albums to the queue.
//
// The albums join one at a time, each once its tracks load. They join under a context of the
// add's own, which a source switch or a stop ends. While an add runs, the panel's top border shows
// how far it has come. A toast tells where an add stopped before its last album joined.
package adding
