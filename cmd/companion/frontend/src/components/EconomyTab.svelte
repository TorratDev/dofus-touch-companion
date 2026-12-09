<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import {
    api,
    type CraftAnalysis,
    type FarmSession,
    type FarmSpotRank,
    type PriceCheckItem,
  } from '../lib/wails';

  let {
    onPriceCheck = () => {},
  }: {
    onPriceCheck?: (itemName: string) => void;
  } = $props();

  let crafts = $state<CraftAnalysis[]>([]);
  let checklist = $state<PriceCheckItem[]>([]);
  let spots = $state<FarmSpotRank[]>([]);
  let sessions = $state<FarmSession[]>([]);

  let qty = $state(1);
  let onlyMyProfessions = $state(false);
  let withinBudget = $state(false);
  let expandedId = $state<number | null>(null);
  let expandedZoneId = $state<string | null>(null);

  // 1-click Session Timer state
  let timerState = $state<'idle' | 'running' | 'stopped'>('idle');
  let timerZoneId = $state('');
  let elapsedSec = $state(0);
  let timerStartedAt = 0;
  let timerHandle: ReturnType<typeof setInterval> | null = null;
  let fightsDone = $state(10);
  let kamas = $state(0);
  let xp = $state(0);
  let manualMode = $state(false);
  let manualMins = $state(30);

  function formatDuration(sec: number): string {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  }

  function clearTimerHandle() {
    if (timerHandle !== null) {
      clearInterval(timerHandle);
      timerHandle = null;
    }
  }

  function startSessionTimer() {
    clearTimerHandle();
    timerStartedAt = Date.now();
    elapsedSec = 0;
    timerState = 'running';
    timerHandle = setInterval(() => {
      elapsedSec = Math.max(1, Math.floor((Date.now() - timerStartedAt) / 1000));
    }, 500);
  }

  function stopSessionTimer() {
    clearTimerHandle();
    elapsedSec = Math.max(1, Math.floor((Date.now() - timerStartedAt) / 1000));
    timerState = 'stopped';
  }

  function discardSessionTimer() {
    clearTimerHandle();
    elapsedSec = 0;
    timerState = 'idle';
  }

  function previewFightsPerHr(sec: number, fights: number): string {
    if (sec <= 0 || fights <= 0) return '0.0';
    return ((fights / sec) * 3600).toFixed(1);
  }

  async function saveTimedSession(e: Event) {
    e.preventDefault();
    const selected = spots.find((s) => s.zone_id === timerZoneId) ?? spots[0];
    const zoneId = selected?.zone_id ?? timerZoneId;
    const zoneName = selected?.zone_name ?? (timerZoneId || 'Farming Zone');
    const durationSec = manualMode ? Math.max(60, Number(manualMins) * 60) : Math.max(1, elapsedSec);
    await api.logFarmSession(zoneId, zoneName, durationSec, Number(fightsDone), Number(kamas), Number(xp), '');
    kamas = 0;
    xp = 0;
    elapsedSec = 0;
    timerState = 'idle';
    await load();
  }

  async function load() {
    [crafts, checklist, spots, sessions] = await Promise.all([
      api.analyzeCraftsFiltered(qty, onlyMyProfessions, withinBudget),
      api.priceCheckChecklist(),
      api.rankFarmSpots(),
      api.listFarmSessions(),
    ]);
    if (!timerZoneId && spots.length > 0) {
      const inBracket = spots.find((s) => s.in_bracket);
      timerZoneId = (inBracket ?? spots[0]).zone_id;
    }
  }

  async function setQty(next: number) {
    qty = next;
    await load();
  }

  onMount(load);
  onDestroy(clearTimerHandle);
</script>

