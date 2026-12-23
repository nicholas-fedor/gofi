// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The parts of a media URL that name its servers. YouTube does not document them.
const (
	// querySites is the query key of the sites that serve the file, separated by commas.
	querySites = "mn"
	// queryServer is the query key of the server's number at the sites other than the assigned one.
	queryServer = "fvip"
	// serverPrefix starts a media host's name, before the server's number.
	serverPrefix = "rr"
	// siteMark separates the server from the site in a media host's name.
	siteMark = "---"
)

// lookupLimit bounds the DNS lookups of one media URL together. A network that drops DNS queries
// would otherwise delay the track by ten seconds or more.
const lookupLimit = 3 * time.Second

// serverName matches the first label of a media host's name, which is the server and the site.
var serverName = regexp.MustCompile(`^rr\d{1,3}---sn(-[a-z0-9]+)+$`)

// reachable returns a media URL whose host has an address in DNS.
//
// That is the URL itself unless DNS reports that its host has no address. It is then the same URL
// at the first backup host that has one. The URL also stays as it is when the lookup times out or
// fails for another reason, since the host may still have an address. The lookups take three seconds
// at most. A URL that is fetched through a proxy is not looked up, since the proxy finds its host.
//
// Parameters:
//   - ctx: bounds the lookups.
//   - address: the media URL.
//
// Returns:
//   - string: the URL to fetch, which is address when no backup host has an address either.
func (r *Resolver) reachable(ctx context.Context, address string) string {
	target, err := url.Parse(address)
	if err != nil || !r.trusts(target) {
		return address
	}

	others := backups(target)
	if len(others) == 0 || r.proxied(target) {
		return address
	}

	ctx, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()

	// The final dot keeps the computer's DNS search domains out of the lookup. A search domain that
	// answers for every name would give a missing host an address.
	_, err = r.lookup(ctx, target.Hostname()+".")

	failure, ok := errors.AsType[*net.DNSError](err)
	if !ok || !failure.IsNotFound {
		return address
	}

	// A backup keeps the scheme and domain of the trusted address, so it is trusted too.
	for _, host := range others {
		target.Host = host

		_, err = r.lookup(ctx, target.Hostname()+".")
		if err == nil {
			return target.String()
		}
	}

	return address
}

// backups returns the other hosts that a media URL's query names for the same file.
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - []string: the hosts in YouTube's order, or none when the query has no other host.
func backups(target *url.URL) []string {
	label, domain, _ := strings.Cut(target.Host, ".")

	_, assigned, _ := strings.Cut(label, siteMark)
	if assigned == "" {
		return nil
	}

	query := target.Query()

	var hosts []string

	for site := range strings.SplitSeq(query.Get(querySites), ",") {
		name := serverPrefix + query.Get(queryServer) + siteMark + site
		if site != assigned && serverName.MatchString(name) {
			hosts = append(hosts, name+"."+domain)
		}
	}

	return hosts
}
