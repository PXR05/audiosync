import { SyncService, type AppState, type DeviceStatus } from "../mygo";
import { esc } from "../lib/format";
import { icons } from "../lib/icons";
import {
  bindDeviceItemEvents,
  renderDetectedVolumeCard,
  renderDeviceItem,
  renderEmptyCard,
  renderPageHead,
} from "../lib/ui";

export function renderDevices(state: AppState): string {
  const { statuses, detected } = state;
  const unregistered = detected.filter((d) => !d.registered);

  return `
    ${renderPageHead({
      title: "Devices",
      actionsHtml: `
        <div class="row-actions">
          <button type="button" class="icon-btn" data-action="refresh-devices" title="Rescan drives" aria-label="Rescan drives">
            ${icons.refresh(16)}
          </button>
          <button type="button" class="icon-btn dark" data-action="add-device" title="Add target device" aria-label="Add target device">
            ${icons.plus(18)}
          </button>
        </div>
      `,
    })}

    <div class="subview-body">
      ${
        unregistered.length > 0
          ? `
            <section>
              <div class="subview-section-head"><span class="section-label">Detected drives</span></div>
              <div class="grid-list subview-list">
                ${unregistered
                  .map((v) =>
                    renderDetectedVolumeCard(
                      v,
                      `<button type="button" class="btn-primary btn-sm" data-action="register-vol" data-mount="${esc(v.mountPath)}" data-label="${esc(v.volumeLabel)}">Add</button>`,
                      "row"
                    )
                  )
                  .join("")}
              </div>
            </section>
          `
          : ""
      }

      <section style="display:flex;flex-direction:column;flex:1">
        ${
          unregistered.length > 0 && statuses.length > 0
            ? `<div class="subview-section-head"><span class="section-label">Registered devices</span></div>`
            : ""
        }
        ${
          statuses.length === 0
            ? renderEmptyCard({
                icon: icons.devices(20),
                title: "No registered devices",
                message: "Plug in a USB player or SD card to register it, or add a local folder target.",
                actionHtml: `<button type="button" class="btn-primary btn-sm" data-action="add-device" style="margin-top:4px">Add device</button>`,
                pane: true,
              })
            : `<div class="sharp-tile-grid">
                ${statuses
                  .map((st, i) =>
                    renderDeviceItem(
                      st,
                      state.config.mappings.filter((m) => m.deviceId === st.device.id).length,
                      "tile",
                      i + 1
                    )
                  )
                  .join("")}
              </div>`
        }
      </section>
    </div>
  `;
}

export function bindDeviceEvents(
  root: HTMLElement,
  state: AppState,
  onOpenDevice: (st: DeviceStatus) => void,
  onAddDevice: () => void,
  onRefresh: () => Promise<void>
): void {
  root.querySelectorAll<HTMLButtonElement>('[data-action="refresh-devices"]').forEach((btn) =>
    btn.addEventListener("click", async () => {
      await SyncService.refreshDevices();
      await onRefresh();
    })
  );
  root.querySelectorAll<HTMLButtonElement>('[data-action="register-vol"]').forEach((btn) =>
    btn.addEventListener("click", async () => {
      await SyncService.registerDevice(btn.dataset.mount || "", btn.dataset.label || "");
      await onRefresh();
    })
  );
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-device"]').forEach((btn) =>
    btn.addEventListener("click", onAddDevice)
  );
  bindDeviceItemEvents(root, state.statuses, onOpenDevice);
}
