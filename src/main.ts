import "./style.css";
import { events, SyncService, type AppState, type DeviceStatus, type Source, type SyncJob, type SyncMapping } from "./mygo";
import { applyFontSize, applyThemeMeta, esc, fmtSpeed, isActiveJob } from "./lib/format";
import { icons } from "./lib/icons";
import { notifyDevicePickers } from "./components/devicePicker";
import { openActivityDialog } from "./dialogs/activityDialog";
import { openAddDeviceDialog } from "./dialogs/addDeviceDialog";
import { openDeviceDialog } from "./dialogs/deviceDialog";
import { openJobDetailDialog, patchJobDetailModal } from "./dialogs/jobDetailDialog";
import { openMappingDialog } from "./dialogs/mappingDialog";
import { openOnboardingWizard } from "./dialogs/onboardingDialog";
import { openSourceDialog } from "./dialogs/sourceDialog";
import { bindOverviewEvents, patchOverviewProgress, renderOverview } from "./views/overview";
import { bindSourceEvents, renderSources } from "./views/sources";
import { bindDeviceEvents, renderDevices } from "./views/devices";
import { bindMappingEvents, renderMappings } from "./views/mappings";
import { bindSettingsEvents, patchUpdateSection, renderSettings } from "./views/settings";

type Tab = "overview" | "sources" | "devices" | "mappings" | "settings";

let currentTab: Tab = "overview";
let state: AppState | null = null;
let onboardingShownThisBoot = false;
let shellMounted = false;

const root = document.getElementById("app")!;

function hasOpenModal(): boolean {
  return document.querySelector("dialog[open]") !== null;
}

function mountShell(): void {
  if (shellMounted) return;
  shellMounted = true;

  root.innerHTML = `
    <div class="app-shell">
      <header class="titlebar">
        <button type="button" class="titlebar-brand" id="btn-brand-settings" title="Settings" aria-label="AudioSync — Settings">
          <span class="brand-circle" aria-hidden="true"></span>
          <span>AudioSync</span>
          <span class="titlebar-update-pill" id="titlebar-update-pill" hidden>Update</span>
        </button>
      </header>
      <main class="app-main">
        <div class="page-wrap">
          <div class="view-container" id="view-container"></div>
        </div>
      </main>
      <footer class="statusbar" id="statusbar">
        <button type="button" class="statusbar-info" id="statusbar-info" role="status" aria-live="polite" title="Activity &amp; logs"></button>
        <button type="button" class="btn-primary btn-sm statusbar-sync" id="btn-sync-toggle">
          ${icons.play(13)}<span>Sync now</span>
        </button>
      </footer>
    </div>
  `;

  root.querySelector("#btn-brand-settings")?.addEventListener("click", () => {
    currentTab = currentTab === "settings" ? "overview" : "settings";
    updateTopbarState();
    renderView(true);
  });

  root.querySelector("#btn-sync-toggle")?.addEventListener("click", () => {
    if ((state?.jobs || []).some(isActiveJob)) {
      void SyncService.cancelAll();
    } else {
      void SyncService.syncAll();
    }
  });

  root.querySelector("#statusbar-info")?.addEventListener("click", () => {
    if (state) openActivityDialog(state);
  });
}

function updateTopbarState(): void {
  const brandBtn = root.querySelector<HTMLButtonElement>("#btn-brand-settings");
  if (brandBtn) {
    const isSettings = currentTab === "settings";
    brandBtn.classList.toggle("active", isSettings);
    brandBtn.setAttribute("aria-pressed", String(isSettings));
    const hasUpdate = Boolean(state?.update?.updateAvailable || state?.update?.status === "ready");
    brandBtn.title = hasUpdate ? "Settings — Update available" : "Settings";
    const updatePill = brandBtn.querySelector<HTMLElement>("#titlebar-update-pill");
    if (updatePill) {
      updatePill.hidden = !hasUpdate;
    }
  }

  const activeJobs = (state?.jobs || []).filter(isActiveJob);
  const syncBtn = root.querySelector<HTMLButtonElement>("#btn-sync-toggle");
  if (syncBtn) {
    const isSyncing = activeJobs.length > 0;
    const connectedCount = (state?.statuses || []).filter((s) => s.connected).length;
    const mappingCount = state?.config.mappings.length ?? 0;
    const nextMode = isSyncing ? "stop" : "sync";

    syncBtn.disabled = !isSyncing && (connectedCount === 0 || mappingCount === 0);
    if (syncBtn.dataset.mode !== nextMode) {
      syncBtn.dataset.mode = nextMode;
      syncBtn.className = isSyncing ? "btn-danger btn-sm statusbar-sync" : "btn-primary btn-sm statusbar-sync";
      syncBtn.innerHTML = isSyncing
        ? `${icons.stop(13)}<span>Stop</span>`
        : `${icons.play(13)}<span>Sync now</span>`;
    }
  }

  updateStatusBar(activeJobs);
}

