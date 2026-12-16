// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sortkeys keeps the articles names sort without, from the library.articles setting.
//
// The local index and the copies of the servers key each name by them, and the servers' own
// listings sort by them where gofi sorts albums itself. When the setting changes, the stores that
// keep keys key their names again, and every listing follows the new articles.
package sortkeys
