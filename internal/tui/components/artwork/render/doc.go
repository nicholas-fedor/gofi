// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package render turns a cover into what a terminal draws.
//
// It draws half-block cells, two pixels to a cell, in truecolor or the nearest colors of the xterm
// 256-color palette. It also scales a cover to a picture of a size in pixels, for a terminal that
// draws pictures at its own resolution. The package is pure and knows no terminal.
package render
