// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// pipeBody is the output of a yt-dlp that downloads a video's audio to it. It reads to the end
// of the download, and closing it kills yt-dlp and waits for it.
type pipeBody struct {
	// err is how yt-dlp ended, once it has.
	err error
	// out is yt-dlp's output.
	out io.ReadCloser
	// cmd is the running yt-dlp.
	cmd *exec.Cmd
	// cancel kills it.
	cancel context.CancelFunc
	// stderr is the end of its error stream.
	stderr *tailBuffer
	// once waits for it once.
	once sync.Once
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
	p.wait()

	return nil
}

// Read reads the next bytes of the download.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] when yt-dlp finished the download, or a [*RunError] when it
//     failed.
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
	p.wait()

	return read, p.end()
}

// end returns how the download ended, for every read after its last byte.
//
// Returns:
//   - error: a bare [io.EOF] when yt-dlp finished it, or a [*RunError] when it failed.
func (p *pipeBody) end() error {
	if p.err != nil {
		return p.err
	}

	return io.EOF
}

// wait waits for yt-dlp once, and keeps how it ended.
func (p *pipeBody) wait() {
	p.once.Do(func() {
		err := p.cmd.Wait()
		if err != nil {
			p.err = runError(err, p.stderr.String())
		}
	})
}

// pipe starts yt-dlp downloading to its output, for the stream to read.
//
// Parameters:
//   - ctx: bounds the download for as long as the stream plays.
//   - args: the arguments, from runArgs.pipe or runArgs.pipeInfo.
//   - input: what yt-dlp reads on its input, such as the info runArgs.pipeInfo reads, or nil
//     for none. It reaches yt-dlp through a pipe of its own, never through its arguments.
//
// Returns:
//   - *pipeBody: the download, which the caller closes.
//   - error: the start failure.
func (r *Runner) pipe(ctx context.Context, args []string, input []byte) (*pipeBody, error) {
	ctx, cancel := context.WithCancel(ctx)

	cmd, stderr := r.prepare(ctx, args)

	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}

	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()

		return nil, fmt.Errorf("start yt-dlp: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		cancel()

		return nil, fmt.Errorf("start yt-dlp: %w", err)
	}

	return &pipeBody{err: nil, out: out, cmd: cmd, cancel: cancel, stderr: stderr, once: sync.Once{}, ended: false}, nil
}