<div class="stack">
  {#if checklist.length > 0}
    <section class="card checklist-card">
      <div class="row-between">
        <h2>Price-check these ingredients</h2>
        <span class="muted">{checklist.length} needed</span>
      </div>
      <div class="checklist">
        {#each checklist.slice(0, 8) as item}
          <button class="chip" onclick={() => onPriceCheck(item.item_name)}>
            <span>{item.priority ? '★ ' : ''}{item.item_name}</span>
            <span class={item.status === 'missing' ? 'bad' : 'stale'}>
              {item.status} · {item.used_by_recipes}x
            </span>
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <section class="card">
    <div class="row-between">
      <h2>Craft ROI (2% HDV Fee)</h2>
      <button onclick={load}>Refresh</button>
    </div>

    <div class="controls">
      <div class="qty-group">
        {#each [1, 5, 10] as q}
          <button class={qty === q ? 'primary' : ''} onclick={() => setQty(q)}>x{q}</button>
        {/each}
      </div>
      <label class="inline">
        <input type="checkbox" bind:checked={onlyMyProfessions} onchange={load} />
        My Professions
      </label>
      <label class="inline">
        <input type="checkbox" bind:checked={withinBudget} onchange={load} />
        Within Budget
      </label>
    </div>

    <table>
      <thead>
        <tr>
          <th>Item</th>
          <th>Capital</th>
          <th>Break/u</th>
          <th>Net</th>
          <th>ROI</th>
          <th>Fresh</th>
        </tr>
      </thead>
      <tbody>
        {#each crafts as c}
          <tr class="clickable" onclick={() => (expandedId = expandedId === c.result_id ? null : c.result_id)}>
            <td>
              <strong>{c.result_name}</strong>
              <span class="tag">{c.item_tag}</span>
              {#if c.shared_ingredients && c.shared_ingredients.length > 0}
                <span class="tag shared" title="Shares ingredients with other recipes">shared</span>
              {/if}
            </td>
            <td>{c.capital_required}</td>
            <td>{c.breakeven_price || '-'}</td>
            <td class={c.net_profit >= 0 ? 'pos' : 'neg'}>{c.net_profit}</td>
            <td>{c.roi_percent}%</td>
            <td>
              <span class={c.freshness === 'fresh' ? 'pos' : c.freshness === 'missing' ? 'neg' : 'stale'}>
                {c.freshness === 'fresh' ? 'Fresh <24h' : c.freshness}
              </span>
            </td>
          </tr>
          {#if expandedId === c.result_id && c.shopping_list}
            <tr>
              <td colspan="6">
                <div class="shop-box">
                  <div class="shop-meta">
                    <span>{c.profession} Lv.{c.level}</span>
                    <span>Sell x{c.qty}: {c.sell_price} k</span>
                    <span>2% Fee: {c.listing_fee} k (Mod ~{c.mod_fee_estimate} k)</span>
                  </div>
                  <ul class="shop-list">
                    {#each c.shopping_list as line}
                      <li>
                        <strong>{line.item_name}</strong> (need {line.required_qty}):
                        {#if line.missing}
                          <button class="link-btn" onclick={() => onPriceCheck(line.item_name)}>
                            missing price — check HDV
                          </button>
                        {:else}
                          {line.count_100}x100 + {line.count_10}x10 + {line.count_1}x1 = {line.cost} k
                          {#if line.leftover_qty > 0}
                            <span class="muted">(+{line.leftover_qty} leftover)</span>
                          {/if}
                        {/if}
                        {#if line.shared_count > 1}
                          <span class="tag shared">used in {line.shared_count} crafts</span>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                </div>
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <div class="row-between">
      <h2>Farming ROI Spots</h2>
      {#if spots.length > 0 && spots[0].bonus_pack_applied}
        <span class="tag shared">Bonus Pack +150% XP/Drops</span>
      {/if}
    </div>
    <table>
      <thead>
        <tr>
          <th>Zone</th>
          <th>Lvl</th>
          <th>Kamas/fight</th>
          <th>Fights/hr</th>
          <th>Kamas/hr</th>
          <th>XP/hr</th>
          <th>Source</th>
        </tr>
      </thead>
      <tbody>
        {#each spots as s}
          <tr
            class={`${s.in_bracket ? 'match' : ''} clickable`}
            onclick={() => (expandedZoneId = expandedZoneId === s.zone_id ? null : s.zone_id)}
          >
            <td>{s.in_bracket ? '★ ' : ''}{s.zone_name}</td>
            <td>{s.level_range}</td>
            <td>{Math.round(s.expected_kamas_per_fight)}</td>
            <td>
              {s.fights_per_hr}
              <span class="tag">{s.speed_source}</span>
            </td>
            <td class="pos">{s.kamas_per_hr}</td>
            <td>{s.xp_per_hr}</td>
            <td>
              <span class={s.price_source === 'hdv' ? 'pos' : s.price_source === 'partial-hdv' ? 'stale' : 'muted'}>
                {s.price_source}
              </span>
            </td>
          </tr>
          {#if expandedZoneId === s.zone_id && s.drops && s.drops.length > 0}
            <tr>
              <td colspan="7">
                <div class="shop-box">
                  <div class="shop-meta">
                    <span>Sub-areas: {(s.sub_areas ?? []).join(', ') || s.zone_name}</span>
                    <span>Drop mult: {s.drop_multiplier}x · XP mult: {s.xp_multiplier}x</span>
                    {#if s.session_count > 0}
                      <span>{s.session_count} session(s) · {s.total_fights_logged} fights logged</span>
                    {/if}
                  </div>
                  <ul class="shop-list">
                    {#each s.drops as d}
                      <li>
                        <strong>{d.monster_name}</strong> → {d.item_name}
                        ({(d.base_rate * 100).toFixed(1)}% → {(d.effective_rate * 100).toFixed(1)}%):
                        {#if d.missing_price}
                          <button class="link-btn" onclick={() => onPriceCheck(d.item_name)}>
                            missing price — check HDV
                          </button>
                        {:else}
                          {d.unit_price} k/u · <strong>{d.expected_kamas.toFixed(1)} k/kill</strong>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                </div>
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <div class="row-between">
      <h2>1-Click Session Timer</h2>
      <label class="inline">
        <input type="checkbox" bind:checked={manualMode} disabled={timerState === 'running'} />
        Manual duration
      </label>
    </div>
    <div class="form-grid">
      <select bind:value={timerZoneId} disabled={timerState === 'running'}>
        {#each spots as s}
          <option value={s.zone_id}>{s.in_bracket ? '★ ' : ''}{s.zone_name} ({s.level_range})</option>
        {/each}
      </select>

      {#if !manualMode}
        {#if timerState === 'idle'}
          <button class="primary" type="button" onclick={startSessionTimer}>▶ Start Session</button>
        {:else if timerState === 'running'}
          <div class="row-between timer-bar">
            <span class="timer-clock">⏱ {formatDuration(elapsedSec)}</span>
            <button class="stop-btn" type="button" onclick={stopSessionTimer}>■ Stop</button>
          </div>
        {:else}
          <form class="form-grid" onsubmit={saveTimedSession}>
            <div class="row-between">
              <span>Elapsed: <strong>{formatDuration(elapsedSec)}</strong> ({elapsedSec}s)</span>
              <span class="muted">~{previewFightsPerHr(elapsedSec, fightsDone)} fights/hr</span>
            </div>
            <div class="row-3">
              <label class="field-lbl">
                Fights done
                <input type="number" min="1" bind:value={fightsDone} required />
              </label>
              <label class="field-lbl">
                Kamas (opt)
                <input type="number" min="0" bind:value={kamas} />
              </label>
              <label class="field-lbl">
                XP (opt)
                <input type="number" min="0" bind:value={xp} />
              </label>
            </div>
            <div class="row-between">
              <button class="primary" type="submit">Save Session</button>
              <button type="button" onclick={discardSessionTimer}>Discard</button>
            </div>
          </form>
        {/if}
      {:else}
        <form class="form-grid" onsubmit={saveTimedSession}>
          <div class="row-3">
            <label class="field-lbl">
              Minutes
              <input type="number" min="1" bind:value={manualMins} required />
            </label>
            <label class="field-lbl">
              Fights done
              <input type="number" min="0" bind:value={fightsDone} />
            </label>
            <label class="field-lbl">
              Kamas (opt)
              <input type="number" min="0" bind:value={kamas} />
            </label>
          </div>
          <button class="primary" type="submit">Log Session</button>
        </form>
      {/if}
    </div>
    {#if sessions.length > 0}
      <ul class="sess-list">
        {#each sessions.slice(0, 5) as ss}
          <li>
            {ss.zone_name}: {formatDuration(ss.duration_sec || ss.duration_min * 60)}
            {#if ss.fights_done > 0}
              · {ss.fights_done} fights ({previewFightsPerHr(ss.duration_sec || ss.duration_min * 60, ss.fights_done)}/hr)
            {/if}
            {#if ss.kamas_earned > 0} · {ss.kamas_earned} k{/if}
            {#if ss.xp_earned > 0} · {ss.xp_earned} XP{/if}
          </li>
        {/each}
      </ul>
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; }
  .checklist-card { border-color: var(--accent); }
  .checklist { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
  .chip { display: flex; gap: 6px; align-items: center; font-size: 11px; padding: 4px 8px; border-radius: 999px; }
  .controls { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; margin: 8px 0; }
  .qty-group { display: flex; gap: 4px; }
  label.inline { display: flex; align-items: center; gap: 4px; font-size: 11px; }
  .clickable { cursor: pointer; }
  .tag { font-size: 10px; padding: 1px 4px; border-radius: 4px; border: 1px solid var(--line); margin-left: 4px; color: var(--muted); }
  .tag.shared { border-color: var(--accent); color: var(--accent); }
  .shop-box { padding: 6px 8px; background: var(--bg); border-radius: 6px; font-size: 11px; }
  .shop-meta { display: flex; flex-wrap: wrap; gap: 10px; color: var(--muted); margin-bottom: 4px; }
  .shop-list { margin: 0; padding-left: 16px; display: grid; gap: 3px; }
  .link-btn { padding: 1px 6px; font-size: 10px; color: var(--warn); }
  .form-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; min-width: 0; }
  .row-3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; min-width: 0; }
  .form-grid input:not([type="checkbox"]), .form-grid select { width: 100%; min-width: 0; }
  .pos { color: var(--accent); font-weight: 600; }
  .neg, .bad { color: var(--bad); }
  .stale { color: var(--warn); }
  .muted { color: var(--muted); font-size: 11px; }
  .match { font-weight: 600; }
  .sess-list { margin: 8px 0 0; padding-left: 16px; font-size: 12px; color: var(--muted); }
  .timer-bar { padding: 8px 10px; border: 1px solid var(--accent); border-radius: 6px; background: var(--bg); }
  .timer-clock { font-family: monospace; font-size: 16px; font-weight: 700; color: var(--accent); }
  .stop-btn { background: var(--bad); color: #fff; border: none; padding: 6px 12px; border-radius: 6px; cursor: pointer; }
  .field-lbl { display: grid; gap: 3px; font-size: 11px; color: var(--muted); }
</style>
