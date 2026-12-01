import {
  SyncService,
  type DetectedVolume,
  type Device,
  type DeviceStatus,
  type Source,
  type SyncMapping,
} from "../mygo";
import {
  conversionSummary,
  describeSource,
  esc,
  fmtBytes,
  scopeSummary,
  storageUsagePct,
  structureLabel,
} from "./format";
import { deviceIcon, icons, sourceTypeIcon } from "./icons";

export function renderPageHead(opts: {
  title: string;
  actionsHtml?: string;
}): string {
  return `
    <div class="page-head">
      <div class="page-head-left">
        <button type="button" class="icon-btn" data-action="go-back" title="Back to Home" aria-label="Back to Home">
          ${icons.arrowLeft(18)}
        </button>
        <h1 class="page-title">${opts.title}</h1>
      </div>
      ${opts.actionsHtml ?? ""}
    </div>
  `;
}

export function renderSwitchRow(opts: {
  name: string;
  title: string;
  desc?: string;
  checked: boolean;
  compact?: boolean;
  smallTitle?: boolean;
  extraAttrs?: string;
}): string {
  const titleStyle = opts.smallTitle ? ' style="font-size:0.93rem"' : "";
  const titleHtml = `<span class="switch-title"${titleStyle}>${opts.title}</span>`;
  const leftHtml = opts.desc
    ? `<div class="switch-label">${titleHtml}<span class="switch-desc">${opts.desc}</span></div>`
    : titleHtml;

  return `
    <label class="switch-row${opts.compact ? " compact" : ""}"${opts.extraAttrs ? ` ${opts.extraAttrs}` : ""}>
      ${leftHtml}
      <input class="toggle-switch" type="checkbox" name="${esc(opts.name)}" ${opts.checked ? "checked" : ""} />
    </label>
  `;
}

export function renderProgressBar(
  pct: number,
  variant: "ok" | "live" | "warn" | "" = "ok",
  fillAttrs = ""
): string {
  const cls = variant ? `progress-fill ${variant}` : "progress-fill";
  const attrs = fillAttrs ? ` ${fillAttrs}` : "";
  return `<div class="progress-track"><div class="${cls}"${attrs} style="width:${pct}%"></div></div>`;
}

export function renderEmptyCard(opts: {
  icon: string;
  title?: string;
  message: string;
  actionHtml?: string;
  inset?: boolean;
  pane?: boolean;
}): string {
  if (opts.pane) {
    return `
      <div class="pane-empty">
        <div class="squircle">${opts.icon}</div>
        ${opts.title ? `<h3>${opts.title}</h3>` : ""}
        <p>${opts.message}</p>
        ${opts.actionHtml ?? ""}
      </div>
    `;
  }
  if (opts.inset) {
    return `
      <div class="inset-card" style="align-items:center;text-align:center;padding:24px 16px;gap:8px">
        <div class="squircle">${opts.icon}</div>
        ${opts.title ? `<div class="row-title" style="font-size:0.96rem">${opts.title}</div>` : ""}
        <div class="row-sub" style="white-space:normal">${opts.message}</div>
        ${opts.actionHtml ?? ""}
      </div>
    `;
  }
  return `
    <div class="empty-card">
      <div class="squircle lg">${opts.icon}</div>
      ${opts.title ? `<h3>${opts.title}</h3>` : ""}
      <p>${opts.message}</p>
      ${opts.actionHtml ?? ""}
    </div>
  `;
}

function fmtIndex(index?: number): string {
  return index != null ? `<span class="row-idx">${String(index).padStart(2, "0")}</span>` : "";
}

