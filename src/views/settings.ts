import { SyncService, type AppSettings, type AppState, type UpdateState } from "../mygo";
import { applyFontSize, applyThemeMeta, esc, fmtBytes, fmtRelative } from "../lib/format";
import { icons } from "../lib/icons";
import { renderPageHead, renderProgressBar, renderSwitchRow } from "../lib/ui";

const DEFAULT_REPO_URL = "https://github.com/PXR05/audiosync";
const DEFAULT_RELEASES_URL = "https://github.com/PXR05/audiosync/releases";

function defaultUpdateState(): UpdateState {
  return {
    currentVersion: "0.1.0",
    status: "idle",
    updateAvailable: false,
    canAutoInstall: false,
    repoUrl: DEFAULT_REPO_URL,
    releasesUrl: DEFAULT_RELEASES_URL,
  };
}

function updatePill(u: UpdateState): { label: string; cls: string } {
  switch (u.status) {
    case "checking":
      return { label: "Checking...", cls: "pill accent" };
    case "available":
      return { label: `v${esc(u.latestVersion || "")} available`, cls: "pill live" };
    case "downloading":
      return { label: `Downloading ${u.progressPct ?? 0}%`, cls: "pill live" };
    case "ready":
      return { label: "Ready to restart", cls: "pill ok" };
    case "up-to-date":
      return { label: "Up to date", cls: "pill ok" };
    case "error":
      return { label: "Check failed", cls: "pill danger" };
    default:
      return { label: "Not checked", cls: "pill" };
  }
}

function updateStatusText(u: UpdateState): string {
  const checked = u.checkedAt ? ` · Last checked ${fmtRelative(u.checkedAt)}` : "";
  switch (u.status) {
    case "checking":
      return "Checking GitHub Releases for a newer version...";
    case "available":
      return u.canAutoInstall
        ? `AudioSync v${esc(u.latestVersion || "")} is ready to download and install.`
        : `AudioSync v${esc(u.latestVersion || "")} is available on GitHub Releases.`;
    case "downloading":
      return `Downloading AudioSync v${esc(u.latestVersion || "")}...`;
    case "ready":
      return `AudioSync v${esc(u.latestVersion || "")} is installed. Restart to finish updating.`;
    case "up-to-date":
      return `You are running the latest version${checked}.`;
    case "error":
      return `Could not check for updates${checked}.`;
    default:
      return "Check GitHub Releases for newer versions.";
  }
}

export function renderUpdateStatusBlock(update?: UpdateState): string {
  const u = update ?? defaultUpdateState();
  const pill = updatePill(u);
  const current = esc(u.currentVersion || "0.1.0");
  const latest = esc(u.latestVersion || "");
  const releaseHref = u.releaseUrl || u.releasesUrl || DEFAULT_RELEASES_URL;

  let actionsHtml = "";
  switch (u.status) {
    case "checking":
      actionsHtml = `<button type="button" class="btn-sm" disabled>${icons.refresh(14)}<span>Checking...</span></button>`;
      break;
    case "downloading":
      actionsHtml = `<button type="button" class="btn-sm" disabled>${icons.download(14)}<span>Downloading...</span></button>`;
      break;
    case "ready":
      actionsHtml = `<button type="button" class="btn-primary btn-sm" data-action="relaunch-app">${icons.refresh(14)}<span>Restart to update</span></button>`;
      break;
    case "available":
      actionsHtml = `
        <div class="row-actions">
          <button type="button" class="btn-sm" data-action="check-updates">${icons.refresh(14)}<span>Check again</span></button>
          ${
            u.canAutoInstall
              ? `<button type="button" class="btn-primary btn-sm" data-action="install-update">${icons.download(14)}<span>Install v${latest}</span></button>`
              : `<button type="button" class="btn-primary btn-sm" data-action="download-update">${icons.download(14)}<span>Download v${latest}</span></button>`
          }
        </div>
      `;
      break;
    default:
      actionsHtml = `<button type="button" class="btn-sm" data-action="check-updates">${icons.refresh(14)}<span>Check for updates</span></button>`;
      break;
  }

  let extraHtml = "";
  if (u.status === "downloading") {
    const pct = Math.min(100, Math.max(0, u.progressPct ?? 0));
    const progressLabel =
      u.totalBytes && u.totalBytes > 0
        ? `${fmtBytes(u.downloadedBytes)} / ${fmtBytes(u.totalBytes)} (${pct}%)`
        : `${pct}%`;
    extraHtml = `
      <div class="update-progress-wrap">
        <div role="progressbar" aria-label="Update download progress" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${pct}">
          ${renderProgressBar(pct, "live")}
        </div>
        <div class="row-sub mono">${esc(progressLabel)}</div>
      </div>
    `;
  } else if ((u.status === "available" || u.status === "ready") && (u.releaseNotes || u.assetName || u.publishedAt)) {
    const published = u.publishedAt ? new Date(u.publishedAt).toLocaleDateString() : "";
    const metaParts = [published, !u.canAutoInstall && u.assetName ? u.assetName : ""].filter(Boolean);
    extraHtml = `
      <div class="inset-card update-notes-card">
        <div class="row-between">
          <div class="row-card-body">
            <div class="row-title">Release v${latest}</div>
            ${metaParts.length > 0 ? `<div class="row-sub">${esc(metaParts.join(" · "))}</div>` : ""}
          </div>
          <a class="btn-sm btn-link" href="${esc(releaseHref)}" target="_blank" rel="noopener noreferrer" data-open-url="${esc(releaseHref)}">
            <span>View release notes</span>
            ${icons.externalLink(14)}
          </a>
        </div>
        ${u.releaseNotes ? `<pre class="update-notes">${esc(u.releaseNotes)}</pre>` : ""}
      </div>
    `;
  } else if (u.status === "error" && u.error) {
    extraHtml = `<div class="test-banner err" role="alert" style="margin-top:8px">${esc(u.error)}</div>`;
  }

  return `
    <div class="version-meta-row">
      <div class="switch-label">
        <div class="version-badges">
          <span class="switch-title">AudioSync</span>
          <span class="pill accent mono">v${current}</span>
          <span class="${pill.cls}">${pill.label}</span>
        </div>
        <span class="switch-desc" aria-live="polite">${updateStatusText(u)}</span>
      </div>
      ${actionsHtml}
    </div>
    ${extraHtml}
  `;
}

