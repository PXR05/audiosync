import { SyncService, type Source } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { mountSourceForm } from "../components/sourceForm";

export function openSourceDialog(
  existing: Source | undefined,
  onSaved: () => Promise<void>
): void {
  const dialog = createDialog({
    id: "source-dialog",
    className: "dialog-tabbed",
    labelledBy: "source-dialog-title",
  });

  dialog.innerHTML = `
    ${renderDialogHead("source-dialog-title", existing ? "Edit source" : "Add music source")}
    <form id="source-form" class="dialog-form">
      <div class="dialog-body" id="source-form-mount"></div>
      <div class="dialog-foot">
        ${existing ? `<button type="button" class="btn-ghost btn-sm btn-danger" id="btn-delete-source" style="margin-right:auto">Delete</button>` : ""}
        <button type="button" class="btn-sm" id="btn-test-modal">Test</button>
        <button type="button" class="btn-ghost btn-sm" data-close>Cancel</button>
        <button type="submit" class="btn-primary btn-sm">Save</button>
      </div>
    </form>
  `;

  const sourceForm = mountSourceForm(dialog.querySelector<HTMLElement>("#source-form-mount")!, {
    existing,
    showEnabledToggle: true,
    showDescriptions: false,
  });

  bindDialogClose(dialog);

  dialog.querySelector("#btn-delete-source")?.addEventListener("click", async () => {
    if (!existing) return;
    await SyncService.deleteSource(existing.id);
    dialog.close("delete");
    await onSaved();
  });

  dialog.querySelector("#btn-test-modal")?.addEventListener("click", () => {
    void sourceForm.testConnection();
  });

  dialog.querySelector<HTMLFormElement>("#source-form")!.addEventListener("submit", async (e) => {
    e.preventDefault();
    await SyncService.saveSource(sourceForm.buildSource());
    dialog.close("save");
    await onSaved();
  });

  dialog.showModal();
}
