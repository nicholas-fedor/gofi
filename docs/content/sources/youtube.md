---
title: YouTube
description: Play YouTube and YouTube Music through yt-dlp, with no account, your browser's cookies, a Google account for your playlists, or both
weight: 8
---

gofi plays [YouTube](https://www.youtube.com) and [YouTube Music](https://music.youtube.com) through [yt-dlp](https://github.com/yt-dlp/yt-dlp), which you install. YouTube is off until you turn it on, and gofi never downloads yt-dlp or anything else for you.

## What It Needs

- **yt-dlp**, kept current. YouTube changes often, and yt-dlp follows it in its releases, so when videos stop playing, update yt-dlp first, with `yt-dlp -U` or your package manager.
- **A JavaScript runtime**, which yt-dlp runs to solve YouTube's challenges, as [yt-dlp's EJS guide](https://github.com/yt-dlp/yt-dlp/wiki/EJS) explains: Deno 2.3.0 or newer, Node 22.0.0 or newer, QuickJS, or Bun 1.2.11 to 1.3.14. gofi turns all four on, and yt-dlp uses the first it finds, in that order. Deno is the one yt-dlp recommends.
- **yt-dlp-ejs**, the challenge scripts. yt-dlp's official releases bundle them. If you installed yt-dlp with pip or pipx, install it with its default dependencies, `pip install -U "yt-dlp[default]"`. A distribution's package may leave them out. gofi runs yt-dlp with `--ignore-config`, so a `--remote-components` line in your yt-dlp configuration does not reach it.
- **ffmpeg**, which decodes YouTube's Opus and AAC audio.

### What gofi doctor Reports

`gofi doctor` checks all three, and each is a warning, never a failure, since gofi runs without YouTube:

```text
ok    yt-dlp      /usr/bin/yt-dlp 2026.08.19
ok    yt-dlp-ejs  0.8.0
ok    js runtime  deno 2.9.7, also node 24.4.0
```

| Check        | Warns when                                                                                                                             |
|--------------|----------------------------------------------------------------------------------------------------------------------------------------|
| `yt-dlp`     | It is not installed, `not installed, which YouTube needs`, or it does not run                                                          |
| `yt-dlp-ejs` | yt-dlp loads no challenge scripts, `yt-dlp lists no yt-dlp-ejs, so its scripts for YouTube's challenges may be missing or out of date` |
| `js runtime` | None of deno, node, quickjs (`qjs`) or bun is installed, or none is a version yt-dlp supports, or Bun is newer than 1.3.14             |

doctor asks yt-dlp only for its version and its debug header, and each runtime only for its version, so it reaches nothing.

## Turning YouTube On

YouTube reaches your account through your browser's cookies, through a Google account, through [both](#both-ways), or with no account at all. You check one, both or neither in the TUI's Add YouTube dialog, or choose with the flags of `gofi source add youtube`.

### In the TUI

`n` in the [Sources view](../#the-sources-view), or a click on **+ Add source**, opens the add source menu, and its **YouTube** opens the Add YouTube dialog, also while gofi plays:

```text
╭─ Add YouTube ────────────────────────────────────────────────╮
│                                                              │
│  ✓ yt-dlp 2026.08.19 · deno 2.9.7                            │
│                                                              │
│   □ Browser cookies                                          │
│     Plays and lists Watch later and History.                 │
│     Browser                      Profile                     │
│      Brave                   ▾    Last used              ▾   │
│                                                              │
│   ■ Google account                                           │
│     Lists your playlists through the API.                    │
│     Client ID                    Client secret               │
│      104372688193-k2v9q3l0hbn…    ••••••••••••••••••••▏      │
│                                  ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔  │
│                                       Cancel    Add source   │
│                                                              │
╰──────────────────────────────────────────────────────────────╯
```

The line at the top checks yt-dlp as the dialog opens, as [gofi doctor](#what-gofi-doctor-reports) does, and reads `◐ Checking yt-dlp…` meanwhile:

| Line                                                        | Means                                                           |
|-------------------------------------------------------------|-----------------------------------------------------------------|
| `✓ yt-dlp 2026.08.19 · deno 2.9.7`                          | yt-dlp runs, with the JavaScript runtime it uses                |
| `▲ yt-dlp 2026.08.19 · no JS runtime · see gofi doctor`     | yt-dlp finds no runtime it supports, so videos may not play     |
| `▲ yt-dlp 2026.08.19 · bun 1.4.2 too new · see gofi doctor` | The runtime yt-dlp would use is newer than it supports          |
| `× yt-dlp not found · see gofi doctor`                      | yt-dlp is not on your `PATH`, so **Add source** adds nothing    |
| `× yt-dlp does not run · see gofi doctor`                   | yt-dlp is there but fails                                       |

The dialog has two checkboxes, **Browser cookies** and **Google account**, which you check on their own. An unchecked row is still shown, with its fields dimmed. The dialog never changes size. `tab` and `↓` move through the rows and the fields of the checked ones, and `space` or `enter` checks or unchecks the row in focus. A click on a row checks or unchecks it, and a click on a dimmed field checks its row. **Add source**, or `enter` in the last text field, adds the source:

- **With neither checked**, the source is added with no account, at once.
- **Browser cookies** reads the browser and the profile in its two pickers, as [Choosing the browser and profile](#choosing-the-browser-and-profile) explains, and adds it at once. A profile yt-dlp cannot read shows `× The profile cannot start with - or hold ::`.
- **Google account** takes your client ID and secret, the secret masked, and shows Google's code, as the [next section](#signing-in) explains. With **Browser cookies** checked too, the source reads [both ways](#both-ways).

The dialog calls the source `YouTube`, or `YouTube-2` when a source has that name in any case. It joins the Sources view, and gofi tests it at once.

A Google account keeps its client and sign-in in the secrets store. When no keyring answers, the [No keyring available](../../reference/security/#without-a-keyring) dialog opens in the dialog's place as you add the source, and once credentials have somewhere to go, Add YouTube opens again with **Google account** checked and the rest as you left it: **Browser cookies** checked or not, with its browser and profile, and the client ID. The client secret never leaves the dialog you typed it in, so its field is empty, has the focus and reads `Enter the client secret`. No account and browser cookies alone never open the secrets store.

#### Choosing the Browser and Profile

In Add YouTube and [Edit YouTube](#editing-the-source), while the **Browser** or **Profile** picker has focus, the dialog's button row reads `← → change · enter list`. `←` and `→`, or `space`, step through the choices, and `enter` opens a menu of them all. A click on a picker opens its menu too.

The **Browser** menu lists every browser gofi reads cookies from. The browsers found on this computer come first, then the rest dimmed, which you can still choose, each group sorted by name. Safari shows on macOS only. On a computer with Brave and Zen, it reads:

```text
╭───────────╮
│ Brave     │
│ Zen       │
│ Chrome    │
│ Chromium  │
│ Edge      │
│ Firefox   │
│ Floorp    │
│ LibreWolf │
│ Opera     │
│ Vivaldi   │
│ Waterfox  │
│ Whale     │
╰───────────╯
```

The picker starts on the first browser found, or Firefox when none is found.

The **Profile** menu lists `Last used` first, which passes no profile, so yt-dlp uses the profile the browser used last. The browser's profiles found on this computer follow, by name. Choosing another browser sets the profile back to `Last used`.

In either menu, `↑` `↓` or `k` `j` move, `enter` or `space` chooses, and `esc` closes the menu without choosing. A click on an entry chooses it.

### From the Shell

With gofi closed:

```bash
gofi source add youtube
```

It checks that yt-dlp runs, adds a source called `YouTube`, unless you name it, and prints `Added YouTube, which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next start.` While gofi runs it prints `gofi: already running: add YouTube from its Sources view, or quit it first`. A name you give is refused when another source has it, in any case. With no name given, a second YouTube source is called `YouTube-2`. `gofi source remove YouTube` turns it off and drops its videos from the queue, as `x` on its card does.

With no flag, gofi reads YouTube as an anonymous viewer: search, links and public playlists, and nothing of your own. The flags `--cookies-from-browser` and `--google` use your account, alone or together:

| Flag                                                  | Your playlists                                                               | Search and playback                    | gofi keeps                                                                |
|-------------------------------------------------------|------------------------------------------------------------------------------|----------------------------------------|---------------------------------------------------------------------------|
| None                                                  | None                                                                         | Anonymous                              | Nothing                                                                   |
| `--cookies-from-browser BROWSER[:PROFILE]`            | Through yt-dlp, from your browser                                            | As you, through your browser's session | The browser and profile names, in the database                            |
| `--google`                                            | Through the YouTube Data API                                                 | Anonymous                              | Your OAuth client and a refresh token, in the [secrets store](../../reference/security/) |
| `--cookies-from-browser BROWSER[:PROFILE] --google`   | Through the Data API, with Watch later and History through your browser      | As you, through your browser's session | Both                                                                      |

## What Plays

- **Search.** `/` asks YouTube along with every other source in search. YouTube answers with videos, through yt-dlp's `ytsearch`, and playlists, through YouTube's search page with its playlist filter, up to 50 of each. YouTube Music's own search gives yt-dlp a song's title alone, so YouTube's search serves both.
- **Links** to a video, a playlist, a mix or a YouTube Music album, on `youtube.com`, `www.youtube.com`, `m.youtube.com`, `music.youtube.com` and `youtu.be`:
  - `https://www.youtube.com/watch?v=…`, `/shorts/…`, `/live/…` and `/embed/…`, and `https://youtu.be/…`
  - `https://www.youtube.com/playlist?list=…`, and a watch link with `&list=`, which plays the playlist from the video it names
  - `https://music.youtube.com/watch?v=…`, `/playlist?list=…` and `/browse/MPRE…` albums, which keep YouTube Music's song titles, artists and albums
- **`gofi play` with links**, while gofi runs, replaces the queue with what they name, as `gofi play https://youtu.be/dQw4w9WgXcQ` does. Links and files cannot be mixed in one command.

A playlist plays its first 1,000 videos. gofi leaves out premieres yet to start and the placeholders of private and deleted videos, and, without browser cookies, the videos that need an account, a membership or Premium.

gofi fetches a video's audio itself, in ranges of at most 10 MiB, from the address yt-dlp resolves, and ffmpeg decodes it. YouTube signs that address, so gofi fetches it without cookies, with browser cookies on the source too. Seeking finds the new position in the file's index, a WebM file's Cues or an MP4 file's sidx, and asks for the range from there. Live streams, and audio YouTube refuses to gofi, play through yt-dlp's own download instead, where a seek decodes from the start. That download starts from what yt-dlp resolved a moment before rather than reading the video again, reads the video again only when YouTube refuses that, and sends your browser's cookies when the source reads them, as a members-only video may need. Thumbnails are the cover art: a YouTube Music song's square cover when it has one, and the video's or the playlist's thumbnail otherwise.

### Fast Starts

Resolving a video takes yt-dlp a second or two, so gofi keeps what it resolved in memory, by video, until ten minutes before YouTube's signed address expires, a few hours on. Playing a video again, seeking in it, or renewing its address while it plays runs no yt-dlp while that lasts. gofi keeps the last 64 videos it resolved and never writes them to disk. When YouTube refuses a kept address, gofi drops it and resolves the video once more.

gofi also resolves a video before you play it. In a YouTube playlist, in the YouTube group of a search and in the Queue view, the video under the cursor resolves once the cursor rests on it for 400 ms, and the first video of a playlist resolves as the playlist opens. Moving on cancels the video the cursor left, so scrolling past a list resolves only where you stop, and gofi resolves two videos at a time at most. Resolving ahead plays nothing and fetches no audio. The next video in the queue opens before the one playing ends, so a playlist that plays on starts each video without a wait.

A source that reads your browser's cookies resolves each video without them first, since yt-dlp then reads no cookies and asks YouTube less. It uses the cookies only when YouTube asks to sign in: an age-restricted, members-only or private video, or YouTube's check that you are not a bot. A video that needed them resolves with them from then on, while gofi runs, and after the bot check every video does for ten minutes. Searches, links, your playlists, Watch later and History read the cookies.

### Videos YouTube Will Not Play

A playlist can list a video YouTube no longer plays: removed, made private, or blocked where you are. When yt-dlp reports one, with `Video unavailable`, `Private video` or `This video is not available`, gofi marks it unavailable while it runs. A Google account's playlist marks the videos the Data API leaves out the same way. A YouTube playlist then shows the video dimmed, with `unavailable` in place of its channel, and a YouTube search with `unavailable` in place of its length. Playing the list skips it without running yt-dlp, and gofi does not resolve it ahead. A video that asks to sign in, such as an age-restricted one on a source without cookies, is not marked: it fails with YouTube's reason each time you play it.

## What Each Way Lists

A YouTube source lists your account's playlists in the [Playlists view](../../usage/tui/library/#playlists), and what each way lists depends on what reaches it:

| Way             | The Playlists view lists                                                             | Albums, Artists and Tracks |
|-----------------|--------------------------------------------------------------------------------------|----------------------------|
| No account      | Nothing of yours, though `f` there finds playlists on YouTube                        | Nothing                    |
| Browser cookies | Liked Music, Liked Videos, Watch later and History, then your playlists              | Nothing                    |
| Google account  | Liked Music, when the Data API has it, and Liked Videos, then the playlists you made | Nothing                    |
| Both            | Liked Music, Liked Videos, Watch later and History, then the playlists you made      | Nothing                    |

Watch later and History come through browser cookies alone. The Data API gives every Watch later empty and has no watch history, so a Google account alone leaves both out. History lists the videos you watched, newest first, up to 1,000.

No way lists your YouTube Music library's albums, artists, songs, podcasts or profiles. yt-dlp reads a `music.youtube.com` page other than a song, a playlist or an album as a `www.youtube.com` page, so `https://music.youtube.com/library/albums` becomes `https://www.youtube.com/library/albums`, which does not exist, with cookies or without them, and the Data API has no YouTube Music library. A YouTube source then shows in the Playlists view alone, and the Albums, Artists and Tracks views leave it out. The songs you liked play from Liked Music, and an album plays from its link.

## Browser Cookies

yt-dlp can read your YouTube session from a browser you are signed in to, which brings your playlists, Liked Music, Liked Videos, Watch later and History, and the videos that need an account, such as your own private videos, age-restricted ones, and members-only ones of the channels you belong to:

```bash
gofi source add youtube --cookies-from-browser firefox
gofi source add youtube --cookies-from-browser chrome:"Profile 1"
gofi source add youtube --cookies-from-browser zen:Work
```

The browser is one yt-dlp supports, `brave`, `chrome`, `chromium`, `edge`, `firefox`, `opera`, `safari`, `vivaldi` or `whale`, or a Firefox fork gofi finds itself, `floorp`, `librewolf`, `waterfox` or `zen`, in any case. The profile after the colon is optional. For the browsers yt-dlp supports it is a name or a path, and without it yt-dlp reads the profile the browser used last. For Firefox and the forks it is the profile's name, as `about:profiles` shows it, such as `default-release`. Only the first colon separates them. A Windows path keeps the colon after its drive letter. gofi refuses a profile that starts with a dash or contains a control character, and `::`, which yt-dlp would read as a Firefox container. It prints `Added YouTube, which plays YouTube through yt-dlp 2026.08.19 with cookies from Firefox. It shows in gofi from its next start.`

### Firefox Forks, Flatpaks and Snaps

yt-dlp knows Firefox but not its forks, which keep a Firefox profile in their own folder. For a fork, gofi reads the fork's `profiles.ini` before every run, picks the profile you named, or the one the fork opens by default, and passes yt-dlp `firefox` with that profile's folder. A profile you add, or a new default, counts from the next run. It looks in these folders, in this order:

| Browser | Linux | Flatpak | macOS | Windows |
|---------|-------|---------|-------|---------|
| Zen | `~/.zen`, then `~/.config/zen` | `~/.var/app/app.zen_browser.zen/.zen`, then its `config/zen` | `~/Library/Application Support/zen` | `%APPDATA%\zen` |
| LibreWolf | `~/.librewolf`, then `~/.config/librewolf/librewolf` | `~/.var/app/io.gitlab.librewolf-community/.librewolf`, then its `config/librewolf/librewolf` | `~/Library/Application Support/librewolf` | `%APPDATA%\librewolf` |
| Floorp | `~/.floorp`, then `~/.config/floorp` | `~/.var/app/one.ablaze.floorp/.floorp`, then its `config/floorp` | `~/Library/Application Support/Floorp` | `%APPDATA%\Floorp` |
| Waterfox | `~/.waterfox` | `~/.var/app/net.waterfox.waterfox/.waterfox` | `~/Library/Application Support/Waterfox` | `%APPDATA%\Waterfox` |

`~/.config` stands for `$XDG_CONFIG_HOME`. Firefox itself goes to yt-dlp by name, which looks in its own folders, flatpak and snap included. A Firefox profile you name gets the same lookup as a fork's, so `firefox:default-release` works, and a name `profiles.ini` does not know, such as a folder name, goes to yt-dlp as it is.

yt-dlp looks for Brave, Chrome and Chromium only where the native browser keeps them. When only a flatpak or a snap is installed, gofi passes yt-dlp the browser with that folder instead, or the folder of the profile you named in it, such as `Profile 1`:

| Browser | Flatpak | Snap |
|---------|---------|------|
| Brave | `~/.var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser` | `~/snap/brave/current/.config/BraveSoftware/Brave-Browser` |
| Chrome | `~/.var/app/com.google.Chrome/config/google-chrome` | None |
| Chromium | `~/.var/app/org.chromium.Chromium/config/chromium` | `~/snap/chromium/common/chromium` |

When a fork has no such profile, gofi says so, such as `no browser profile found: Zen has no profile named "Work"`, and never names a folder. The folders gofi finds live only in yt-dlp's arguments for that run.

gofi keeps only the browser and profile names, in the database, and never opens the secrets store for them. Every run of yt-dlp that reaches YouTube, for a search, a link, a playlist or a video, passes `--cookies-from-browser` with them, and yt-dlp reads the cookies itself. The cookies never pass through gofi, and gofi never uses `--cookies` with a cookie file, which would keep them in plain text.

Your playlists list Liked Music, Liked Videos, Watch later and History first, then the playlists from your [Playlists](https://www.youtube.com/feed/playlists) page, in YouTube's order. `gofi source test YouTube` lists them and prints `YouTube works (yt-dlp 2026.08.19, cookies from Firefox, 14 playlists).`

## Google Account

A Google account lists your playlists through the [YouTube Data API](https://developers.google.com/youtube/v3) with an OAuth client of your own in Google Cloud. It covers your library only: yt-dlp's OAuth sign-in [no longer works](https://github.com/yt-dlp/yt-dlp/wiki/Extractors#logging-in-with-oauth), so search and playback are anonymous, and videos that need an account need browser cookies, which a source can read [beside it](#both-ways).

### Setting Up Your Google Cloud Client

You do this once, at the [Google Cloud console](https://console.cloud.google.com), signed in with the Google account whose playlists you want:

1. **Choose a project.** Create one, such as `gofi`, or pick one of yours.
2. **Turn on the YouTube Data API v3.** In **APIs & Services**, open **Library**, search for **YouTube Data API v3**, and choose **Enable**.
3. **Set up the consent screen.** Open **Google Auth Platform**, then **Branding**, and choose **Get started** if it asks. Give the app a name and your email as the support email, choose **External** under **Audience**, give your email for contact, agree to the user data policy, and choose **Create**.
4. **Add yourself as a test user.** In **Audience**, under **Test users**, choose **Add users** and add your Google account.
5. **Add the scope.** In **Data Access**, choose **Add or Remove Scopes**, pick `.../auth/youtube.readonly`, and save. It is the only scope gofi asks for: a read-only view of your YouTube account, with no email or profile.
6. **Create the client.** In **Clients**, choose **Create client**, pick **TVs and Limited Input devices** as the application type, name it, and choose **Create**. Keep the client ID and the client secret it shows. A client of the Desktop app type does not work, because Google refuses it in the device flow, which is how gofi signs in.

### Signing In

In the TUI, **Add source** with **Google account** checked asks Google for a code, and the dialog shows it as Google gives it:

```text
╭─ Add YouTube ────────────────────────────────────────╮
│                                                      │
│  Go to www.google.com/device and enter:              │
│                                                      │
│                ╭───────────────────╮                 │
│                │     GQVQ-JKEC     │                 │
│                ╰───────────────────╯                 │
│                                                      │
│  ◐ Waiting for approval · expires in 29:41           │
│                                                      │
│                                                      │
│   Copy link    Copy code                    Cancel   │
│                                                      │
╰──────────────────────────────────────────────────────╯
```

**Copy link** copies `https://www.google.com/device`, **Copy code** copies the code, and **Cancel** or `esc` stops the sign-in. Once you approve, the source joins the Sources view and gofi tests it. When the sign-in stops, the form comes back with your fields and says why:

| Line                                                      | Means                                                                                                |
|-----------------------------------------------------------|------------------------------------------------------------------------------------------------------|
| `× Enter the client ID`, `× Enter the client secret`      | A field is empty                                                                                     |
| `× Wrong client, or not the TVs and Limited Input type`   | Google refused the client: a mistyped ID or secret, or a client of another type, such as Desktop app |
| `× The Google account denied access`                      | You chose **Cancel** on Google's consent screen                                                      |
| `× The code expired`                                      | You did not enter the code within 30 minutes                                                         |
| `× Enable the YouTube Data API v3 in the Cloud project`   | The project has not turned on the API, step 2 above                                                  |
| `× The Cloud project used up its YouTube quota for today` | The project's 10,000 daily units are spent                                                           |

From the shell, with gofi closed:

```console
$ gofi source add youtube --google
Client ID:
Client secret:
Go to www.google.com/device and enter:

  GQVQ-JKEC

Waiting for approval · expires in 30:00
Added YouTube (Google account · nick), which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next start.
```

gofi asks for the client ID and secret on the terminal without showing them, and never takes them from a flag or the environment. Open [google.com/device](https://www.google.com/device) on any device, enter the code as shown, choose your account, and allow gofi to view your YouTube account. gofi waits until the code expires, after 30 minutes. If it expires first, gofi prints `the sign-in was not approved in time, run the command again`. A client ID or secret Google does not accept, or a client of the wrong type, ends with `the OAuth client was refused: check the client ID and secret, and that the client's type is TVs and Limited Input devices`.

The client ID, the client secret and the refresh token go to the [secrets store](../../reference/security/), one item each, and the database keeps your channel's name. The access token is kept in memory and is renewed from the refresh token. `gofi source test YouTube` signs in with them, changes none, and prints `YouTube works (yt-dlp 2026.08.19, Google account · nick, 14 playlists).`

### Your Playlists

Your playlists list Liked Music, Liked Videos, then the playlists you made, up to 1,000. Watch later and History are left out, since the Data API cannot fill them, and so is your YouTube Music library, as [What each way lists](#what-each-way-lists) explains. The videos of your own and liked playlists come from the Data API too, without private and deleted ones, while any other playlist, such as one a search or a link found, comes through yt-dlp.

Liked Music, `LM`, is not in the Data API's documentation, though the API has served it with an OAuth token. gofi asks for it by ID each time, and lists it only when the API returns it, so it disappears rather than failing if Google stops serving it. Browser cookies list it through YouTube Music itself.

Each call costs one unit of the project's 10,000 a day: the channel, the liked playlists, each 50 playlists, each 50 videos of a playlist and their lengths. gofi never calls the API's search, which uses 100 units a call, since yt-dlp searches. When the project runs out, gofi says `the Google Cloud project used up its YouTube Data API quota for today`, and when the API is not turned on, `the YouTube Data API v3 is not enabled in the Google Cloud project`.

### The Seven-Day Sign-In

While the app is in the **Testing** state, Google's sign-ins expire after a week: a project whose consent screen is for external users and whose publishing status is Testing is issued refresh tokens that expire in 7 days, as [Google's OAuth guide](https://developers.google.com/identity/protocols/oauth2#expiration) explains. Any test user's sign-in expires the same way, as [Google's audience help](https://support.google.com/cloud/answer/15549945) says. After a week the source's card reads `▲ sign in`, and `gofi source test` fails with `sign in again`.

To sign in again in the TUI, press **Sign in** on the card, or `enter` on it, in the [Sources view](#in-the-sources-view). The dialog, titled `Sign in to YouTube`, shows a new code at once, asked for with the client the secrets store keeps, and the source keeps its name, its place and its videos in the queue. From the shell, with gofi closed, `gofi source test` names the command that signs in again, which keeps the client that is in the secrets store:

```bash
gofi source edit YouTube --sign-in
```

To keep the sign-in, publish the app: in **Google Auth Platform**, open **Audience** and choose **Publish app**. Its status then reads **In production**. Since `youtube.readonly` is a sensitive scope and the app is not verified, Google then shows its [unverified app screen](https://support.google.com/cloud/answer/7454865) before the consent screen when you sign in, which you, as the app's developer and only user, can go past. An unverified app is limited to 100 new users, which a client of your own never nears. A refresh token then lasts until you revoke it in your [Google account](https://myaccount.google.com/connections), or until it goes six months unused.

## Both Ways

A source can read your browser's cookies and a Google account together, and gofi uses each where it serves:

```bash
gofi source add youtube --cookies-from-browser brave --google
```

- **Your playlists** list through the Data API, fast and with their counts: Liked Music, when the API has it, Liked Videos and the playlists you made, their videos and their thumbnails.
- **Watch later and History** list after the liked playlists, through your browser's cookies, which reach them alone. They cost no run of yt-dlp until you open them.
- **Liked Music** comes through your browser's cookies when the Data API does not list it, or fails to read it.
- **Search and links** run yt-dlp with your browser's cookies, and so does playback for the videos that need an account, as [Fast starts](#fast-starts) explains.

gofi asks for the client and shows Google's code as a [Google account](#signing-in) alone does, then keeps the browser and profile names in the database, and the client and the refresh token in the secrets store. It prints `Added YouTube (cookies from Brave · Google account · nick), which plays YouTube through yt-dlp 2026.08.19. It shows in gofi from its next start.`, and `gofi source test YouTube` prints `YouTube works (yt-dlp 2026.08.19, cookies from Brave · Google account · nick, 16 playlists).`

## Editing the Source

`e` or **Edit** on the source's card in the [Sources view](#in-the-sources-view) opens **Edit** and the source's name, such as **Edit YouTube**. It is the Add YouTube dialog with a **Name** field first, the source's ways checked, and its browser and profile picked. Here **Google account** is checked for a source that reads Brave's cookies, with a client typed in:

```text
╭─ Edit YouTube ───────────────────────────────────────────────╮
│                                                              │
│  ✓ yt-dlp 2026.08.19 · deno 2.9.7                            │
│                                                              │
│  Name                                                        │
│   YouTube                                                    │
│                                                              │
│   ■ Browser cookies                                          │
│     Plays and lists Watch later and History.                 │
│     Browser                      Profile                     │
│      Brave                   ▾    Last used              ▾   │
│                                                              │
│   ■ Google account                                           │
│     Lists your playlists through the API.                    │
│     Client ID                    Client secret               │
│      104372688193-k2v9q3l0hbn…    ••••••••••••••••••••▏      │
│                                  ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔  │
│                                             Cancel    Save   │
│                                                              │
╰──────────────────────────────────────────────────────────────╯
```

**Save** changes the source in place, so it keeps its playlists and its videos in the queue. Checking, unchecking or changing **Browser cookies** saves at once. A source that keeps a Google sign-in shows its client ID in **Client ID** and `unchanged` in **Client secret**, and saves at once while you type no new client. Unchecking **Google account** keeps its client and refresh token in the secrets store, unused, so checking it again later uses them with no new sign-in. Checking **Google account** for a source that keeps none, or typing a new OAuth client, shows Google's code on **Save**, as [adding](#signing-in) does, and your approval saves the edit with the cookies checked beside it. While **Google account** is checked, **Sign in** on the card signs in again whenever you want a new sign-in. Removing the source deletes its client and refresh token. [Editing sources](../#editing-sources) covers what saving keeps and what the status line says.

From the shell, `gofi source edit` changes how a YouTube source uses your account in place, with gofi closed. Its videos in the queue and in playlists still belong to it:

```bash
gofi source edit YouTube --cookies-from-browser brave
gofi source edit YouTube --cookies-from-browser zen:Work --google
gofi source edit YouTube --no-cookies
gofi source edit YouTube --no-google
gofi source edit YouTube --forget-google
gofi source edit YouTube --no-account
gofi source edit YouTube --name yt
```

Each way turns on and off on its own, and a way without a flag is left as it is:

| Flag                                       | Does                                                                                                                                                                                              |
|--------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `--cookies-from-browser BROWSER[:PROFILE]` | Reads that browser's cookies, or changes the browser or the profile                                                                                                                               |
| `--no-cookies`                             | Stops reading a browser's cookies                                                                                                                                                                 |
| `--google`                                 | Turns a kept Google sign-in back on with no new sign-in, and does nothing for a source that uses it already, or signs in through the device flow with a client it asks for when the source keeps none |
| `--sign-in`                                | Signs in to Google again through the device flow, with the client the source keeps, or asks for one when the secrets store has none                                                               |
| `--no-google`                              | Stops using the Google account, and keeps its client and refresh token in the secrets store for `--google`                                                                                        |
| `--forget-google`                          | Leaves the Google account, and deletes its client and refresh token from the secrets store                                                                                                        |
| `--no-account`                             | Leaves both, for no account. It keeps a Google sign-in unless `--forget-google` goes with it                                                                                                      |

A flag and its `--no-` form never go together, `--google` never goes with `--forget-google`, and `--no-account` goes alone or with `--forget-google`. Only `--google` that signs in, `--sign-in` and `--forget-google` open the secrets store. Turning cookies on or off beside a Google account keeps its client and refresh token as they are. It prints `Updated YouTube (cookies from Zen (Work) · Google account · nick).`

## In the Sources View

A YouTube source's card shows its host, how it reaches your account, the playlists once you have listed them, and whether it is in search:

```text
╭─ YouTube ─ YouTube ───────────────────────────────────────────────────────── ● connected ─╮
│ youtube.com · cookies from Brave · Google account · nick · 14 playlists · in search       │
│ Credentials OS keyring                                 Test    Sign in    Edit    Remove  │
╰───────────────────────────────────────────────────────────────────────────────────────────╯
```

| Way                | Details                                                                                                                                | Credentials                                              | Buttons                                     |
|--------------------|----------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------|---------------------------------------------|
| No account         | `youtube.com · no account · in search`                                                                                                 | `none`                                                   | **Test**, **Edit**, **Remove**              |
| Browser cookies    | `youtube.com · cookies from Firefox · 14 playlists · in search`, with the profile in brackets when you named one                       | `none`, since the cookies stay in your browser           | **Test**, **Edit**, **Remove**              |
| Google account     | `youtube.com · Google account · nick · 14 playlists · in search`, with your channel's name                                             | Where the secrets store keeps them, such as `OS keyring` | **Test**, **Sign in**, **Edit**, **Remove** |
| Both               | `youtube.com · cookies from Brave · Google account · nick · 16 playlists · in search`                                                  | Where the secrets store keeps them, such as `OS keyring` | **Test**, **Sign in**, **Edit**, **Remove** |
| Google account off | `youtube.com · cookies from Brave · Google account off · in search`, or `youtube.com · Google account off · in search` with no cookies | Where the secrets store keeps them, such as `OS keyring` | **Test**, **Edit**, **Remove**              |

`t` or **Test** runs yt-dlp for its version and, with an account, lists your playlists, as `gofi source test` does. On the card of a Google account turned on, `enter` or **Sign in** [signs in again](#the-seven-day-sign-in), and keeps the browser cookies of a source that reads both. On the others, `enter` tests. `e` or **Edit** opens [Edit YouTube](#editing-the-source), and `x` or **Remove** removes the source after you confirm. A browser's session is renewed by signing in to YouTube in that browser. A Google account turned off in [Edit YouTube](#editing-the-source) keeps its client and refresh token. Its card shows where they are kept, and **Sign in** returns once you turn it on again.

## Risks

- **Your account.** yt-dlp's own guide warns: "By using your account with yt-dlp, you run the risk of it being banned (temporarily or permanently)." Browser cookies sign every search, listing and video that needs them in as you, so keep the request rate low, or use an account you can lose. A Google account alone has no such risk for playback, which is anonymous, but its Data API calls are signed in.
- **YouTube's terms.** YouTube's terms and developer policies do not allow playing its audio apart from its video, outside its own players.
- **yt-dlp gets no secret.** Its command line holds fixed options, the browser and profile names when the source reads cookies, and the link or search after `--`, so neither a link nor a search can read as an option. The OAuth client, the tokens and the signed media addresses never appear in its arguments, in gofi's logs, in errors or over the remote control socket, and errors show a link's host at most. A signed address is kept in memory alone, in the stream that plays it and in the resolves gofi keeps until it expires, and never on disk. When yt-dlp's own download takes over from gofi's, the address it resolved goes back to it through a private pipe on its standard input, never its arguments, without a cookie, and gofi never sends a cookie itself.
