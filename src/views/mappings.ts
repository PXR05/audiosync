import type { AppState, SyncMapping } from "../mygo";
import { icons } from "../lib/icons";
import { bindRuleItemEvents, renderEmptyCard, renderPageHead, renderRuleItem } from "../lib/ui";

export function renderMappings(state: AppState): string {
  const { sources, devices, mappings } = state.config;
  const lookups = {
    sourceById: new Map(sources.map((s) => [s.id, s])),
    deviceById: new Map(devices.map((d) => [d.id, d])),
    statusById: new Map(state.statuses.map((s) => [s.device.id, s])),
  };
  const canCreate = sources.length > 0 && devices.length > 0;

  return `
    ${renderPageHead({
      title: "Sync rules",
      subtitle: "Choose which music goes to each device folder.",
      actionsHtml: `<button type="button" class="icon-btn dark" data-action="add-mapping" title="New rule" aria-label="New rule" ${!canCreate ? "disabled" : ""}>${icons.plus(18)}</button>`,
    })}

    ${
      !canCreate
        ? renderEmptyCard({
            icon: icons.mappings(20),
            title: "Add a source and a device first",
            message: "Once you have at least one source and one device, you can link them here.",
          })
        : mappings.length === 0
          ? renderEmptyCard({
              icon: icons.mappings(20),
              title: "No sync rules yet",
              message: "Create a rule to sync an entire library or pick specific albums, artists, or playlists.",
              actionHtml: `<button type="button" class="btn-primary btn-sm" data-action="add-mapping" style="margin-top:4px">New rule</button>`,
            })
          : `<div class="stack">
              ${mappings.map((m) => renderRuleItem(m, lookups, "row")).join("")}
            </div>`
    }
  `;
}

export function bindMappingEvents(
  root: HTMLElement,
  state: AppState,
  onOpenEditor: (mapping?: SyncMapping) => void
): void {
  root.querySelectorAll<HTMLButtonElement>('[data-action="add-mapping"]').forEach((btn) =>
    btn.addEventListener("click", () => onOpenEditor(undefined))
  );
  bindRuleItemEvents(root, state.config.mappings, onOpenEditor);
}
