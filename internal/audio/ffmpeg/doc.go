// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ffmpeg decodes the formats gofi has no native decoder for by running the user's ffmpeg,
// and reads a local file's length from the header ffmpeg prints. It runs ffmpeg without a shell,
// bound to the caller's context, with a short list of the demuxers and protocols ffmpeg may use
// and only the environment it needs. [SupportFor] tells what decodes a codec's label.
package ffmpeg
