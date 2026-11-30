import { SyncService, type PlaylistOption, type Source, type SourceType } from "../mygo";
import { esc } from "../lib/format";
import { sourceTypeIcon } from "../lib/icons";
import { renderSwitchRow } from "../lib/ui";

export const SOURCE_OPTIONS: Array<{ type: SourceType; title: string; desc: string }> = [
  { type: "audiostream", title: "AudioStream", desc: "Your AudioStream server" },
  { type: "subsonic", title: "Subsonic", desc: "Navidrome / OpenSubsonic" },
  { type: "jellyfin", title: "Jellyfin", desc: "Jellyfin audio library" },
  { type: "local", title: "Local folder", desc: "Music folder on this PC" },
  { type: "smb", title: "SMB share", desc: "NAS or network folder" },
];

export interface SourceFormOptions {
  existing?: Source;
  showEnabledToggle?: boolean;
  showDescriptions?: boolean;
}

export interface SourceFormHandle {
  buildSource: () => Source;
  testConnection: () => Promise<void>;
  getType: () => SourceType;
}

function renderCredFields(opts: {
  prefix: string;
  userName: string;
  passName: string;
  userVal: string;
  passVal: string;
  required: boolean;
}): string {
  const req = opts.required ? " required" : "";
  return `
    <div class="field-row">
      <div class="field">
        <label for="sf-${opts.prefix}-user">Username</label>
        <input id="sf-${opts.prefix}-user" name="${opts.userName}" type="text"${req} value="${esc(opts.userVal)}" />
      </div>
      <div class="field">
        <label for="sf-${opts.prefix}-pass">Password</label>
        <input id="sf-${opts.prefix}-pass" name="${opts.passName}" type="password"${req} value="${esc(opts.passVal)}" />
      </div>
    </div>
  `;
}

function renderPlaylistField(opts: {
  id: string;
  name: string;
  emptyLabel: string;
  playlistId?: string;
  playlistName?: string;
}): string {
  return `
    <div class="field">
      <label for="${opts.id}">Playlist filter (optional)</label>
      <div class="input-group">
        <select id="${opts.id}" name="${opts.name}">
          <option value="">${opts.emptyLabel}</option>
          ${opts.playlistId ? `<option value="${esc(opts.playlistId)}" selected>${esc(opts.playlistName || opts.playlistId)}</option>` : ""}
        </select>
        <button type="button" class="btn-sm" data-sf-fetch-pl>Load</button>
      </div>
    </div>
  `;
}

