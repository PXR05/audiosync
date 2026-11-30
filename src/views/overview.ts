import { SyncService, type AppState, type DeviceStatus, type SyncJob, type SyncMapping } from "../mygo";
import { esc, fmtSpeed, isActiveJob, jobProgressPct } from "../lib/format";
import { icons } from "../lib/icons";
import {
  bindDeviceItemEvents,
  bindRuleItemEvents,
  renderDeviceItem,
  renderEmptyCard,
  renderProgressBar,
  renderRuleItem,
} from "../lib/ui";

export interface OverviewHandlers {
  onLaunchOnboarding: () => void;
  onNavigate: (tab: "sources" | "devices" | "mappings") => void;
  onOpenJob: (jobId: string) => void;
  onEditMapping: (mapping?: SyncMapping) => void;
  onEditDevice: (st: DeviceStatus) => void;
  onAddDevice: () => void;
}

export function renderOverview(state: AppState): string {
  const { config, statuses, jobs } = state;
  const connected = statuses.filter((s) => s.connected);
  const activeJobs = jobs.filter(isActiveJob);
  const needsSetup = config.sources.length === 0 || config.devices.length === 0 || config.mappings.length === 0;
  const canCreateRule = config.sources.length > 0 && config.devices.length > 0;

  const lookups = {
    sourceById: new Map(config.sources.map((s) => [s.id, s])),
    deviceById: new Map(config.devices.map((d) => [d.id, d])),
    statusById: new Map(statuses.map((s) => [s.device.id, s])),
  };

  const heroTitle =
    activeJobs.length > 0
      ? `Syncing ${activeJobs.length} device${activeJobs.length > 1 ? "s" : ""}`
      : needsSetup
        ? "Welcome to AudioSync"
        : connected.length > 0
          ? "Ready to sync"
          : "All caught up";

  const enabledRules = config.mappings.filter((m) => m.enabled).length;
  const heroSub =
    activeJobs.length > 0
      ? "Transferring music atomically in the background."
      : `${connected.length} device${connected.length === 1 ? "" : "s"} online · ${enabledRules} active rule${enabledRules === 1 ? "" : "s"}`;

  const statusPillClass = activeJobs.length > 0 ? "live" : connected.length > 0 ? "ok" : "";
  const statusDotClass = activeJobs.length > 0 ? "live" : connected.length > 0 ? "online" : "";
  const statusPillText =
    activeJobs.length > 0 ? "Syncing" : connected.length > 0 ? "Online" : "Idle";

  return `
    <div class="bento-grid">
      <div class="bento-card fill bento-span-8">
        <div class="bento-card-head">
          <span class="pill ${statusPillClass}">
            <span class="status-dot ${statusDotClass}"></span>
            <span>${statusPillText}</span>
          </span>
        </div>
        <div class="bento-hero-body">
          <div style="min-width:0">
            <h1 class="page-title">${heroTitle}</h1>
            <p class="page-sub">${heroSub}</p>
          </div>
          <div style="flex-shrink:0">
            ${
              activeJobs.length > 0
                ? `<button type="button" class="btn-danger" data-action="cancel-all">${icons.stop(15)}<span>Stop</span></button>`
                : `<button type="button" class="btn-primary" data-action="sync-all" ${connected.length === 0 || config.mappings.length === 0 ? "disabled" : ""}>${icons.play(14)}<span>Sync now</span></button>`
            }
          </div>
        </div>
      </div>

      <div class="bento-card bento-span-4">
        <div class="bento-card-head">
          <span class="bento-card-title">Library</span>
        </div>
        <div class="bento-stat-list">
          <div class="bento-stat-row" data-action="nav-tab" data-target="sources">
            <span class="bento-stat-label">${icons.sources(18)}<span>Sources</span></span>
            <span class="bento-stat-value">${config.sources.length}</span>
          </div>
          <div class="bento-stat-row" data-action="nav-tab" data-target="devices">
            <span class="bento-stat-label">${icons.devices(18)}<span>Devices online</span></span>
            <span class="bento-stat-value">${connected.length}/${statuses.length}</span>
          </div>
          <div class="bento-stat-row" data-action="nav-tab" data-target="mappings">
            <span class="bento-stat-label">${icons.mappings(18)}<span>Active rules</span></span>
            <span class="bento-stat-value">${enabledRules}/${config.mappings.length}</span>
          </div>
        </div>
      </div>

      ${
        needsSetup
          ? `
            <div class="bento-card clickable bento-span-12" data-action="launch-onboarding">
              <div class="row-between" style="padding:4px 6px;gap:14px">
                <div style="display:flex;align-items:center;gap:14px;min-width:0">
                  <div class="squircle inverted">${icons.sparkles(19)}</div>
                  <div class="row-card-body">
                    <div class="row-title" style="font-size:1.04rem">Finish setting up AudioSync</div>
                    <div class="row-sub" style="font-size:0.9rem">Connect a music source, pick a device, and choose what to sync.</div>
                  </div>
                </div>
                <span class="btn-primary btn-sm" style="border-radius:999px;padding:0.45rem 0.95rem;flex-shrink:0">Start guide</span>
              </div>
            </div>
          `
          : ""
      }

      ${
        activeJobs.length > 0
          ? `
            <div class="bento-card bento-span-12">
              <div class="bento-card-head">
                <span class="bento-card-title">In progress</span>
                <span class="pill live">${activeJobs.length} active</span>
              </div>
              <div class="stack-sm">${activeJobs.map(renderActiveJob).join("")}</div>
            </div>
          `
          : ""
      }

      <div class="bento-card bento-span-5">
        <div class="bento-card-head">
          <span class="bento-card-title">Connected devices</span>
          <div class="row-actions">
            <span class="pill ${connected.length > 0 ? "ok" : ""}">${connected.length} online</span>
            <button type="button" class="btn-ghost btn-sm" data-action="add-device" title="Add target device" aria-label="Add target device" style="padding:0.3rem">
              ${icons.plus(16)}
            </button>
          </div>
        </div>
        ${
          connected.length === 0
            ? renderEmptyCard({
                icon: icons.devices(19),
                message: "No registered devices plugged in right now.",
                inset: true,
              })
            : `<div class="stack-sm">
                ${connected
                  .map((s) =>
                    renderDeviceItem(
                      s,
                      config.mappings.filter((m) => m.deviceId === s.device.id && m.enabled).length,
                      "bento"
                    )
                  )
                  .join("")}
              </div>`
        }
      </div>

      <div class="bento-card bento-span-7">
        <div class="bento-card-head">
          <span class="bento-card-title">Sync rules</span>
          <div class="row-actions">
            ${config.mappings.length > 5 ? `<button type="button" class="btn-ghost btn-sm" data-action="nav-tab" data-target="mappings">See all</button>` : ""}
            <button type="button" class="btn-ghost btn-sm" data-action="add-mapping" title="New rule" aria-label="New rule" ${!canCreateRule ? "disabled" : ""} style="padding:0.3rem">
              ${icons.plus(16)}
            </button>
          </div>
        </div>
        ${
          config.mappings.length === 0
            ? renderEmptyCard({
                icon: icons.mappings(19),
                message: canCreateRule
                  ? "No sync rules yet. Create one to link a source and device."
                  : "Add a source and a device first to create sync rules.",
                actionHtml: canCreateRule
                  ? `<button type="button" class="btn-primary btn-sm" data-action="add-mapping">New rule</button>`
                  : undefined,
                inset: true,
              })
            : `<div class="stack-sm">
                ${config.mappings
                  .slice(0, 5)
                  .map((m) => renderRuleItem(m, lookups, "bento"))
                  .join("")}
              </div>`
        }
      </div>
    </div>
  `;
}

