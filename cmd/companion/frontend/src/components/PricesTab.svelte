<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    api,
    eventsOn,
    type HDVQueueSnapshot,
    type PriceEntry,
    type StagedRow,
    type VisionHealth,
  } from '../lib/wails';

  let {
    server,
    screenshots = [],
    prefillItem = '',
    marketHotkey = 'Ctrl+Shift+M',
  }: {
    server: string;
    screenshots?: string[];
    prefillItem?: string;
    marketHotkey?: string;
  } = $props();

  let prices = $state<PriceEntry[]>([]);
  let health = $state<VisionHealth | null>(null);
  let queue = $state<HDVQueueSnapshot>({ jobs: [], rows: [] });
  let selectedShot = $state('');
  let commitToast = $state('');

  let itemName = $state('');
  let unit = $state(0);
  let x10 = $state(0);
  let x100 = $state(0);
  let error = $state('');

  let unsub: (() => void) | null = null;

  $effect(() => {
    if (prefillItem) {
      itemName = prefillItem;
    }
  });

  $effect(() => {
    if (!selectedShot && screenshots.length > 0) {
      selectedShot = screenshots[0];
    }
  });

  async function load() {
    try {
      const [pList, qSnap, vHealth] = await Promise.all([
        api.listPrices(),
        api.getHDVQueue(),
        api.visionHealth(),
      ]);
      prices = pList;
      queue = qSnap;
      health = vHealth;
    } catch (e) {
      error = String(e);
    }
  }

  async function saveManual(e: Event) {
    e.preventDefault();
    error = '';
    try {
      await api.setPrice(itemName, Number(unit), Number(x10), Number(x100));
      itemName = '';
      unit = 0;
      x10 = 0;
      x100 = 0;
      await load();
    } catch (err) {
      error = String(err);
    }
  }

  async function captureNow() {
    error = '';
    try {
      await api.captureHDVNow();
      queue = await api.getHDVQueue();
    } catch (err) {
      error = String(err);
    }
  }

  async function queueSelectedShot() {
    if (!selectedShot) return;
    error = '';
    try {
      await api.enqueueHDVScreenshot(selectedShot);
      queue = await api.getHDVQueue();
    } catch (err) {
      error = String(err);
    }
  }

  async function updateRow(row: StagedRow) {
    try {
      await api.updateHDVStagedRow(row);
    } catch (err) {
      error = String(err);
    }
  }

  function selectCandidate(row: StagedRow, itemIDStr: string) {
    const id = Number(itemIDStr);
    const cand = row.candidates?.find((c) => c.item_id === id);
    if (cand) {
      row.selected_item_id = cand.item_id;
      row.selected_item_name = cand.item_name;
      void updateRow(row);
    }
  }

  async function commitSelected() {
    error = '';
    try {
      const res = await api.commitHDVQueue();
      commitToast = res.message;
      setTimeout(() => (commitToast = ''), 6000);
      await load();
    } catch (err) {
      error = String(err);
    }
  }

  async function clearQueue() {
    await api.clearHDVQueue();
    queue = await api.getHDVQueue();
  }

  onMount(async () => {
    unsub = eventsOn('hdv:queue-updated', (snap) => {
      queue = snap as HDVQueueSnapshot;
    });
    void api.prewarmVision().catch(() => {});
    await load();
  });

  onDestroy(() => {
    if (unsub) unsub();
  });
</script>

