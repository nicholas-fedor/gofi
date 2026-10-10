// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package sessionbustest

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// Daemon files.
const (
	// config is the bus configuration, with the socket directory to fill in. It names no service
	// directories, so nothing on the bus can start the desktop's real services, such as its
	// notification daemon.
	config = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:dir=%s</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`
	// configMode is the mode of the configuration file.
	configMode = 0o600
)

// Start runs a private dbus-daemon until the test ends and returns its address. The socket lives
// in a new directory with a short path, within the Unix socket path limit. The test is skipped
// when dbus-daemon is not installed.
//
// Parameters:
//   - tb: the test that owns the daemon.
//
// Returns:
//   - string: the bus address.
func Start(tb testing.TB) string {
	tb.Helper()

	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		tb.Skip("dbus-daemon is not installed, so the D-Bus tests cannot run")
	}

	//nolint:usetesting // A test's own directory can be too deep for the Unix socket path limit.
	dir, err := os.MkdirTemp("", "gofi-dbus-")
	if err != nil {
		tb.Fatalf("create the bus directory: %v", err)
	}

	tb.Cleanup(func() { _ = os.RemoveAll(dir) })

	conf := filepath.Join(dir, "bus.conf")

	err = os.WriteFile(conf, fmt.Appendf(nil, config, dir), configMode)
	if err != nil {
		tb.Fatalf("write the bus configuration: %v", err)
	}

	// The test's context ends before its cleanups run, which stops the daemon.
	cmd := exec.CommandContext(tb.Context(), bin, "--config-file="+conf, "--print-address", "--nofork")

	out, err := cmd.StdoutPipe()
	if err != nil {
		tb.Fatalf("pipe the bus address: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		tb.Fatalf("start dbus-daemon: %v", err)
	}

	tb.Cleanup(func() {
		// The end of the test's context kills the daemon, so Wait reports the kill.
		waitErr := cmd.Wait()
		if waitErr != nil {
			tb.Logf("dbus-daemon stopped: %v", waitErr)
		}
	})

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		tb.Fatalf("read the bus address: %v", err)
	}

	return strings.TrimSpace(line)
}

// Dial connects a client to the bus at address, closed when the test ends.
//
// Parameters:
//   - tb: the test that owns the connection.
//   - address: the bus address [Start] returned.
//
// Returns:
//   - *dbus.Conn: the connection, ready for calls.
func Dial(tb testing.TB, address string) *dbus.Conn {
	tb.Helper()

	conn, err := dbus.Connect(address)
	if err != nil {
		tb.Fatalf("connect to the test bus: %v", err)
	}

	tb.Cleanup(func() { _ = conn.Close() })

	return conn
}