export function renderSourceItem(s: Source, variant: "grid" | "row" = "grid", index?: number): string {
  const cls = variant === "grid" ? "grid-row clickable" : "row-card clickable";
  return `
    <div class="${cls}" data-action="edit-source" data-id="${esc(s.id)}">
      ${fmtIndex(index)}
      <div class="squircle">${sourceTypeIcon(s.type, 18)}</div>
      <div class="row-card-body">
        <div class="row-title">${esc(s.name)}</div>
        <div class="row-sub" data-source-sub="${esc(s.id)}">${esc(describeSource(s))}${!s.enabled ? " · Paused" : ""}</div>
      </div>
      <button type="button" class="btn-sm" data-action="test-source" data-id="${esc(s.id)}">Test</button>
    </div>
  `;
}

export function bindSourceItemEvents(
  root: HTMLElement,
  sources: Source[],
  onEdit: (s: Source) => void
): void {
  root.querySelectorAll<HTMLElement>('[data-action="edit-source"]').forEach((row) =>
    row.addEventListener("click", () => {
      const src = sources.find((s) => s.id === row.dataset.id);
      if (src) onEdit(src);
    })
  );

  root.querySelectorAll<HTMLButtonElement>('[data-action="test-source"]').forEach((btn) =>
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      const src = sources.find((s) => s.id === btn.dataset.id);
      if (!src) return;
      const subEl = root.querySelector<HTMLElement>(`[data-source-sub="${CSS.escape(src.id)}"]`);
      btn.disabled = true;
      btn.textContent = "Testing...";
      try {
        const res = await SyncService.testSource(src);
        if (subEl) {
          subEl.style.color = res.ok ? "var(--ok)" : "var(--danger)";
          subEl.textContent = res.message;
        }
      } catch (err) {
        if (subEl) {
          subEl.style.color = "var(--danger)";
          subEl.textContent = String(err);
        }
      } finally {
        btn.disabled = false;
        btn.textContent = "Test";
      }
    })
  );
}

export function renderDetectedVolumeCard(
  v: DetectedVolume,
  actionHtml: string,
  variant: "row" | "option"
): string {
  const pct = storageUsagePct(v.totalBytes, v.freeBytes);
  if (variant === "row") {
    return `
      <div class="grid-row">
        <div class="squircle ok">${icons.usb(18)}</div>
        <div class="row-card-body">
          <div class="row-title">${esc(v.volumeLabel || "Removable drive")} (${esc(v.mountPath)})</div>
          <div class="row-sub">${esc(v.busType)} · ${fmtBytes(v.freeBytes)} free of ${fmtBytes(v.totalBytes)}</div>
        </div>
        ${actionHtml}
      </div>
    `;
  }

  return `
    <div class="device-option-card">
      <div class="row-between">
        <div style="display:flex;align-items:center;gap:12px;min-width:0;flex:1">
          <div class="squircle sm ok">${icons.usb(16)}</div>
          <div class="row-card-body">
            <div class="row-title">${esc(v.volumeLabel || "Removable drive")} (${esc(v.mountPath)})</div>
            <div class="row-sub">${esc(v.busType)} · ${fmtBytes(v.freeBytes)} free of ${fmtBytes(v.totalBytes)}</div>
          </div>
        </div>
        ${actionHtml}
      </div>
      ${v.totalBytes > 0 ? renderProgressBar(pct, "ok") : ""}
    </div>
  `;
}

