---
title: Sources
description: Your music folders, Navidrome and Subsonic, Jellyfin, Plex, YouTube, SoundCloud, internet radio and podcasts, and the Sources view that manages them
weight: 3
---

gofi plays from these sources:

| Source                                         | How gofi uses it                                                                                          |
|------------------------------------------------|-----------------------------------------------------------------------------------------------------------|
| [Local folders](/sources/local/)               | Indexed into gofi's database, then watched for changes                                                    |
| [Navidrome and Subsonic](/sources/subsonic/)   | Album and track lists copied, signed in with a salted token or an API key                                 |
| [Jellyfin](/sources/jellyfin/)                 | Album and track lists copied, signed in with a password or Quick Connect                                  |
| [Plex](/sources/plex/)                         | Album and track lists copied, linked to your account on plex.tv                                           |
| [YouTube and YouTube Music](/sources/youtube/) | Searched and played through yt-dlp, with your playlists through browser cookies, a Google account or both |
| [SoundCloud](/sources/soundcloud/)             | Searched and played through SoundCloud's API with your own app, with your likes, reposts and playlists    |
| [Internet radio](/sources/radio/)              | Stations you save by their stream URL or find on radio-browser.info, with the title the station sends     |
| [Podcasts](/sources/podcasts/)                 | Followed by their RSS or Atom feed, with how far you played each episode                                  |

gofi's database keeps the index of your music folders, the podcasts you follow and a copy of each server's album and track lists. The music itself stays on the server. gofi asks each server whether its library changed as it starts and every 15 minutes, which costs one request while nothing changed, and copies again only what did. [Search](/sources/search/) asks every source at once.

## Adding Sources