function jobSubtitle(j: SyncJob): string {
  const n = j.activeTransfers?.length || 0;
  const activePart = n > 0 ? `${n} active · ` : `${j.status} · `;
  return `${activePart}${j.filesDone}/${j.filesTotal} files · ${fmtSpeed(j.speedBps)}`;
}

function renderActiveJob(j: SyncJob): string {
  const pct = jobProgressPct(j);
  const n = j.activeTransfers?.length || 0;

  return `
    <div class="inset-card clickable" data-job-card="${esc(j.id)}" data-action="open-job" data-id="${esc(j.id)}" style="gap:10px">
      <div class="row-between">
        <div style="display:flex;align-items:center;gap:10px;min-width:0">
          <span class="status-dot live"></span>
          <div style="min-width:0">
            <div class="row-title" style="font-size:1.04rem">${esc(j.deviceName)}</div>
            <div class="row-sub" data-job-sub>${esc(jobSubtitle(j))}</div>
          </div>
        </div>
        <div class="row-actions">
          <span class="pill live" data-job-count>${n > 0 ? `${n} concurrent` : esc(j.status)}</span>
          <button type="button" class="btn-sm btn-danger" data-action="cancel-job" data-id="${esc(j.id)}">Cancel</button>
        </div>
      </div>
      ${renderProgressBar(pct, "live", "data-job-fill")}
      <div class="row-sub" style="font-size:0.82rem">Click to view all active transfers</div>
    </div>
  `;
}

