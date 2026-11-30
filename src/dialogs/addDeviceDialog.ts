import type { AppState } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { mountDevicePicker } from "../components/devicePicker";

export function openAddDeviceDialog(
  initialState: AppState,
  onAdded: () => Promise<void>
): void {
  const dialog = createDialog({
    id: "add-device-dialog",
    labelledBy: "add-device-dialog-title",
  });

  dialog.innerHTML = `
    ${renderDialogHead("add-device-dialog-title", "Add target device")}
    <div class="dialog-body" id="add-device-mount"></div>
    <div class="dialog-foot">
      <button type="button" class="btn-ghost btn-sm" data-close>Close</button>
    </div>
  `;

  const picker = mountDevicePicker(dialog.querySelector<HTMLElement>("#add-device-mount")!, {
    state: initialState,
    mode: "add",
    onStateChanged: () => {},
    onSelectDevice: async () => {
      dialog.close("added");
      await onAdded();
    },
  });

  dialog.addEventListener("close", () => picker.destroy());
  bindDialogClose(dialog, "close");
  dialog.showModal();
}
