<script lang="ts">
  import { api, type EmuStatus, type PreflightReport } from '../lib/wails';

  let {
    status,
    preflight,
    onRefreshPreflight,
  }: {
    status: EmuStatus;
    preflight: PreflightReport | null;
    onRefreshPreflight: () => Promise<void>;
  } = $props();

  let busy = $state(false);
  let msg = $state('');
  let errMsg = $state('');
  let snapOnStart = $state(true);

  const stateLabels: Record<EmuStatus['state'], string> = {
    stopped: 'Stopped',
    booting: 'Booting...',
    running: 'Running',
    error: 'Error',
  };

  async function runAction(label: string, fn: () => Promise<unknown>) {
    busy = true;
    errMsg = '';
    msg = '';
    try {
      const res = await fn();
      msg = typeof res === 'string' && res ? `${label}: ${res}` : label;
    } catch (e) {
      errMsg = String(e);
    } finally {
      busy = false;
    }
  }

  function copySteps(text: string) {
    navigator.clipboard?.writeText(text);
    msg = 'Copied setup steps to clipboard';
  }
</script>

<div class="stack">
  {#if preflight && !preflight.ok}
    <section class="card warn-card">
      <div class="row-between">
        <h2>Startup Preflight Checklist</h2>
        <div class="row-actions">
          {#if preflight.can_auto_install}
            <button class="primary small-btn" disabled={busy} onclick={() => runAction('SDK install', async () => { const res = await api.installEmulator(); await onRefreshPreflight(); return res; })}>
              Install Missing
            </button>
          {:else}
            <button class="small-btn" disabled={busy} onclick={() => api.openAndroidStudioDownload()}>
              Download Android Studio
            </button>
          {/if}
          <button class="small-btn" disabled={busy} onclick={onRefreshPreflight}>Recheck</button>
        </div>
      </div>
      <div class="checks">
        {#each preflight.checks as chk}
          <div class="check-item">
            <div class="check-head">
              <span class={chk.ok ? 'badge ok' : 'badge bad'}>{chk.ok ? 'OK' : 'MISSING'}</span>
              <strong>{chk.label}</strong>
            </div>
            <div class="muted small">{chk.detail}</div>
            {#if !chk.ok && chk.fix_steps}
              <pre class="steps">{chk.fix_steps}</pre>
              <button class="small-btn" onclick={() => copySteps(chk.fix_steps || '')}>Copy steps</button>
            {/if}
          </div>
        {/each}
      </div>
    </section>
  {/if}

  <section class="card">
    <div class="row-between">
      <h2>Emulator</h2>
      <span class="muted small">{status.cores || 6} cores · {Math.round((status.ram_mb || 6144) / 1024)} GB RAM</span>
    </div>
    <div class="state-line">
      <span class="dot {status.state}"></span>
      <strong>{stateLabels[status.state]}</strong>
    </div>
    <dl class="kv">
      <dt>Image</dt><dd>{status.image || status.error || 'Not detected'}</dd>
      <dt>Device</dt><dd>{status.avd ? 'DofusTouch (created)' : 'Created on first start'}</dd>
      <dt>Game</dt><dd>{status.state !== 'running' ? '-' : status.installed ? 'Installed' : 'Not installed'}</dd>
    </dl>
    {#if status.state === 'error' && status.error}
      <p class="err-box">{status.error}</p>
    {/if}
  </section>

  <section class="card">
    <div class="row-between">
      <h2>Controls</h2>
      <label class="small muted">
        <input type="checkbox" bind:checked={snapOnStart} /> Snap side-by-side
      </label>
    </div>
    <div class="btn-grid">
      <button class="primary" disabled={busy || (status.state !== 'stopped' && status.state !== 'error') || !status.image} onclick={() => runAction('Emulator starting', () => api.startEmu(snapOnStart))}>Start</button>
      <button disabled={busy || status.state === 'stopped' || status.state === 'error'} onclick={() => runAction('Stopping emulator', () => api.stopEmu())}>Stop</button>
      <button class={status.state === 'running' && !status.installed ? 'primary' : ''} disabled={busy || status.state !== 'running'} onclick={() => runAction('Play Store opened', () => api.openStore())}>
        {status.state === 'running' && !status.installed ? 'Install Dofus Touch (Play Store)' : 'Play Store'}
      </button>
      <button class="primary" disabled={busy || status.state !== 'running' || !status.installed} onclick={() => runAction('Launching Dofus Touch', () => api.playGame())}>Play Dofus Touch</button>
    </div>
    <div class="btn-full">
      <button disabled={busy || status.state !== 'running'} onclick={() => runAction('Saved screenshot', () => api.takeScreenshot())}>Take Screenshot</button>
    </div>
    {#if msg}<p class="status-ok">{msg}</p>{/if}
    {#if errMsg}<p class="status-err">{errMsg}</p>{/if}
  </section>

  <section class="card">
    <h2>Recent Screenshots</h2>
    {#if status.screenshots && status.screenshots.length > 0}
      <div class="shots">
        {#each status.screenshots.slice(0, 6) as shot}
          <a href="/shots/{encodeURIComponent(shot)}" target="_blank" title={shot}>
            <img src="/shots/{encodeURIComponent(shot)}" alt={shot} loading="lazy" />
          </a>
        {/each}
      </div>
    {:else}
      <p class="muted small">No screenshots yet.</p>
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
  .row-actions { display: flex; align-items: center; gap: 6px; }
  .small { font-size: 11px; }
  .muted { color: var(--muted); }
  .state-line { display: flex; align-items: center; gap: 8px; font-size: 15px; margin: 4px 0 8px; }
  .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--muted); }
  .dot.running { background: var(--accent); }
  .dot.booting { background: var(--warn); }
  .dot.error { background: var(--bad); }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 3px 10px; margin: 0; font-size: 12px; }
  .kv dt { color: var(--muted); }
  .kv dd { margin: 0; overflow-wrap: anywhere; }
  .btn-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 8px; }
  .btn-full { display: grid; margin-top: 8px; }
  .status-ok { color: var(--accent); font-size: 12px; margin: 8px 0 0; }
  .status-err, .err-box { color: var(--bad); font-size: 12px; margin: 8px 0 0; white-space: pre-wrap; }
  .shots { display: grid; grid-template-columns: repeat(2, 1fr); gap: 8px; }
  .shots a { display: block; border: 1px solid var(--line); border-radius: 6px; overflow: hidden; }
  .shots img { width: 100%; display: block; }
  .warn-card { border-color: var(--warn); }
  .checks { display: grid; gap: 10px; margin-top: 8px; }
  .check-head { display: flex; align-items: center; gap: 6px; }
  .badge { font-size: 10px; font-weight: 700; padding: 1px 6px; border-radius: 4px; }
  .badge.ok { background: var(--accent); color: var(--accent-fg); }
  .badge.bad { background: var(--bad); color: #fff; }
  .steps { background: var(--bg); border: 1px solid var(--line); border-radius: 6px; padding: 6px 8px; font-size: 11px; white-space: pre-wrap; margin: 4px 0; }
  .small-btn { font-size: 11px; padding: 3px 8px; }
</style>
