<script lang="ts">
  import { onMount } from 'svelte';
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

  let zone = $state('Tainela / Gobball Corner');
  let mins = $state(30);
  let kamas = $state(0);
  let xp = $state(0);

  async function load() {
    [crafts, checklist, spots, sessions] = await Promise.all([
      api.analyzeCraftsFiltered(qty, onlyMyProfessions, withinBudget),
      api.priceCheckChecklist(),
      api.rankFarmSpots(),
      api.listFarmSessions(),
    ]);
  }

  async function setQty(next: number) {
    qty = next;
    await load();
  }

  async function logSession(e: Event) {
    e.preventDefault();
    await api.logFarmSession(zone, Number(mins), Number(kamas), Number(xp), '');
    kamas = 0;
    xp = 0;
    await load();
  }

  onMount(load);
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
    <h2>Farming ROI Spots</h2>
    <table>
      <thead>
        <tr><th>Zone</th><th>Lvl</th><th>Kamas/hr</th><th>XP/hr</th></tr>
      </thead>
      <tbody>
        {#each spots as s}
          <tr class={s.in_bracket ? 'match' : ''}>
            <td>{s.in_bracket ? '★ ' : ''}{s.zone_name}</td>
            <td>{s.level_range}</td>
            <td>{s.kamas_per_hr}</td>
            <td>{s.xp_per_hr}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </section>

  <section class="card">
    <h2>Log Farm Session</h2>
    <form class="form-grid" onsubmit={logSession}>
      <input bind:value={zone} placeholder="Zone" required />
      <div class="row-3">
        <input type="number" min="1" bind:value={mins} placeholder="Min" />
        <input type="number" min="0" bind:value={kamas} placeholder="Kamas" />
        <input type="number" min="0" bind:value={xp} placeholder="XP" />
      </div>
      <button class="primary" type="submit">Log Session</button>
    </form>
    {#if sessions.length > 0}
      <ul class="sess-list">
        {#each sessions.slice(0, 5) as ss}
          <li>{ss.zone_name}: {ss.duration_min}m · {ss.kamas_earned} kamas · {ss.xp_earned} XP</li>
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
  .form-grid { display: grid; gap: 8px; }
  .row-3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
  .pos { color: var(--accent); font-weight: 600; }
  .neg, .bad { color: var(--bad); }
  .stale { color: var(--warn); }
  .muted { color: var(--muted); font-size: 11px; }
  .match { font-weight: 600; }
  .sess-list { margin: 8px 0 0; padding-left: 16px; font-size: 12px; color: var(--muted); }
</style>
