import { SyncService, type AppSettings, type AppState } from "../mygo";
import { applyFontSize, applyThemeMeta, esc } from "../lib/format";
import { renderPageHead, renderSwitchRow } from "../lib/ui";

export function renderSettings(state: AppState): string {
  const st = state.config.settings;
  const sysDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  const fontSize = st.fontSize || "medium";

  return `
    ${renderPageHead({
      title: "Settings",
      subtitle: "Startup, tray behavior, sync speed, and appearance.",
      actionsHtml: `
        <div class="row-actions">
          <button type="button" class="btn-sm" data-action="launch-onboarding">Setup guide</button>
          <button type="button" class="btn-sm" data-action="open-config-dir">Config folder</button>
        </div>
      `,
    })}

    <form id="settings-form" class="stack-lg">
      <div class="card">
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

      <div class="card">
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

      <div class="card">
        <div class="section-label">Appearance &amp; formats</div>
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
        <div class="field" style="margin-top:4px">
          <label for="audio-exts">Audio extensions</label>
          <input id="audio-exts" type="text" name="audioExtensions" value="${esc(st.audioExtensions.join(", "))}" required />
        </div>
      </div>

      <div class="row-between">
        <span id="settings-saved" class="pill ok" style="visibility:hidden">Saved</span>
        <button type="submit" class="btn-primary">Save settings</button>
      </div>
    </form>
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
  const themeInput = form?.querySelector<HTMLInputElement>('input[name="theme"]');
  const fontInput = form?.querySelector<HTMLInputElement>('input[name="fontSize"]');

  const bindChoice = (attr: string, input: HTMLInputElement | null | undefined, apply: (v: string) => void) => {
    form?.querySelectorAll<HTMLButtonElement>(`[${attr}]`).forEach((btn) =>
      btn.addEventListener("click", () => {
        const val = btn.getAttribute(attr) || "";
        if (input) input.value = val;
        form.querySelectorAll(`[${attr}]`).forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        apply(val);
      })
    );
  };

  bindChoice("data-theme-choice", themeInput, applyThemeMeta);
  bindChoice("data-font-choice", fontInput, applyFontSize);

  form?.addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(form);
    const exts = String(fd.get("audioExtensions") || "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const next: AppSettings = {
      ...state.config.settings,
      openAtLogin: form.querySelector<HTMLInputElement>('[name="openAtLogin"]')?.checked ?? false,
      startMinimized: form.querySelector<HTMLInputElement>('[name="startMinimized"]')?.checked ?? false,
      minimizeToTray: form.querySelector<HTMLInputElement>('[name="minimizeToTray"]')?.checked ?? true,
      autoSyncOnAttach: form.querySelector<HTMLInputElement>('[name="autoSyncOnAttach"]')?.checked ?? true,
      autoSyncDebounceSec: Number(fd.get("autoSyncDebounceSec") || 2),
      notifications: form.querySelector<HTMLInputElement>('[name="notifications"]')?.checked ?? true,
      concurrency: Number(fd.get("concurrency") || 4),
      theme: String(fd.get("theme") || "system"),
      fontSize: String(fd.get("fontSize") || "medium"),
      audioExtensions: exts,
    };
    const saved = await SyncService.updateSettings(next);
    applyThemeMeta(saved.theme);
    applyFontSize(saved.fontSize);
    onSaved(saved);
    const badge = root.querySelector<HTMLElement>("#settings-saved");
    if (badge) {
      badge.style.visibility = "visible";
      setTimeout(() => {
        badge.style.visibility = "hidden";
      }, 2500);
    }
  });
}