export function patchUpdateSection(root: HTMLElement, update: UpdateState): void {
  const block = root.querySelector<HTMLElement>("#update-status-block");
  if (!block) return;
  block.innerHTML = renderUpdateStatusBlock(update);
}

export function renderSettings(state: AppState): string {
  const st = state.config.settings;
  const upd = state.update ?? defaultUpdateState();
  const repoUrl = upd.repoUrl || DEFAULT_REPO_URL;
  const releasesUrl = upd.releasesUrl || DEFAULT_RELEASES_URL;
  const sysDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  const fontSize = st.fontSize || "medium";

  return `
    ${renderPageHead({
      title: "Settings",
      actionsHtml: `
        <div class="row-actions">
          <button type="button" class="btn-sm" data-action="launch-onboarding">Setup guide</button>
          <button type="button" class="btn-sm" data-action="open-config-dir">Config folder</button>
        </div>
      `,
    })}

    <div class="subview-body">
      <form id="settings-form" class="settings-layout">
        <div class="settings-grid">
          <div class="settings-cell">
            <div class="section-label">Startup &amp; tray</div>
            <div>
              ${renderSwitchRow({
                name: "openAtLogin",
                title: "Launch at login",
                desc: "Start AudioSync automatically when you sign in.",
                checked: st.openAtLogin,
              })}
              ${renderSwitchRow({
                name: "startMinimized",
                title: "Start minimized to tray",
                desc: "Keep the window hidden on launch.",
                checked: st.startMinimized,
              })}
              ${renderSwitchRow({
                name: "minimizeToTray",
                title: "Minimize to tray on close",
                desc: "Closing the window keeps AudioSync running in the tray.",
                checked: st.minimizeToTray,
              })}
            </div>
          </div>

          <div class="settings-cell">
            <div class="section-label">Sync &amp; performance</div>
            <div>
              ${renderSwitchRow({
                name: "autoSyncOnAttach",
                title: "Auto-sync on device attach",
                desc: "Sync automatically when a registered drive is plugged in.",
                checked: st.autoSyncOnAttach,
              })}
              ${renderSwitchRow({
                name: "notifications",
                title: "Desktop notifications",
                desc: "Notify when background syncs finish or fail.",
                checked: st.notifications,
              })}
              <div class="switch-row" style="cursor:default">
                <div class="switch-label">
                  <span class="switch-title">Attach delay (seconds)</span>
                  <span class="switch-desc">Wait briefly after plug-in before syncing.</span>
                </div>
                <input type="number" name="autoSyncDebounceSec" min="0" max="30" value="${st.autoSyncDebounceSec}" style="width:84px" />
              </div>
              <div class="switch-row" style="cursor:default">
                <div class="switch-label">
                  <span class="switch-title">Concurrent streams</span>
                  <span class="switch-desc">Parallel file transfers per device (1–16).</span>
                </div>
                <input type="number" name="concurrency" min="1" max="16" value="${st.concurrency}" style="width:84px" />
              </div>
            </div>
          </div>

          <div class="settings-cell full">
            <div class="section-label">Appearance &amp; formats</div>
            <div>
              <div class="switch-row" style="cursor:default">
                <div class="switch-label">
                  <span class="switch-title">Theme</span>
                  <span class="switch-desc">Match system or pick light / dark.</span>
                </div>
                <div class="segmented" role="group" aria-label="Theme">
                  <button type="button" data-theme-choice="system" class="${st.theme === "system" ? "active" : ""}">System (${sysDark ? "Dark" : "Light"})</button>
                  <button type="button" data-theme-choice="light" class="${st.theme === "light" ? "active" : ""}">Light</button>
                  <button type="button" data-theme-choice="dark" class="${st.theme === "dark" ? "active" : ""}">Dark</button>
                </div>
                <input type="hidden" name="theme" value="${esc(st.theme)}" />
              </div>
              <div class="switch-row" style="cursor:default">
                <div class="switch-label">
                  <span class="switch-title">Text size</span>
                  <span class="switch-desc">Scale interface text across the app.</span>
                </div>
                <div class="segmented" role="group" aria-label="Text size">
                  <button type="button" data-font-choice="small" class="${fontSize === "small" ? "active" : ""}">Small</button>
                  <button type="button" data-font-choice="medium" class="${fontSize === "medium" ? "active" : ""}">Default</button>
                  <button type="button" data-font-choice="large" class="${fontSize === "large" ? "active" : ""}">Large</button>
                  <button type="button" data-font-choice="xlarge" class="${fontSize === "xlarge" ? "active" : ""}">XL</button>
                </div>
                <input type="hidden" name="fontSize" value="${esc(fontSize)}" />
              </div>
            </div>
            <div class="field" style="margin-top:4px">
              <label for="audio-exts">Audio extensions</label>
              <input id="audio-exts" type="text" name="audioExtensions" value="${esc(st.audioExtensions.join(", "))}" required />
            </div>
          </div>

          <div class="settings-cell full">
            <h2 class="section-label">Version &amp; updates</h2>
            <div id="update-status-block">
              ${renderUpdateStatusBlock(upd)}
            </div>
            <div>
              ${renderSwitchRow({
                name: "autoCheckUpdates",
                title: "Check for updates automatically",
                desc: "Check GitHub Releases shortly after AudioSync starts.",
                checked: st.autoCheckUpdates,
              })}
              ${renderSwitchRow({
                name: "includePrereleases",
                title: "Include pre-releases",
                desc: "Offer beta and release candidate builds when checking for updates.",
                checked: st.includePrereleases,
              })}
            </div>
            <div class="version-links">
              <div class="switch-label">
                <span class="switch-title">Project links</span>
                <span class="switch-desc">Source code, issue tracker, and release downloads on GitHub.</span>
              </div>
              <div class="row-actions">
                <a class="btn-sm btn-link" href="${esc(repoUrl)}" target="_blank" rel="noopener noreferrer" data-open-url="${esc(repoUrl)}">
                  ${icons.github(15)}<span>GitHub</span>${icons.externalLink(14)}
                </a>
                <a class="btn-sm btn-link" href="${esc(releasesUrl)}" target="_blank" rel="noopener noreferrer" data-open-url="${esc(releasesUrl)}">
                  ${icons.tag(15)}<span>Releases</span>${icons.externalLink(14)}
                </a>
              </div>
            </div>
          </div>
        </div>
      </form>
    </div>
  `;
}

