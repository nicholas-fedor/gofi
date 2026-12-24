// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

// pipeBody is the output of a yt-dlp that downloads a video's audio to it. It reads to the end of
// the download, and closing it kills yt-dlp and waits for it.
type pipeBody struct {
	// out is yt-dlp's output.
	out io.ReadCloser
	// cancel kills yt-dlp.
	cancel context.CancelFunc
	// wait waits for yt-dlp and returns how it ended, the same each time.
	wait func() error
	// ended reports that the download's last byte was read, which only Read reads and changes.
	ended bool
}

var _ io.ReadCloser = (*pipeBody)(nil)

// Close kills yt-dlp, if it still runs, and waits for it.
//
// Returns:
//   - error: always nil. How yt-dlp ended shows in the last Read.
func (p *pipeBody) Close() error {
	p.cancel()

	_ = p.wait() //nolint:errcheck // The last Read returns how yt-dlp ended.

	return nil
}

// Read reads the next bytes of the download.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] when yt-dlp finished the download, or an error with yt-dlp's last error
//     line when it failed.
func (p *pipeBody) Read(dst []byte) (int, error) {
	if p.ended {
		return 0, p.end()
	}

	read, err := p.out.Read(dst)
	if err == nil {
		return read, nil
	}

	if !errors.Is(err, io.EOF) {
		return read, fmt.Errorf("read yt-dlp output: %w", err)
	}

	p.ended = true

	return read, p.end()
}

// end returns how the download ended, for every read after its last byte.
//
// Returns:
//   - error: a bare [io.EOF] when yt-dlp finished it, or an error with yt-dlp's last error line
//     when it failed.
func (p *pipeBody) end() error {
	err := p.wait()
	if err != nil {
		return err
	}

	return io.EOF
}

// Pipe starts yt-dlp downloading to its output, for the stream to read.
//
// Parameters:
//   - ctx: bounds the download for as long as the stream plays.
//   - args: the arguments of a run that writes the download to its output.
//   - input: what yt-dlp reads on its input, such as the info of a run that loads it, or nil for
//     none. It reaches yt-dlp through a pipe of its own, never through its arguments.
//
// Returns:
//   - [io.ReadCloser]: the download. The caller closes it. A failed run reads as an error with
//     yt-dlp's last error line once its output ends.
//   - error: [toolchain.ErrNoYtdlp], the cause of ctx when it ended first, or [ErrFailed] when yt-dlp
//     does not start.
func (r *Runner) Pipe(ctx context.Context, args []string, input []byte) (io.ReadCloser, error) {
	found, err := r.find()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(ctx)

	cmd, stderr := found.prepare(ctx, args)

	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}

	out, err := start(ctx, cmd, stderr)
	if err != nil {
		cancel()
		r.note(err)

		return nil, err
	}

	wait := sync.OnceValue(func() error {
		err := ended(ctx, cmd.Wait(), stderr)

		r.note(err)

		return err
	})

	return &pipeBody{out: out, cancel: cancel, wait: wait, ended: false}, nil
}
