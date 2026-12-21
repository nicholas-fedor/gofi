---
title: Playlists
description: Your own playlists in gofi, mixing tracks and podcast episodes from any source, and what happens when a source goes
weight: 6
---

gofi keeps playlists of your own in its database. A playlist can mix tracks from your music folders, your servers and YouTube with podcast episodes, and it lists and plays without asking those sources first, because each entry keeps the title, artist, album, length, format and ReplayGain data it had when you added it.

These are gofi's playlists. The playlists a server or YouTube keeps for you are listed live from that source in the [Playlists view](../../tui/library/#playlists) and are not copied here.

## In the TUI

`4` opens the [Playlists view](../../tui/library/#playlists) on gofi's own lists, the first source of its source menu: [Favorites](../favorites/) and [Recently played](../history/), then your playlists, then `+ New playlist`. Each playlist shows its name, `gofi` as its owner, how many tracks it holds and its length. `enter` opens its detail, which lists every entry with its source and marks the ones that cannot play, `enter` there plays the playlist from the entry under the cursor, and `a` and `A` add an entry or the whole playlist to the queue. A track played from a playlist names it as where it was queued from, so the list and the detail mark it as playing.

The view edits them too. `n`, or `enter` on `+ New playlist`, creates one, `e` renames the playlist under the cursor, and `x` deletes it once you confirm. In a playlist's detail, `e` renames it, `x` removes the entry under the cursor, `J` and `K` move it down and up, and `X` deletes the playlist once you confirm. `P` on a track or an album anywhere in the library opens the [Add to playlist](../../tui/library/#add-to-playlist) menu, which adds it to one of your playlists, or to a new one. While gofi runs, the view and an open detail list the playlists again as soon as a `gofi playlist` command changes them.

## Managing Playlists

[`gofi playlist`](../../../reference/cli-reference/playlist/) creates, edits and plays them from the shell:

| Command                                                             | Does                                                                                      |
|---------------------------------------------------------------------|-------------------------------------------------------------------------------------------|
| [`gofi playlist list`](../../../reference/cli-reference/playlist/list/)               | Lists the playlists, with how many tracks each holds, its length and when it last changed |
| [`gofi playlist show NAME`](../../../reference/cli-reference/playlist/show/)          | Lists a playlist's entries, numbered from 1, and marks the ones that cannot play          |
| [`gofi playlist create NAME`](../../../reference/cli-reference/playlist/create/)      | Creates an empty playlist                                                                 |
| [`gofi playlist rename NAME NEW`](../../../reference/cli-reference/playlist/rename/)  | Renames a playlist                                                                        |
| [`gofi playlist delete NAME`](../../../reference/cli-reference/playlist/delete/)      | Deletes a playlist and its entries, after asking                                          |
| [`gofi playlist add NAME --current`](../../../reference/cli-reference/playlist/add/)  | Adds the track playing to the end of the playlist                                         |
| [`gofi playlist add NAME --queue`](../../../reference/cli-reference/playlist/add/)    | Adds every track in the queue, in play order, to the end of the playlist                  |
| [`gofi playlist remove NAME N...`](../../../reference/cli-reference/playlist/remove/) | Removes the entries at those numbers                                                      |
| [`gofi playlist move NAME FROM TO`](../../../reference/cli-reference/playlist/move/)  | Moves the entry at `FROM` to `TO`, and the entries between shift by one                   |
| [`gofi playlist play NAME`](../../../reference/cli-reference/playlist/play/)          | Replaces the queue with the playlist and plays it                                         |

```bash
gofi playlist create Road Trip
gofi playlist add Road Trip --queue
gofi playlist show Road Trip
gofi playlist move Road Trip 7 1
gofi playlist play Road Trip --shuffle
```

### Names

A name joins the words you give it with single spaces, so `gofi playlist create Road Trip` and `gofi playlist create "Road  Trip"` both create `Road Trip`. Names are up to 100 characters and unique without case, in any language: `Mötley` and `MÖTLEY` are the same name, and every command finds a playlist by its name in any case.

`rename` takes the old name and the new one as two arguments, so quote a name of several words: `gofi playlist rename "Road Trip" "Road Trip 2026"`. `remove` reads the numbers at the end of its arguments as positions, so quote a name that ends in a number: `gofi playlist remove "Top 40" 3`. `move` always reads its last two arguments as the positions.

### Positions

`gofi playlist show` numbers the entries from 1, and `remove` and `move` take those numbers. The numbers never have gaps, since removing an entry moves the ones after it up, and moving one shifts those between its old and new place. Run `show` again after a change before you pick more numbers.

```text
Road Trip: 3 tracks, 15:32, 1 unavailable
1  Angel           Massive Attack  Mezzanine  6:19
2  Roads           Portishead      Dummy      5:05  source removed
3  Glory Box       Portishead      Dummy      5:08
```

### Adding

`--current` adds the track playing, or the one a stopped queue is on. `--queue` adds the whole queue in the order it plays. While gofi is closed, both read the queue it saved, the one it resumes on its next start. Radio stations are left out, and the command counts them, since a station is a live stream rather than a track. Adding to a playlist leaves the queue as it is. A playlist holds up to 100000 entries.

### Deleting

`gofi playlist delete` asks `Delete Road Trip and its 12 tracks? [y/N]` on the terminal, and only `y` or `yes` deletes it. `--yes` deletes without asking. In a script, with no terminal to answer, `delete` refuses unless you pass `--yes`. If the playlist gains or loses entries while the question waits, `delete` keeps it and says so.

## Playing a Playlist

`gofi playlist play NAME` replaces the running gofi's queue with the playlist and plays it from its first track, in the shuffle mode the player is in. `--shuffle` turns shuffle on and starts at a random track. Each entry plays through its own source. A server song streams from its server and an episode resumes where you stopped it, as it does from the [podcasts](../../../sources/podcasts/). Like the other [playback commands](../../remote-control/#playback-commands), `play` needs gofi to be running.

The entries that cannot play are left out of the queue, and `play` counts them: `Playing Road Trip, 11 tracks, leaving out 1 unavailable.` A playlist with nothing that can play is refused, and the queue stays as it was. The TUI leaves them out the same way, and draws them dimmed in the playlist's detail.

## Entries Whose Source Is Gone

An entry stays in its playlist when its source goes, and `show` and the playlist's detail in the TUI mark why it cannot play:

| Mark             | Means                                                                                                 |
|------------------|-------------------------------------------------------------------------------------------------------|
| `source removed` | gofi no longer has the entry's source, such as a server or YouTube account you removed                |
| `missing`        | The source is there but no longer holds the entry, such as a file that moved or a podcast you removed |

gofi tells from its own database and your files, without asking any server, so a server that is down for a moment still counts as there, and its songs play once it is back.

[`gofi source remove`](../../../reference/cli-reference/source/remove/) leaves the playlists alone. It drops the server's songs from the queue, which is the player's working state, but a playlist is a list you made, and its entries still tell you what was on it. A file comes back when its drive is mounted again, or when you move it back. A removed server does not come back, since adding it again gives it a new number, and its old entries still read `source removed`. Remove them with `gofi playlist remove` once you have found the tracks elsewhere.

## What a Playlist Keeps

Each entry keeps the source it plays from, such as `local`, `podcast` or `subsonic:3`, the reference that source opens it by, and the details gofi shows and applies. The reference is not an address and contains no credential: a file is its path, a server song its ID on the server, and a podcast episode its number in gofi's database. A [private podcast](../../../sources/podcasts/)'s episodes keep no part of the feed's address, which stays in the secrets store. Radio stations are not kept, because a station's reference is its stream's address.

## While gofi Runs

While gofi runs, `create`, `rename`, `delete`, `add`, `remove`, `move` and `play` go through it, so it makes the change as the one writer of its database, and `add` takes the queue it is playing. `list` and `show` read the database alongside it. With gofi closed, the changes write the database themselves. See [Remote control](../../remote-control/#commands-that-work-while-gofi-runs).