export function patchOverviewProgress(root: HTMLElement, jobs: SyncJob[]): void {
  for (const j of jobs) {
    const card = root.querySelector<HTMLElement>(`[data-job-card="${CSS.escape(j.id)}"]`);
    if (!card) continue;
    const sub = card.querySelector<HTMLElement>("[data-job-sub]");
    const count = card.querySelector<HTMLElement>("[data-job-count]");
    const fill = card.querySelector<HTMLElement>("[data-job-fill]");
    if (sub) sub.textContent = jobSubtitle(j);
    const n = j.activeTransfers?.length || 0;
    if (count) count.textContent = n > 0 ? `${n} concurrent` : j.status;
    if (fill) fill.style.width = `${jobProgressPct(j)}%`;
  }
}

export function bindOverviewEvents(
  root: HTMLElement,
  state: AppState,
  handlers: OverviewHandlers
): void {
  root.querySelector('[data-action="launch-onboarding"]')?.addEventListener("click", handlers.onLaunchOnboarding);
  root.querySelector('[data-action="add-device"]')?.addEventListener("click", handlers.onAddDevice);
  root.querySelectorAll<HTMLElement>('[data-action="nav-tab"]').forEach((el) =>
    el.addEventListener("click", () => {
      const target = el.dataset.target as "sources" | "devices" | "mappings" | undefined;
      if (target) handlers.onNavigate(target);
    })
  );
  root.querySelector('[data-action="sync-all"]')?.addEventListener("click", () => void SyncService.syncAll());
  root.querySelector('[data-action="cancel-all"]')?.addEventListener("click", () => void SyncService.cancelAll());
  root.querySelectorAll<HTMLElement>('[data-action="open-job"]').forEach((card) =>
    card.addEventListener("click", () => {
      if (card.dataset.id) handlers.onOpenJob(card.dataset.id);
    })
  );
  root.querySelectorAll<HTMLButtonElement>('[data-action="cancel-job"]').forEach((btn) =>
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (btn.dataset.id) void SyncService.cancelJob(btn.dataset.id);
    })
  );
  bindDeviceItemEvents(root, state.statuses, handlers.onEditDevice);
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-mapping"]').forEach((btn) =>
    btn.addEventListener("click", () => handlers.onEditMapping(undefined))
  );
  bindRuleItemEvents(root, state.config.mappings, handlers.onEditMapping);
}
