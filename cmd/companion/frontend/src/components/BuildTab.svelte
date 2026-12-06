<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type GoalBuild } from '../lib/wails';

  let builds = $state<GoalBuild[]>([]);
  let name = $state('');
  let targetLevel = $state(60);
  let hat = $state('');
  let cape = $state('');
  let amulet = $state('');
  let notes = $state('');

  async function load() {
    builds = await api.listGoalBuilds();
  }

  async function addBuild(e: Event) {
    e.preventDefault();
    await api.saveGoalBuild({
      id: 0,
      profile_id: 0,
      name,
      target_level: Number(targetLevel),
      slots: { hat, cape, amulet },
      notes,
      created_at: '',
      updated_at: '',
    });
    name = '';
    hat = '';
    cape = '';
    amulet = '';
    notes = '';
    await load();
  }

  async function remove(id: number) {
    await api.deleteGoalBuild(id);
    await load();
  }

  onMount(load);
</script>

<div class="stack">
  <section class="card">
    <h2>New Goal Build</h2>
    <form class="form-grid" onsubmit={addBuild}>
      <div class="row-2">
        <input placeholder="Build name" bind:value={name} required />
        <input type="number" min="1" max="200" bind:value={targetLevel} placeholder="Level" />
      </div>
      <div class="row-3">
        <input placeholder="Hat" bind:value={hat} />
        <input placeholder="Cape" bind:value={cape} />
        <input placeholder="Amulet" bind:value={amulet} />
      </div>
      <input placeholder="Notes (AP/MP target, trophy/dofus)" bind:value={notes} />
      <button class="primary" type="submit">Save Build</button>
    </form>
  </section>

  <section class="card">
    <h2>Saved Builds</h2>
    {#if builds.length === 0}
      <p class="muted">No goal builds saved for this character yet.</p>
    {:else}
      <div class="builds">
        {#each builds as b}
          <div class="build-item">
            <div class="row-between">
              <strong>{b.name} (Lv.{b.target_level})</strong>
              <button onclick={() => remove(b.id)}>Delete</button>
            </div>
            <div class="muted small">
              {Object.entries(b.slots).filter(([, v]) => v).map(([k, v]) => `${k}: ${v}`).join(' · ') || 'No slots'}
            </div>
            {#if b.notes}<div class="small">{b.notes}</div>{/if}
          </div>
        {/each}
      </div>
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .form-grid { display: grid; gap: 8px; }
  .row-2 { display: grid; grid-template-columns: 2fr 1fr; gap: 6px; }
  .row-3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; }
  .builds { display: grid; gap: 8px; }
  .build-item { border-bottom: 1px solid var(--line); padding-bottom: 8px; }
  .muted { color: var(--muted); font-size: 12px; }
  .small { font-size: 11px; }
</style>
