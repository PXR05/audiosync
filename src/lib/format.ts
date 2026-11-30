import { SyncService, type Source, type SyncJob, type SyncMapping } from "../mygo";
import { sourceTypeLabel } from "./icons";

export function esc(v: string | number | undefined | null): string {
  return String(v ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

export function fmtBytes(bytes: number | undefined): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let val = bytes;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val >= 10 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
}

export function fmtSpeed(bps: number | undefined): string {
  if (!bps || bps <= 0) return "—";
  return `${fmtBytes(bps)}/s`;
}

export function fmtTime(unixMs: number | undefined): string {
  if (!unixMs) return "Never";
  const d = new Date(unixMs);
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

export function fmtRelative(unixMs: number | undefined): string {
  if (!unixMs) return "Never";
  const diff = Math.floor((Date.now() - unixMs) / 1000);
  if (diff < 60) return "Just now";
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
  return new Date(unixMs).toLocaleDateString();
}

export function pathBasename(p: string): string {
  const parts = p.replace(/\\/g, "/").split("/").filter(Boolean);
  return parts[parts.length - 1] ?? p;
}

export function structureLabel(s: string): string {
  switch (s) {
    case "album-track":
      return "Album / Track";
    case "playlist-track":
      return "Playlist / Track";
    case "artist-album":
      return "Artist / Album / Track";
    case "flat":
      return "Flat";
    default:
      return "Preserve";
  }
}

export function scopeSummary(m: SyncMapping): string {
  const ft = m.filterType || "all";
  const count = m.filterValues?.length || 0;
  if (ft === "all" || count === 0) return "All music";
  const labels = m.filterLabels?.length ? m.filterLabels : m.filterValues || [];
  if (labels.length === 1) return labels[0] ?? "";
  return `${count} ${ft}`;
}

const CODEC_LABELS: Record<string, string> = {
  mp3: "MP3",
  opus: "Opus",
  m4a: "M4A",
  flac: "FLAC",
  ogg: "OGG",
  wav: "WAV",
};

export function conversionSummary(m: SyncMapping): string {
  if (!m.convertFormat) return "";
  const fmt = CODEC_LABELS[m.convertFormat] || m.convertFormat;
  const br = m.convertBitrate ? ` ${m.convertBitrate}k` : "";
  return ` · ${fmt}${br}`;
}

export function describeSource(s: Source): string {
  const label = sourceTypeLabel(s.type);
  switch (s.type) {
    case "local":
      return `${label} · ${s.local?.path || "Unconfigured"}`;
    case "audiostream":
      return `${label} · ${s.audiostream?.baseUrl || ""}`;
    case "subsonic":
      return `${label} · ${s.subsonic?.baseUrl || ""}`;
    case "jellyfin":
      return `${label} · ${s.jellyfin?.baseUrl || ""}`;
    case "smb":
      return `${label} · \\\\${s.smb?.host || ""}\\${s.smb?.share || ""}`;
    default:
      return label;
  }
}

export function storageUsagePct(totalBytes: number, freeBytes: number): number {
  if (totalBytes <= 0) return 0;
  const used = Math.max(0, totalBytes - freeBytes);
  return Math.min(100, Math.round((used / totalBytes) * 100));
}

export function isActiveJob(j: SyncJob): boolean {
  return j.status === "queued" || j.status === "listing" || j.status === "syncing";
}

export function jobProgressPct(j: SyncJob): number {
  if (j.bytesTotal > 0) return Math.min(100, Math.round((j.bytesDone / j.bytesTotal) * 100));
  if (j.filesTotal > 0) return Math.min(100, Math.round((j.filesDone / j.filesTotal) * 100));
  return j.status === "completed" ? 100 : 0;
}

export function jobStatusClass(status: string, activeVariant: "live" | "accent" = "live"): string {
  if (status === "completed") return "ok";
  if (status === "failed") return "danger";
  if (status === "cancelled") return "warn";
  return activeVariant;
}

export function jobStatsSummary(j: SyncJob): string {
  return `+${j.filesCopied} copied · =${j.filesSkipped} skipped · -${j.filesDeleted} deleted${j.filesFailed > 0 ? ` · ${j.filesFailed} failed` : ""}`;
}

export async function pickTargetSubDir(deviceMountPath: string): Promise<string | null> {
  const chosen = await SyncService.pickDirectoryIn(
    "Choose target folder on device",
    deviceMountPath || ""
  );
  if (!chosen) return null;

  const normChosen = chosen.replace(/\\/g, "/").replace(/\/+$/, "");
  const normMount = (deviceMountPath || "").replace(/\\/g, "/").replace(/\/+$/, "");

  if (normMount) {
    const lowChosen = normChosen.toLowerCase();
    const lowMount = normMount.toLowerCase();
    if (lowChosen === lowMount) {
      return "";
    }
    if (lowChosen.startsWith(lowMount + "/")) {
      return normChosen.slice(normMount.length + 1);
    }
  }
  const parts = normChosen.split("/").filter(Boolean);
  return parts[parts.length - 1] ?? "";
}

export function applyThemeMeta(theme: string): void {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (!meta) return;
  if (theme === "light" || theme === "dark") {
    meta.content = theme;
    try {
      localStorage.setItem("color-scheme", theme);
    } catch {}
  } else {
    meta.content = "light dark";
    try {
      localStorage.removeItem("color-scheme");
    } catch {}
  }
}

export function applyFontSize(size: string | undefined): void {
  const valid = size === "small" || size === "medium" || size === "large" || size === "xlarge" ? size : "medium";
  document.documentElement.dataset.fontSize = valid;
  try {
    localStorage.setItem("font-size", valid);
  } catch {}
}
