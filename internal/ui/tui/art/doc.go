// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package art turns a cover image into terminal cells. Each cell draws two pixels as the upper
// half block, the upper pixel in the foreground color and the lower one in the background
// color, in truecolor or in the nearest colors of the xterm 256-color palette. The package is
// pure: it reads no file and draws nothing itself.
package art
