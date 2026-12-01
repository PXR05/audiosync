# AudioSync

Keep USB music players, DAPs, and SD cards in sync with Navidrome, Jellyfin, SMB shares, or local folders-manually or automatically when you plug them in.

[Website](https://pxr05.github.io/audiosync/) · [Releases](https://github.com/PXR05/audiosync/releases/latest)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshot-dark.png" />
  <img alt="AudioSync desktop workspace showing music sources, connected devices, sync rules, and an active transfer" src="docs/assets/screenshot-light.png" />
</picture>

## Why AudioSync

- **Any library** - Sync from local folders, SMB shares, Subsonic / Navidrome, Jellyfin, and AudioStream.
- **Auto-sync on plug-in** - Identifies registered drives by volume ID and syncs quietly from the system tray.
- **Curated rules** - Filter by artists, albums, or playlists so only what you want lands on limited storage.
- **On-the-fly transcoding** - Convert FLAC to Opus, MP3, AAC, or OGG via FFmpeg without touching your originals.
- **Flexible folders** - Keep original paths or organize into `Artist / Album / Track`, `Album / Track`, `Playlist / Track`, or flat layouts.
- **Safe incremental sync** - Preview changes first, write atomically, and choose **Keep all** or **Mirror** mode.

## Install

Download the package for your OS from [Releases](https://github.com/PXR05/audiosync/releases/latest):

- **Windows** - `.exe` installer (x64 & ARM64)
- **macOS** - Universal `.dmg` (Apple Silicon & Intel)
- **Linux** - `.deb`, `.rpm`, or `.tar.gz` (x64 & ARM64)

## Quick start

1. Open AudioSync and add a music source (local folder, SMB share, Subsonic / Navidrome, Jellyfin, or AudioStream).
2. Plug in your USB player or SD card and add it as a device, or pick a local folder.
3. Create a sync rule to choose what to copy, how folders are organized, and whether to transcode.
4. Select **Sync now**-or enable **Auto-sync on device attach** in Settings to sync automatically on plug-in.

## CLI

AudioSync also includes a guided terminal CLI (`audiosync --help`):

- `audiosync add [source|device|rule]` / `audiosync edit [source|device|rule]` - Guided setup and editing
- `audiosync list [sources|devices|rules]` - View configured items and live device status
- `audiosync start [--minimized]` - Launch the desktop app (or start in tray)
- `audiosync config [path|open]` - Print or open `config.json`
- `audiosync update [--check]` - Check for and install updates
