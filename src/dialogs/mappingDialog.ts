import { SyncService, type AppState, type SyncMapping } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { esc, fmtBytes } from "../lib/format";
import { mountRuleForm } from "../components/ruleForm";

export function openMappingDialog(
  state: AppState,
  existing: SyncMapping | undefined,
  onSaved: () => Promise<void>
): void {
  const dialog = createDialog({
    id: "mapping-dialog",
    className: "dialog-tabbed",
    labelledBy: "mapping-dialog-title",
  });

  dialog.innerHTML = `
    ${renderDialogHead("mapping-dialog-title", existing ? "Edit sync rule" : "New sync rule")}
    <div class="dialog-tabs" id="map-tabs" role="tablist" aria-label="Rule settings"></div>
    <form id="mapping-form" class="dialog-form">
      <div class="dialog-body">
        <div id="map-form-mount"></div>
        <div id="map-preview-banner" class="test-banner" style="display:none"></div>
      </div>

      <div class="dialog-foot">
        ${existing ? `<button type="button" class="btn-ghost btn-sm btn-danger" id="btn-delete-mapping" style="margin-right:auto">Delete</button>` : ""}
        ${existing ? `<button type="button" class="btn-sm" id="btn-preview-mapping">Preview</button>` : ""}
        <button type="button" class="btn-ghost btn-sm" data-close>Cancel</button>
        <button type="submit" class="btn-primary btn-sm">Save</button>
      </div>
    </form>
  `;

  const ruleForm = mountRuleForm({
    tabsContainer: dialog.querySelector<HTMLElement>("#map-tabs")!,
    bodyContainer: dialog.querySelector<HTMLElement>("#map-form-mount")!,
    state,
    existing,
    showEnabledToggle: true,
  });

  const previewBox = dialog.querySelector<HTMLElement>("#map-preview-banner")!;
  bindDialogClose(dialog);

  dialog.querySelector("#btn-delete-mapping")?.addEventListener("click", async () => {
    if (!existing) return;
    await SyncService.deleteMapping(existing.id);
    dialog.close("delete");
    await onSaved();
  });

  dialog.querySelector("#btn-preview-mapping")?.addEventListener("click", async () => {
    if (!existing) return;
    previewBox.style.display = "block";
    previewBox.className = "test-banner";
    previewBox.textContent = "Scanning source and target...";
    try {
      const res = await SyncService.previewMapping(existing.id);
      previewBox.className = "test-banner ok";
      previewBox.innerHTML = `
        <div><strong>Dry run:</strong> +${res.addCount} add, ~${res.updateCount} update, -${res.deleteCount} remove, ${res.skipCount} unchanged (${fmtBytes(res.transferSize)})</div>
        ${res.samplePaths?.length ? `<div class="mono" style="margin-top:4px;opacity:0.85">${res.samplePaths.map((p) => esc(p)).join(" · ")}</div>` : ""}
      `;
    } catch (e) {
      previewBox.className = "test-banner err";
      previewBox.textContent = String(e);
    }
  });

  dialog.querySelector<HTMLFormElement>("#mapping-form")!.addEventListener("submit", async (e) => {
    e.preventDefault();
    await SyncService.saveMapping(ruleForm.buildMapping());
    dialog.close("save");
    await onSaved();
  });

  dialog.showModal();
}
