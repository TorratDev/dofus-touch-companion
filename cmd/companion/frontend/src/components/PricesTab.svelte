<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type PriceEntry } from '../lib/wails';

  let { server }: { server: string } = $props();

  let prices = $state<PriceEntry[]>([]);
  let itemName = $state('');
  let unit = $state(0);
  let x10 = $state(0);
  let x100 = $state(0);
  let error = $state('');

  async function load() {
    try {
      prices = await api.listPrices();
    } catch (e) {
      error = String(e);
    }
  }

  async function save(e: Event) {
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

  onMount(load);
</script>

<div class="stack">
  <section class="card">
    <h2>Record HDV Price ({server})</h2>
    <form class="form-grid" onsubmit={save}>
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
          <tr><th>Item</th><th>x1</th><th>x10</th><th>x100</th><th>Status</th></tr>
        </thead>
        <tbody>
          {#each prices as p}
            <tr>
              <td>{p.item_name}</td>
              <td>{p.price_unit}</td>
              <td>{p.price_10 || '-'}</td>
              <td>{p.price_100 || '-'}</td>
              <td><span class={p.stale ? 'stale' : 'fresh'}>{p.stale ? 'Stale' : 'Fresh'}</span></td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .form-grid { display: grid; gap: 8px; }
  .row-3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; }
  .muted { color: var(--muted); font-size: 12px; }
  .err { color: var(--bad); font-size: 12px; margin: 6px 0 0; }
  .stale { color: var(--warn); font-weight: 600; }
  .fresh { color: var(--accent); }
</style>
