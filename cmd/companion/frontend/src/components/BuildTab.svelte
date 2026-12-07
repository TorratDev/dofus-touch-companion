<script lang="ts">
  import { onMount } from 'svelte';
  import {
    api,
    type BuildShoppingList,
    type BuildTemplate,
    type CaptureItem,
    type GoalBuild,
  } from '../lib/wails';

  let templates = $state<BuildTemplate[]>([]);
  let builds = $state<GoalBuild[]>([]);
  let captures = $state<CaptureItem[]>([]);
  let selectedBuildId = $state<number>(0);
  let shopping = $state<BuildShoppingList | null>(null);

  let importMode = $state<'templates' | 'paste' | 'screenshot'>('templates');
  let pasteName = $state('');
  let pasteLevel = $state(105);
  let pasteText = $state('');
  let selectedShot = $state('');
  let busy = $state(false);
  let statusMsg = $state('');
  let errorMsg = $state('');

  function fmtK(n: number | undefined): string {
    if (!n) return '0 k';
    return `${n.toLocaleString()} k`;
  }

  async function loadAll(selectId?: number) {
    const [tpls, blds, caps] = await Promise.all([
      api.listBuildTemplates(),
      api.listGoalBuilds(),
      api.listCaptures(),
    ]);
    templates = tpls;
    builds = blds;
    captures = caps;
    if (!selectedShot && caps.length > 0) {
      selectedShot = caps[0].filename;
    }

    const targetId =
      selectId && blds.some((b) => b.id === selectId)
        ? selectId
        : blds.find((b) => b.is_pinned)?.id ?? blds[0]?.id ?? 0;

    selectedBuildId = targetId;
    if (targetId > 0) {
      shopping = await api.priceGoalBuild(targetId);
    } else {
      shopping = null;
    }
  }

  async function selectBuild(id: number) {
    selectedBuildId = id;
    errorMsg = '';
    shopping = await api.priceGoalBuild(id);
  }

  async function applyTemplate(tpl: BuildTemplate) {
    busy = true;
    errorMsg = '';
    statusMsg = '';
    try {
      const res = await api.applyBuildTemplate(tpl.id, true);
      shopping = res;
      statusMsg = `Loaded & pinned ${tpl.name}`;
      await loadAll(res.build_id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function submitPaste(e: Event) {
    e.preventDefault();
    if (!pasteText.trim()) return;
    busy = true;
    errorMsg = '';
    statusMsg = '';
    try {
      const res = await api.importBuildText(pasteName.trim(), Number(pasteLevel) || 0, pasteText, true);
      shopping = res;
      pasteText = '';
      pasteName = '';
      statusMsg = `Imported & pinned ${res.build_name} (${res.filled_slots} slots)`;
      await loadAll(res.build_id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function captureAndImport() {
    busy = true;
    errorMsg = '';
    statusMsg = '';
    try {
      const shot = await api.takeScreenshotTagged('build');
      selectedShot = shot;
      const res = await api.importBuildFromScreenshot(shot, '', 0, true);
      shopping = res;
      statusMsg = `Scanned ${shot} -> ${res.filled_slots} slots`;
      await loadAll(res.build_id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function importSelectedShot() {
    if (!selectedShot) return;
    busy = true;
    errorMsg = '';
    statusMsg = '';
    try {
      const res = await api.importBuildFromScreenshot(selectedShot, '', 0, true);
      shopping = res;
      statusMsg = `Scanned ${selectedShot} -> ${res.filled_slots} slots`;
      await loadAll(res.build_id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function pinBuild(id: number) {
    busy = true;
    errorMsg = '';
    try {
      shopping = await api.pinGoalBuild(id);
      statusMsg = 'Pinned as Active Goal Build (synced to Session Brief & HDV Watchlist)';
      await loadAll(id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function removeBuild(id: number) {
    await api.deleteGoalBuild(id);
    await loadAll();
  }

  async function toggleOwned(slot: string, owned: boolean) {
    if (!shopping) return;
    shopping = await api.toggleBuildSlotOwned(shopping.build_id, slot, owned);
  }

  async function setMode(slot: string, mode: string) {
    if (!shopping) return;
    shopping = await api.setBuildSlotMode(shopping.build_id, slot, mode);
  }

  async function feedMissingToHDV() {
    if (!shopping) return;
    const added = await api.feedBuildMissingToWatchlist(shopping.build_id);
    statusMsg =
      added.length > 0
        ? `Added ${added.length} missing item(s) to HDV Price-Check Checklist`
        : 'All missing items are already on your HDV watchlist';
  }

  onMount(() => {
    loadAll();
  });
</script>

<div class="stack">
  <section class="card">
    <div class="row-between">
      <h2>Price My Build</h2>
      <div class="pill-group">
        <button class:active={importMode === 'templates'} onclick={() => (importMode = 'templates')}>
          Templates
        </button>
        <button class:active={importMode === 'paste'} onclick={() => (importMode = 'paste')}>
          Paste List
        </button>
        <button class:active={importMode === 'screenshot'} onclick={() => (importMode = 'screenshot')}>
          Screenshot
        </button>
      </div>
    </div>

    {#if importMode === 'templates'}
      <div class="tpl-grid">
        {#each templates as tpl}
          <button class="tpl-btn" disabled={busy} onclick={() => applyTemplate(tpl)}>
            <strong>Lv {tpl.level}</strong>
            <span class="small">{tpl.name}</span>
            <span class="muted small">{tpl.target_ap_mp}</span>
          </button>
        {/each}
      </div>
    {:else if importMode === 'paste'}
      <form class="form-grid" onsubmit={submitPaste}>
        <div class="row-2">
          <input placeholder="Build name (optional)" bind:value={pasteName} />
          <input type="number" min="1" max="200" bind:value={pasteLevel} placeholder="Level" />
        </div>
        <textarea
          rows="4"
          placeholder="Paste dofusfashionista.gg/touch/ or dofusbook item list (e.g. Hat: Caracap, Ring 1: Gelano...)"
          bind:value={pasteText}
          required
        ></textarea>
        <button class="primary" type="submit" disabled={busy}>
          {busy ? 'Importing...' : 'Import & Pin Build'}
        </button>
      </form>
    {:else}
      <div class="form-grid">
        <div class="row-2">
          <select bind:value={selectedShot}>
            {#if captures.length === 0}
              <option value="">No captures yet</option>
            {:else}
              {#each captures as cap}
                <option value={cap.filename}>{cap.filename}</option>
              {/each}
            {/if}
          </select>
          <button disabled={busy || !selectedShot} onclick={importSelectedShot}>
            Scan Selected
          </button>
        </div>
        <button class="primary" disabled={busy} onclick={captureAndImport}>
          {busy ? 'Scanning...' : 'Capture Equipment & Import'}
        </button>
      </div>
    {/if}

    {#if statusMsg}<p class="ok small">{statusMsg}</p>{/if}
    {#if errorMsg}<p class="warn small">{errorMsg}</p>{/if}
  </section>

  {#if builds.length > 0}
    <section class="card">
      <div class="row-between">
        <h3>Saved Builds ({builds.length})</h3>
      </div>
      <div class="builds-row">
        {#each builds as b}
          <div class="build-chip" class:selected={b.id === selectedBuildId}>
            <button class="link-btn" onclick={() => selectBuild(b.id)}>
              {b.is_pinned ? '📌 ' : ''}{b.name} (Lv.{b.target_level})
            </button>
            {#if !b.is_pinned}
              <button class="mini" onclick={() => pinBuild(b.id)} title="Pin Active Goal Build">Pin</button>
            {/if}
            <button class="mini" onclick={() => removeBuild(b.id)} title="Delete">✕</button>
          </div>
        {/each}
      </div>
    </section>
  {/if}

  {#if shopping}
    <section class="card">
      <div class="row-between">
        <div>
          <h3>{shopping.build_name} · Lv.{shopping.target_level}</h3>
          <p class="muted small">
            {shopping.owned_count}/{shopping.filled_slots} owned · Server: {shopping.server}
          </p>
        </div>
        {#if !shopping.is_pinned}
          <button class="primary" onclick={() => pinBuild(shopping!.build_id)}>Pin Active Goal</button>
        {:else}
          <span class="pill">Pinned to Session Brief</span>
        {/if}
      </div>

      <div class="kpi-grid">
        <div class="kpi">
          <span class="muted small">Remaining Kamas</span>
          <strong>{fmtK(shopping.remaining_cost)}</strong>
        </div>
        <div class="kpi">
          <span class="muted small">Budget Gap</span>
          <strong class={shopping.budget_gap > 0 ? 'warn' : 'ok'}>
            {shopping.budget_gap > 0 ? fmtK(shopping.budget_gap) : 'Ready!'}
          </strong>
        </div>
        <div class="kpi">
          <span class="muted small">Craft Savings</span>
          <strong class="ok">{fmtK(shopping.craft_savings)}</strong>
        </div>
      </div>

      {#if shopping.missing_prices.length > 0}
        <div class="row-between warn-box">
          <span class="small">{shopping.missing_prices.length} item/mat price(s) missing in HDV</span>
          <button onclick={feedMissingToHDV}>Feed Missing to HDV Checklist</button>
        </div>
      {/if}

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Own</th>
              <th>Slot</th>
              <th>Item</th>
              <th>Buy</th>
              <th>Craft</th>
              <th>Mode</th>
            </tr>
          </thead>
          <tbody>
            {#each shopping.slots as s}
              <tr class:owned-row={s.owned}>
                <td>
                  <input
                    type="checkbox"
                    checked={s.owned}
                    onchange={(e) => toggleOwned(s.slot, (e.currentTarget as HTMLInputElement).checked)}
                  />
                </td>
                <td class="muted small">{s.slot_label}</td>
                <td>{s.item_name}</td>
                <td>{s.buy_price > 0 ? fmtK(s.buy_price) : '—'}</td>
                <td>{s.craftable ? (s.missing_craft_mats > 0 ? 'missing mats' : fmtK(s.craft_cost)) : '—'}</td>
                <td>
                  <select
                    value={s.mode_override || 'auto'}
                    onchange={(e) => setMode(s.slot, (e.currentTarget as HTMLSelectElement).value)}
                  >
                    <option value="auto">Auto ({s.recommended_mode})</option>
                    <option value="buy">Buy (FM/Exo)</option>
                    {#if s.craftable}
                      <option value="craft">Craft</option>
                    {/if}
                  </select>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>

    {#if shopping.craft_materials.length > 0}
      <section class="card">
        <h3>Consolidated Craft Lot-Mix Shopping List</h3>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Material</th>
                <th>Qty</th>
                <th>x100</th>
                <th>x10</th>
                <th>x1</th>
                <th>Total</th>
              </tr>
            </thead>
            <tbody>
              {#each shopping.craft_materials as m}
                <tr>
                  <td>
                    {m.item_name}
                    <div class="muted small">{m.used_by.join(', ')}</div>
                  </td>
                  <td>{m.total_qty}</td>
                  <td>{m.lot_mix.count_100}</td>
                  <td>{m.lot_mix.count_10}</td>
                  <td>{m.lot_mix.count_1}</td>
                  <td class={m.missing_hdv ? 'warn' : ''}>
                    {m.missing_hdv ? 'Missing HDV' : fmtK(m.lot_mix.total_cost)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </section>
    {/if}
  {/if}
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .form-grid { display: grid; gap: 8px; margin-top: 8px; }
  .row-2 { display: grid; grid-template-columns: 2fr 1fr; gap: 6px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
  .pill-group { display: flex; gap: 4px; }
  .pill-group button.active { background: var(--accent, #d97706); color: #111; }
  .tpl-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; margin-top: 8px; }
  .tpl-btn { display: grid; gap: 2px; text-align: left; padding: 6px; }
  .builds-row { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
  .build-chip { display: flex; align-items: center; gap: 4px; border: 1px solid var(--line); border-radius: 6px; padding: 2px 6px; }
  .build-chip.selected { border-color: var(--accent, #d97706); }
  .link-btn { background: none; border: none; padding: 2px 4px; cursor: pointer; font-size: 12px; }
  .mini { padding: 1px 5px; font-size: 11px; }
  .kpi-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin: 8px 0; }
  .kpi { border: 1px solid var(--line); border-radius: 6px; padding: 6px 8px; display: grid; gap: 2px; }
  .warn-box { border: 1px solid var(--line); border-radius: 6px; padding: 6px 8px; margin-bottom: 8px; }
  .table-wrap { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th, td { text-align: left; padding: 4px 6px; border-bottom: 1px solid var(--line); }
  .owned-row { opacity: 0.55; }
  .pill { font-size: 11px; padding: 2px 8px; border-radius: 999px; border: 1px solid var(--line); }
  .muted { color: var(--muted); }
  .small { font-size: 11px; }
  .ok { color: #22c55e; }
  .warn { color: #f59e0b; }
</style>
