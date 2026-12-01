# AudioSync

AudioSync copies music from your library to a USB music player, SD card, or folder. Choose what to sync and run it manually or automatically when your device connects.

## Install AudioSync

Open **Releases** on the project's GitHub page and download the package for your computer.

- **Windows** — Run the `.exe` installer for x64 or ARM64.
- **macOS** — Open the `.dmg` and drag AudioSync into Applications. It supports Apple silicon and Intel Macs.
- **Linux** — Install the `.deb` on Debian or Ubuntu, or the `.rpm` on an RPM-based distribution. Choose x64 or ARM64 to match your computer.

## Sync your music

1. Open AudioSync and add a music source. You can use a local folder, SMB share, AudioStream, Subsonic or Navidrome, or Jellyfin.
2. Connect your USB player or SD card and add it as a device. You can also use a local folder as the destination.
3. Create a sync rule to choose what to copy and where it goes.
4. Select **Sync now** in the Overview.

## Sync options

- Use **Preview** on a saved rule to see what will be added, updated, or removed before syncing.
- Choose **Keep all** to preserve tracks already on the device. **Mirror** can remove previously synced tracks that are no longer part of the rule.
- Enable **Auto-sync on device attach** in Settings and enable auto-sync for the device to sync when it connects.
- Install FFmpeg if you want AudioSync to convert tracks to a different audio format during sync.