export function mountSourceForm(container: HTMLElement, opts: SourceFormOptions): SourceFormHandle {
  const { existing, showEnabledToggle = true, showDescriptions = false } = opts;
  let currentType: SourceType = existing?.type || "audiostream";
  let playlists: PlaylistOption[] = [];
  let nameDirty = Boolean(existing?.name);

  const defaultNameFor = (t: SourceType): string =>
    SOURCE_OPTIONS.find((x) => x.type === t)?.title || "Music source";

  container.innerHTML = `
    <div class="stack-md">
      ${
        existing
          ? ""
          : `<div class="tile-grid" data-sf-tiles>
              ${SOURCE_OPTIONS.map(
                (o) => `
                <button type="button" class="select-tile ${currentType === o.type ? "selected" : ""}" data-sf-type="${o.type}">
                  <div class="squircle sm">${sourceTypeIcon(o.type, 15)}</div>
                  <span class="select-tile-title">${o.title}</span>
                  ${showDescriptions ? `<span class="select-tile-desc">${o.desc}</span>` : ""}
                </button>
              `
              ).join("")}
            </div>`
      }

      <div class="field">
        <label for="sf-name">Friendly name</label>
        <input id="sf-name" name="name" type="text" required autofocus value="${esc(existing ? existing.name : defaultNameFor(currentType))}" placeholder="e.g. Home Navidrome / Lossless folder" />
        <span class="error-msg">Please enter a source name.</span>
      </div>

      ${
        showEnabledToggle
          ? renderSwitchRow({
              name: "enabled",
              title: "Source enabled",
              checked: existing?.enabled ?? true,
              compact: true,
              smallTitle: true,
            })
          : ""
      }

      <div data-sf-fields class="stack-sm"></div>
      <div data-sf-test-banner class="test-banner" style="display:none"></div>
    </div>
  `;

  const nameInput = container.querySelector<HTMLInputElement>("#sf-name")!;
  const typeFields = container.querySelector<HTMLElement>("[data-sf-fields]")!;
  const testBanner = container.querySelector<HTMLElement>("[data-sf-test-banner]")!;

  nameInput.addEventListener("input", () => {
    nameDirty = nameInput.value.trim().length > 0;
  });

  const getChecked = (name: string, fallback: boolean): boolean =>
    container.querySelector<HTMLInputElement>(`[name="${name}"]`)?.checked ?? fallback;

  const getValue = (name: string): string =>
    container.querySelector<HTMLInputElement | HTMLSelectElement>(`[name="${name}"]`)?.value ?? "";

  const playlistConfig = (fieldName: string, existingName?: string) => {
    const pid = getValue(fieldName);
    const pname = playlists.find((p) => p.id === pid)?.name || existingName || "";
    return { playlistId: pid, playlistName: pid ? pname : "" };
  };

  const buildSource = (): Source => {
    const t = existing ? existing.type : currentType;
    const base: Source = {
      id: existing?.id || "",
      name: nameInput.value.trim() || defaultNameFor(t),
      type: t,
      enabled: showEnabledToggle ? getChecked("enabled", true) : true,
      createdAt: existing?.createdAt || 0,
      updatedAt: existing?.updatedAt || 0,
    };

    if (t === "local") {
      base.local = {
        path: getValue("localPath").trim(),
        recursive: getChecked("recursive", true),
        audioOnly: getChecked("audioOnly", true),
        includeSidecars: getChecked("includeSidecars", false),
      };
    } else if (t === "audiostream") {
      base.audiostream = {
        baseUrl: getValue("asUrl").trim(),
        username: getValue("asUser").trim(),
        password: getValue("asPass"),
        ...playlistConfig("asPlaylist", existing?.audiostream?.playlistName),
      };
    } else if (t === "subsonic") {
      base.subsonic = {
        baseUrl: getValue("subUrl").trim(),
        username: getValue("subUser").trim(),
        password: getValue("subPass"),
        legacyAuth: getChecked("legacyAuth", false),
        useStreamFallback: getChecked("useStreamFallback", true),
        ...playlistConfig("subPlaylist", existing?.subsonic?.playlistName),
      };
    } else if (t === "jellyfin") {
      base.jellyfin = {
        baseUrl: getValue("jfUrl").trim(),
        apiKey: getValue("jfKey").trim(),
        username: getValue("jfUser").trim(),
        password: getValue("jfPass"),
        ...playlistConfig("jfPlaylist", existing?.jellyfin?.playlistName),
      };
    } else if (t === "smb") {
      base.smb = {
        host: getValue("smbHost").trim(),
        port: Number(getValue("smbPort") || 445),
        share: getValue("smbShare").trim(),
        subPath: getValue("smbSub").trim(),
        username: getValue("smbUser").trim(),
        password: getValue("smbPass"),
        audioOnly: getChecked("smbAudioOnly", true),
        includeSidecars: getChecked("smbSidecars", false),
      };
    }

    return base;
  };

  const bindPlaylistFetcher = (selectSelector: string) => {
    typeFields.querySelector("[data-sf-fetch-pl]")?.addEventListener("click", async () => {
      const sel = typeFields.querySelector<HTMLSelectElement>(selectSelector);
      if (!sel) return;
      testBanner.style.display = "block";
      testBanner.className = "test-banner";
      testBanner.textContent = "Loading playlists...";
      try {
        playlists = await SyncService.fetchSourcePlaylists(buildSource());
        const current = sel.value;
        sel.innerHTML =
          `<option value="">All library tracks</option>` +
          playlists
            .map(
              (p) =>
                `<option value="${esc(p.id)}" ${p.id === current ? "selected" : ""}>${esc(p.name)} (${p.count})</option>`
            )
            .join("");
        testBanner.className = "test-banner ok";
        testBanner.textContent = `Loaded ${playlists.length} playlist(s).`;
      } catch (e) {
        testBanner.className = "test-banner err";
        testBanner.textContent = String(e);
      }
    });
  };

  const renderFields = (t: SourceType) => {
    testBanner.style.display = "none";
    if (t === "local") {
      const c = existing?.local;
      typeFields.innerHTML = `
        <div class="field">
          <label for="sf-local-path">Directory path</label>
          <div class="input-group">
            <input id="sf-local-path" name="localPath" type="text" required value="${esc(c?.path || "")}" placeholder="C:\\Music\\FLAC" />
            <button type="button" class="btn-sm" data-sf-browse-local>Browse</button>
          </div>
          <span class="error-msg">Folder path is required.</span>
        </div>
        <div class="inset-card tight">
          ${renderSwitchRow({ name: "recursive", title: "Include subfolders", checked: c?.recursive ?? true, smallTitle: true })}
          ${renderSwitchRow({ name: "audioOnly", title: "Audio files only", checked: c?.audioOnly ?? true, smallTitle: true })}
          ${renderSwitchRow({ name: "includeSidecars", title: "Include .lrc lyrics &amp; cover art", checked: Boolean(c?.includeSidecars), smallTitle: true })}
        </div>
      `;
      typeFields.querySelector("[data-sf-browse-local]")?.addEventListener("click", async () => {
        const dir = await SyncService.pickDirectory("Select local music folder");
        if (dir) {
          const inp = typeFields.querySelector<HTMLInputElement>("#sf-local-path");
          if (inp) inp.value = dir;
        }
      });
    } else if (t === "audiostream") {
      const c = existing?.audiostream;
      typeFields.innerHTML = `
        <div class="field">
          <label for="sf-as-url">AudioStream server URL</label>
          <input id="sf-as-url" name="asUrl" type="url" required value="${esc(c?.baseUrl || "http://localhost:3000")}" placeholder="http://localhost:3000" />
        </div>
        ${renderCredFields({
          prefix: "as",
          userName: "asUser",
          passName: "asPass",
          userVal: c?.username || "",
          passVal: c?.password || "",
          required: true,
        })}
        ${renderPlaylistField({
          id: "sf-as-playlist",
          name: "asPlaylist",
          emptyLabel: "All library tracks",
          playlistId: c?.playlistId,
          playlistName: c?.playlistName,
        })}
      `;
      bindPlaylistFetcher("#sf-as-playlist");
    } else if (t === "subsonic") {
      const c = existing?.subsonic;
      typeFields.innerHTML = `
        <div class="field">
          <label for="sf-sub-url">Server URL (Navidrome / OpenSubsonic)</label>
          <input id="sf-sub-url" name="subUrl" type="url" required value="${esc(c?.baseUrl || "")}" placeholder="https://music.example.com" />
        </div>
        ${renderCredFields({
          prefix: "sub",
          userName: "subUser",
          passName: "subPass",
          userVal: c?.username || "",
          passVal: c?.password || "",
          required: true,
        })}
        ${renderPlaylistField({
          id: "sf-sub-playlist",
          name: "subPlaylist",
          emptyLabel: "All library tracks",
          playlistId: c?.playlistId,
          playlistName: c?.playlistName,
        })}
        <div class="inset-card tight">
          ${renderSwitchRow({ name: "legacyAuth", title: "Legacy hex password auth", checked: Boolean(c?.legacyAuth), smallTitle: true })}
          ${renderSwitchRow({ name: "useStreamFallback", title: "Fallback to stream.view", checked: c?.useStreamFallback ?? true, smallTitle: true })}
        </div>
      `;
      bindPlaylistFetcher("#sf-sub-playlist");
    } else if (t === "jellyfin") {
      const c = existing?.jellyfin;
      typeFields.innerHTML = `
        <div class="field">
          <label for="sf-jf-url">Jellyfin server URL</label>
          <input id="sf-jf-url" name="jfUrl" type="url" required value="${esc(c?.baseUrl || "")}" placeholder="http://localhost:8096" />
        </div>
        <div class="field">
          <label for="sf-jf-key">API key (recommended) or username &amp; password</label>
          <input id="sf-jf-key" name="jfKey" type="password" value="${esc(c?.apiKey || "")}" placeholder="Optional if using username/password" />
        </div>
        ${renderCredFields({
          prefix: "jf",
          userName: "jfUser",
          passName: "jfPass",
          userVal: c?.username || "",
          passVal: c?.password || "",
          required: false,
        })}
        ${renderPlaylistField({
          id: "sf-jf-playlist",
          name: "jfPlaylist",
          emptyLabel: "All audio tracks",
          playlistId: c?.playlistId,
          playlistName: c?.playlistName,
        })}
      `;
      bindPlaylistFetcher("#sf-jf-playlist");
    } else if (t === "smb") {
      const c = existing?.smb;
      typeFields.innerHTML = `
        <div class="field-row">
          <div class="field"><label for="sf-smb-host">Host / IP</label><input id="sf-smb-host" name="smbHost" type="text" required value="${esc(c?.host || "")}" placeholder="192.168.1.50" /></div>
          <div class="field"><label for="sf-smb-port">Port</label><input id="sf-smb-port" name="smbPort" type="number" min="1" max="65535" value="${c?.port || 445}" /></div>
        </div>
        <div class="field-row">
          <div class="field"><label for="sf-smb-share">Share name</label><input id="sf-smb-share" name="smbShare" type="text" required value="${esc(c?.share || "")}" placeholder="music" /></div>
          <div class="field"><label for="sf-smb-sub">Subfolder (optional)</label><input id="sf-smb-sub" name="smbSub" type="text" value="${esc(c?.subPath || "")}" placeholder="Lossless" /></div>
        </div>
        ${renderCredFields({
          prefix: "smb",
          userName: "smbUser",
          passName: "smbPass",
          userVal: c?.username || "",
          passVal: c?.password || "",
          required: false,
        })}
        <div class="inset-card tight">
          ${renderSwitchRow({ name: "smbAudioOnly", title: "Audio files only", checked: c?.audioOnly ?? true, smallTitle: true })}
          ${renderSwitchRow({ name: "smbSidecars", title: "Include .lrc lyrics &amp; cover art", checked: Boolean(c?.includeSidecars), smallTitle: true })}
        </div>
      `;
    }
  };

  renderFields(currentType);

  container.querySelectorAll<HTMLButtonElement>("[data-sf-type]").forEach((btn) =>
    btn.addEventListener("click", () => {
      const next = btn.dataset.sfType as SourceType;
      if (next === currentType) return;
      currentType = next;
      container.querySelectorAll("[data-sf-type]").forEach((b) => {
        b.classList.toggle("selected", b === btn);
      });
      if (!nameDirty) {
        nameInput.value = defaultNameFor(currentType);
      }
      renderFields(currentType);
    })
  );

  const testConnection = async () => {
    testBanner.style.display = "block";
    testBanner.className = "test-banner";
    testBanner.textContent = "Testing connection...";
    try {
      const res = await SyncService.testSource(buildSource());
      testBanner.className = `test-banner ${res.ok ? "ok" : "err"}`;
      testBanner.textContent = res.message;
    } catch (e) {
      testBanner.className = "test-banner err";
      testBanner.textContent = String(e);
    }
  };

  return {
    buildSource,
    testConnection,
    getType: () => (existing ? existing.type : currentType),
  };
}
