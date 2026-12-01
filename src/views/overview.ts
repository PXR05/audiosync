import { SyncService, type AppState, type DeviceStatus, type Source, type SyncJob, type SyncMapping } from "../mygo";
import { esc, fmtSpeed, isActiveJob, jobProgressPct } from "../lib/format";
import { icons } from "../lib/icons";
import {
  bindDeviceItemEvents,
  bindRuleItemEvents,
  bindSourceItemEvents,
  renderDeviceItem,
  renderEmptyCard,
  renderProgressBar,
  renderRuleItem,
  renderSourceItem,
} from "../lib/ui";

export interface OverviewHandlers {
  onLaunchOnboarding: () => void;
  onNavigate: (tab: "sources" | "devices" | "mappings") => void;
  onOpenJob: (jobId: string) => void;
  onEditSource: (source?: Source) => void;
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
  const enabledRules = config.mappings.filter((m) => m.enabled).length;

  const lookups = {
    sourceById: new Map(config.sources.map((s) => [s.id, s])),
    deviceById: new Map(config.devices.map((d) => [d.id, d])),
    statusById: new Map(statuses.map((s) => [s.device.id, s])),
  };

  return `
    <div class="workspace-shell">
      <h1 class="visually-hidden">AudioSync</h1>
      ${
        needsSetup
          ? `
            <div class="workspace-banner clickable" data-action="launch-onboarding">
              <div class="workspace-banner-inner">
                <div style="display:flex;align-items:center;gap:14px;min-width:0;padding:10px 0">
                  <div class="squircle inverted">${icons.sparkles(18)}</div>
                  <div class="row-card-body">
                    <div class="row-title">Finish setting up AudioSync</div>
                    <div class="row-sub">Connect a music source, pick a device, and choose what to sync.</div>
                  </div>
                </div>
                <span class="btn-primary workspace-banner-cta">Start guide</span>
              </div>
            </div>
          `
          : ""
      }

      ${
        activeJobs.length > 0
          ? `
            <div class="workspace-banner">
              <div class="jobs-strip-head">
                <span class="section-label">In progress</span>
                <span class="pill live">${activeJobs.length} active</span>
              </div>
              <div class="jobs-strip-grid">
                ${activeJobs.map(renderActiveJob).join("")}
              </div>
            </div>
          `
          : ""
      }

      <div class="sharp-grid">
        <section class="grid-pane pane-sources">
          <div class="pane-head">
            <h2 class="pane-heading">
              <button type="button" class="pane-title-btn" data-action="nav-tab" data-target="sources">
                <span>Sources</span>
                <span class="pane-count">${config.sources.length}</span>
                <span class="pane-title-arrow">${icons.arrowRight(14)}</span>
              </button>
            </h2>
            <button type="button" class="btn-ghost btn-icon-sm" data-action="add-source" title="Add source" aria-label="Add source">
              ${icons.plus(16)}
            </button>
          </div>
          <div class="pane-body">
            ${
              config.sources.length === 0
                ? renderEmptyCard({
                    icon: icons.sources(20),
                    message: "No music sources yet. Add a server, SMB share, or local folder.",
                    actionHtml: `<button type="button" class="btn-primary btn-sm" data-action="add-source">Add source</button>`,
                    pane: true,
                  })
                : `<div class="grid-list">
                    ${config.sources.map((s, i) => renderSourceItem(s, "grid", i + 1)).join("")}
                  </div>`
            }
          </div>
        </section>

        <section class="grid-pane pane-devices">
          <div class="pane-head">
            <h2 class="pane-heading">
              <button type="button" class="pane-title-btn" data-action="nav-tab" data-target="devices">
                <span>Connected devices</span>
                <span class="pane-count">${connected.length}/${statuses.length}</span>
                <span class="pane-title-arrow">${icons.arrowRight(14)}</span>
              </button>
            </h2>
            <button type="button" class="btn-ghost btn-icon-sm" data-action="add-device" title="Add target device" aria-label="Add target device">
              ${icons.plus(16)}
            </button>
          </div>
          <div class="pane-body">
            ${
              connected.length === 0
                ? renderEmptyCard({
                    icon: icons.devices(20),
                    message: "No devices plugged in right now.",
                    pane: true,
                  })
                : `<div class="grid-list">
                    ${connected
                      .map((s, i) =>
                        renderDeviceItem(
                          s,
                          config.mappings.filter((m) => m.deviceId === s.device.id && m.enabled).length,
                          "grid",
                          i + 1
                        )
                      )
                      .join("")}
                  </div>`
            }
          </div>
        </section>

        <section class="grid-pane pane-rules">
          <div class="pane-head">
            <h2 class="pane-heading">
              <button type="button" class="pane-title-btn" data-action="nav-tab" data-target="mappings">
                <span>Sync rules</span>
                <span class="pane-count">${enabledRules}/${config.mappings.length}</span>
                <span class="pane-title-arrow">${icons.arrowRight(14)}</span>
              </button>
            </h2>
            <button type="button" class="btn-ghost btn-icon-sm" data-action="add-mapping" title="New rule" aria-label="New rule" ${!canCreateRule ? "disabled" : ""}>
              ${icons.plus(16)}
            </button>
          </div>
          <div class="pane-body">
            ${
              config.mappings.length === 0
                ? renderEmptyCard({
                    icon: icons.mappings(20),
                    message: canCreateRule
                      ? "No rules yet. Create one to link a source and device."
                      : "Add a source and a device first to create sync rules.",
                    actionHtml: canCreateRule
                      ? `<button type="button" class="btn-primary btn-sm" data-action="add-mapping">New rule</button>`
                      : undefined,
                    pane: true,
                  })
                : `<div class="grid-list">
                    ${config.mappings.map((m, i) => renderRuleItem(m, lookups, "grid", i + 1)).join("")}
                  </div>`
            }
          </div>
        </section>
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

  return `
    <div class="job-cell" data-job-card="${esc(j.id)}" data-action="open-job" data-id="${esc(j.id)}">
      <div class="row-between">
        <div style="display:flex;align-items:center;gap:10px;min-width:0">
          <span class="status-dot live"></span>
          <div style="min-width:0">
            <div class="row-title">${esc(j.deviceName)}</div>
            <div class="row-sub" data-job-sub>${esc(jobSubtitle(j))}</div>
          </div>
        </div>
        <button type="button" class="btn-sm btn-danger" data-action="cancel-job" data-id="${esc(j.id)}">Cancel</button>
      </div>
      ${renderProgressBar(pct, "live", "data-job-fill")}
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
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-source"]').forEach((btn) =>
    btn.addEventListener("click", () => handlers.onEditSource(undefined))
  );
  root.querySelector('[data-action="add-device"]')?.addEventListener("click", handlers.onAddDevice);
  root.querySelectorAll<HTMLElement>('[data-action="nav-tab"]').forEach((el) =>
    el.addEventListener("click", () => {
      const target = el.dataset.target as "sources" | "devices" | "mappings" | undefined;
      if (target) handlers.onNavigate(target);
    })
  );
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
  bindSourceItemEvents(root, state.config.sources, handlers.onEditSource);
  bindDeviceItemEvents(root, state.statuses, handlers.onEditDevice);
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-mapping"]').forEach((btn) =>
    btn.addEventListener("click", () => handlers.onEditMapping(undefined))
  );
  bindRuleItemEvents(root, state.config.mappings, handlers.onEditMapping);
}
