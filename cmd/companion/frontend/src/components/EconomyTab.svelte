<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type CraftAnalysis, type FarmSession, type FarmSpotRank } from '../lib/wails';

  let crafts = $state<CraftAnalysis[]>([]);
  let spots = $state<FarmSpotRank[]>([]);
  let sessions = $state<FarmSession[]>([]);

  let zone = $state('Tainela / Gobball Corner');
  let mins = $state(30);
  let kamas = $state(0);
  let xp = $state(0);

  async function load() {
    [crafts, spots, sessions] = await Promise.all([
      api.analyzeCrafts(),
      api.rankFarmSpots(),
      api.listFarmSessions(),
    ]);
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
  <section class="card">
    <div class="row-between">
      <h2>Craft Profitability (2% HDV Fee)</h2>
      <button onclick={load}>Refresh</button>
    </div>
    <table>
      <thead>
        <tr><th>Item</th><th>Cost</th><th>Sell</th><th>Net</th><th>ROI</th></tr>
      </thead>
      <tbody>
        {#each crafts as c}
          <tr>
            <td>{c.result_name}</td>
            <td>{c.ingredient_cost}</td>
            <td>{c.sell_price || '-'}</td>
            <td class={c.net_profit >= 0 ? 'pos' : 'neg'}>{c.net_profit}</td>
            <td>{c.roi_percent}%</td>
          </tr>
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
  .form-grid { display: grid; gap: 8px; }
  .row-3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
  .pos { color: var(--accent); font-weight: 600; }
  .neg { color: var(--bad); }
  .match { font-weight: 600; }
  .sess-list { margin: 8px 0 0; padding-left: 16px; font-size: 12px; color: var(--muted); }
</style>
