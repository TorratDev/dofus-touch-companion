<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type BossNote, type Monster } from '../lib/wails';

  let { screenshots }: { screenshots: string[] } = $props();

  let bosses = $state<Monster[]>([]);
  let notesById = $state<Record<number, BossNote>>({});
  let selectedId = $state<number>(0);
  let draftNotes = $state('');
  let draftShot = $state('');
  let savedMsg = $state('');

  async function load() {
    const [bList, nList] = await Promise.all([api.listBosses(), api.listBossNotes()]);
    bosses = bList;
    const map: Record<number, BossNote> = {};
    for (const n of nList) map[n.boss_id] = n;
    notesById = map;
    if (!selectedId && bosses.length > 0) {
      selectBoss(bosses[0].id);
    }
  }

  function selectBoss(id: number) {
    selectedId = id;
    const saved = notesById[id];
    const m = bosses.find(b => b.id === id);
    draftNotes = saved?.notes ?? m?.notes ?? '';
    draftShot = saved?.screenshot_path ?? '';
    savedMsg = '';
  }

  async function save() {
    const m = bosses.find(b => b.id === selectedId);
    if (!m) return;
    await api.saveBossNote({
      id: notesById[selectedId]?.id ?? 0,
      boss_id: m.id,
      boss_name: m.name,
      notes: draftNotes,
      screenshot_path: draftShot,
      updated_at: '',
    });
    await load();
    savedMsg = 'Saved boss notes';
  }

  onMount(load);
</script>

<div class="stack">
  <section class="card">
    <h2>Boss Tactical Notes</h2>
    <div class="boss-tabs">
      {#each bosses as b}
        <button class={b.id === selectedId ? 'primary' : ''} onclick={() => selectBoss(b.id)}>
          {b.name} (Lv.{b.level})
        </button>
      {/each}
    </div>
    {#if bosses.find(b => b.id === selectedId)}
      {@const boss = bosses.find(b => b.id === selectedId)!}
      <div class="meta">{boss.zone} · HP {boss.hp} · {boss.ap} AP / {boss.mp} MP</div>
      <textarea rows="4" bind:value={draftNotes} placeholder="Tactical notes..."></textarea>
      <div class="row">
        <select bind:value={draftShot}>
          <option value="">No attached screenshot</option>
          {#each screenshots as s}
            <option value={s}>{s}</option>
          {/each}
        </select>
        <button class="primary" onclick={save}>Save Notes</button>
      </div>
      {#if savedMsg}<p class="ok">{savedMsg}</p>{/if}
      {#if draftShot}
        <img class="preview" src="/shots/{encodeURIComponent(draftShot)}" alt={draftShot} />
      {/if}
    {/if}
  </section>
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .boss-tabs { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 8px; }
  .meta { font-size: 12px; color: var(--muted); margin-bottom: 6px; }
  textarea { width: 100%; margin-bottom: 8px; }
  .row { display: grid; grid-template-columns: 1fr auto; gap: 8px; }
  .ok { color: var(--accent); font-size: 12px; margin: 6px 0 0; }
  .preview { width: 100%; border-radius: 6px; border: 1px solid var(--line); margin-top: 8px; }
</style>