| Source              | In the TUI                                                         | From the shell, with gofi closed                                                                                                                                                                                                   |
|---------------------|--------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Music folders       | The first run's Welcome screen                                     | [`gofi config set local.paths`](/sources/local/#choosing-the-folders), also while gofi runs                                                                                                                                      |
| Navidrome, Subsonic | The add source menu, or the first run                              | [`gofi source add subsonic`](/cli-reference/source/add/subsonic/)                                                                                                                                                                  |
| Jellyfin            | The add source menu, or the first run                              | [`gofi source add jellyfin`](/cli-reference/source/add/jellyfin/)                                                                                                                                                                  |
| Plex                | The add source menu, or the first run                              | [`gofi source add plex`](/cli-reference/source/add/plex/)                                                                                                                                                                          |
| YouTube             | The add source menu                                                | [`gofi source add youtube`](/cli-reference/source/add/youtube/), with `--cookies-from-browser` or `--google` for your playlists                                                                                                    |
| SoundCloud          | The add source menu                                                | [`gofi source add soundcloud`](/cli-reference/source/add/soundcloud/), with [your own app](/sources/soundcloud/#registering-an-app)                                                                                                |
| Radio stations      | The [Radio view](/tui/radio/)'s `n`, `i` and `b`, or the first run | [`gofi radio add`](/cli-reference/radio/add/), also for a station [radio-browser.info lists](/sources/radio/#finding-stations-on-radio-browserinfo), and [`gofi radio import`](/cli-reference/radio/import/), also while gofi runs |
| Podcasts            | None                                                               | [`gofi podcast add`](/cli-reference/podcast/add/) and [`gofi podcast import`](/cli-reference/podcast/import/), also while gofi runs                                                                                                |

`n` in the Sources view, or a click on **+ Add source** in the sidebar or the Sources panel's border, opens the add source menu:

```text
╭──────────────────────╮
│ Jellyfin             │
│ Navidrome / Subsonic │
│ Plex                 │
│ SoundCloud           │
│ YouTube              │
╰──────────────────────╯
```

`↑` `↓` or `j` `k` move, and `enter` or a click opens the dialog that adds a [Jellyfin](/sources/jellyfin/#adding-the-server), [Navidrome or Subsonic](/sources/subsonic/#adding-the-server) or [Plex](/sources/plex/#linking) server, [SoundCloud](/sources/soundcloud/#in-the-tui) or [YouTube](/sources/youtube/#in-the-tui). `esc` or `n` closes the menu. The servers' dialogs are the ones the first run's Welcome screen opens. Before one of them or Add SoundCloud opens, gofi checks that it has somewhere to keep the credentials, as [Without a keyring](/security/#without-a-keyring) explains. Add YouTube opens at once, since only its Google account keeps credentials, and checks for them as you add that one.

`gofi source add` saves credentials, which never cross gofi's socket, so it needs gofi to be closed. While gofi runs it prints `gofi: already running: add sources from its Sources view, or quit it first`.

Each source gets a name. In the TUI it starts as the source's kind, such as `Navidrome`, `Jellyfin`, `Plex`, `SoundCloud` or `YouTube`, with `-2`, `-3` for a second and third, and its [Edit dialog](#editing-sources) renames it. From the shell you choose it as you add it. A name is letters, digits, dots, dashes and `_`, starting with a letter or digit, up to 64 characters. `local` is kept for your music folders, and `gofi` for your [playlists](/playback/playlists/). Names match in any case: a name that differs from a source's only in case is taken, and `gofi source test youtube` finds a source called `YouTube`.

## Playlists

The [Playlists view](/tui/library/#playlists), on `4`, lists the playlists of one source at a time:

| Source              | Playlists                                                                                         |
|---------------------|---------------------------------------------------------------------------------------------------|
| gofi                | Your own [playlists](/playback/playlists/), which mix tracks and episodes from every source       |
| Navidrome, Subsonic | Your playlists and the public ones of other users, in the server's order                          |
| Jellyfin            | The playlists you may play, by name                                                               |
| Plex                | Your account's audio playlists                                                                    |
| YouTube             | Liked Music, Liked Videos and your playlists, with [an account](/sources/youtube/#your-playlists) |
| SoundCloud          | Likes, Reposts, then [your playlists](/sources/soundcloud/#what-plays)                            |

A server's, YouTube's and SoundCloud's playlists are read live and read-only, as their albums are: change them on the server, on YouTube or on SoundCloud. Jellyfin and Plex name no owner, so their Owner column is blank. Your music folders keep no playlists. YouTube and SoundCloud keep playlists and no albums. The Albums, Artists and Tracks views leave them out.

## The Sources View

`7` opens the Sources view, a card for your music folders and one for each server, YouTube and SoundCloud source, Local first, then the rest by name. The panel's border counts them, such as `3 configured`.

A server's card shows its name, its kind, and its status at the right, then its address, user name, number of albums and whether it is in search, and where its credentials are kept. A YouTube source's card shows how it reaches your account and its playlists in place of the address and albums, as [YouTube in the Sources view](/sources/youtube/#in-the-sources-view) shows, and a SoundCloud source's card its account and its playlists, as [SoundCloud in the Sources view](/sources/soundcloud/#in-the-sources-view) shows:

| Status          | Means                                                                  |
|-----------------|------------------------------------------------------------------------|
| `● not checked` | gofi has not heard back from the server since it started               |
| `◐ checking`    | A test is running                                                      |
| `● connected`   | The server answered                                                    |
| `▲ sign in`     | The server refused the stored credentials, or gofi could not read them |
| `▲ not linked`  | The same for Plex                                                      |
| `× offline`     | The server did not answer                                              |

When gofi starts, it checks each server in the background, as **Test** does, and checks a server again after you add or edit it. A card reads `not checked` until its server answers. The status then follows each answer: a request that fails shows the server `offline` until it next answers, and a search that times out leaves the status as it was.

The Local card's status is `● ready`, or `● scanning 42%` during a scan, and its details show your folders, the number of albums, how gofi updates them, and whether they are in search. [Local folders](/sources/local/#updating-the-library) explains `watching for changes`, `checking every 15 min` and `folder missing · tracks kept`.

```text
╭─ Navidrome ─ Subsonic ────────────────────────────────────────────────────── ● connected ─╮
│ https://music.home.lan · nick · 2,104 albums · in search                                  │
│ Credentials OS keyring                                            Test    Edit    Remove  │
╰───────────────────────────────────────────────────────────────────────────────────────────╯
```

Each card ends with its buttons, **Remove** always rightmost:

| Card                                                | Buttons                                     |
|-----------------------------------------------------|---------------------------------------------|
| A connected server                                  | **Test**, **Edit**, **Remove**              |
| A server that needs signing in, or Plex not linked  | **Sign in**, **Edit**, **Remove**           |
| YouTube with its Google account on                  | **Test**, **Sign in**, **Edit**, **Remove** |
| Any other YouTube source                            | **Test**, **Edit**, **Remove**              |
| SoundCloud                                          | **Test**, **Sign in**, **Edit**, **Remove** |
| Local                                               | **Edit**, which opens Settings › Library    |

A click on a button presses it, and **Remove** asks first, as `x` does. The panel's first row shows the keys at the right, `n add · e edit · t test · i in search · x remove`:

| Key     | Does                                                                                                                                                      |
|---------|-----------------------------------------------------------------------------------------------------------------------------------------------------------|
| `n`     | Opens the [add source menu](#adding-sources)                                                                                                              |
| `e`     | Opens the card's [Edit dialog](#editing-sources), or on the Local card Settings › Library, where your music folders live                                  |
| `enter` | Presses the card's button: **Sign in** when the server needs it, or on a SoundCloud card or a YouTube card whose Google account is on, **Test** otherwise |
| `t`     | Tests the server with one request, a YouTube source with yt-dlp, or a SoundCloud source by reading its account                                            |
| `i`     | Puts the source in searches of every source, or leaves it out. Local too                                                                                  |
| `x`     | Removes the server, after you confirm with `y` or `enter`. `n` or `esc` cancels                                                                           |

A double-click on a card presses **Test** or **Sign in**, as `enter` does. The Local card cannot be removed.

### Removing a Server

`x` or **Remove** on the card asks first. Removing a server deletes its credentials from the secrets store, then the server, then its songs from the queue. From the shell, with gofi closed:

```bash
gofi source remove home
```

It prints `Removed home.` If the secrets store cannot be opened, nothing is removed.

### Editing Sources

`e` or **Edit** on a card opens its Edit dialog, titled `Edit` and the source's name, such as **Edit Navidrome**. It is the add dialog of the source's kind, with a **Name** field first, then **Cancel** and **Save**. Each kind's page covers its dialog: [Navidrome and Subsonic](/sources/subsonic/#editing-the-server), [Jellyfin](/sources/jellyfin/#editing-the-server), [Plex](/sources/plex/#editing-the-server) and [YouTube](/sources/youtube/#editing-the-source). SoundCloud's dialog [renames the source](/sources/soundcloud/#in-the-sources-view). `e` or **Edit** on the Local card opens Settings › Library, where your [music folders](/tui/settings/#library) live.

Saving keeps the source's place in the queue and in playlists, and gofi uses the new details at once: the card tests the source and shows its new status. A renamed source moves to its place by name in the sidebar and the Sources view.

The dialog's status line reads `◐ Saving…` while it saves, or says why it did not:

| Line                                                  | Means                                                                         |
|-------------------------------------------------------|-------------------------------------------------------------------------------|
| `× Enter the name`                                    | The name is empty                                                             |
| `× That name is taken`                                | Another source has that name, in any case                                     |
| `× Use letters, digits, dots, dashes and underscores` | The name is outside the [allowed form](#adding-sources)                       |
| `× The names local and gofi are taken`                | gofi keeps `local` for your music folders and `gofi` for your playlists       |
| `× The server URL starts with http:// or https://`    | The address has no `http://` or `https://`                                    |
| `× A source with an API key takes no username`        | The Subsonic source signs in with an API key, so its **Username** is empty     |

The add dialogs' failures show too, such as `× Wrong username or password`.

From the shell, with gofi closed, [`gofi source edit`](#editing-a-source) changes a source too.

### Editing a Source

`gofi source edit NAME` changes a source in place, with gofi closed. The source keeps its songs in the queue and in playlists, since they belong to its ID rather than its name. gofi stores the new details only when the server accepts them, and an edit that changes nothing is refused.

```bash
gofi source edit home --name den
gofi source edit den --url https://music.example.com
gofi source edit den --user nick --password
```

| Flag                                                                                                   | Sources             | What it does                                                                                                                 |
|--------------------------------------------------------------------------------------------------------|---------------------|------------------------------------------------------------------------------------------------------------------------------|
| `--name NAME`                                                                                          | Every source        | Renames it. The name follows the rules of an add, and no other source may have it in any case                                |
| `--url URL`                                                                                            | Subsonic, Jellyfin  | Moves it to a new address, which must start with `http://` or `https://`. The stored token signs in there first              |
| `--user USER`                                                                                          | Subsonic, Jellyfin  | Changes the account name. Jellyfin needs `--password` or `--quick-connect` with it                                           |
| `--password`                                                                                           | Subsonic, Jellyfin  | Asks for the password on the terminal, never as a flag value. Subsonic keeps a new salted token, Jellyfin a new access token |
| `--quick-connect`                                                                                      | Jellyfin            | Signs in again with a code you approve in Jellyfin                                                                           |
| `--cookies-from-browser`, `--google`, `--no-cookies`, `--no-google`, `--no-account`, `--forget-google` | YouTube             | Switches how it reaches your account. See [Editing YouTube](/sources/youtube/#editing-the-source)                            |
| `--sign-in`                                                                                            | YouTube, SoundCloud | Signs in to Google again with the client a YouTube source keeps, or to SoundCloud with the app it keeps                      |

A flag the source's kind does not take is refused. A Plex server takes `--name` alone and links again from the Sources view. A new address at plain http outside a private network prints the warning an add prints. It prints `Renamed home to den.` for a new name, and `Updated den (nick at https://music.example.com).` for the rest. While gofi runs it prints `gofi: already running: edit sources from its Sources view, or quit it first`.

## Signing In Again

When a server refuses its stored credentials, such as after you change your password or revoke gofi's token, its card reads `▲ sign in` and a **needs sign in** toast appears. In the Sources view, move to the card and press `enter`:

- **Navidrome and Subsonic** ask for the password again, with the address and user name filled in.
- **Jellyfin** starts Quick Connect, and offers the password instead.
- **Plex** links again on plex.tv.
- **YouTube** of a Google account shows a new Google code, as [The seven-day sign-in](/sources/youtube/#the-seven-day-sign-in) explains. Its card offers **Sign in** beside **Test** whenever the Google account is on.
- **SoundCloud** opens the sign-in step, `Sign in to SoundCloud`, with the app gofi keeps, as [Signing in again](/sources/soundcloud/#signing-in-again) explains.

The server keeps its place, its name and its songs in the queue. A server's [Edit dialog](#editing-sources) signs in again too: with a new password for Navidrome and Subsonic, with Quick Connect or a password for Jellyfin, and with **Link again** for Plex. From the shell, with gofi closed, [`gofi source edit`](#editing-a-source) signs in again: `--password` for Navidrome and Subsonic, `--password` or `--quick-connect` for Jellyfin, and `--sign-in` for [YouTube](/sources/youtube/#the-seven-day-sign-in) and [SoundCloud](/sources/soundcloud/#signing-in-again). Plex links again from the Sources view alone.

## Listing and Testing From the Shell

These read the database, so they work while gofi runs too:

```console
$ gofi source list
No sources yet. Add one with gofi source add.
```

With sources added, `gofi source list` prints a line for each: its name, kind, address and user name, and `not in search` when it sits out. `gofi source test NAME` signs in with the stored credentials, asking for the secrets file's passphrase if they live there, and prints `NAME works` with the server's software, or why it failed. It keeps nothing it reads, apart from a SoundCloud source's test, which renews its sign-in, stores the new refresh token, and so [needs gofi to be closed](/sources/soundcloud/#testing).
