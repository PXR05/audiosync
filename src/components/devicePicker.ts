import { SyncService, type AppState } from "../mygo";
import { esc, pathBasename } from "../lib/format";
import { icons } from "../lib/icons";
import { renderDetectedVolumeCard, renderEmptyCard } from "../lib/ui";

export interface DevicePickerOptions {
  state: AppState;
  mode: "add" | "onboarding";
  onSelectDevice: (deviceId: string) => void | Promise<void>;
  onStateChanged: (next: AppState) => void;
}

export interface DevicePickerHandle {
  updateState: (next: AppState) => void;
  destroy: () => void;
}

const activePickers = new Set<DevicePickerHandle>();

export function notifyDevicePickers(state: AppState): void {
  for (const picker of activePickers) {
    picker.updateState(state);
  }
}

export function mountDevicePicker(
  container: HTMLElement,
  opts: DevicePickerOptions
): DevicePickerHandle {
  let currentState = opts.state;
  let lastAutoFolderName = "";

  container.innerHTML = `
    <div class="dialog-section">
      <div class="dialog-section-head">
        <div class="dialog-section-head-left">
          <span class="section-label">Detected drives</span>
          <span class="pane-count" data-dp-count>${currentState.detected.length}</span>
        </div>
        <button type="button" class="btn-ghost btn-sm" data-dp-rescan>
          ${icons.refresh(14)}<span>Rescan</span>
        </button>
      </div>
      <div data-dp-drives></div>
    </div>

    <div class="dialog-section">
      <div class="dialog-section-head">
        <span class="section-label">Local folder target</span>
      </div>
      <div class="dialog-band">
        <div class="field">
          <label for="dp-folder-path">Target folder</label>
          <div class="input-group">
            <input id="dp-folder-path" type="text" readonly placeholder="Choose a folder on this PC..." data-dp-folder-path />
            <button type="button" class="btn-sm" data-dp-browse>Browse</button>
          </div>
        </div>
        <div class="field">
          <label for="dp-folder-name">Device name</label>
          <input id="dp-folder-name" type="text" placeholder="e.g. Walkman SD, Backup folder" data-dp-folder-name />
        </div>
        <div class="test-banner err" data-dp-error style="display:none"></div>
        <div class="row-between">
          <span class="field-hint">Sync music into any folder on your computer.</span>
          <button type="button" class="btn-primary btn-sm" data-dp-add-folder disabled>Add folder</button>
        </div>
      </div>
    </div>
  `;

  const drivesWrap = container.querySelector<HTMLElement>("[data-dp-drives]")!;
  const countEl = container.querySelector<HTMLElement>("[data-dp-count]")!;
  const rescanBtn = container.querySelector<HTMLButtonElement>("[data-dp-rescan]")!;
  const pathInput = container.querySelector<HTMLInputElement>("[data-dp-folder-path]")!;
  const nameInput = container.querySelector<HTMLInputElement>("[data-dp-folder-name]")!;
  const errBanner = container.querySelector<HTMLElement>("[data-dp-error]")!;
  const browseBtn = container.querySelector<HTMLButtonElement>("[data-dp-browse]")!;
  const addFolderBtn = container.querySelector<HTMLButtonElement>("[data-dp-add-folder]")!;

  const renderDrives = () => {
    const detected = currentState.detected;
    countEl.textContent = String(detected.length);
    if (detected.length === 0) {
      drivesWrap.innerHTML = renderEmptyCard({
        icon: icons.usb(18),
        title: "No USB or SD drives detected",
        message: "Plug in a player or card and it will appear here automatically.",
        pane: true,
      });
      return;
    }

    drivesWrap.innerHTML = `<div class="grid-list">${detected
      .map((v, i) => {
        const actionHtml =
          opts.mode === "onboarding"
            ? `<button type="button" class="btn-primary btn-sm" data-dp-pick-vol="${esc(v.mountPath)}" data-dp-pick-label="${esc(v.volumeLabel)}">
                ${v.registered ? "Select" : "Add & continue"}
              </button>`
            : v.registered
              ? `<span class="pill ok dialog-row-pill">Added</span>`
              : `<button type="button" class="btn-primary btn-sm" data-dp-pick-vol="${esc(v.mountPath)}" data-dp-pick-label="${esc(v.volumeLabel)}">Add</button>`;

        return renderDetectedVolumeCard(v, actionHtml, "option", i + 1);
      })
      .join("")}</div>`;

    drivesWrap.querySelectorAll<HTMLButtonElement>("[data-dp-pick-vol]").forEach((btn) =>
      btn.addEventListener("click", async () => {
        btn.disabled = true;
        const mount = btn.dataset.dpPickVol || "";
        const label = btn.dataset.dpPickLabel || "";
        try {
          const existing = currentState.statuses.find((s) => s.mountPath === mount)?.device;
          let deviceId = existing?.id || "";
          if (!deviceId) {
            const dev = await SyncService.registerDevice(mount, label);
            deviceId = dev.id;
          }
          currentState = await SyncService.getState();
          opts.onStateChanged(currentState);
          await opts.onSelectDevice(deviceId);
        } catch (err) {
          btn.disabled = false;
          errBanner.style.display = "block";
          errBanner.textContent = String(err);
        }
      })
    );
  };

  renderDrives();

  rescanBtn.addEventListener("click", async () => {
    rescanBtn.disabled = true;
    try {
      await SyncService.refreshDevices();
      currentState = await SyncService.getState();
      opts.onStateChanged(currentState);
      renderDrives();
    } finally {
      rescanBtn.disabled = false;
    }
  });

  browseBtn.addEventListener("click", async () => {
    errBanner.style.display = "none";
    const dir = await SyncService.pickDirectory("Select target music folder");
    if (!dir) return;
    pathInput.value = dir;
    const basename = pathBasename(dir);
    const currentName = nameInput.value.trim();
    if (!currentName || currentName === lastAutoFolderName) {
      nameInput.value = basename;
      lastAutoFolderName = basename;
    }
    addFolderBtn.disabled = false;
  });

  addFolderBtn.addEventListener("click", async () => {
    const dir = pathInput.value.trim();
    if (!dir) return;
    const name = nameInput.value.trim() || pathBasename(dir);
    addFolderBtn.disabled = true;
    errBanner.style.display = "none";
    try {
      const dev = await SyncService.addFolderDevice(dir, name);
      currentState = await SyncService.getState();
      opts.onStateChanged(currentState);
      await opts.onSelectDevice(dev.id);
    } catch (err) {
      addFolderBtn.disabled = false;
      errBanner.style.display = "block";
      errBanner.textContent = String(err);
    }
  });

  const handle: DevicePickerHandle = {
    updateState: (next: AppState) => {
      currentState = next;
      renderDrives();
    },
    destroy: () => {
      activePickers.delete(handle);
    },
  };

  activePickers.add(handle);
  return handle;
}
