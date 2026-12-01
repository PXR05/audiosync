import { icons } from "./icons";

export function attachDialogFallbacks(dialog: HTMLDialogElement): void {
  dialog.addEventListener("close", () => {
    dialog.returnValue = "";
  });
  if (!("closedBy" in HTMLDialogElement.prototype)) {
    let pressedOutside = false;
    const isOutside = (e: PointerEvent) => {
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    dialog.addEventListener("pointerdown", (e) => {
      pressedOutside = isOutside(e);
    });
    dialog.addEventListener("pointerup", (e) => {
      if (pressedOutside && isOutside(e)) {
        dialog.close();
      }
    });
  }
}

export interface CreateDialogOptions {
  id: string;
  className?: string;
  labelledBy: string;
}

export function createDialog(opts: CreateDialogOptions): HTMLDialogElement {
  document.getElementById(opts.id)?.remove();

  const dialog = document.createElement("dialog");
  dialog.id = opts.id;
  if (opts.className) {
    dialog.className = opts.className;
  }
  dialog.setAttribute("closedby", "any");
  dialog.setAttribute("aria-labelledby", opts.labelledBy);
  attachDialogFallbacks(dialog);
  document.body.appendChild(dialog);
  return dialog;
}

export function renderDialogHead(titleId: string, title: string, extraLeftHtml = ""): string {
  return `
    <div class="dialog-head">
      ${
        extraLeftHtml
          ? `<div class="dialog-head-group">${extraLeftHtml}<h1 id="${titleId}">${title}</h1></div>`
          : `<h1 id="${titleId}">${title}</h1>`
      }
      <button type="button" class="btn-ghost btn-icon-sm" data-close aria-label="Close" title="Close">${icons.close(16)}</button>
    </div>
  `;
}

export function bindDialogClose(dialog: HTMLDialogElement, returnValue = "cancel"): void {
  dialog.querySelectorAll("[data-close]").forEach((b) =>
    b.addEventListener("click", () => dialog.close(returnValue))
  );
}
