// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// StationKeeper adds and removes the radio stations of the instance.
type StationKeeper interface {
	// AddStation adds a station with the details the user gave.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
	// RemoveStation removes the station called name.
	RemoveStation(ctx context.Context, name string) error
	// ImportStations adds the stations of a playlist, leaving out the names a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
}

// addStationParams adds a radio station.
type addStationParams struct {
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
	// UUID is the station's radio-browser.info ID, or "".
	UUID string `json:"uuid"`
	// Kbps is the stream's bitrate in kbps, or 0.
	Kbps int `json:"kbps"`
	// Variable reports whether the bitrate follows the music.
	Variable bool `json:"variable"`
}

// stationEntry is a station of a playlist, as the client read it.
type stationEntry struct {
	// Name is the playlist's title for the station.
	Name string `json:"name"`
	// URL is the stream address.
	URL string `json:"url"`
}

// importStationsParams adds the stations of a playlist.
type importStationsParams struct {
	// Entries are the playlist's stations, in order. The client reads the playlist, since the
	// instance resolves no path against the client's working directory.
	Entries []stationEntry `json:"entries"`
}

// tallyResult counts what adding the stations of a playlist did.
type tallyResult struct {
	// Added is how many stations were added.
	Added int `json:"added"`
	// Skipped is how many were left out, because a station had their name.
	Skipped int `json:"skipped"`
}

// AddStation adds a radio station to the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station's name.
//   - rawURL: the stream address.
//   - details: what the user gave and radio-browser lists of the station, each "" or 0 when
//     not known.
//
// Returns:
//   - string: the name the station was added under.
//   - error: the call failure, a [CodeInvalidParams] error for a name taken or a value the
//     station does not take.
func (c *Client) AddStation(ctx context.Context, name, rawURL string, details stations.Details) (string, error) {
	var result nameResult

	params := addStationParams{
		Name: name, URL: rawURL, Genre: details.Genre, Country: details.Country, Codec: details.Codec,
		Homepage: details.Homepage, UUID: details.UUID, Kbps: details.Kbps, Variable: details.Variable,
	}

	err := c.call(ctx, methodRadioAdd, params, &result)
	if err != nil {
		return "", err
	}

	return result.Name, nil
}

// ImportStations adds the stations of a playlist to the instance, leaving out each whose name a
// station has.
//
// Parameters:
//   - ctx: bounds the call.
//   - entries: the playlist's stations, as [stations.ReadPlaylist] returns them.
//
// Returns:
//   - stations.Tally: how many were added and how many left out.
//   - error: the call failure, a [CodeInvalidParams] error for a URL a station does not take.
func (c *Client) ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error) {
	sent := make([]stationEntry, 0, len(entries))
	for _, entry := range entries {
		sent = append(sent, stationEntry{Name: entry.Name, URL: entry.URL})
	}

	var result tallyResult

	err := c.call(ctx, methodRadioImport, importStationsParams{Entries: sent}, &result)
	if err != nil {
		return stations.Tally{}, err
	}

	return stations.Tally{Added: result.Added, Skipped: result.Skipped}, nil
}

// RemoveStation removes a radio station from the instance.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the station's name.
//
// Returns:
//   - error: the call failure, a [CodeInvalidParams] error for a name no station has.
func (c *Client) RemoveStation(ctx context.Context, name string) error {
	return c.call(ctx, methodRadioRemove, stationParams{Name: name}, nil)
}

// stationHandlers returns the handlers of the radio methods that change the stations.
//
// Returns:
//   - map[string]RawHandler: the handlers by method name.
func (s *Server) stationHandlers() map[string]RawHandler {
	return map[string]RawHandler{
		methodRadioAdd:    withResult(s.addStation),
		methodRadioRemove: withParams(s.removeStation),
		methodRadioImport: withResult(s.importStations),
	}
}

// addStation adds a radio station.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the station.
//
// Returns:
//   - nameResult: the name the station was added under.
//   - error: the validation or write failure.
func (s *Server) addStation(ctx context.Context, params addStationParams) (nameResult, error) {
	details := stations.Details{
		Genre: params.Genre, Country: params.Country, Codec: params.Codec, Homepage: params.Homepage,
		UUID: params.UUID, Kbps: params.Kbps, Variable: params.Variable,
	}

	station, err := s.keeper.AddStation(ctx, params.Name, params.URL, details)
	if err != nil {
		return nameResult{}, keepError("add station", err)
	}

	return nameResult{Name: station.Name}, nil
}

// importStations adds the stations of a playlist.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - params: the playlist's stations.
//
// Returns:
//   - tallyResult: how many were added and how many left out.
//   - error: the validation or write failure.
func (s *Server) importStations(ctx context.Context, params importStationsParams) (tallyResult, error) {
	entries := make([]stations.Entry, 0, len(params.Entries))
	for _, entry := range params.Entries {
		entries = append(entries, stations.Entry{Name: entry.Name, URL: entry.URL})
	}

	tally, err := s.keeper.ImportStations(ctx, entries)
	if err != nil {
		return tallyResult{}, keepError("import stations", err)
	}

	return tallyResult{Added: tally.Added, Skipped: tally.Skipped}, nil
}

// removeStation removes a radio station.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the station's name.
//
// Returns:
//   - error: the lookup or write failure.
func (s *Server) removeStation(ctx context.Context, params stationParams) error {
	err := s.keeper.RemoveStation(ctx, params.Name)
	if err != nil {
		return keepError("remove station", err)
	}

	return nil
}
