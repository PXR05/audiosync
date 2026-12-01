import { SyncService, type CatalogItem, type SourceCatalog, type SyncFilterType } from "../mygo";
import { esc } from "../lib/format";
import { icons } from "../lib/icons";
import { renderEmptyCard } from "../lib/ui";

export interface ScopeState {
  filterType: SyncFilterType;
  selectedValues: string[];
  selectedLabels: string[];
}

export function mountScopePicker(
  container: HTMLElement,
  getSourceId: () => string,
  initial: ScopeState
): { getValue: () => ScopeState; reloadCatalog: () => void } {
  let filterType: SyncFilterType = (initial.filterType as SyncFilterType) || "all";
  const selected = new Map<string, string>();
  initial.selectedValues.forEach((v, i) => {
    selected.set(v, initial.selectedLabels[i] || v);
  });

  let catalog: SourceCatalog | null = null;
  let loadedSourceId = "";
  let loading = false;
  let loadErr = "";
  let search = "";

  const ensureCatalog = async () => {
    const sid = getSourceId();
    if (!sid || (catalog && loadedSourceId === sid)) return;
    loading = true;
    loadErr = "";
    render();
    try {
      catalog = await SyncService.browseSourceCatalog(sid);
      loadedSourceId = sid;
    } catch (e) {
      loadErr = String(e);
      catalog = null;
    } finally {
      loading = false;
      render();
    }
  };

  const getItems = (): CatalogItem[] => {
    if (!catalog) return [];
    if (filterType === "artists") return catalog.artists;
    if (filterType === "albums") return catalog.albums;
    if (filterType === "playlists") return catalog.playlists;
    return [];
  };

  const render = () => {
    const items = getItems();
    const q = search.trim().toLowerCase();
    const visible = q
      ? items.filter(
          (it) =>
            it.name.toLowerCase().includes(q) ||
            (it.subtitle && it.subtitle.toLowerCase().includes(q))
        )
      : items;

    container.innerHTML = `
      <div class="scope-head-band">
        <span class="scope-head-label">What to sync</span>
        <div class="segmented" role="group" aria-label="Sync scope">
          <button type="button" data-scope="all" class="${filterType === "all" ? "active" : ""}">All</button>
          <button type="button" data-scope="artists" class="${filterType === "artists" ? "active" : ""}">Artists</button>
          <button type="button" data-scope="albums" class="${filterType === "albums" ? "active" : ""}">Albums</button>
          <button type="button" data-scope="playlists" class="${filterType === "playlists" ? "active" : ""}">Playlists</button>
        </div>
      </div>

      ${
        filterType === "all"
          ? renderEmptyCard({
              icon: icons.mappings(18),
              message: "Syncs everything available from this source.",
              pane: true,
            })
          : `
            <div class="scope-box">
              <div class="scope-toolbar">
                <input type="text" data-scope-search placeholder="Filter ${esc(filterType)}..." value="${esc(search)}" />
                <span class="scope-count${selected.size > 0 ? " active" : ""}" data-scope-count>${selected.size} selected</span>
                <button type="button" class="btn-sm" data-scope-all>Select all</button>
                <button type="button" class="btn-sm btn-ghost" data-scope-clear>Clear</button>
              </div>
              ${
                loading
                  ? renderEmptyCard({
                      icon: icons.refresh(18),
                      message: `Loading ${esc(filterType)} from source...`,
                      pane: true,
                    })
                  : loadErr
                    ? `<div class="test-banner flush err">${esc(loadErr)}</div>`
                    : visible.length === 0
                      ? renderEmptyCard({
                          icon: icons.mappings(18),
                          message: `No ${esc(filterType)} found in this source.`,
                          pane: true,
                        })
                      : `<div class="scope-list">
                          ${visible
                            .slice(0, 200)
                            .map((it) => {
                              const checked = selected.has(it.id);
                              return `
                                <label class="scope-item">
                                  <input type="checkbox" data-scope-id="${esc(it.id)}" data-scope-label="${esc(it.name)}" ${checked ? "checked" : ""} />
                                  <span class="scope-item-name">${esc(it.name)}${it.subtitle ? ` <span class="scope-item-sub">· ${esc(it.subtitle)}</span>` : ""}</span>
                                  <span class="pane-count">${it.count}</span>
                                </label>
                              `;
                            })
                            .join("")}
                        </div>`
              }
            </div>
          `
      }
    `;

    container.querySelectorAll<HTMLButtonElement>("[data-scope]").forEach((btn) =>
      btn.addEventListener("click", () => {
        const next = btn.dataset.scope as SyncFilterType;
        if (next === filterType) return;
        filterType = next;
        selected.clear();
        search = "";
        render();
        if (filterType !== "all") {
          void ensureCatalog();
        }
      })
    );

    const searchInput = container.querySelector<HTMLInputElement>("[data-scope-search]");
    searchInput?.addEventListener("input", () => {
      search = searchInput.value;
      const pos = searchInput.selectionStart || search.length;
      render();
      const nextInp = container.querySelector<HTMLInputElement>("[data-scope-search]");
      if (nextInp) {
        nextInp.focus();
        nextInp.setSelectionRange(pos, pos);
      }
    });

    container.querySelector("[data-scope-all]")?.addEventListener("click", () => {
      visible.forEach((it) => selected.set(it.id, it.name));
      render();
    });

    container.querySelector("[data-scope-clear]")?.addEventListener("click", () => {
      selected.clear();
      render();
    });

    container.querySelectorAll<HTMLInputElement>("[data-scope-id]").forEach((chk) =>
      chk.addEventListener("change", () => {
        const id = chk.dataset.scopeId || "";
        const label = chk.dataset.scopeLabel || id;
        if (chk.checked) {
          selected.set(id, label);
        } else {
          selected.delete(id);
        }
        const badge = container.querySelector("[data-scope-count]");
        if (badge) {
          badge.textContent = `${selected.size} selected`;
          badge.classList.toggle("active", selected.size > 0);
        }
      })
    );
  };

  render();
  if (filterType !== "all") {
    void ensureCatalog();
  }

  return {
    getValue: () => ({
      filterType,
      selectedValues: Array.from(selected.keys()),
      selectedLabels: Array.from(selected.values()),
    }),
    reloadCatalog: () => {
      catalog = null;
      loadedSourceId = "";
      selected.clear();
      if (filterType !== "all") {
        void ensureCatalog();
      }
    },
  };
}
