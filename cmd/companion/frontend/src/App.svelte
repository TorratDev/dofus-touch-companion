<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { api, eventsOn, type AppSettings, type EmuStatus, type PreflightReport, type Profile } from './lib/wails';
  import PlayTab from './components/PlayTab.svelte';
  import PricesTab from './components/PricesTab.svelte';
  import EconomyTab from './components/EconomyTab.svelte';
  import FightTab from './components/FightTab.svelte';
  import PlanTab from './components/PlanTab.svelte';
  import BuildTab from './components/BuildTab.svelte';
  import ProfileSettingsDrawer from './components/ProfileSettingsDrawer.svelte';

  type TabID = 'play' | 'prices' | 'economy' | 'fight' | 'plan' | 'build';
  const tabs: { id: TabID; label: string }[] = [
    { id: 'play', label: 'Play' },
    { id: 'prices', label: 'Prices' },
    { id: 'economy', label: 'Economy' },
    { id: 'fight', label: 'Fight' },
    { id: 'plan', label: 'Plan' },
    { id: 'build', label: 'Build' },
  ];

  let activeTab = $state<TabID>('play');
  let drawerOpen = $state(false);
  let closeConfirmOpen = $state(false);
  let setupModal = $state<'none' | 'missing_emu' | 'start_emu' | 'missing_game'>('none');
  let dismissedEmuPrompt = $state(false);
  let dismissedGamePrompt = $state(false);
  let setupBusy = $state(false);
  let setupError = $state('');
  let toast = $state('');
  let pricePrefill = $state('');

  let preflight = $state<PreflightReport | null>(null);
  let emuStatus = $state<EmuStatus>({
    sdk: '',
    image: '',
    avd: false,
    state: 'stopped',
    installed: false,
    screenshots: [],
    cores: 6,
    ram_mb: 6144,
  });
  let profiles = $state<Profile[]>([]);
  let activeProfile = $state<Profile | null>(null);
  let settings = $state<AppSettings | null>(null);

  let unsubs: (() => void)[] = [];

  async function refreshAll() {
    const [pf, st, profs, act, cfg] = await Promise.all([
      api.preflight(),
      api.emuStatus(),
      api.listProfiles(),
      api.activeProfile(),
      api.getSettings(),
    ]);
    preflight = pf;
    emuStatus = st;
    profiles = profs;
    activeProfile = act;
    settings = cfg;
  }

  async function toggleTop() {
    if (!settings) return;
    await api.setAlwaysOnTop(!settings.always_on_top);
    settings = await api.getSettings();
  }

  function showToast(message: string) {
    toast = message;
    setTimeout(() => (toast = ''), 3500);
  }

  function evaluateStartupPrompt() {
    if (preflight && !preflight.ok) {
      if (!dismissedEmuPrompt) setupModal = 'missing_emu';
      return;
    }
    if (emuStatus.state === 'running' && !emuStatus.installed) {
      if (!dismissedGamePrompt) setupModal = 'missing_game';
      return;
    }
    if (preflight?.ok && (emuStatus.state === 'stopped' || emuStatus.state === 'error')) {
      if (!dismissedEmuPrompt) setupModal = 'start_emu';
      return;
    }
    setupModal = 'none';
  }

  async function installEmulatorComponents() {
    setupBusy = true;
    setupError = '';
    try {
      const res = await api.installEmulator();
      await refreshAll();
      showToast(res || 'Emulator components installed');
      evaluateStartupPrompt();
    } catch (e) {
      setupError = String(e);
    } finally {
      setupBusy = false;
    }
  }

  async function startEmulatorFromPrompt() {
    setupBusy = true;
    setupError = '';
    try {
      await api.startEmu(true);
      setupModal = 'none';
      showToast('Starting emulator...');
    } catch (e) {
      setupError = String(e);
    } finally {
      setupBusy = false;
    }
  }

  async function openStoreFromPrompt() {
    setupBusy = true;
    setupError = '';
    try {
      await api.openStore();
      setupModal = 'none';
      showToast('Opened Dofus Touch in Google Play Store');
    } catch (e) {
      setupError = String(e);
    } finally {
      setupBusy = false;
    }
  }

  onMount(async () => {
    unsubs.push(
      eventsOn('emu:status', (st) => {
        const next = st as EmuStatus;
        emuStatus = next;
        if (next.state === 'running' && !next.installed && !dismissedGamePrompt && setupModal !== 'missing_emu') {
          setupModal = 'missing_game';
        } else if (next.installed && setupModal === 'missing_game') {
          setupModal = 'none';
          showToast('Dofus Touch detected! Ready to play.');
        }
      }),
      eventsOn('app:confirm-close', () => {
        closeConfirmOpen = true;
      }),
      eventsOn('settings:updated', (cfg) => {
        settings = cfg as AppSettings;
      }),
      eventsOn('hotkey:triggered', (payload) => {
        const p = payload as { kind?: string; screenshot?: string; error?: string };
        showToast(p.error ? `Hotkey error: ${p.error}` : `Hotkey (${p.kind}): saved ${p.screenshot}`);
        if (!p.error && p.kind === 'fight') {
          activeTab = 'fight';
        }
      })
    );
    await refreshAll();
    evaluateStartupPrompt();
  });

  onDestroy(() => {
    for (const u of unsubs) u();
  });
