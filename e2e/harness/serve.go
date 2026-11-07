// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec" //nolint:depguard // The harness runs the gofi binary under test.
	"syscall"
	"time"
)

// Service is gofi serve running in a sandbox, with no terminal.
type Service struct {
	// cmd is the gofi serve process.
	cmd *exec.Cmd
	// done closes once the process has exited and err holds its result.
	done chan struct{}
	// err is the process's exit failure, once done closes.
	err error
	// out holds what the process wrote, read only once done closes.
	out bytes.Buffer
}

const (
	// servePoll is how often [Sandbox.Serve] asks whether gofi serve answers yet.
	servePoll = 100 * time.Millisecond
	// killDelay is how long gofi serve has to exit before SIGKILL.
	killDelay = 5 * time.Second
)

// Errors of a gofi serve that does not run as asked.
var (
	// ErrServeExited is returned by [Sandbox.Serve] when gofi serve exits before it answers.
	ErrServeExited = errors.New("gofi serve exited")
	// ErrServeRuns is returned by [Service.Wait] when gofi serve has not exited after 5 seconds.
	ErrServeRuns = errors.New("gofi serve still runs")
)

// Serve starts gofi serve in the sandbox and waits until it answers gofi status.
//
// Parameters:
//   - ctx: bounds the wait for gofi serve to answer.
//
// Returns:
//   - *Service: the running service, which the caller stops.
//   - error: the start failure, with what gofi wrote and the end of its log.
func (sb *Sandbox) Serve(ctx context.Context) (*Service, error) {
	//nolint:gosec,noctx // The binary under test, stopped by Service.Stop rather than a context.
	cmd := exec.Command(sb.Binary, "serve")

	svc := &Service{cmd: cmd, done: make(chan struct{}), err: nil, out: bytes.Buffer{}}

	cmd.Dir = sb.Home
	cmd.Env = sb.Env()
	cmd.Stdout, cmd.Stderr = &svc.out, &svc.out

	err := cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start gofi serve: %w", err)
	}

	go func() {
		svc.err = cmd.Wait()
		close(svc.done)
	}()

	ticker := time.NewTicker(servePoll)
	defer ticker.Stop()

	for {
		_, err = sb.Run(ctx, "", "status")
		if err == nil {
			return svc, nil
		}

		select {
		case <-svc.done:
			return nil, fmt.Errorf("%w: %w\n%s%s", ErrServeExited, svc.err, svc.out.String(), sb.LogReport())
		case <-ctx.Done():
			return nil, errors.Join(fmt.Errorf("wait for gofi serve: %w", ctx.Err()), svc.Stop())
		case <-ticker.C:
		}
	}
}

// Stop stops gofi serve with SIGTERM, as systemd does. It sends SIGKILL when gofi serve has not
// exited after 5 seconds.
//
// Returns:
//   - error: the exit failure, with what gofi wrote, or nil for a clean exit.
func (s *Service) Stop() error {
	_ = s.cmd.Process.Signal(syscall.SIGTERM) //nolint:errcheck // An exited process is what Stop wants.

	select {
	case <-s.done:
	case <-time.After(killDelay):
		_ = s.cmd.Process.Kill() //nolint:errcheck // The exit below reports the kill.

		<-s.done
	}

	if s.err != nil {
		return fmt.Errorf("gofi serve: %w\n%s", s.err, s.out.String())
	}

	return nil
}

// Wait waits for gofi serve to exit on its own, as gofi quit has it. It kills gofi serve when it
// has not exited after 5 seconds.
//
// Returns:
//   - error: [ErrServeRuns] when it had to be killed. Otherwise the exit failure with what gofi
//     wrote, or nil for a clean exit.
func (s *Service) Wait() error {
	select {
	case <-s.done:
	case <-time.After(killDelay):
		_ = s.cmd.Process.Kill() //nolint:errcheck // The error below reports the kill.

		<-s.done

		return fmt.Errorf("%w\n%s", ErrServeRuns, s.out.String())
	}

	if s.err != nil {
		return fmt.Errorf("gofi serve: %w\n%s", s.err, s.out.String())
	}

	return nil
}