export function renderDeviceItem(
  st: DeviceStatus,
  mappingCount: number,
  variant: "tile" | "grid",
  index?: number
): string {
  const { device, connected, mountPath, totalBytes, freeBytes } = st;
  const pct = storageUsagePct(totalBytes, freeBytes);
  const progress = totalBytes > 0 ? renderProgressBar(pct, "ok") : "";

  if (variant === "grid") {
    return `
      <div class="grid-row clickable" data-action="edit-device" data-id="${esc(device.id)}">
        ${fmtIndex(index)}
        <div class="squircle ok">${deviceIcon(device.customPath, 18)}</div>
        <div class="row-card-body">
          <div class="row-title">${esc(device.name)}</div>
          <div class="row-sub">${totalBytes > 0 ? `${fmtBytes(freeBytes)} free` : esc(mountPath)}</div>
        </div>
        <button type="button" class="btn-sm" data-action="sync-device" data-id="${esc(device.id)}" ${mappingCount === 0 ? "disabled" : ""}>Sync</button>
      </div>
    `;
  }

  return `
    <div class="tile-card clickable" data-action="edit-device" data-id="${esc(device.id)}">
      <div class="row-between">
        <div style="display:flex;align-items:center;gap:10px">
          ${fmtIndex(index)}
          <div class="squircle ${connected ? "ok" : ""}">${deviceIcon(device.customPath, 18)}</div>
        </div>
        <button type="button" class="btn-sm" data-action="sync-device" data-id="${esc(device.id)}" ${!connected || mappingCount === 0 ? "disabled" : ""}>Sync</button>
      </div>
      <div>
        <div class="row-title">${esc(device.name)}</div>
        <div class="row-sub" style="display:flex;align-items:center;gap:6px">
          <span class="status-dot ${connected ? "online" : ""}"></span>
          <span>${connected ? (totalBytes > 0 ? `${fmtBytes(freeBytes)} free` : esc(mountPath)) : "Offline"}</span>
        </div>
      </div>
      ${progress}
    </div>
  `;
}

export function bindDeviceItemEvents(
  root: HTMLElement,
  statuses: DeviceStatus[],
  onEdit: (st: DeviceStatus) => void
): void {
  root.querySelectorAll<HTMLButtonElement>('[data-action="sync-device"]').forEach((btn) =>
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (btn.dataset.id) void SyncService.syncDevice(btn.dataset.id);
    })
  );
  root.querySelectorAll<HTMLElement>('[data-action="edit-device"]').forEach((card) =>
    card.addEventListener("click", () => {
      const st = statuses.find((s) => s.device.id === card.dataset.id);
      if (st) onEdit(st);
    })
  );
}

export interface RuleLookups {
  sourceById: Map<string, Source>;
  deviceById: Map<string, Device>;
  statusById: Map<string, DeviceStatus>;
}

export function renderRuleItem(
  m: SyncMapping,
  lookups: RuleLookups,
  variant: "row" | "grid",
  index?: number
): string {
  const src = lookups.sourceById.get(m.sourceId);
  const dev = lookups.deviceById.get(m.deviceId);
  const st = lookups.statusById.get(m.deviceId);
  const cls = variant === "grid" ? "grid-row clickable" : "row-card clickable";

  return `
    <div class="${cls}" data-action="edit-mapping" data-id="${esc(m.id)}">
      ${fmtIndex(index)}
      <div class="squircle">${sourceTypeIcon(src?.type || "", 18)}</div>
      <div class="row-card-body">
        <div class="row-title">${esc(src?.name || "Source")} &rarr; ${esc(dev?.name || "Device")}</div>
        <div class="row-sub">/${esc(m.targetSubDir || "Root")} · ${esc(structureLabel(m.folderStructure))} · ${esc(scopeSummary(m))}${esc(conversionSummary(m))}${!m.enabled ? " · Paused" : ""}</div>
      </div>
      <button type="button" class="btn-sm" data-action="sync-mapping" data-id="${esc(m.id)}" ${!st?.connected || !m.enabled ? "disabled" : ""}>Sync</button>
    </div>
  `;
}

export function bindRuleItemEvents(
  root: HTMLElement,
  mappings: SyncMapping[],
  onEdit: (m: SyncMapping) => void
): void {
  root.querySelectorAll<HTMLElement>('[data-action="edit-mapping"]').forEach((row) =>
    row.addEventListener("click", () => {
      const m = mappings.find((x) => x.id === row.dataset.id);
      if (m) onEdit(m);
    })
  );
  root.querySelectorAll<HTMLButtonElement>('[data-action="sync-mapping"]').forEach((btn) =>
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (btn.dataset.id) void SyncService.syncMapping(btn.dataset.id);
    })
  );
}
