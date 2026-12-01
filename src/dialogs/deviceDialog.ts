import { SyncService, type DeviceStatus } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { esc, fmtBytes, storageUsagePct } from "../lib/format";
import { renderProgressBar, renderSwitchRow } from "../lib/ui";

export function openDeviceDialog(
  st: DeviceStatus,
  onChanged: () => Promise<void>
): void {
  const dialog = createDialog({
    id: "device-dialog",
    labelledBy: "device-dialog-title",
  });

  const { device, connected, mountPath, totalBytes, freeBytes } = st;
  const pct = storageUsagePct(totalBytes, freeBytes);

  dialog.innerHTML = `
    ${renderDialogHead("device-dialog-title", "Device settings")}
    <form id="device-form" class="dialog-form">
      <div class="dialog-body">
        <section class="dialog-section">
          <div class="dialog-section-head">
            <span class="section-label">Location &amp; storage</span>
            <span class="pill ${connected ? "ok" : ""}">${connected ? "Online" : "Offline"}</span>
          </div>
          <div class="dialog-kv">
            <span class="mono" style="color:var(--fg-strong)">
              ${esc(mountPath || device.customPath || device.lastMountPath || "Offline")}
              ${device.volumeSerial ? ` · Serial ${esc(device.volumeSerial)}` : ""}
              ${totalBytes > 0 ? ` · ${fmtBytes(freeBytes)} free of ${fmtBytes(totalBytes)}` : ""}
            </span>
            ${totalBytes > 0 ? renderProgressBar(pct, "ok") : ""}
          </div>
        </section>

        <section class="dialog-section">
          <div class="dialog-band">
            <div class="field">
              <label for="dev-name">Device name</label>
              <input id="dev-name" name="name" type="text" required autofocus value="${esc(device.name)}" />
            </div>
          </div>
          <div class="dialog-band switches">
            ${renderSwitchRow({
              name: "autoSync",
              title: "Auto-sync when attached",
              desc: "Automatically sync enabled rules when plugged in.",
              checked: device.autoSync,
              smallTitle: true,
            })}
          </div>
        </section>
      </div>
      <div class="dialog-foot">
        <button type="button" class="btn-danger btn-sm dialog-foot-lead" id="btn-remove-dev">Remove</button>
        ${connected ? `<button type="button" class="btn-sm" id="btn-sync-dev-modal">Sync now</button>` : ""}
        <button type="submit" class="btn-primary btn-sm">Save</button>
      </div>
    </form>
  `;

  bindDialogClose(dialog);

  dialog.querySelector("#btn-remove-dev")?.addEventListener("click", async () => {
    await SyncService.deleteDevice(device.id);
    dialog.close("delete");
    await onChanged();
  });

  dialog.querySelector("#btn-sync-dev-modal")?.addEventListener("click", () => {
    void SyncService.syncDevice(device.id);
    dialog.close("sync");
  });

  const form = dialog.querySelector<HTMLFormElement>("#device-form")!;
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = String(new FormData(form).get("name") || "").trim();
    if (!name) return;
    const autoSync = form.querySelector<HTMLInputElement>('[name="autoSync"]')?.checked ?? true;
    await SyncService.updateDevice({ ...device, name, autoSync });
    dialog.close("save");
    await onChanged();
  });

  dialog.showModal();
}
