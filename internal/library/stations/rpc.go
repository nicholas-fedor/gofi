// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Service adds, removes and imports the radio stations as the gofi radio commands ask. It is the
// local [Library] of a command that runs without gofi, or [Remote] through the running gofi. It
// has no mock, since a mock of it would import this package back. The tests use the library
// itself.
//
//mockery:generate: false
type Service interface {
	// AddStation adds a station with the details known of it, and returns it as added.
	AddStation(ctx context.Context, name, rawURL string, details Details) (Station, error)
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []Entry) (Tally, error)
}

// Remote adds, removes and imports the stations of the running gofi over its socket. Each call's
// failure is the running gofi's or the connection's. The running gofi's is an [*ipc.Error] that
// is [ipc.CodeInvalidParams] for the caller's mistake.
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// addParams adds a radio station.
type addParams struct {
	// Name is the station's name.
	Name string `json:"name"`
	// URL is the stream address.
	URL string `json:"url"`
	// Genre is the station's genre, or "".
	Genre string `json:"genre"`
	// Country is the station's two-letter country code, or "".
	Country string `json:"country"`
	// Codec labels the stream's codec, or "".
	Codec string `json:"codec"`
	// Homepage is the station's web site, or "".
	Homepage string `json:"homepage"`
	// Logo is the link to the station's logo, or "".
	Logo string `json:"logo"`
	// UUID is the station's radio-browser.info ID, or "".
	UUID string `json:"uuid"`
	// Kbps is the stream's bitrate in kbps, or 0.
	Kbps int `json:"kbps"`
	// Variable reports whether the bitrate follows the music.
	Variable bool `json:"variable"`
}

// nameParams names a radio station.
type nameParams struct {
	// Name is the station's name.
	Name string `json:"name"`
}

// nameResult names the station a call changed.
type nameResult struct {
	// Name is the name the running gofi gives it.
	Name string `json:"name"`
}

// entryParams is a station of a playlist, as the client read it.
type entryParams struct {
	// Name is the playlist's title for the station.
	Name string `json:"name"`
	// URL is the stream address.
	URL string `json:"url"`
}

// importParams adds the stations of a playlist.
type importParams struct {
	// Entries are the playlist's stations, in order. The client reads the playlist, since the
	// running gofi resolves no path against the client's working directory.
	Entries []entryParams `json:"entries"`
}

// tallyResult counts what adding the stations of a playlist did.
type tallyResult struct {
	// Added is how many stations were added.
	Added int `json:"added"`
	// Skipped is how many were left out, because a station had their name.
	Skipped int `json:"skipped"`
}

// The station methods.
var (
	// addMethod adds a radio station.
	addMethod = ipc.Method[addParams, nameResult]{Name: "radio.add"}
	// removeMethod removes a radio station.
	removeMethod = ipc.Method[nameParams, ipc.None]{Name: "radio.remove"}
	// importMethod adds the stations of a playlist.
	importMethod = ipc.Method[importParams, tallyResult]{Name: "radio.import"}
)

// The library and the running gofi both keep the stations.
var (
	_ Service = (*Library)(nil)
	_ Service = Remote{Client: nil}
)

// Serve registers the station methods of the running gofi, which add, remove and import the
// stations of lib.
//
// Parameters:
//   - srv: the server.
//   - lib: the running gofi's stations.
func Serve(srv *ipc.Server, lib *Library) {
	ipc.Register(srv, addMethod, func(ctx context.Context, params addParams) (nameResult, error) {
		station, err := lib.AddStation(ctx, params.Name, params.URL, Details{
			Genre: params.Genre, Country: params.Country, Codec: params.Codec, Homepage: params.Homepage,
			Logo: params.Logo, UUID: params.UUID, Kbps: params.Kbps, Variable: params.Variable,
		})
		if err != nil {
			return nameResult{}, ipc.Fail("add station", err)
		}

		return nameResult{Name: station.Name}, nil
	})
	ipc.Register(srv, removeMethod, func(ctx context.Context, params nameParams) (ipc.None, error) {
		err := lib.RemoveStation(ctx, params.Name)
		if err != nil {
			return ipc.None{}, ipc.Fail("remove station", err)
		}

		return ipc.None{}, nil
	})
	ipc.Register(srv, importMethod, func(ctx context.Context, params importParams) (tallyResult, error) {
		entries := make([]Entry, 0, len(params.Entries))
		for _, entry := range params.Entries {
			entries = append(entries, Entry(entry))
		}

		tally, err := lib.ImportStations(ctx, entries)
		if err != nil {
			return tallyResult{}, ipc.Fail("import stations", err)
		}

		return tallyResult(tally), nil
	})
}

// AddStation adds a radio station to the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station's name.
//   - rawURL: the stream address.
//   - details: what the user gave and radio-browser lists of the station, each "" or 0 when
//     not known.
//
// Returns:
//   - Station: the station as added, of which the running gofi tells only the name.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name taken or a value
//     the station does not take.
func (r Remote) AddStation(ctx context.Context, name, rawURL string, details Details) (Station, error) {
	result, err := ipc.Call(ctx, r.Client, addMethod, addParams{
		Name: name, URL: rawURL, Genre: details.Genre, Country: details.Country, Codec: details.Codec,
		Homepage: details.Homepage, Logo: details.Logo, UUID: details.UUID, Kbps: details.Kbps,
		Variable: details.Variable,
	})
	if err != nil {
		return Station{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	var added Station

	added.Name = result.Name

	return added, nil
}

// ImportStations adds the stations of a playlist to the running gofi. It leaves out each one
// whose name is taken already.
//
// Parameters:
//   - ctx: bounds the call.
//   - entries: the playlist's stations, as [ReadPlaylist] returns them.
//
// Returns:
//   - Tally: how many were added and how many left out.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a URL a station does not
//     take.
func (r Remote) ImportStations(ctx context.Context, entries []Entry) (Tally, error) {
	sent := make([]entryParams, 0, len(entries))
	for _, entry := range entries {
		sent = append(sent, entryParams(entry))
	}

	result, err := ipc.Call(ctx, r.Client, importMethod, importParams{Entries: sent})
	if err != nil {
		return Tally{}, err //nolint:wrapcheck // The running gofi says what failed.
	}

	return Tally(result), nil
}

// RemoveStation removes a radio station from the running gofi.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station's name.
//
// Returns:
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name no station has.
func (r Remote) RemoveStation(ctx context.Context, name string) error {
	_, err := ipc.Call(ctx, r.Client, removeMethod, nameParams{Name: name})

	return err //nolint:wrapcheck // The running gofi says what failed.
}