export function bindSettingsEvents(
  root: HTMLElement,
  state: AppState,
  onSaved: (settings: AppSettings) => void,
  onLaunchOnboarding: () => void
): void {
  root.querySelector('[data-action="launch-onboarding"]')?.addEventListener("click", onLaunchOnboarding);
  root.querySelector('[data-action="open-config-dir"]')?.addEventListener("click", () => {
    void SyncService.openConfigDir();
  });

  const form = root.querySelector<HTMLFormElement>("#settings-form");
  if (!form) return;

  form.addEventListener("click", (e) => {
    const target = e.target as HTMLElement | null;
    const link = target?.closest<HTMLAnchorElement>("[data-open-url]");
    if (link) {
      e.preventDefault();
      const url = link.dataset.openUrl || link.href;
      if (url) void SyncService.openExternalURL(url);
      return;
    }

    const actionEl = target?.closest<HTMLElement>("#update-status-block [data-action]");
    if (!actionEl) return;
    switch (actionEl.dataset.action) {
      case "check-updates":
        void SyncService.checkForUpdates().catch(() => {});
        break;
      case "install-update":
        void SyncService.installUpdate().catch(() => {});
        break;
      case "download-update": {
        const u = state.update;
        const url = u?.downloadUrl || u?.releaseUrl || u?.releasesUrl || DEFAULT_RELEASES_URL;
        void SyncService.openExternalURL(url);
        break;
      }
      case "relaunch-app":
        void SyncService.relaunchApp();
        break;
    }
  });

  const themeInput = form.querySelector<HTMLInputElement>('input[name="theme"]');
  const fontInput = form.querySelector<HTMLInputElement>('input[name="fontSize"]');
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  let saveSeq = 0;

  const clampInt = (raw: string, min: number, max: number, fallback: number): number => {
    const n = Number(raw);
    if (!Number.isFinite(n)) return fallback;
    return Math.min(max, Math.max(min, Math.round(n)));
  };

  const persistSettings = async () => {
    clearTimeout(saveTimer);
    const fd = new FormData(form);
    const exts = String(fd.get("audioExtensions") || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    if (exts.length === 0) return;

    const rawDebounce = String(fd.get("autoSyncDebounceSec") ?? "").trim();
    const rawConcurrency = String(fd.get("concurrency") ?? "").trim();

    const next: AppSettings = {
      ...state.config.settings,
      openAtLogin: form.querySelector<HTMLInputElement>('[name="openAtLogin"]')?.checked ?? false,
      startMinimized: form.querySelector<HTMLInputElement>('[name="startMinimized"]')?.checked ?? false,
      minimizeToTray: form.querySelector<HTMLInputElement>('[name="minimizeToTray"]')?.checked ?? true,
      autoSyncOnAttach: form.querySelector<HTMLInputElement>('[name="autoSyncOnAttach"]')?.checked ?? true,
      autoSyncDebounceSec: rawDebounce ? clampInt(rawDebounce, 0, 30, state.config.settings.autoSyncDebounceSec) : state.config.settings.autoSyncDebounceSec,
      notifications: form.querySelector<HTMLInputElement>('[name="notifications"]')?.checked ?? true,
      concurrency: rawConcurrency ? clampInt(rawConcurrency, 1, 16, state.config.settings.concurrency) : state.config.settings.concurrency,
      theme: String(fd.get("theme") || "system"),
      fontSize: String(fd.get("fontSize") || "medium"),
      autoCheckUpdates: form.querySelector<HTMLInputElement>('[name="autoCheckUpdates"]')?.checked ?? true,
      includePrereleases: form.querySelector<HTMLInputElement>('[name="includePrereleases"]')?.checked ?? false,
      audioExtensions: exts,
    };

    const seq = ++saveSeq;
    const saved = await SyncService.updateSettings(next);
    if (seq !== saveSeq) return;
    applyThemeMeta(saved.theme);
    applyFontSize(saved.fontSize);
    onSaved(saved);
  };

  const scheduleSave = (delayMs = 350) => {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      void persistSettings();
    }, delayMs);
  };

  const bindChoice = (attr: string, input: HTMLInputElement | null, apply: (v: string) => void) => {
    form.querySelectorAll<HTMLButtonElement>(`[${attr}]`).forEach((btn) =>
      btn.addEventListener("click", () => {
        const val = btn.getAttribute(attr) || "";
        if (input) input.value = val;
        form.querySelectorAll(`[${attr}]`).forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        apply(val);
        void persistSettings();
      })
    );
  };

  bindChoice("data-theme-choice", themeInput, applyThemeMeta);
  bindChoice("data-font-choice", fontInput, applyFontSize);

  form.querySelectorAll<HTMLInputElement>('input[type="checkbox"]').forEach((chk) => {
    chk.addEventListener("change", () => {
      void persistSettings();
    });
  });

  form.querySelectorAll<HTMLInputElement>('input[type="number"], input[type="text"]').forEach((inp) => {
    inp.addEventListener("input", () => {
      if (inp.value.trim() === "") return;
      scheduleSave(350);
    });
    inp.addEventListener("change", () => {
      void persistSettings();
    });
  });

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    void persistSettings();
  });
}
