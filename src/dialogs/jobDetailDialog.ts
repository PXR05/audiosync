import { SyncService, type SyncJob } from "../mygo";
import { bindDialogClose, createDialog, renderDialogHead } from "../lib/dialog";
import {
  esc,
  fmtBytes,
  fmtSpeed,
  fmtTime,
  isActiveJob,
  jobProgressPct,
  jobStatsSummary,
  jobStatusClass,
} from "../lib/format";
import { icons } from "../lib/icons";
import { renderEmptyCard, renderProgressBar } from "../lib/ui";

export function openJobDetailDialog(
  jobId: string,
  getJobs: () => SyncJob[]
): void {
  const job = getJobs().find((j) => j.id === jobId);
  if (!job) return;

  const dialog = createDialog({
    id: "job-detail-dialog",
    className: "dialog-wide",
    labelledBy: "job-detail-title",
  });
  dialog.dataset.jobId = jobId;

  dialog.innerHTML = `
    ${renderDialogHead("job-detail-title", esc(job.deviceName))}
    <div class="dialog-body">
      <section class="dialog-section">
        <div class="dialog-section-head">
          <div class="dialog-section-head-left">
            <span class="status-dot live" id="jd-dot"></span>
            <span class="row-sub mono" id="jd-speed">${fmtSpeed(job.speedBps)}</span>
          </div>
          <span class="pill live" id="jd-status">${esc(job.status)}</span>
        </div>
        <div class="dialog-band sheen" style="gap:10px">
          <div class="row-sub" id="jd-summary"></div>
          ${renderProgressBar(0, "live", 'id="jd-overall-fill"')}
        </div>
      </section>

      <section class="dialog-section">
        <div class="dialog-section-head">
          <div class="dialog-section-head-left">
            <span class="section-label">Concurrent transfers</span>
            <span class="pane-count" id="jd-transfer-count">0</span>
          </div>
        </div>
        <div id="jd-transfers"></div>
      </section>
    </div>
    <div class="dialog-foot">
      <button type="button" class="btn-sm btn-danger dialog-foot-lead" id="jd-cancel">Cancel sync</button>
      <button type="button" class="btn-primary btn-sm" data-close>Done</button>
    </div>
  `;

  bindDialogClose(dialog, "close");
  dialog.querySelector("#jd-cancel")?.addEventListener("click", () => {
    void SyncService.cancelJob(jobId);
  });

  patchJobDetailModal(getJobs());
  dialog.showModal();
}

export function patchJobDetailModal(jobs: SyncJob[]): void {
  const dialog = document.getElementById("job-detail-dialog") as HTMLDialogElement | null;
  if (!dialog) return;
  const jobId = dialog.dataset.jobId;
  const job = jobs.find((j) => j.id === jobId);
  if (!job) return;

  const running = isActiveJob(job);
  const pct = jobProgressPct(job);

  const dotEl = dialog.querySelector<HTMLElement>("#jd-dot");
  const statusEl = dialog.querySelector<HTMLElement>("#jd-status");
  const speedEl = dialog.querySelector<HTMLElement>("#jd-speed");
  const fillEl = dialog.querySelector<HTMLElement>("#jd-overall-fill");
  const summaryEl = dialog.querySelector<HTMLElement>("#jd-summary");
  const cancelBtn = dialog.querySelector<HTMLButtonElement>("#jd-cancel");
  const transferCountEl = dialog.querySelector<HTMLElement>("#jd-transfer-count");

  if (dotEl) {
    dotEl.className = `status-dot ${running ? "live" : job.status === "completed" ? "online" : ""}`;
  }
  if (statusEl) {
    statusEl.className = `pill ${jobStatusClass(job.status, "live")}`;
    statusEl.textContent = job.status;
  }
  if (speedEl) speedEl.textContent = running ? fmtSpeed(job.speedBps) : fmtTime(job.finishedAt || job.startedAt);
  if (fillEl) {
    fillEl.className = `progress-fill ${job.status === "completed" ? "ok" : running ? "live" : ""}`;
    fillEl.style.width = `${pct}%`;
  }
  if (summaryEl) {
    summaryEl.textContent = `${job.filesDone}/${job.filesTotal} files · ${jobStatsSummary(job)}`;
  }
  if (cancelBtn) {
    cancelBtn.style.display = running ? "inline-flex" : "none";
  }

  const listEl = dialog.querySelector<HTMLElement>("#jd-transfers");
  if (!listEl) return;

  const transfers = job.activeTransfers || [];
  if (transferCountEl) {
    transferCountEl.textContent = String(transfers.length);
  }
  if (transfers.length === 0) {
    listEl.innerHTML = renderEmptyCard({
      icon: icons.mappings(18),
      message: running ? "Preparing next batch..." : "All transfers finished.",
      pane: true,
    });
    return;
  }

  const existingRows = new Map<string, HTMLElement>();
  listEl.querySelectorAll<HTMLElement>("[data-transfer-id]").forEach((el) => {
    existingRows.set(el.dataset.transferId || "", el);
  });

  if (existingRows.size === 0) {
    listEl.innerHTML = "";
  }

  const activeIds = new Set(transfers.map((t) => t.id));
  for (const [id, el] of existingRows) {
    if (!activeIds.has(id)) {
      el.remove();
    }
  }

  for (const t of transfers) {
    const tPct = t.bytesTotal > 0 ? Math.min(100, Math.round((t.bytesDone / t.bytesTotal) * 100)) : 0;
    const stageClass = t.stage === "converting" ? "warn" : t.stage === "downloading" ? "live" : "accent";
    const stageLabel = t.stage === "converting" ? "Converting" : t.stage === "downloading" ? "Downloading" : "Writing";
    const bytesText = t.bytesTotal > 0 ? `${fmtBytes(t.bytesDone)} / ${fmtBytes(t.bytesTotal)}` : fmtBytes(t.bytesDone);

    let row = existingRows.get(t.id);
    if (!row) {
      row = document.createElement("div");
      row.className = "transfer-row";
      row.dataset.transferId = t.id;
      row.innerHTML = `
        <div class="row-between">
          <div style="min-width:0;flex:1">
            <div class="row-title" style="font-size:0.9rem" data-tr-name></div>
            <div class="row-sub mono" style="font-size:0.78rem" data-tr-path></div>
          </div>
          <span class="pill" data-tr-stage></span>
        </div>
        ${renderProgressBar(0, "", "data-tr-fill")}
        <div class="row-sub mono" style="font-size:0.76rem" data-tr-bytes></div>
      `;
      listEl.appendChild(row);
    }

    const nameEl = row.querySelector<HTMLElement>("[data-tr-name]");
    const pathEl = row.querySelector<HTMLElement>("[data-tr-path]");
    const stageEl = row.querySelector<HTMLElement>("[data-tr-stage]");
    const tFillEl = row.querySelector<HTMLElement>("[data-tr-fill]");
    const bytesEl = row.querySelector<HTMLElement>("[data-tr-bytes]");

    if (nameEl) nameEl.textContent = t.filename;
    if (pathEl) pathEl.textContent = t.relPath;
    if (stageEl) {
      stageEl.className = `pill ${stageClass}`;
      stageEl.textContent = stageLabel;
    }
    if (tFillEl) {
      tFillEl.className = `progress-fill ${t.stage === "converting" ? "warn" : "live"}`;
      tFillEl.style.width = `${tPct}%`;
    }
    if (bytesEl) bytesEl.textContent = bytesText;
  }
}