<div class="stack">
  {#if health}
    <section class={health.ok ? 'card banner-ok' : 'card banner-warn'}>
      <div class="row-between">
        <strong>Vision ({health.provider}: {health.vision_model})</strong>
        <button onclick={load}>Check</button>
      </div>
      <p class="muted">{health.message}</p>
      {#if !health.ok && health.pull_command}
        <code class="cmd">{health.pull_command}</code>
      {/if}
    </section>
  {/if}

  <section class="card">
    <div class="row-between">
      <h2>Batch HDV Capture ({server})</h2>
      <span class="hint">Hotkey: {marketHotkey}</span>
    </div>
    <div class="capture-bar">
      <button class="primary" onclick={captureNow}>Capture HDV</button>
      {#if screenshots.length > 0}
        <select bind:value={selectedShot}>
          {#each screenshots as s}
            <option value={s}>{s}</option>
          {/each}
        </select>
        <button onclick={queueSelectedShot}>Queue Shot</button>
      {/if}
    </div>

    {#if queue.jobs.length > 0}
      <div class="jobs">
        {#each queue.jobs.slice(0, 4) as j}
          <span class="job-pill {j.status}">
            {j.screenshot_name}: {j.status}{j.view_type ? ` (${j.view_type})` : ''}{j.error ? ` — ${j.error}` : ''}
          </span>
        {/each}
      </div>
    {/if}

    {#if commitToast}
      <div class="roi-toast">{commitToast}</div>
    {/if}

    {#if queue.rows.length > 0}
      <div class="staging">
        {#if queue.rows[0]?.thumbnail_data_uri}
          <img class="thumb" src={queue.rows[0].thumbnail_data_uri} alt="Latest HDV capture" />
        {/if}
        <div class="staging-table-wrap">
          <table>
            <thead>
              <tr>
                <th></th>
                <th>Item (Top-3 Match)</th>
                <th>x1</th>
                <th>x10</th>
                <th>x100</th>
                <th>Checks</th>
              </tr>
            </thead>
            <tbody>
              {#each queue.rows as row (row.row_id)}
                <tr>
                  <td>
                    <input type="checkbox" bind:checked={row.checked} onchange={() => updateRow(row)} />
                  </td>
                  <td>
                    {#if row.candidates && row.candidates.length > 0}
                      <select
                        value={String(row.selected_item_id)}
                        onchange={(e) => selectCandidate(row, (e.currentTarget as HTMLSelectElement).value)}
                      >
                        {#each row.candidates as c}
                          <option value={String(c.item_id)}>{c.item_name} ({Math.round(c.score * 100)}%)</option>
                        {/each}
                      </select>
                    {:else}
                      <input bind:value={row.selected_item_name} onchange={() => updateRow(row)} />
                    {/if}
                    {#if row.second_lowest_price}
                      <div class="sub">2nd lowest: {row.second_lowest_price} k</div>
                    {/if}
                  </td>
                  <td><input class="num" type="number" min="0" bind:value={row.price_1} onchange={() => updateRow(row)} /></td>
                  <td><input class="num" type="number" min="0" bind:value={row.price_10} onchange={() => updateRow(row)} /></td>
                  <td><input class="num" type="number" min="0" bind:value={row.price_100} onchange={() => updateRow(row)} /></td>
                  <td>
                    {#if row.anomalies && row.anomalies.length > 0}
                      {#each row.anomalies as a}
                        <span class="anom {a.severity}" title={a.message}>{a.code}</span>
                      {/each}
                    {:else}
                      <span class="fresh">OK</span>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
          <div class="staging-actions">
            <button onclick={clearQueue}>Clear</button>
            <button class="primary" onclick={commitSelected}>Confirm &amp; Save Selected</button>
          </div>
        </div>
      </div>
    {/if}
  </section>

  <section class="card">
    <h2>Manual HDV Price ({server})</h2>
    <form class="form-grid" onsubmit={saveManual}>
      <input placeholder="Item name (e.g. Gobball Wool)" bind:value={itemName} required />
      <div class="row-3">
        <input type="number" min="0" placeholder="x1" bind:value={unit} />
        <input type="number" min="0" placeholder="x10" bind:value={x10} />
        <input type="number" min="0" placeholder="x100" bind:value={x100} />
      </div>
      <button class="primary" type="submit">Save Price</button>
    </form>
    {#if error}<p class="err">{error}</p>{/if}
  </section>

  <section class="card">
    <div class="row-between">
      <h2>Server Price Book</h2>
      <button onclick={load}>Refresh</button>
    </div>
    {#if prices.length === 0}
      <p class="muted">No prices recorded for {server} yet.</p>
    {:else}
      <table>
        <thead>
          <tr><th>Item</th><th>x1</th><th>x10</th><th>x100</th><th>Freshness</th></tr>
        </thead>
        <tbody>
          {#each prices as p}
            <tr>
              <td>{p.item_name}</td>
              <td>{p.price_unit}</td>
              <td>{p.price_10 || '-'}</td>
              <td>{p.price_100 || '-'}</td>
              <td>
                <span class={p.freshness === 'fresh' ? 'fresh' : p.freshness === 'stale' ? 'stale' : 'aging'}>
                  {p.freshness === 'fresh' ? 'Fresh <24h' : p.freshness === 'stale' ? 'Stale' : 'Aging'}
                </span>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; }
  .form-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; min-width: 0; }
  .row-3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; min-width: 0; }
  .form-grid input:not([type="checkbox"]) { width: 100%; min-width: 0; }
  .row-between { display: flex; justify-content: space-between; align-items: center; gap: 6px; }
  .banner-ok { border-color: var(--accent); }
  .banner-warn { border-color: var(--warn); }
  .cmd { display: block; margin-top: 4px; font-size: 11px; padding: 4px 6px; background: var(--bg); border-radius: 4px; }
  .capture-bar { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-top: 6px; }
  .jobs { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 6px; }
  .job-pill { font-size: 11px; padding: 2px 6px; border-radius: 999px; border: 1px solid var(--line); }
  .job-pill.done { border-color: var(--accent); color: var(--accent); }
  .job-pill.error { border-color: var(--bad); color: var(--bad); }
  .roi-toast { margin-top: 8px; padding: 6px 8px; border-radius: 6px; border: 1px solid var(--accent); font-size: 12px; color: var(--accent); }
  .staging { display: grid; gap: 8px; margin-top: 8px; }
  .thumb { max-height: 120px; width: auto; border-radius: 6px; border: 1px solid var(--line); object-fit: contain; }
  .staging-table-wrap { overflow-x: auto; }
  .num { width: 64px; }
  .sub { font-size: 10px; color: var(--muted); }
  .anom { display: inline-block; font-size: 10px; padding: 1px 4px; border-radius: 4px; margin-right: 2px; }
  .anom.high { background: rgba(220, 60, 60, 0.2); color: var(--bad); }
  .anom.warn { background: rgba(220, 160, 40, 0.2); color: var(--warn); }
  .staging-actions { display: flex; justify-content: flex-end; gap: 6px; margin-top: 8px; }
  .hint, .muted { color: var(--muted); font-size: 11px; margin: 2px 0 0; }
  .err { color: var(--bad); font-size: 12px; margin: 6px 0 0; }
  .stale { color: var(--warn); font-weight: 600; }
  .aging { color: var(--muted); }
  .fresh { color: var(--accent); font-weight: 600; }
</style>