</script>

<div class="shell">
  <header class="topbar">
    <div class="brand">
      <strong>Dofus Touch</strong>
      <button class="pill" onclick={() => (drawerOpen = true)}>
        {activeProfile ? `${activeProfile.name} · Lv.${activeProfile.level}` : 'Profile'}
      </button>
    </div>
    <div class="top-actions">
      <button title="Snap side-by-side" onclick={() => api.snapWindows()}>Snap</button>
      <button class={settings?.always_on_top ? 'primary' : ''} title="Always on Top" onclick={toggleTop}>
        Pin
      </button>
      <button onclick={() => (drawerOpen = true)}>Settings</button>
    </div>
  </header>

  <nav class="tabs">
    {#each tabs as t}
      <button class={activeTab === t.id ? 'tab active' : 'tab'} onclick={() => (activeTab = t.id)}>
        {t.label}
      </button>
    {/each}
  </nav>

  {#if toast}
    <div class="toast">{toast}</div>
  {/if}

  <main class="content">
    {#if activeTab === 'play'}
      <PlayTab status={emuStatus} {preflight} onRefreshPreflight={async () => { preflight = await api.preflight(); }} />
    {:else if activeTab === 'prices'}
      <PricesTab
        server={activeProfile?.server ?? 'Talok'}
        screenshots={emuStatus.screenshots || []}
        prefillItem={pricePrefill}
        marketHotkey={settings?.hotkeys.market_screenshot ?? 'Ctrl+Shift+M'}
      />
    {:else if activeTab === 'economy'}
      <EconomyTab
        onPriceCheck={(name) => {
          pricePrefill = name;
          activeTab = 'prices';
        }}
      />
    {:else if activeTab === 'fight'}
      <FightTab
        {activeProfile}
        fightHotkey={settings?.hotkeys.fight_screenshot ?? 'Ctrl+Shift+F'}
      />
    {:else if activeTab === 'plan'}
      <PlanTab />
    {:else if activeTab === 'build'}
      <BuildTab />
    {/if}
  </main>

  <ProfileSettingsDrawer
    open={drawerOpen}
    {profiles}
    active={activeProfile}
    {settings}
    onClose={() => (drawerOpen = false)}
    onChanged={refreshAll}
  />

  {#if closeConfirmOpen}
    <div class="modal-backdrop">
      <div class="card modal">
        <strong>Emulator is still running</strong>
        <p>Keep the Android emulator running in the background or stop it before quitting?</p>
        <div class="modal-actions">
          <button onclick={() => (closeConfirmOpen = false)}>Cancel</button>
          <button onclick={() => api.confirmQuit(false)}>Keep Running &amp; Quit</button>
          <button class="danger" onclick={() => api.confirmQuit(true)}>Stop &amp; Quit</button>
        </div>
      </div>
    </div>
  {/if}

  {#if !closeConfirmOpen && setupModal !== 'none'}
    <div class="modal-backdrop">
      <div class="card modal">
        {#if setupModal === 'missing_emu'}
          <strong>Emulator Setup Required</strong>
          <p class="small-p">Some Android emulator prerequisites are missing:</p>
          <ul class="missing-list">
            {#each (preflight?.checks ?? []).filter((c) => !c.ok) as chk}
              <li><strong>{chk.label}</strong>: {chk.detail}</li>
            {/each}
          </ul>
          {#if setupError}
            <p class="err-p">{setupError}</p>
          {/if}
          <div class="modal-actions">
            {#if preflight?.can_auto_install}
              <button class="primary" disabled={setupBusy} onclick={installEmulatorComponents}>
                {setupBusy ? 'Installing...' : 'Install Missing Components'}
              </button>
            {/if}
            <button disabled={setupBusy} onclick={() => api.openAndroidStudioDownload()}>Download Android Studio</button>
            <button disabled={setupBusy} onclick={async () => { await refreshAll(); evaluateStartupPrompt(); }}>Recheck</button>
            <button disabled={setupBusy} onclick={() => { dismissedEmuPrompt = true; setupModal = 'none'; }}>Later</button>
          </div>
        {:else if setupModal === 'start_emu'}
          <strong>Start Android Emulator?</strong>
          <p class="small-p">Emulator prerequisites are ready, but the emulator is stopped. Start it now to check and launch Dofus Touch?</p>
          {#if setupError}
            <p class="err-p">{setupError}</p>
          {/if}
          <div class="modal-actions">
            <button disabled={setupBusy} onclick={() => { dismissedEmuPrompt = true; setupModal = 'none'; }}>Later</button>
            <button class="primary" disabled={setupBusy} onclick={startEmulatorFromPrompt}>
              {setupBusy ? 'Starting...' : 'Start Emulator'}
            </button>
          </div>
        {:else if setupModal === 'missing_game'}
          <strong>Dofus Touch Not Installed</strong>
          <p class="small-p">The emulator is running, but Dofus Touch is not installed yet. Open Google Play Store on the emulator to install it?</p>
          {#if setupError}
            <p class="err-p">{setupError}</p>
          {/if}
          <div class="modal-actions">
            <button disabled={setupBusy} onclick={() => { dismissedGamePrompt = true; setupModal = 'none'; }}>Later</button>
            <button class="primary" disabled={setupBusy} onclick={openStoreFromPrompt}>
              {setupBusy ? 'Opening...' : 'Install from Play Store'}
            </button>
          </div>
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .shell { display: grid; grid-template-rows: auto auto 1fr; min-height: 100vh; }
  .topbar { display: flex; justify-content: space-between; align-items: center; gap: 8px; padding: 8px 12px; background: var(--card); border-bottom: 1px solid var(--line); }
  .brand { display: flex; align-items: center; gap: 8px; }
  .pill { font-size: 11px; padding: 3px 8px; border-radius: 999px; }
  .top-actions { display: flex; gap: 4px; }
  .tabs { display: grid; grid-template-columns: repeat(6, 1fr); gap: 4px; padding: 6px 10px; background: var(--card); border-bottom: 1px solid var(--line); }
  .tab { border-radius: 6px; padding: 6px 4px; font-size: 12px; }
  .tab.active { background: var(--accent); border-color: var(--accent); color: var(--accent-fg); font-weight: 600; }
  .content { padding: 10px; overflow-y: auto; }
  .toast { margin: 8px 10px 0; padding: 6px 10px; border-radius: 6px; background: var(--card); border: 1px solid var(--accent); font-size: 12px; }
  .modal-backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.55); display: grid; place-items: center; padding: 16px; z-index: 60; }
  .modal { max-width: 360px; display: grid; gap: 10px; }
  .modal-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
  .small-p { margin: 0; font-size: 12px; color: var(--muted); }
  .err-p { margin: 0; font-size: 12px; color: var(--bad); white-space: pre-wrap; }
  .missing-list { margin: 0; padding-left: 16px; display: grid; gap: 4px; font-size: 11px; color: var(--muted); }
</style>
