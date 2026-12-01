import {
  Add01Icon,
  ArrowDataTransferHorizontalIcon,
  ArrowLeft01Icon,
  ArrowRight01Icon,
  ArrowUpRight01Icon,
  Cancel01Icon,
  Clock01Icon,
  CloudIcon,
  Delete02Icon,
  Download01Icon,
  Folder01Icon,
  FolderShared01Icon,
  GithubIcon,
  HardDriveIcon,
  Home01Icon,
  MusicNote03Icon,
  PencilEdit01Icon,
  PlayIcon,
  RefreshIcon,
  ServerStack01Icon,
  Settings01Icon,
  SparklesIcon,
  StopIcon,
  Tag01Icon,
  Tick02Icon,
  UsbMemory01Icon,
  ViewIcon,
} from "@hugeicons/core-free-icons";

type HugeIconData = readonly (readonly [string, { readonly [key: string]: string | number }])[];

const SVG_ATTR_MAP: Record<string, string> = {
  strokeWidth: "stroke-width",
  strokeLinecap: "stroke-linecap",
  strokeLinejoin: "stroke-linejoin",
  strokeMiterlimit: "stroke-miterlimit",
  strokeDasharray: "stroke-dasharray",
  strokeDashoffset: "stroke-dashoffset",
  strokeOpacity: "stroke-opacity",
  fillRule: "fill-rule",
  clipRule: "clip-rule",
  fillOpacity: "fill-opacity",
};

function escAttr(v: string | number): string {
  return String(v)
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function renderHugeIcon(icon: HugeIconData, size = 18, strokeWidth = 1.75): string {
  const children = icon
    .map(([tag, attrs]) => {
      const serialized = Object.entries(attrs)
        .filter(([key]) => key !== "key")
        .map(([key, val]) => {
          const attrName = SVG_ATTR_MAP[key] || key;
          const attrVal = attrName === "stroke-width" ? strokeWidth : val;
          return `${attrName}="${escAttr(attrVal)}"`;
        })
        .join(" ");
      return `<${tag} ${serialized}/>`;
    })
    .join("");

  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" color="currentColor" aria-hidden="true">${children}</svg>`;
}

export const icons = {
  overview: (s = 18) => renderHugeIcon(Home01Icon, s),
  sources: (s = 18) => renderHugeIcon(MusicNote03Icon, s),
  devices: (s = 18) => renderHugeIcon(HardDriveIcon, s),
  mappings: (s = 18) => renderHugeIcon(ArrowDataTransferHorizontalIcon, s),
  settings: (s = 18) => renderHugeIcon(Settings01Icon, s),
  folder: (s = 18) => renderHugeIcon(Folder01Icon, s),
  cloud: (s = 18) => renderHugeIcon(CloudIcon, s),
  server: (s = 18) => renderHugeIcon(ServerStack01Icon, s),
  network: (s = 18) => renderHugeIcon(FolderShared01Icon, s),
  usb: (s = 18) => renderHugeIcon(UsbMemory01Icon, s),
  plus: (s = 16) => renderHugeIcon(Add01Icon, s),
  play: (s = 16) => renderHugeIcon(PlayIcon, s),
  stop: (s = 16) => renderHugeIcon(StopIcon, s),
  refresh: (s = 16) => renderHugeIcon(RefreshIcon, s),
  check: (s = 16) => renderHugeIcon(Tick02Icon, s),
  sparkles: (s = 18) => renderHugeIcon(SparklesIcon, s),
  edit: (s = 15) => renderHugeIcon(PencilEdit01Icon, s),
  trash: (s = 15) => renderHugeIcon(Delete02Icon, s),
  eye: (s = 15) => renderHugeIcon(ViewIcon, s),
  arrowLeft: (s = 18) => renderHugeIcon(ArrowLeft01Icon, s),
  arrowRight: (s = 16) => renderHugeIcon(ArrowRight01Icon, s),
  externalLink: (s = 15) => renderHugeIcon(ArrowUpRight01Icon, s),
  github: (s = 15) => renderHugeIcon(GithubIcon, s),
  tag: (s = 15) => renderHugeIcon(Tag01Icon, s),
  download: (s = 15) => renderHugeIcon(Download01Icon, s),
  close: (s = 16) => renderHugeIcon(Cancel01Icon, s),
  clock: (s = 17) => renderHugeIcon(Clock01Icon, s),
};

export function sourceTypeIcon(type: string, size = 18): string {
  switch (type) {
    case "local":
      return icons.folder(size);
    case "audiostream":
      return icons.cloud(size);
    case "subsonic":
    case "jellyfin":
      return icons.server(size);
    case "smb":
      return icons.network(size);
    default:
      return icons.sources(size);
  }
}

export function sourceTypeLabel(type: string): string {
  switch (type) {
    case "local":
      return "Local folder";
    case "audiostream":
      return "AudioStream";
    case "subsonic":
      return "Subsonic / Navidrome";
    case "jellyfin":
      return "Jellyfin";
    case "smb":
      return "SMB share";
    default:
      return type;
  }
}

export function deviceIcon(customPath: string | undefined, size = 18): string {
  return customPath ? icons.folder(size) : icons.usb(size);
}
