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
  const pkgLabels = { deb: ".deb", rpm: ".rpm", appimage: ".AppImage", targz: ".tar.gz" };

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
    if (pkg === "appimage") {
      return arch === "arm64" ? match(/aarch64\.AppImage$/i) : match(/x86_64\.AppImage$/i);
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
    if (pkg === "appimage") return `audiosync-${arch === "arm64" ? "aarch64" : "x86_64"}.AppImage`;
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
    if (pkgRow) {
      pkgRow.inert = !isLinux;
      pkgRow.setAttribute("aria-hidden", String(!isLinux));
    }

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

  const cacheKey = "audiosync:latest-release";
  const cacheTtlMs = 10 * 60 * 1000;

  function applyRelease(release) {
    if (!release || !release.tag_name) return false;
    if (versionEl) {
      versionEl.textContent = release.tag_name;
    }
    releaseAssets = Array.isArray(release.assets) ? release.assets : [];
    render();
    return true;
  }

  let hasFreshCache = false;
  try {
    const raw = sessionStorage.getItem(cacheKey);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (parsed && Date.now() - parsed.ts < cacheTtlMs && applyRelease(parsed.release)) {
        hasFreshCache = true;
      }
    }
  } catch {}

  if (!hasFreshCache) {
    fetch(apiUrl, { headers: { Accept: "application/vnd.github+json" } })
      .then((res) => (res.ok ? res.json() : null))
      .then((release) => {
        if (!release || !release.tag_name) return null;
        applyRelease(release);
        try {
          const compact = {
            tag_name: release.tag_name,
            assets: (Array.isArray(release.assets) ? release.assets : []).map((a) => ({
              name: a.name,
              browser_download_url: a.browser_download_url,
            })),
          };
          sessionStorage.setItem(cacheKey, JSON.stringify({ ts: Date.now(), release: compact }));
        } catch {}
        return release;
      })
      .then((release) => {
        if (release) return null;
        return fetch("release.json", { cache: "no-cache" })
          .then((res) => (res.ok ? res.json() : null))
          .then((snapshot) => {
            applyRelease(snapshot);
          });
      })
      .catch(() => {
        fetch("release.json", { cache: "no-cache" })
          .then((res) => (res.ok ? res.json() : null))
          .then((snapshot) => {
            applyRelease(snapshot);
          })
          .catch(() => {});
      });
  }

  function initRulesFlow() {
    const flow = document.getElementById("rules-flow");
    const desktopStreamsGroup = document.getElementById("rf-streams-desktop");
    const mobileStreamsGroup = document.getElementById("rf-streams-mobile");
    const ambientPaths = Array.from(document.querySelectorAll(".rf-ambient"));
    if (!flow || !desktopStreamsGroup || !mobileStreamsGroup) return;

    const desktopIncomingD = {
      audiostream: "M 0 36 C 170 40, 320 138, 520 150",
      subsonic: "M 0 98 C 165 100, 335 148, 520 155",
      jellyfin: "M 0 160 L 520 160",
      local: "M 0 222 C 165 220, 335 172, 520 165",
      smb: "M 0 284 C 170 280, 320 182, 520 170",
    };

    const mobileIncomingD = {
      audiostream: "M 66 0 L 66 40 C 66 150, 160 205, 170 270",
      subsonic: "M 180 0 V 270",
      jellyfin: "M 294 0 L 294 40 C 294 150, 200 205, 190 270",
      local: "M 114 0 L 114 104 C 114 185, 168 220, 175 270",
      smb: "M 246 0 L 246 104 C 246 185, 192 220, 185 270",
    };

    const desktopDeviceX = { walkman: 700, car: 830, hiby: 960 };
    const mobileDeviceY = { walkman: 374, car: 442, hiby: 510 };

    const combos = [
      { source: "subsonic", device: "walkman" },
      { source: "smb", device: "walkman" },
      { source: "audiostream", device: "car" },
      { source: "local", device: "car" },
      { source: "subsonic", device: "hiby" },
      { source: "jellyfin", device: "hiby" },
    ];

    function configureRun(path, pulseLen, speedPx, delaySec, fallbackLen) {
      let len = 0;
      try {
        len = path.getTotalLength();
      } catch {}
      if (!len || !Number.isFinite(len)) len = fallbackLen;
      path.setAttribute("stroke-dasharray", `${pulseLen} ${Math.ceil(len + pulseLen)}`);
      path.style.setProperty("--from", String(pulseLen));
      path.style.setProperty("--to", String(-Math.ceil(len)));
      path.style.setProperty("--dur", `${(len / speedPx).toFixed(2)}s`);
      path.style.setProperty("--delay", `${delaySec.toFixed(2)}s`);
    }

    const desktopStreams = combos.map((c, i) => {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("class", "rf-stream");
      path.setAttribute("d", `${desktopIncomingD[c.source]} L 520 160 H ${desktopDeviceX[c.device]}`);
      desktopStreamsGroup.appendChild(path);
      return { path, i };
    });

    const mobileStreams = combos.map((c, i) => {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("class", "rf-stream");
      path.setAttribute("d", `${mobileIncomingD[c.source]} L 180 270 V ${mobileDeviceY[c.device]}`);
      mobileStreamsGroup.appendChild(path);
      return { path, i };
    });

    function measureAll() {
      ambientPaths.forEach((path, i) => {
        const isMobile = Boolean(path.closest(".rf-svg-mobile"));
        configureRun(path, isMobile ? 55 : 70, 240, -(i * 0.55), isMobile ? 260 : 480);
      });
      desktopStreams.forEach(({ path, i }) => configureRun(path, 110, 340, -(i * 0.65), 820));
      mobileStreams.forEach(({ path, i }) => configureRun(path, 85, 260, -(i * 0.55), 500));
    }

    const motionMq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const mobileMq = window.matchMedia("(max-width: 760px)");
    mobileMq.addEventListener?.("change", measureAll);

    let primaryIdx = 0;
    let secondaryIdx = 2;
    let timerId = 0;

    function applyState() {
      [desktopStreams, mobileStreams].forEach((list) => {
        list.forEach(({ path, i }) => {
          path.classList.toggle("is-active", i === primaryIdx);
          path.classList.toggle("is-secondary", i === secondaryIdx && i !== primaryIdx);
        });
      });
    }

    function pickRandomNext() {
      const candidates = combos
        .map((c, i) => ({ c, i }))
        .filter(({ i }) => i !== primaryIdx && i !== secondaryIdx);
      const pool = candidates.length ? candidates : combos.map((c, i) => ({ c, i })).filter(({ i }) => i !== primaryIdx);
      const distinct = pool.filter(
        ({ c }) => c.source !== combos[primaryIdx].source && c.device !== combos[primaryIdx].device
      );
      const list = distinct.length ? distinct : pool;
      return list[Math.floor(Math.random() * list.length)].i;
    }

    function scheduleNext() {
      clearTimeout(timerId);
      if (motionMq.matches) return;
      timerId = window.setTimeout(() => {
        secondaryIdx = primaryIdx;
        primaryIdx = pickRandomNext();
        applyState();
        scheduleNext();
      }, 3400);
    }

    measureAll();
    applyState();
    scheduleNext();
  }

  initRulesFlow();
})();
