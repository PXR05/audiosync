import { SyncService, type AppState, type Source } from "../mygo";
import { describeSource, esc } from "../lib/format";
import { icons, sourceTypeIcon } from "../lib/icons";
import { renderEmptyCard, renderPageHead } from "../lib/ui";

export function renderSources(state: AppState): string {
  const { sources } = state.config;

  return `
    ${renderPageHead({
      title: "Sources",
      subtitle: "Music servers and local folders you sync from.",
      actionsHtml: `<button type="button" class="icon-btn dark" data-action="add-source" title="Add source" aria-label="Add source">${icons.plus(18)}</button>`,
    })}

    ${
      sources.length === 0
        ? renderEmptyCard({
            icon: icons.sources(20),
            title: "No music sources yet",
            message: "Add AudioStream, Subsonic / Navidrome, Jellyfin, an SMB share, or a local folder.",
            actionHtml: `<button type="button" class="btn-primary btn-sm" data-action="add-source" style="margin-top:4px">Add source</button>`,
          })
        : `<div class="stack">
            ${sources.map((s) => renderSourceRow(s)).join("")}
          </div>`
    }
  `;
}

function renderSourceRow(s: Source): string {
  return `
    <div class="row-card clickable" data-action="edit-source" data-id="${esc(s.id)}">
      <div class="squircle">${sourceTypeIcon(s.type, 18)}</div>
      <div class="row-card-body">
        <div class="row-title">${esc(s.name)}</div>
        <div class="row-sub" id="src-sub-${esc(s.id)}">${esc(describeSource(s))}${!s.enabled ? " · Paused" : ""}</div>
      </div>
      <button type="button" class="btn-sm" data-action="test-source" data-id="${esc(s.id)}">Test</button>
    </div>
  `;
}

export function bindSourceEvents(
  root: HTMLElement,
  state: AppState,
  onOpenEditor: (source?: Source) => void
): void {
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-source"]').forEach((btn) =>
    btn.addEventListener("click", () => onOpenEditor(undefined))
  );

  root.querySelectorAll<HTMLElement>('[data-action="edit-source"]').forEach((row) =>
    row.addEventListener("click", () => {
      const src = state.config.sources.find((s) => s.id === row.dataset.id);
      if (src) onOpenEditor(src);
    })
  );

  root.querySelectorAll<HTMLButtonElement>('[data-action="test-source"]').forEach((btn) =>
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      const src = state.config.sources.find((s) => s.id === btn.dataset.id);
      if (!src) return;
      const subEl = root.querySelector<HTMLElement>(`#src-sub-${CSS.escape(src.id)}`);
      btn.disabled = true;
      btn.textContent = "Testing...";
      try {
        const res = await SyncService.testSource(src);
        if (subEl) {
          subEl.style.color = res.ok ? "var(--ok)" : "var(--danger)";
          subEl.textContent = res.message;
        }
      } catch (err) {
        if (subEl) {
          subEl.style.color = "var(--danger)";
          subEl.textContent = String(err);
        }
      } finally {
        btn.disabled = false;
        btn.textContent = "Test";
      }
    })
  );
}
