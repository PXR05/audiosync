import type { AppState } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import { esc, fmtTime, jobStatsSummary, jobStatusClass } from "../lib/format";
import { icons } from "../lib/icons";
import { renderEmptyCard } from "../lib/ui";

export function openActivityDialog(state: AppState): void {
  const dialog = createDialog({
    id: "activity-dialog",
    className: "dialog-wide",
    labelledBy: "activity-dialog-title",
  });

  const jobs = state.jobs.slice(0, 8);
  const logs = [...state.logs].reverse().slice(0, 60);

  dialog.innerHTML = `
    ${renderDialogHead("activity-dialog-title", "Activity &amp; logs")}
    <div class="dialog-body">
      <section class="dialog-section">
        <div class="dialog-section-head">
          <div class="dialog-section-head-left">
            <span class="section-label">Recent sync jobs</span>
            <span class="pane-count">${jobs.length}</span>
          </div>
        </div>
        ${
          jobs.length === 0
            ? renderEmptyCard({
                icon: icons.mappings(18),
                message: "No sync jobs recorded yet.",
                pane: true,
              })
            : `<div class="grid-list">
                ${jobs
                  .map(
                    (j, i) => `
                    <div class="grid-row">
                      <span class="row-idx">${String(i + 1).padStart(2, "0")}</span>
                      <div class="row-card-body">
                        <div class="row-title">${esc(j.deviceName)}</div>
                        <div class="row-sub">${jobStatsSummary(j)}</div>
                      </div>
                      <span class="pill dialog-row-pill ${jobStatusClass(j.status, "accent")}">${esc(j.status)}</span>
                    </div>
                  `
                  )
                  .join("")}
              </div>`
        }
      </section>

      <section class="dialog-section">
        <div class="dialog-section-head">
          <div class="dialog-section-head-left">
            <span class="section-label">Event log</span>
            <span class="pane-count">${logs.length}</span>
          </div>
        </div>
        ${
          logs.length === 0
            ? renderEmptyCard({
                icon: icons.sources(18),
                message: "No events yet.",
                pane: true,
              })
            : `<div class="log-feed">
                ${logs
                  .map(
                    (l) => `
                    <div class="log-item">
                      <span class="log-ts">${fmtTime(l.timestamp)}</span>
                      <span class="pill ${l.level === "error" ? "danger" : l.level === "warn" ? "warn" : ""}">${esc(l.level)}</span>
                      <span>${esc(l.message)}</span>
                    </div>
                  `
                  )
                  .join("")}
              </div>`
        }
      </section>
    </div>
    <div class="dialog-foot">
      <button type="button" class="btn-primary btn-sm" data-close>Done</button>
    </div>
  `;

  bindDialogClose(dialog, "close");
  dialog.showModal();
}
