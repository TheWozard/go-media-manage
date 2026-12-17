# go-media-manage

A CLI replacement for TinyMediaManager. Point it at a directory of TV shows or movies and it will match against [TMDB](https://www.themoviedb.org/), download artwork, write [Jellyfin](https://jellyfin.org/)-compatible NFO files, and rename your files — no GUI required.

## Features

- Three-stage workflow: `match` → `pull` → `rename`
- Auto-detects TV shows and movies from filenames and directory structure
- Searches TMDB and prompts you to confirm when multiple matches exist
- Optional episode group selection for alternative orderings (absolute, DVD, etc.)
- Caches the match in `matches.json` inside each media directory
- Writes Jellyfin-compatible NFO files for shows, seasons, episodes, and movies
- Downloads poster, backdrop, season posters, and episode thumbnails
- Renames video files and NFOs to a clean standard format using NFO metadata

## Workflow

```sh
# 1. Match — interactive TMDB lookup, saves matches.json
gmm match /media/TV/Breaking\ Bad

# 2. Pull — fetch metadata and artwork (opt-in)
gmm pull /media/TV/Breaking\ Bad --metadata --images

# 3. Rename — rename files using the written NFO metadata
gmm rename /media/TV/Breaking\ Bad
```

## Output layout

**TV show:**
```
/media/TV/Breaking Bad/
├── tvshow.nfo
├── poster.jpg
├── backdrop.jpg
├── season01-poster.jpg
├── Season 01/
│   ├── season.nfo
│   ├── Breaking Bad S01E01 - Pilot.mkv
│   ├── Breaking Bad S01E01 - Pilot.nfo
│   ├── Breaking Bad S01E01 - Pilot-thumb.jpg
│   └── ...
└── Season 02/
    └── ...
```

**Movie:**
```
/media/Movies/Inception (2010)/
├── Inception (2010).mkv
├── movie.nfo
├── poster.jpg
└── backdrop.jpg
```

## Installation

**Install script (recommended):** downloads the latest release for your platform (macOS/Linux, amd64/arm64), verifies its checksum, and installs `gmm` to `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/TheWozard/go-media-manage/main/scripts/install.sh | sh
```

Set `GMM_INSTALL_DIR` to install elsewhere. Once installed, keep it up to date with:

```sh
gmm update
```

**Manual download:** grab the archive for your platform from the [Releases page](https://github.com/TheWozard/go-media-manage/releases) instead, and extract the `gmm` binary yourself.

**From source:** requires Go 1.26+.

```sh
git clone https://github.com/TheWozard/go-media-manage
cd go-media-manage
go install ./gmm
```

This places the `gmm` binary in `$GOPATH/bin` (usually `~/go/bin`). Make sure that directory is on your `$PATH`:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

With [just](https://github.com/casey/just), `just install` does the `go install` and also installs bash tab completion to `~/.local/share/bash-completion/completions/gmm`. Re-run it after pulling changes to update both. `just uninstall` removes them.

## Setup

Get a free Read Access Token from [themoviedb.org/settings/api](https://www.themoviedb.org/settings/api) (under the "API Read Access Token" section), then:

```sh
gmm config set-token YOUR_READ_ACCESS_TOKEN
```

## Commands

Commands that take a `[directory]` use the current directory if you leave it out.

### `match`

Scans a directory, searches TMDB, and saves the result to `matches.json`. Always re-matches, overwriting any existing cache.

```sh
gmm match [directory] [flags]

Flags:
  -t, --type string   Media type: auto, tv, movie (default "auto")
```

The directory doesn't need to contain any video files yet. If it's empty, pass `--type tv` or `--type movie`, and the search uses the directory name.

When TMDB returns multiple results you'll be prompted to pick one:

```
Multiple results — pick one:
  [1] Breaking Bad (2008) — TMDB 1396
  [2] Breaking Bad (2012) — TMDB 99999
  [0] None / cancel
> 1
```

For TV shows, if TMDB has alternative episode groups (absolute order, DVD order, etc.) you'll be offered a choice:

```
Episode groups available — pick one (or 0 for standard ordering):
  [1] Absolute Order (Absolute, 226 episodes)
  [2] DVD Order (DVD, 200 episodes)
  [0] None / use standard ordering
> 0
```

### `pull`

Reads `matches.json` and downloads metadata and artwork. Scope is auto-detected from the directory: a `Season N` directory targets that season only; any other directory targets everything. Use `--root` to restrict to show-level files only. Errors if `match` hasn't been run yet.

```sh
gmm pull [directory] [flags]

Flags:
  --root          Show-level only (tvshow.nfo, poster, backdrop)
  --metadata      Write NFO files
  --images        Download missing artwork
  --all-images    Download all artwork, replacing existing files
```

At least one of `--metadata`, `--images`, or `--all-images` must be provided.

**Examples:**

```sh
# Full first-time pull
gmm pull /media/TV/Breaking\ Bad --metadata --images

# Re-fetch metadata only for season 2
gmm pull "/media/TV/Breaking Bad/Season 02" --metadata

# Force re-download all artwork
gmm pull /media/TV/Breaking\ Bad --all-images
```

### `rename`

Reads the NFO files written by `pull` and renames the matching video, NFO, and thumbnail to a clean standard format.

```sh
gmm rename [directory]
```

**TV:** `Show Name - S01E01 - Episode Title.mkv`  
**Movie:** `Movie Title (2010).mkv`

Season directories are renamed to `Season 01`, `Season 02`, etc.

Characters illegal on common filesystems (`:`, `*`, `?`, etc.) are replaced with `-`.

### `cleanup`

Moves all non-MKV files (NFOs, JPGs, JSONs, etc.) into a `.archive/` subfolder at the root of the directory, preserving relative paths. Empty directories are removed after the move. `matches.json` is always skipped so the match cache is preserved.

```sh
gmm cleanup [directory]
```

### `open`

Reads `matches.json` and opens the matched show, movie, or list on TMDB in your default browser. Pass `--season` to go straight to that season's episode list. If you run it on a `Season N` directory, it picks that season for you.

```sh
gmm open [directory] [flags]

Flags:
  -s, --season int   Open the episode list for this season
```

```sh
gmm open /media/TV/Breaking\ Bad              # show page
gmm open /media/TV/Breaking\ Bad -s 2         # season 2 episodes
gmm open "/media/TV/Breaking Bad/Season 03"   # season 3 episodes
```

Shows matched with an episode group open the group page instead, because the local season numbers follow the group's ordering and not TMDB's standard seasons.

### `watch`

Watches a folder for MKV rips (e.g. from MakeMKV) and encodes each one with the [HandBrake flatpak](https://flathub.org/apps/fr.handbrake.ghb), running until you stop it. Files directly in the watch folder or one subfolder deep are picked up, and the subfolder structure is kept in the output.

```sh
gmm watch [flags]

Flags:
  --watch-dir string          Source directory to watch (default "~/Videos/mkv-input")
  --output-dir string         Output directory for encoded files (default "~/Videos/encoded")
  --preset string             HandBrake preset (default "H.264 MKV 1080p30")
  --quality int               CRF quality 0-51, lower is better (default 22)
  --delete-original           Delete original files after encoding
  --check-interval duration   Time between directory checks (default 30s)
```

- Files modified in the last minute are skipped until they finish writing.
- After a successful encode the original moves to `~/Videos/.completed-originals/` (or is deleted with `--delete-original`).
- If an output already exists, which means an earlier encode was interrupted, it is renamed to `<name>.old.<timestamp>.mkv` and the file is encoded again.
- Sleep is blocked with `systemd-inhibit` while an encode runs.
- Logs go to `~/.local/share/mkv-watcher/logs/`: `watcher.log` plus one HandBrake log per file.

Requires `flatpak install flathub fr.handbrake.ghb`.

### `download`

Downloads a YouTube playlist at the best available video and audio, merged into MKV, into the given directory (default: current directory). Files are named by playlist position to match `sponsorblock`: `S01E03 - <title> [<video id>].mkv`.

```sh
gmm download <playlist-url> [directory] [flags]

Flags:
  -s, --season int   Season number used in file names (default 1)
```

Existing files are skipped, so re-running resumes an interrupted download. Requires `yt-dlp` and `ffmpeg` on PATH.

### `sponsorblock`

Downloads [SponsorBlock](https://sponsor.ajay.app/) skip segments for every video in a YouTube playlist, one CSV per video, named by playlist position: `S01E03 - <title> [<video id>].csv`.

```sh
gmm sponsorblock <playlist-url> [flags]

Flags:
  -o, --output string        Directory to write CSV files to (default ".")
  -s, --season int           Season number used in file names (default 1)
  -c, --categories strings   Categories to fetch (default sponsor,selfpromo,interaction,intro,outro)
  -f, --force                Overwrite existing CSV files
```

- Each row is `start,end,category` in seconds, the format LosslessCut imports as segments.
- Videos with no segments get no file. Existing files are skipped, so you can re-run it later to pick up new submissions.

Requires `yt-dlp` on PATH.

### `config`

```sh
gmm config set-token <read-access-token>   # set TMDB token
gmm config set-language <lang>             # e.g. de-DE
gmm config show                            # print current config
```

## Supported filename formats

The scanner recognises these patterns without any configuration:

**TV episodes:**
- `Show.Name.S01E02.mkv`
- `Show Name - s01e02 - Episode Title.mkv`
- `Show_Name_1x02.mkv`
- `1.mkv`, `2.mkv` … inside a `Season 01/` directory
- `01 - Episode Title.mkv`, `01-Episode Title.mkv` … inside a `Season 01/` directory

**Movies:**
- `Movie Title (2020).mkv`
- `Movie.Title.2020.1080p.mkv`

## Configuration

Config is stored at `~/.config/go-media-manage/config.json`. The match cache (`matches.json`) is written directly into each scanned directory and travels with the media files.

```
TMDB token : abcd****ef12
Language   : en-US
```

## NFO format

NFO files follow the Jellyfin/Kodi XML schema and are compatible with Jellyfin, Emby, and any media server that reads Kodi-style metadata.

## Releasing

Releases are cut by pushing a semver tag to `main`. Pushing the tag triggers [.github/workflows/release.yml](.github/workflows/release.yml), which runs GoReleaser to cross-compile `gmm` for macOS/Linux (amd64/arm64), publish the archives and a `checksums.txt` as release assets, and generate release notes from the commits since the last tag.

```sh
git checkout main
git pull

git tag v1.2.3
git push origin v1.2.3
```

The tag must match `v*.*.*` (see the `on.push.tags` filter in the workflow) and follow [semver](https://semver.org/). Once the workflow finishes, the new version is live on the [Releases page](https://github.com/TheWozard/go-media-manage/releases) and `gmm update` will pick it up.

To fix a bad release, delete the GitHub release and the tag, then push a corrected tag:

```sh
git push --delete origin v1.2.3
git tag -d v1.2.3
```
