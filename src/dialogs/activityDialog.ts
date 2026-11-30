import type { AppState } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { esc, fmtTime, jobStatsSummary, jobStatusClass } from "../lib/format";

export function openActivityDialog(state: AppState): void {
  const dialog = createDialog({
    id: "activity-dialog",
    labelledBy: "activity-dialog-title",
  });

  const jobs = state.jobs.slice(0, 8);
  const logs = [...state.logs].reverse().slice(0, 60);

  dialog.innerHTML = `
    ${renderDialogHead("activity-dialog-title", "Activity &amp; logs")}
    <div class="dialog-body">
      <div class="section-label">Recent sync jobs</div>
      ${
        jobs.length === 0
          ? `<div class="row-sub">No sync jobs recorded yet.</div>`
          : `<div class="stack">
              ${jobs
                .map(
                  (j) => `
                  <div class="row-card" style="padding:11px 14px">
                    <div class="row-card-body">
                      <div class="row-title" style="font-size:0.95rem">${esc(j.deviceName)}</div>
                      <div class="row-sub">${jobStatsSummary(j)}</div>
                    </div>
                    <span class="pill ${jobStatusClass(j.status, "accent")}">${esc(j.status)}</span>
                  </div>
                `
                )
                .join("")}
            </div>`
      }

      <div class="section-label" style="margin-top:6px">Event log</div>
      <div class="log-feed">
        ${
          logs.length === 0
            ? `<div class="row-sub" style="padding:6px">No events yet.</div>`
            : logs
                .map(
                  (l) => `
                  <div class="log-item">
                    <span class="log-ts">${fmtTime(l.timestamp)}</span>
                    <span class="pill ${l.level === "error" ? "danger" : l.level === "warn" ? "warn" : ""}">${esc(l.level)}</span>
                    <span>${esc(l.message)}</span>
                  </div>
                `
                )
                .join("")
        }
      </div>
    </div>
    <div class="dialog-foot">
      <button type="button" class="btn-primary btn-sm" data-close>Done</button>
    </div>
  `;

  bindDialogClose(dialog, "close");
  dialog.showModal();
}
