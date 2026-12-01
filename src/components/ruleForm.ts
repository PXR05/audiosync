import { SyncService, type AppState, type SyncMapping } from "../mygo";
import { esc, pickTargetSubDir } from "../lib/format";
import { renderSwitchRow } from "../lib/ui";
import { mountScopePicker } from "./scopePicker";

export type RuleTab = "destination" | "content" | "layout" | "audio";

export interface RuleFormOptions {
  tabsContainer: HTMLElement;
  bodyContainer: HTMLElement;
  state: AppState;
  existing?: SyncMapping;
  initialSourceId?: string;
  initialDeviceId?: string;
  showEnabledToggle?: boolean;
  onDeviceChange?: (deviceId: string) => void;
}

export interface RuleFormHandle {
  buildMapping: () => SyncMapping;
  switchTab: (tab: RuleTab) => void;
  getSelectedDeviceId: () => string;
}

export function mountRuleForm(opts: RuleFormOptions): RuleFormHandle {
  const {
    tabsContainer,
    bodyContainer,
    state,
    existing,
    initialSourceId,
    initialDeviceId,
    showEnabledToggle = true,
    onDeviceChange,
  } = opts;

  const { sources, devices } = state.config;
  const statusByDev = new Map(state.statuses.map((s) => [s.device.id, s]));
  const selectedSourceId = existing?.sourceId || initialSourceId || sources[0]?.id || "";
  const selectedDeviceId = existing?.deviceId || initialDeviceId || devices[0]?.id || "";

  let activeTab: RuleTab = "destination";

  tabsContainer.innerHTML = `
    <button type="button" class="dialog-tab" role="tab" aria-selected="true" data-rf-tab="destination"><span class="dialog-tab-idx">01</span><span>Destination</span></button>
    <button type="button" class="dialog-tab" role="tab" aria-selected="false" data-rf-tab="content"><span class="dialog-tab-idx">02</span><span>Content</span></button>
    <button type="button" class="dialog-tab" role="tab" aria-selected="false" data-rf-tab="layout"><span class="dialog-tab-idx">03</span><span>Layout</span></button>
    <button type="button" class="dialog-tab" role="tab" aria-selected="false" data-rf-tab="audio"><span class="dialog-tab-idx">04</span><span>Audio</span></button>
  `;

  bodyContainer.innerHTML = `
    <div data-rf-panel="destination" class="dialog-section">
      <div class="dialog-band">
        <div class="field-row">
          <div class="field">
            <label for="rf-source">Music source</label>
            <select id="rf-source" name="sourceId" required autofocus>
              ${sources.map((s) => `<option value="${esc(s.id)}" ${s.id === selectedSourceId ? "selected" : ""}>${esc(s.name)}</option>`).join("")}
            </select>
          </div>
          <div class="field">
            <label for="rf-device">Target device</label>
            <select id="rf-device" name="deviceId" required>
              ${devices.map((d) => `<option value="${esc(d.id)}" ${d.id === selectedDeviceId ? "selected" : ""}>${esc(d.name)}</option>`).join("")}
            </select>
          </div>
        </div>

        <div class="field">
          <label for="rf-subdir">Target folder on device</label>
          <div class="input-group">
            <input id="rf-subdir" name="targetSubDir" type="text" value="${esc(existing?.targetSubDir ?? "Music")}" placeholder="Music (leave blank for root)" />
            <button type="button" class="btn-sm" data-rf-browse-target>Browse</button>
          </div>
          <span class="field-hint">Multiple sources can safely share the same folder.</span>
        </div>
      </div>

      ${
        showEnabledToggle
          ? `<div class="dialog-band switches">
              ${renderSwitchRow({
                name: "enabled",
                title: "Rule enabled",
                checked: existing?.enabled ?? true,
                smallTitle: true,
              })}
            </div>`
          : ""
      }
    </div>

    <div data-rf-panel="content" class="dialog-section" style="display:none">
      <div data-rf-scope-mount></div>
    </div>

    <div data-rf-panel="layout" class="dialog-section" style="display:none">
      <div class="dialog-band">
        <div class="field">
          <label for="rf-mode">Sync mode</label>
          <select id="rf-mode" name="syncMode">
            <option value="mirror" ${(existing?.syncMode || "mirror") === "mirror" ? "selected" : ""}>Mirror (remove deleted tracks)</option>
            <option value="additive" ${existing?.syncMode === "additive" ? "selected" : ""}>Keep all (never delete)</option>
          </select>
        </div>
        <div class="field">
          <label for="rf-struct">Folder layout</label>
          <select id="rf-struct" name="folderStructure">
            <option value="preserve" ${(existing?.folderStructure || "preserve") === "preserve" ? "selected" : ""}>Preserve source layout</option>
            <option value="album-track" ${existing?.folderStructure === "album-track" ? "selected" : ""}>Album / ###.  Artist - Title</option>
            <option value="playlist-track" ${existing?.folderStructure === "playlist-track" ? "selected" : ""}>Playlist / ###.  Artist - Title</option>
            <option value="artist-album" ${existing?.folderStructure === "artist-album" ? "selected" : ""}>Artist / Album / ###.  Artist - Title</option>
            <option value="flat" ${existing?.folderStructure === "flat" ? "selected" : ""}>Flat (###.  Artist - Title)</option>
          </select>
        </div>
      </div>
      <div class="dialog-kv">
        <span class="section-label">Example output path</span>
        <span class="mono" data-rf-layout-example style="color:var(--fg-strong)">Music/Beyond/001.  higma - See you.flac</span>
      </div>
    </div>

    <div data-rf-panel="audio" class="dialog-section" style="display:none">
      <div class="dialog-band">
        <div class="field">
          <label for="rf-conv-fmt">Convert audio during sync</label>
          <select id="rf-conv-fmt" name="convertFormat">
            <option value="" ${!existing?.convertFormat ? "selected" : ""}>Keep original format</option>
            <option value="mp3" ${existing?.convertFormat === "mp3" ? "selected" : ""}>MP3</option>
            <option value="opus" ${existing?.convertFormat === "opus" ? "selected" : ""}>Opus</option>
            <option value="m4a" ${existing?.convertFormat === "m4a" ? "selected" : ""}>AAC (M4A)</option>
            <option value="flac" ${existing?.convertFormat === "flac" ? "selected" : ""}>FLAC (Lossless)</option>
            <option value="ogg" ${existing?.convertFormat === "ogg" ? "selected" : ""}>OGG Vorbis</option>
            <option value="wav" ${existing?.convertFormat === "wav" ? "selected" : ""}>WAV (PCM)</option>
          </select>
        </div>

        <div class="field" data-rf-bitrate-wrap style="display:none">
          <label for="rf-conv-bitrate">Target bitrate</label>
          <select id="rf-conv-bitrate" name="convertBitrate">
            <option value="128" ${existing?.convertBitrate === 128 ? "selected" : ""}>128 kbps</option>
            <option value="192" ${existing?.convertBitrate === 192 ? "selected" : ""}>192 kbps</option>
            <option value="256" ${existing?.convertBitrate === 256 ? "selected" : ""}>256 kbps</option>
            <option value="320" ${!existing?.convertBitrate || existing?.convertBitrate === 320 ? "selected" : ""}>320 kbps</option>
          </select>
        </div>
      </div>

      <div class="dialog-band switches" data-rf-skip-match-wrap style="display:none">
        ${renderSwitchRow({
          name: "convertSkipMatching",
          title: "Skip if already in target format",
          desc: "Copy directly without re-encoding matching files.",
          checked: existing?.convertSkipMatching ?? true,
          smallTitle: true,
        })}
      </div>

      <div class="dialog-kv">
        <span class="section-label">Encoder</span>
        <div class="row-sub" data-rf-ffmpeg-status>Checking FFmpeg availability...</div>
      </div>
    </div>
  `;

  const srcSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-source")!;
  const devSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-device")!;
  const subdirInput = bodyContainer.querySelector<HTMLInputElement>("#rf-subdir")!;
  const modeSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-mode")!;
  const structSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-struct")!;
  const convFmtSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-conv-fmt")!;
  const convBitrateSelect = bodyContainer.querySelector<HTMLSelectElement>("#rf-conv-bitrate")!;
  const bitrateWrap = bodyContainer.querySelector<HTMLElement>("[data-rf-bitrate-wrap]")!;
  const skipMatchWrap = bodyContainer.querySelector<HTMLElement>("[data-rf-skip-match-wrap]")!;
  const layoutExample = bodyContainer.querySelector<HTMLElement>("[data-rf-layout-example]")!;

  const switchTab = (tab: RuleTab) => {
    activeTab = tab;
    tabsContainer.querySelectorAll<HTMLButtonElement>("[data-rf-tab]").forEach((btn) => {
      btn.setAttribute("aria-selected", btn.dataset.rfTab === activeTab ? "true" : "false");
    });
    bodyContainer.querySelectorAll<HTMLElement>("[data-rf-panel]").forEach((panel) => {
      if (panel.dataset.rfPanel === "content") {
        panel.style.display = activeTab === "content" ? "block" : "none";
      } else {
        panel.style.display = panel.dataset.rfPanel === activeTab ? "flex" : "none";
      }
    });
  };

  tabsContainer.querySelectorAll<HTMLButtonElement>("[data-rf-tab]").forEach((btn) =>
    btn.addEventListener("click", () => switchTab(btn.dataset.rfTab as RuleTab))
  );

  const updateLayoutExample = () => {
    const sub = subdirInput.value.trim().replace(/\\/g, "/").replace(/^\/+|\/+$/g, "");
    const prefix = sub ? sub + "/" : "";
    const ext = convFmtSelect.value || "flac";
    let sample = `higma/Beyond/Track.${ext}`;
    switch (structSelect.value) {
      case "album-track":
        sample = `Beyond/001.  higma - See you.${ext}`;
        break;
      case "playlist-track":
        sample = `Favorites/001.  higma - See you.${ext}`;
        break;
      case "artist-album":
        sample = `higma/Beyond/001.  higma - See you.${ext}`;
        break;
      case "flat":
        sample = `001.  higma - See you.${ext}`;
        break;
      default:
        sample = `higma/Beyond/Track.${ext}`;
        break;
    }
    layoutExample.textContent = prefix + sample;
  };

  const updateAudioControls = () => {
    const fmt = convFmtSelect.value;
    const isLossy = fmt === "mp3" || fmt === "opus" || fmt === "m4a" || fmt === "ogg";
    bitrateWrap.style.display = isLossy ? "flex" : "none";
    skipMatchWrap.style.display = fmt !== "" ? "flex" : "none";
    updateLayoutExample();
  };

  convFmtSelect.addEventListener("change", updateAudioControls);
  structSelect.addEventListener("change", updateLayoutExample);
  subdirInput.addEventListener("input", updateLayoutExample);
  updateAudioControls();

  void SyncService.checkFFmpeg().then((st) => {
    const el = bodyContainer.querySelector<HTMLElement>("[data-rf-ffmpeg-status]");
    if (!el) return;
    if (st.available) {
      el.innerHTML = `<span class="pill ok">FFmpeg ready</span> <span class="mono" style="margin-left:6px">${esc(st.path)}</span>`;
    } else {
      el.innerHTML = `<span class="pill warn">FFmpeg missing</span> <span style="margin-left:6px">Install FFmpeg in PATH to enable audio conversion.</span>`;
    }
  });

  const scope = mountScopePicker(
    bodyContainer.querySelector<HTMLElement>("[data-rf-scope-mount]")!,
    () => srcSelect.value,
    {
      filterType: existing?.filterType || "all",
      selectedValues: existing?.filterValues || [],
      selectedLabels: existing?.filterLabels || [],
    }
  );

  srcSelect.addEventListener("change", () => scope.reloadCatalog());
  devSelect.addEventListener("change", () => onDeviceChange?.(devSelect.value));

  bodyContainer.querySelector("[data-rf-browse-target]")?.addEventListener("click", async () => {
    const devId = devSelect.value;
    const st = statusByDev.get(devId);
    const dev = devices.find((d) => d.id === devId);
    const mount = st?.mountPath || dev?.customPath || dev?.lastMountPath || "";
    const rel = await pickTargetSubDir(mount);
    if (rel !== null) {
      subdirInput.value = rel;
      updateLayoutExample();
    }
  });

  const buildMapping = (): SyncMapping => {
    const sc = scope.getValue();
    const fmt = convFmtSelect.value;
    const bitrate = fmt ? Number(convBitrateSelect.value || 320) : 0;
    const skipMatch =
      bodyContainer.querySelector<HTMLInputElement>('[name="convertSkipMatching"]')?.checked ?? true;
    const enabled = showEnabledToggle
      ? bodyContainer.querySelector<HTMLInputElement>('[name="enabled"]')?.checked ?? true
      : true;

    return {
      id: existing?.id || "",
      sourceId: srcSelect.value,
      deviceId: devSelect.value,
      targetSubDir: subdirInput.value.trim(),
      syncMode: modeSelect.value || "mirror",
      folderStructure: structSelect.value || "preserve",
      filterType: sc.filterType,
      filterValues: sc.selectedValues,
      filterLabels: sc.selectedLabels,
      convertFormat: fmt,
      convertBitrate: bitrate,
      convertSkipMatching: skipMatch,
      enabled,
      lastSyncedAt: existing?.lastSyncedAt || 0,
      lastFileCount: existing?.lastFileCount || 0,
      lastBytesSynced: existing?.lastBytesSynced || 0,
    };
  };

  return {
    buildMapping,
    switchTab,
    getSelectedDeviceId: () => devSelect.value,
  };
}
