(() => {
  if (!Object.hasOwn(HTMLElement.prototype, "popover")) {
    import("https://unpkg.com/@oddbird/popover-polyfill@latest/dist/popover.min.js").catch(() => {});
  }

  const repo = "PXR05/audiosync";
  const apiUrl = `https://api.github.com/repos/${repo}/releases/latest`;
  const fallbackReleaseUrl = `https://github.com/${repo}/releases/latest`;

  const splitEl = document.getElementById("dl-split");
  const heroBtn = document.getElementById("hero-dl-btn");
  const triggerBtn = document.getElementById("dl-picker-trigger");
  const panelEl = document.getElementById("dl-picker-panel");
  const archRow = document.getElementById("dl-arch-row");
  const archUniversal = document.getElementById("dl-arch-universal");
  const pkgRow = document.getElementById("dl-pkg-row");
  const assetNameEl = document.getElementById("dl-asset-name");
  const versionEl = document.getElementById("latest-version");

  const osLabels = { windows: "Windows", macos: "macOS", linux: "Linux" };
  const archLabels = { amd64: "x64", arm64: "ARM64" };
  const pkgLabels = { deb: ".deb", rpm: ".rpm", targz: ".tar.gz" };

  function detectSync() {
    const ua = navigator.userAgent || "";
    const plat = navigator.platform || "";
    const isMobile = /Android|iPhone|iPad|iPod/i.test(ua);

    let os = "windows";
    let detectedDesktop = false;
    if (!isMobile) {
      if (/Win/i.test(plat) || /Windows/i.test(ua)) {
        os = "windows";
        detectedDesktop = true;
      } else if (/Mac/i.test(plat) || /Macintosh/i.test(ua)) {
        os = "macos";
        detectedDesktop = true;
      } else if (/Linux|X11/i.test(plat) || /Linux/i.test(ua)) {
        os = "linux";
        detectedDesktop = true;
      }
    }

    const isArm = /arm64|aarch64|armv8/i.test(ua) || /arm64|aarch64/i.test(plat);
    const arch = isArm ? "arm64" : "amd64";

    return { os, arch, pkg: "deb", detectedDesktop };
  }

  const state = detectSync();
  let userOverrode = false;
  let releaseAssets = [];

  function findAsset(os, arch, pkg) {
    const match = (re) => releaseAssets.find((a) => re.test(a.name || "")) || null;
    if (os === "windows") {
      return arch === "arm64" ? match(/setup.*arm64\.exe$/i) : match(/setup.*amd64\.exe$/i);
    }
    if (os === "macos") {
      return match(/\.dmg$/i);
    }
    if (pkg === "rpm") {
      return arch === "arm64" ? match(/aarch64\.rpm$/i) : match(/x86_64\.rpm$/i);
    }
    if (pkg === "targz") {
      return arch === "arm64" ? match(/linux-arm64\.tar\.gz$/i) : match(/linux-amd64\.tar\.gz$/i);
    }
    return arch === "arm64" ? match(/arm64\.deb$/i) : match(/amd64\.deb$/i);
  }

  function defaultFilename(os, arch, pkg) {
    if (os === "windows") return `audiosync-setup-${arch}.exe`;
    if (os === "macos") return "audiosync.dmg";
    if (pkg === "rpm") return `audiosync.${arch === "arm64" ? "aarch64" : "x86_64"}.rpm`;
    if (pkg === "targz") return `audiosync-linux-${arch}.tar.gz`;
    return `audiosync_${arch}.deb`;
  }

  function render() {
    if (!heroBtn || !panelEl) return;

    panelEl.querySelectorAll("[data-os]").forEach((btn) => {
      btn.setAttribute("aria-pressed", String(btn.dataset.os === state.os));
    });
    panelEl.querySelectorAll("[data-arch]").forEach((btn) => {
      btn.setAttribute("aria-pressed", String(btn.dataset.arch === state.arch));
    });
    panelEl.querySelectorAll("[data-pkg]").forEach((btn) => {
      btn.setAttribute("aria-pressed", String(btn.dataset.pkg === state.pkg));
    });

    const isMac = state.os === "macos";
    const isLinux = state.os === "linux";
    if (archRow) archRow.hidden = isMac;
    if (archUniversal) archUniversal.hidden = !isMac;
    if (pkgRow) pkgRow.hidden = !isLinux;

    const asset = findAsset(state.os, state.arch, state.pkg);
    const url = asset?.browser_download_url || fallbackReleaseUrl;
    heroBtn.setAttribute("href", url);

    if (userOverrode || state.detectedDesktop) {
      if (isMac) {
        heroBtn.textContent = "Download for macOS";
      } else if (isLinux) {
        heroBtn.textContent = `Download for Linux (${archLabels[state.arch]} ${pkgLabels[state.pkg]})`;
      } else {
        heroBtn.textContent = `Download for ${osLabels[state.os]} (${archLabels[state.arch]})`;
      }
    } else {
      heroBtn.textContent = "Download";
    }

    if (assetNameEl) {
      assetNameEl.textContent = asset?.name || defaultFilename(state.os, state.arch, state.pkg);
    }
  }

  function positionPopoverFallback() {
    if (!panelEl || !splitEl || CSS.supports("position-area: block-end")) return;
    if (!panelEl.matches(":popover-open")) return;

    const anchor = splitEl.getBoundingClientRect();
    const panel = panelEl.getBoundingClientRect();
    const pad = 16;
    const gap = 6;

    let top = anchor.bottom + gap;
    if (top + panel.height > window.innerHeight - pad && anchor.top - gap - panel.height >= pad) {
      top = anchor.top - gap - panel.height;
    }
    const left = Math.max(pad, Math.min(anchor.left, window.innerWidth - panel.width - pad));

    panelEl.style.top = `${Math.round(top)}px`;
    panelEl.style.left = `${Math.round(left)}px`;
  }

  panelEl?.addEventListener("click", (e) => {
    const btn = e.target.closest("button");
    if (!btn) return;
    if (btn.dataset.os) {
      state.os = btn.dataset.os;
      state.detectedDesktop = true;
      userOverrode = true;
      render();
      positionPopoverFallback();
    } else if (btn.dataset.arch) {
      state.arch = btn.dataset.arch;
      state.detectedDesktop = true;
      userOverrode = true;
      render();
    } else if (btn.dataset.pkg) {
      state.pkg = btn.dataset.pkg;
      state.detectedDesktop = true;
      userOverrode = true;
      render();
    }
  });

  panelEl?.addEventListener("toggle", (e) => {
    const isOpen = e.newState === "open";
    triggerBtn?.setAttribute("aria-expanded", String(isOpen));
    if (isOpen) positionPopoverFallback();
  });

  window.addEventListener("resize", positionPopoverFallback);

  heroBtn?.addEventListener("click", () => {
    if (panelEl?.matches(":popover-open")) {
      panelEl.hidePopover();
    }
  });

  render();

  if (navigator.userAgentData?.getHighEntropyValues) {
    navigator.userAgentData
      .getHighEntropyValues(["architecture", "platform"])
      .then((ua) => {
        if (userOverrode) return;
        const p = (ua.platform || "").toLowerCase();
        if (p.includes("win")) {
          state.os = "windows";
          state.detectedDesktop = true;
        } else if (p.includes("mac")) {
          state.os = "macos";
          state.detectedDesktop = true;
        } else if (p.includes("linux")) {
          state.os = "linux";
          state.detectedDesktop = true;
        }
        if ((ua.architecture || "").toLowerCase().includes("arm")) {
          state.arch = "arm64";
        } else if ((ua.architecture || "").toLowerCase().includes("x86")) {
          state.arch = "amd64";
        }
        render();
      })
      .catch(() => {});
  }

  fetch(apiUrl, { headers: { Accept: "application/vnd.github+json" } })
    .then((res) => (res.ok ? res.json() : null))
    .then((release) => {
      if (!release || !release.tag_name) return;

      if (versionEl) {
        versionEl.textContent = release.tag_name;
      }

      releaseAssets = Array.isArray(release.assets) ? release.assets : [];

      render();
    })
    .catch(() => {});
})();
