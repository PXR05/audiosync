#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-$(jq -r '.version' mygo.json)}"
if [[ -z "$VERSION" || "$VERSION" == "null" ]]; then
  echo "::error::Could not determine version from argument or mygo.json" >&2
  exit 1
fi

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

APPIMAGETOOL="$WORK_DIR/appimagetool-x86_64.AppImage"
curl -fsSL -o "$APPIMAGETOOL" \
  "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage"
chmod +x "$APPIMAGETOOL"

for pair in "amd64:x86_64" "arm64:aarch64"; do
  goarch="${pair%%:*}"
  appimage_arch="${pair##*:}"
  stage="build/linux-${goarch}"
  bin="${stage}/audiosync"

  if [[ ! -f "$bin" ]]; then
    continue
  fi

  appdir="$WORK_DIR/AppDir-${goarch}"
  rm -rf "$appdir"
  mkdir -p "$appdir/usr/bin" "$appdir/usr/share/icons/hicolor/256x256/apps"

  cp "$bin" "$appdir/usr/bin/audiosync"
  chmod +x "$appdir/usr/bin/audiosync"

  cat > "$appdir/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/audiosync" "$@"
EOF
  chmod +x "$appdir/AppRun"

  cp "${stage}/audiosync.desktop" "$appdir/audiosync.desktop"

  if [[ -f "${stage}/audiosync-256x256.png" ]]; then
    icon_src="${stage}/audiosync-256x256.png"
  elif [[ -f "${stage}/icon.png" ]]; then
    icon_src="${stage}/icon.png"
  else
    icon_src="icon.png"
  fi
  cp "$icon_src" "$appdir/audiosync.png"
  ln -sf "audiosync.png" "$appdir/.DirIcon"
  cp "$icon_src" "$appdir/usr/share/icons/hicolor/256x256/apps/audiosync.png"

  runtime="$WORK_DIR/runtime-${appimage_arch}"
  curl -fsSL -o "$runtime" \
    "https://github.com/AppImage/type2-runtime/releases/download/continuous/runtime-${appimage_arch}"

  out_appimage="${stage}/audiosync-${VERSION}-${appimage_arch}.AppImage"
  APPIMAGE_EXTRACT_AND_RUN=1 ARCH="${appimage_arch}" "$APPIMAGETOOL" \
    --no-appstream \
    --runtime-file "$runtime" \
    "$appdir" \
    "$out_appimage"
  chmod +x "$out_appimage"
done
