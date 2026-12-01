import { SyncService, type AppState } from "../mygo";
import { createDialog, renderDialogHead } from "../lib/dialog";
import { icons } from "../lib/icons";
import { renderSwitchRow } from "../lib/ui";
import { mountSourceForm } from "../components/sourceForm";
import { mountDevicePicker, type DevicePickerHandle } from "../components/devicePicker";
import { mountRuleForm, type RuleFormHandle } from "../components/ruleForm";

export function openOnboardingWizard(
  initialState: AppState,
  onFinished: () => Promise<void>
): void {
  const dialog = createDialog({
    id: "onboarding-dialog",
    className: "onboarding-dialog",
    labelledBy: "onboarding-title",
  });

  let step = 0;
  let state = initialState;
  let createdSourceId = state.config.sources[0]?.id || "";
  let createdDeviceId = state.config.devices[0]?.id || "";
  let devicePickerHandle: DevicePickerHandle | null = null;

  const cleanupStep = () => {
    devicePickerHandle?.destroy();
    devicePickerHandle = null;
  };

  dialog.addEventListener("close", cleanupStep);

  const completeAndClose = async (syncNowDeviceId?: string) => {
    cleanupStep();
    const nextSettings = { ...state.config.settings, onboardingCompleted: true };
    await SyncService.updateSettings(nextSettings);
    if (syncNowDeviceId) {
      void SyncService.syncDevice(syncNowDeviceId);
    }
    dialog.close("done");
    await onFinished();
  };

  const renderDots = () =>
    `<div class="step-indicator">
      <span class="pane-count">0${step + 1}/04</span>
      <div class="step-dots">${[0, 1, 2, 3]
        .map((i) => `<span class="step-dot ${i === step ? "active" : i < step ? "done" : ""}"></span>`)
        .join("")}</div>
    </div>`;

  const bindWizardClose = () => {
    dialog.querySelector("[data-close]")?.addEventListener("click", () => void completeAndClose());
  };

  const renderStep = () => {
    cleanupStep();

    if (step === 0) {
      dialog.innerHTML = `
        <div class="dialog-head">
          ${renderDots()}
          <button type="button" class="btn-ghost btn-sm" id="ob-skip-all">Skip</button>
        </div>
        <div class="dialog-body">
          <div class="wizard-hero">
            <div class="squircle lg inverted">${icons.sparkles(22)}</div>
            <h1 id="onboarding-title">Welcome to AudioSync</h1>
            <p>Sync your music libraries to USB players, SD cards, and local folders.</p>
          </div>
          <div class="wizard-preview-grid">
            <div class="wizard-preview-card">
              <div class="row-between">
                <span class="row-idx">01</span>
                <div class="squircle sm">${icons.sources(16)}</div>
              </div>
              <div class="row-title" style="font-size:0.92rem">Connect music</div>
              <div class="row-sub">AudioStream, Navidrome, Jellyfin, SMB, or local folders.</div>
            </div>
            <div class="wizard-preview-card">
              <div class="row-between">
                <span class="row-idx">02</span>
                <div class="squircle sm ok">${icons.devices(16)}</div>
              </div>
              <div class="row-title" style="font-size:0.92rem">Pick device</div>
              <div class="row-sub">Auto-detects USB &amp; SD drives on plug-in.</div>
            </div>
            <div class="wizard-preview-card">
              <div class="row-between">
                <span class="row-idx">03</span>
                <div class="squircle sm">${icons.mappings(16)}</div>
              </div>
              <div class="row-title" style="font-size:0.92rem">Create rule</div>
              <div class="row-sub">Pick scope, folder layout, and optional audio conversion.</div>
            </div>
          </div>
        </div>
        <div class="dialog-foot">
          <button type="button" class="btn-primary" id="ob-start" autofocus>
            <span>Start setup</span>
            ${icons.arrowRight(15)}
          </button>
        </div>
      `;
      dialog.querySelector("#ob-skip-all")?.addEventListener("click", () => void completeAndClose());
      dialog.querySelector("#ob-start")?.addEventListener("click", () => {
        step = 1;
        renderStep();
      });
      return;
    }

    if (step === 1) {
      dialog.innerHTML = `
        ${renderDialogHead("onboarding-title", "Step 1 · Add music source", renderDots())}
        <form id="ob-source-form" class="dialog-form">
          <div class="dialog-body" id="ob-source-mount"></div>
          <div class="dialog-foot">
            <button type="button" class="btn-ghost btn-sm dialog-foot-lead" id="ob-back">Back</button>
            <button type="button" class="btn-sm" id="ob-test">Test</button>
            <button type="button" class="btn-ghost btn-sm" id="ob-skip-step">Skip</button>
            <button type="submit" class="btn-primary btn-sm">Save &amp; continue</button>
          </div>
        </form>
      `;

      const sourceForm = mountSourceForm(dialog.querySelector<HTMLElement>("#ob-source-mount")!, {
        showEnabledToggle: false,
        showDescriptions: true,
      });

      bindWizardClose();
      dialog.querySelector("#ob-back")?.addEventListener("click", () => {
        step = 0;
        renderStep();
      });
      dialog.querySelector("#ob-skip-step")?.addEventListener("click", () => {
        step = 2;
        renderStep();
      });
      dialog.querySelector("#ob-test")?.addEventListener("click", () => {
        void sourceForm.testConnection();
      });
      dialog.querySelector<HTMLFormElement>("#ob-source-form")!.addEventListener("submit", async (e) => {
        e.preventDefault();
        const saved = await SyncService.saveSource(sourceForm.buildSource());
        createdSourceId = saved.id;
        state = await SyncService.getState();
        step = 2;
        renderStep();
      });
      return;
    }

    if (step === 2) {
      dialog.innerHTML = `
        ${renderDialogHead("onboarding-title", "Step 2 · Choose target device", renderDots())}
        <div class="dialog-body" id="ob-device-mount"></div>
        <div class="dialog-foot">
          <button type="button" class="btn-ghost btn-sm dialog-foot-lead" id="ob-back">Back</button>
          <button type="button" class="btn-ghost btn-sm" id="ob-later">Plug in later</button>
        </div>
      `;

      devicePickerHandle = mountDevicePicker(dialog.querySelector<HTMLElement>("#ob-device-mount")!, {
        state,
        mode: "onboarding",
        onStateChanged: (next) => {
          state = next;
        },
        onSelectDevice: (deviceId) => {
          createdDeviceId = deviceId;
          step = 3;
          renderStep();
        },
      });

      bindWizardClose();
      dialog.querySelector("#ob-back")?.addEventListener("click", () => {
        step = 1;
        renderStep();
      });
      dialog.querySelector("#ob-later")?.addEventListener("click", () => {
        step = 3;
        renderStep();
      });
      return;
    }

    const sources = state.config.sources;
    const devices = state.config.devices;
    const canLink = sources.length > 0 && devices.length > 0;
    const initialDevId = createdDeviceId || devices[0]?.id || "";
    const isDevOnline = (id: string) => state.statuses.some((s) => s.device.id === id && s.connected);

    dialog.innerHTML = `
      ${renderDialogHead("onboarding-title", "Step 3 · Sync rule &amp; preferences", renderDots())}
      <div class="dialog-tabs" id="ob-rule-tabs" role="tablist" aria-label="Rule settings"></div>
      <form id="ob-finish-form" class="dialog-form">
        <div class="dialog-body">
          <div id="ob-rule-mount"></div>
          <section class="dialog-section">
            <div class="dialog-section-head">
              <span class="section-label">Preferences</span>
            </div>
            <div class="dialog-band switches">
              ${renderSwitchRow({
                name: "autoSyncOnAttach",
                title: "Auto-sync when plugged in",
                desc: "Start syncing automatically when a registered drive attaches.",
                checked: state.config.settings.autoSyncOnAttach,
                smallTitle: true,
              })}
              ${renderSwitchRow({
                name: "minimizeToTray",
                title: "Minimize to tray when closed",
                desc: "Keep AudioSync running quietly in the background.",
                checked: state.config.settings.minimizeToTray,
                smallTitle: true,
              })}
            </div>
          </section>
        </div>
        <div class="dialog-foot" id="ob-step3-foot"></div>
      </form>
    `;

    const ruleMount = dialog.querySelector<HTMLElement>("#ob-rule-mount")!;
    const tabsMount = dialog.querySelector<HTMLElement>("#ob-rule-tabs")!;
    const footEl = dialog.querySelector<HTMLElement>("#ob-step3-foot")!;
    let ruleHandle: RuleFormHandle | null = null;

    const renderStep3Footer = (devId: string) => {
      const devOnline = canLink && isDevOnline(devId);
      footEl.innerHTML = `
        <button type="button" class="btn-ghost btn-sm dialog-foot-lead" id="ob-back">Back</button>
        ${devOnline
          ? `<button type="button" class="btn-soft btn-sm" id="ob-finish-only">Finish</button>
               <button type="submit" class="btn-primary btn-sm">Finish &amp; sync now</button>`
          : `<button type="submit" class="btn-primary btn-sm">Finish setup</button>`
        }
      `;
      footEl.querySelector("#ob-back")?.addEventListener("click", () => {
        step = 2;
        renderStep();
      });
      footEl.querySelector("#ob-finish-only")?.addEventListener("click", () => void saveStep3(false));
    };

    if (canLink) {
      ruleHandle = mountRuleForm({
        tabsContainer: tabsMount,
        bodyContainer: ruleMount,
        state,
        initialSourceId: createdSourceId,
        initialDeviceId: initialDevId,
        showEnabledToggle: false,
        onDeviceChange: (nextDevId) => renderStep3Footer(nextDevId),
      });
    } else {
      ruleMount.innerHTML = `
        <section class="dialog-section">
          <div class="dialog-kv">
            <div class="row-title" style="font-size:0.94rem">Almost ready</div>
            <div class="row-sub" style="white-space:normal">You can create a sync rule anytime from the Rules page once you have both a source and a device.</div>
          </div>
        </section>
      `;
    }

    renderStep3Footer(initialDevId);
    bindWizardClose();

    const saveStep3 = async (andSync: boolean) => {
      const form = dialog.querySelector<HTMLFormElement>("#ob-finish-form")!;
      let targetDevId = "";
      if (canLink && ruleHandle) {
        const mapping = ruleHandle.buildMapping();
        targetDevId = mapping.deviceId;
        await SyncService.saveMapping(mapping);
      }
      state.config.settings = {
        ...state.config.settings,
        autoSyncOnAttach: form.querySelector<HTMLInputElement>('[name="autoSyncOnAttach"]')?.checked ?? true,
        minimizeToTray: form.querySelector<HTMLInputElement>('[name="minimizeToTray"]')?.checked ?? true,
      };
      await completeAndClose(andSync ? targetDevId : undefined);
    };

    dialog.querySelector<HTMLFormElement>("#ob-finish-form")!.addEventListener("submit", (e) => {
      e.preventDefault();
      const devId = ruleHandle?.getSelectedDeviceId() || initialDevId;
      void saveStep3(canLink && isDevOnline(devId));
    });
  };

  renderStep();
  dialog.showModal();
}
