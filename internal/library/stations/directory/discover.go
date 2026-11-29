// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Resolver looks names up in DNS, as [net.Resolver] does.
type Resolver interface {
	// LookupSRV returns the SRV records of _service._proto.name.
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	// LookupHost returns the addresses of host.
	LookupHost(ctx context.Context, host string) ([]string, error)
	// LookupAddr returns the names of the address addr.
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// The DNS names radio-browser.info lists its servers under.
const (
	// srvService is the service of the SRV record that names every server,
	// _api._tcp.radio-browser.info.
	srvService = "api"
	// srvProto is the SRV record's protocol.
	srvProto = "tcp"
	// srvDomain is the SRV record's domain.
	srvDomain = "radio-browser.info"
	// allServers has the address of every server.
	allServers = "all.api.radio-browser.info"
	// serverSuffix ends the name of every server, such as de1.api.radio-browser.info.
	serverSuffix = ".radio-browser.info"
	// httpsPort is the port an https URL leaves out.
	httpsPort = 443
	// discoverTimeout bounds finding the servers.
	discoverTimeout = 10 * time.Second
)

// The system's resolver finds the servers.
var _ Resolver = (*net.Resolver)(nil)

// discover finds radio-browser's servers through DNS. The SRV record
// _api._tcp.radio-browser.info names them at once, as the directory's preferred example does.
// When it names none, the addresses of all.api.radio-browser.info are looked up again for their
// names, as the directory's documentation describes. Only names inside radio-browser.info count,
// so a reverse lookup cannot send gofi elsewhere.
//
// Parameters:
//   - ctx: bounds the lookups, within 10 seconds.
//   - resolver: looks the names up.
//
// Returns:
//   - []string: the servers' https base URLs, such as https://de1.api.radio-browser.info.
//   - error: the failure to find a server, with the lookup failures.
func discover(ctx context.Context, resolver Resolver) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, discoverTimeout)
	defer cancel()

	servers, srvErr := fromSRV(ctx, resolver)
	if len(servers) > 0 {
		return servers, nil
	}

	servers, hostErr := fromAddresses(ctx, resolver)
	if len(servers) > 0 {
		return servers, nil
	}

	failures := errors.Join(srvErr, hostErr)
	if failures == nil {
		return nil, errNoServers
	}

	return nil, fmt.Errorf("%w: %w", errNoServers, failures)
}

// fromSRV reads the servers from the SRV record. A record whose target is not a radio-browser
// server is left out.
//
// Parameters:
//   - ctx: bounds the lookup.
//   - resolver: looks the record up.
//
// Returns:
//   - []string: the servers' base URLs, in the record's order, without repeats.
//   - error: the lookup failure, which may come with some servers.
func fromSRV(ctx context.Context, resolver Resolver) ([]string, error) {
	// A resolver returns the valid records alongside an error for the others.
	_, records, err := resolver.LookupSRV(ctx, srvService, srvProto, srvDomain)

	var servers []string

	for _, record := range records {
		name, ok := serverName(record.Target)
		if !ok {
			continue
		}

		base := "https://" + name
		if record.Port != 0 && record.Port != httpsPort {
			base += ":" + strconv.Itoa(int(record.Port))
		}

		servers = appendNew(servers, base)
	}

	if err != nil {
		return servers, fmt.Errorf("look up the SRV record: %w", err)
	}

	return servers, nil
}

// fromAddresses reads the servers from the addresses of all.api.radio-browser.info, each looked
// up again for its name. Several addresses, such as a server's IPv4 and IPv6 ones, share a name.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - resolver: looks the names and addresses up.
//
// Returns:
//   - []string: the servers' base URLs, without repeats.
//   - error: the lookup failures, which may come with some servers.
func fromAddresses(ctx context.Context, resolver Resolver) ([]string, error) {
	addrs, err := resolver.LookupHost(ctx, allServers)
	if err != nil {
		return nil, fmt.Errorf("look up %s: %w", allServers, err)
	}

	var (
		servers  []string
		failures []error
	)

	for _, addr := range addrs {
		names, lookupErr := resolver.LookupAddr(ctx, addr)
		if lookupErr != nil {
			failures = append(failures, fmt.Errorf("look up the name of %s: %w", addr, lookupErr))
		}

		for _, raw := range names {
			if name, ok := serverName(raw); ok {
				servers = appendNew(servers, "https://"+name)
			}
		}
	}

	return servers, errors.Join(failures...)
}

// serverName reads a DNS name as the name of a radio-browser server.
//
// Parameters:
//   - raw: the name, as DNS gives it, perhaps ending in a dot.
//
// Returns:
//   - string: the name in lower case, without the final dot.
//   - bool: whether the name is a host name inside radio-browser.info.
func serverName(raw string) (string, bool) {
	name := strings.ToLower(strings.TrimSuffix(raw, "."))
	if !strings.HasSuffix(name, serverSuffix) {
		return "", false
	}

	for label := range strings.SplitSeq(name, ".") {
		if !hostLabel(label) {
			return "", false
		}
	}

	return name, true
}

// hostLabel reports whether label can be a part of a host name: letters, digits and hyphens,
// neither starting nor ending with a hyphen.
//
// Parameters:
//   - label: the part between two dots, in lower case.
//
// Returns:
//   - bool: whether the label is valid.
func hostLabel(label string) bool {
	if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}

	return strings.IndexFunc(label, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	}) < 0
}

// appendNew appends base to servers unless it is there already.
//
// Parameters:
//   - servers: the servers so far.
//   - base: the server to add.
//
// Returns:
//   - []string: the servers.
func appendNew(servers []string, base string) []string {
	if slices.Contains(servers, base) {
		return servers
	}

	return append(servers, base)
}
