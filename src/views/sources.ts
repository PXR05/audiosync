import type { AppState, Source } from "../mygo";
import { icons } from "../lib/icons";
import { bindSourceItemEvents, renderEmptyCard, renderPageHead, renderSourceItem } from "../lib/ui";

export function renderSources(state: AppState): string {
  const { sources } = state.config;

  return `
    ${renderPageHead({
      title: "Sources",
      actionsHtml: `<button type="button" class="icon-btn dark" data-action="add-source" title="Add source" aria-label="Add source">${icons.plus(18)}</button>`,
    })}

    <div class="subview-body">
      ${
        sources.length === 0
          ? renderEmptyCard({
              icon: icons.sources(20),
              title: "No music sources yet",
              message: "Add AudioStream, Subsonic / Navidrome, Jellyfin, an SMB share, or a local folder.",
              actionHtml: `<button type="button" class="btn-primary btn-sm" data-action="add-source" style="margin-top:4px">Add source</button>`,
              pane: true,
            })
          : `<div class="grid-list subview-list">
              ${sources.map((s, i) => renderSourceItem(s, "grid", i + 1)).join("")}
            </div>`
      }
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

  bindSourceItemEvents(root, state.config.sources, onOpenEditor);
}