function updateStatusBar(activeJobs: SyncJob[]): void {
  const bar = root.querySelector<HTMLElement>("#statusbar-info");
  if (!bar || !state) return;

  let dot = "";
  let text = "";
  if (activeJobs.length > 0) {
    const done = activeJobs.reduce((n, j) => n + j.filesDone, 0);
    const total = activeJobs.reduce((n, j) => n + j.filesTotal, 0);
    const speed = activeJobs.reduce((n, j) => n + (j.speedBps || 0), 0);
    const who = activeJobs.length === 1 ? activeJobs[0]!.deviceName : `${activeJobs.length} devices`;
    dot = "live";
    text = `Syncing ${who} · ${done}/${total} files · ${fmtSpeed(speed)}`;
  } else {
    const online = state.statuses.filter((s) => s.connected).length;
    const rules = state.config.mappings.filter((m) => m.enabled).length;
    dot = online > 0 ? "online" : "";
    text = `${online} device${online === 1 ? "" : "s"} online · ${rules} active rule${rules === 1 ? "" : "s"}`;
  }

  const html = `<span class="status-dot ${dot}"></span><span class="statusbar-text">${esc(text)}</span>`;
  if (bar.innerHTML !== html) bar.innerHTML = html;
}

function launchOnboarding(): void {
  if (!state) return;
  openOnboardingWizard(state, refreshState);
}

function renderView(animate = false): void {
  if (!state) return;
  mountShell();
  updateTopbarState();

  const viewEl = root.querySelector<HTMLElement>("#view-container")!;
  if (animate) {
    viewEl.classList.remove("page-animate");
    void viewEl.offsetWidth;
    viewEl.classList.add("page-animate");
  } else {
    viewEl.classList.remove("page-animate");
  }

  switch (currentTab) {
    case "overview":
      viewEl.innerHTML = renderOverview(state);
      bindOverviewEvents(viewEl, state, {
        onLaunchOnboarding: launchOnboarding,
        onNavigate: (tab) => {
          currentTab = tab;
          updateTopbarState();
          renderView(true);
        },
        onOpenJob: (jobId: string) => openJobDetailDialog(jobId, () => state?.jobs || []),
        onEditSource: (src?: Source) => openSourceDialog(src, refreshState),
        onEditMapping: (m?: SyncMapping) => openMappingDialog(state!, m, refreshState),
        onEditDevice: (st: DeviceStatus) => openDeviceDialog(st, refreshState),
        onAddDevice: () => openAddDeviceDialog(state!, refreshState),
      });
      break;
    case "sources":
      viewEl.innerHTML = renderSources(state);
      bindSourceEvents(
        viewEl,
        state,
        (src?: Source) => openSourceDialog(src, refreshState)
      );
      break;
    case "devices":
      viewEl.innerHTML = renderDevices(state);
      bindDeviceEvents(
        viewEl,
        state,
        (st: DeviceStatus) => openDeviceDialog(st, refreshState),
        () => openAddDeviceDialog(state!, refreshState),
        refreshState
      );
      break;
    case "mappings":
      viewEl.innerHTML = renderMappings(state);
      bindMappingEvents(
        viewEl,
        state,
        (m?: SyncMapping) => openMappingDialog(state!, m, refreshState)
      );
      break;
    case "settings":
      viewEl.innerHTML = renderSettings(state);
      bindSettingsEvents(
        viewEl,
        state,
        (saved) => {
          if (state) {
            state.config.settings = saved;
          }
        },
        launchOnboarding
      );
      break;
  }

  viewEl.querySelectorAll<HTMLButtonElement>('[data-action="go-back"]').forEach((btn) =>
    btn.addEventListener("click", () => {
      currentTab = "overview";
      updateTopbarState();
      renderView(true);
    })
  );
}

async function refreshState(): Promise<void> {
  state = await SyncService.getState();
  applyThemeMeta(state.config.settings.theme);
  applyFontSize(state.config.settings.fontSize);
  renderView(false);

  if (
    !onboardingShownThisBoot &&
    !state.config.settings.onboardingCompleted &&
    state.config.sources.length === 0 &&
    state.config.devices.length === 0
  ) {
    onboardingShownThisBoot = true;
    openOnboardingWizard(state, refreshState);
  }
}

function jobStatusSignature(jobs: SyncJob[]): string {
  return jobs
    .filter(isActiveJob)
    .map((j) => `${j.id}:${j.status}`)
    .join("|");
}

events.devicesUpdated.on((payload) => {
  if (!state) return;
  state.statuses = payload.statuses;
  state.detected = payload.detected;
  updateTopbarState();
  notifyDevicePickers(state);
  if (!hasOpenModal() && (currentTab === "overview" || currentTab === "devices" || currentTab === "mappings")) {
    renderView(false);
  }
});

events.syncProgress.on((jobs) => {
  if (!state) return;
  const prevSig = jobStatusSignature(state.jobs);
  const nextSig = jobStatusSignature(jobs);
  state.jobs = jobs;
  updateTopbarState();

  patchJobDetailModal(jobs);

  if (currentTab === "overview") {
    if (prevSig !== nextSig && !hasOpenModal()) {
      renderView(false);
    } else {
      const viewEl = root.querySelector<HTMLElement>("#view-container");
      if (viewEl) patchOverviewProgress(viewEl, jobs);
    }
  }
});

events.syncLog.on((entry) => {
  if (!state) return;
  state.logs = [...state.logs.slice(-199), entry];
});

events.updateStatus.on((upd) => {
  if (!state) return;
  state.update = upd;
  updateTopbarState();
  if (currentTab === "settings") {
    const viewEl = root.querySelector<HTMLElement>("#view-container");
    if (viewEl) patchUpdateSection(viewEl, upd);
  }
});

void refreshState();
