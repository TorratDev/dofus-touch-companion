<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import CapturesDrawer from './CapturesDrawer.svelte';
  import {
    api,
    eventsOn,
    type CaptureItem,
    type FightCard,
    type FightScanResult,
    type FightSearchResult,
    type Profile,
    type TacticsResponse,
  } from '../lib/wails';

  let {
    activeProfile,
    fightHotkey,
  }: {
    activeProfile: Profile | null;
    fightHotkey: string;
  } = $props();

  let query = $state('');
  let bossesOnly = $state(false);
  let searchResults = $state<FightSearchResult[]>([]);
  let searchFocused = $state(false);

  let selectedIDs = $state<number[]>([]);
  let card = $state<FightCard | null>(null);

  let dungeonMode = $state(false);
  let scanning = $state(false);
  let scanMeta = $state('');
  let scanError = $state('');
  let unmatched = $state<string[]>([]);

  let noteDrafts = $state<Record<number, string>>({});
  let noteSavedID = $state<number>(0);

  let tacticsOpen = $state(false);
  let tacticsQuestion = $state('');
  let tacticsLoading = $state(false);
  let tacticsResp = $state<TacticsResponse | null>(null);
  let tacticsError = $state('');

  let drawerOpen = $state(false);
  let captures = $state<CaptureItem[]>([]);

  let unsubs: Array<() => void> = [];

  const elemLabels: Record<string, string> = {
    neutral: 'Neu',
    earth: 'Earth',
    fire: 'Fire',
    water: 'Water',
    air: 'Air',
  };

  async function runSearch() {
    searchResults = await api.searchFightMonsters(query, bossesOnly);
  }

  async function refreshCard(ids: number[]) {
    selectedIDs = ids;
    tacticsResp = null;
    tacticsError = '';
    if (ids.length === 0) {
      card = null;
      return;
    }
    const built = await api.buildFightCard(ids);
    card = built;
    const drafts: Record<number, string> = { ...noteDrafts };
    for (const mc of built.monsters) {
      drafts[mc.monster.id] = mc.personal_note ?? '';
    }
    noteDrafts = drafts;
  }

  async function addMonster(id: number) {
    searchFocused = false;
    if (!selectedIDs.includes(id)) {
      await refreshCard([...selectedIDs, id]);
    }
  }

  async function removeMonster(id: number) {
    await refreshCard(selectedIDs.filter((x) => x !== id));
  }

  async function toggleDungeonMode() {
    dungeonMode = await api.setDungeonMode(!dungeonMode);
  }

  async function scanNow() {
    scanError = '';
    scanning = true;
    try {
      const shot = await api.takeScreenshotTagged('fight');
      await scanFromFilename(shot);
      await loadCaptures();
    } catch (e) {
      scanError = String(e);
      scanning = false;
    }
  }

  async function scanFromFilename(filename: string) {
    scanError = '';
    unmatched = [];
    scanning = true;
    try {
      const res = await api.scanFightScreenshot(filename, dungeonMode);
      applyScanResult(filename, res);
    } catch (e) {
      scanError = String(e);
    } finally {
      scanning = false;
    }
  }

  function applyScanResult(filename: string, res: FightScanResult) {
    card = res.card;
    selectedIDs = res.card.monsters.map((m) => m.monster.id);
    unmatched = res.unmatched ?? [];
    scanMeta = `${filename} · ${res.view_type} · ${res.model ?? ''} (${res.duration_ms ?? 0}ms${res.keep_alive ? `, keep_alive ${res.keep_alive}` : ''})`;
    const drafts: Record<number, string> = { ...noteDrafts };
    for (const mc of res.card.monsters) {
      drafts[mc.monster.id] = mc.personal_note ?? '';
    }
    noteDrafts = drafts;
    tacticsResp = null;
    tacticsError = '';
  }

  async function saveNote(monsterId: number, monsterName: string) {
    await api.saveBossNote({
      id: 0,
      boss_id: monsterId,
      boss_name: monsterName,
      notes: noteDrafts[monsterId] ?? '',
      screenshot_path: '',
      updated_at: '',
    });
    noteSavedID = monsterId;
    setTimeout(() => {
      if (noteSavedID === monsterId) noteSavedID = 0;
    }, 1500);
  }

  async function askTactics() {
    if (selectedIDs.length === 0) return;
    tacticsLoading = true;
    tacticsError = '';
    try {
      tacticsResp = await api.askFightTactics(selectedIDs, tacticsQuestion);
    } catch (e) {
      tacticsError = String(e);
    } finally {
      tacticsLoading = false;
    }
  }

  async function loadCaptures() {
    try {
      captures = await api.listCaptures();
    } catch {
      captures = [];
    }
  }

  onMount(async () => {
    dungeonMode = await api.getDungeonMode();
    await runSearch();
    await loadCaptures();

    // Preselect Royal Gobball if nothing selected yet for instant 1-glance preview
    if (selectedIDs.length === 0 && searchResults.length > 0) {
      const firstBoss = searchResults.find((r) => r.is_boss) ?? searchResults[0];
      await refreshCard([firstBoss.id]);
    }

    unsubs.push(
      eventsOn('captures:updated', () => {
        void loadCaptures();
      }),
      eventsOn('fight:scanned', (payload) => {
        const p = payload as { screenshot?: string; result?: FightScanResult; error?: string };
        scanning = false;
        if (p.error) {
          scanError = p.error;
          return;
        }
        if (p.result) {
          applyScanResult(p.screenshot ?? 'hotkey', p.result);
        }
      }),
    );
  });

  onDestroy(() => {
    for (const u of unsubs) u();
  });

  $effect(() => {
    // Re-build Fight Card when active profile changes (e.g. elements updated)
    if (activeProfile && selectedIDs.length > 0) {
      void api.buildFightCard(selectedIDs).then((built) => {
        card = built;
      });
    }
  });
</script>

<div class="fight-wrap">
  <!-- Path 1 + Path 2 Compact Controls -->
  <section class="card controls">
    <div class="search-row">
      <div class="search-box">
        <input
          type="search"
          placeholder="Quick search monster / boss / level (<5ms)..."
          bind:value={query}
          oninput={runSearch}
          onfocus={() => (searchFocused = true)}
        />
        {#if searchFocused && searchResults.length > 0}
          <div class="dropdown card">
            {#each searchResults.slice(0, 8) as r}
              <button class="drop-item" onclick={() => addMonster(r.id)}>
                <span class="drop-main">
                  <strong>{r.name}</strong>
                  <span class="muted">Lv.{r.level} · {r.zone}</span>
                </span>
                <span class="drop-badges">
                  {#if r.is_boss}<span class="badge boss">BOSS</span>{/if}
                  {#each r.danger_badges ?? [] as b}
                    <span class="badge danger-b">{b}</span>
                  {/each}
                </span>
              </button>
            {/each}
            <button class="drop-close" onclick={() => (searchFocused = false)}>Close list</button>
          </div>
        {/if}
      </div>
      <label class="chk">
        <input type="checkbox" bind:checked={bossesOnly} onchange={runSearch} />
        Bosses
      </label>
    </div>

    <div class="action-row">
      <button class="primary" disabled={scanning} onclick={scanNow}>
        {scanning ? 'Scanning...' : `Scan Fight (${fightHotkey} / F9)`}
      </button>
      <button
        class={dungeonMode ? 'primary' : ''}
        title="Keep qwen3-vl:8b warm for 10 minutes between dungeon rooms"
        onclick={toggleDungeonMode}
      >
        Dungeon Mode {dungeonMode ? 'ON (10m)' : 'OFF'}
      </button>
      <button onclick={() => { void loadCaptures(); drawerOpen = true; }}>
        Captures ({captures.length})
      </button>
    </div>

    {#if card && card.monsters.length > 0}
      <div class="chips">
        {#each card.monsters as mc}
          <span class="chip">
            {mc.monster.name} (Lv.{mc.monster.level})
            <button class="chip-x" title="Remove" onclick={() => removeMonster(mc.monster.id)}>×</button>
          </span>
        {/each}
      </div>
    {/if}

    {#if scanMeta}
      <div class="scan-meta">{scanMeta}</div>
    {/if}
    {#if scanError}
      <div class="scan-err">Scan error: {scanError}</div>
    {/if}
    {#if unmatched.length > 0}
      <div class="scan-warn">Unmatched OCR names (not guessed): {unmatched.join(', ')}</div>
    {/if}
  </section>

  <!-- 2-Second Scannable Fight Card -->
  {#if card && card.monsters.length > 0}
    <section class="card summary-bar">
      <div>
        <span class="muted">Profile:</span>
        <strong>{card.profile_name}</strong>
        ({card.profile_class} Lv.{card.profile_level})
        {#if card.profile_elements.length > 0}
          · <span class="muted">Elements:</span> <strong>{card.profile_elements.join(', ')}</strong>
        {/if}
      </div>
      {#if card.recommended_element}
        <div class="rec-pill">
          Best Element: <strong>{elemLabels[card.recommended_element] ?? card.recommended_element}</strong>
        </div>
      {/if}
    </section>

    {#if card.monsters.length > 1 && card.group_matrix.length > 0}
      <section class="card">
        <h2>Group Resistance Average</h2>
        <div class="matrix">
          {#each card.group_matrix as g}
            <div class="cell tier-{g.tier} {g.profile_match ? 'prof-hit' : ''}">
              <span class="el-name">{elemLabels[g.element] ?? g.element}{g.profile_match ? ' ★' : ''}</span>
              <span class="el-val">{g.avg_resistance > 0 ? `+${g.avg_resistance}%` : `${g.avg_resistance}%`}</span>
            </div>
          {/each}
        </div>
      </section>
    {/if}

    {#each card.monsters as mc (mc.monster.id)}
      <section class="card monster-card">
        <div class="m-head">
          <div>
            <strong class="m-name">{mc.monster.name}</strong>
            <span class="muted">Lv.{mc.monster.level} · {mc.monster.zone}</span>
          </div>
          <div class="stats-pills">
            <span>HP {mc.monster.hp}</span>
            <span>AP {mc.monster.ap}</span>
            <span>MP {mc.monster.mp}</span>
          </div>
        </div>

        {#if mc.danger_badges.length > 0}
          <div class="danger-row">
            {#each mc.danger_badges as badge}
              <span class="badge danger-b">{badge}</span>
            {/each}
          </div>
        {/if}

        <!-- Color-coded 5-element weakness matrix -->
        <div class="matrix">
          {#each mc.elements as cell}
            <div class="cell tier-{cell.tier} {cell.profile_match ? 'prof-hit' : ''}">
              <span class="el-name">{elemLabels[cell.element] ?? cell.element}{cell.profile_match ? ' ★' : ''}</span>
              <span class="el-val">{cell.resistance > 0 ? `+${cell.resistance}%` : `${cell.resistance}%`}</span>
            </div>
          {/each}
        </div>

        {#if mc.de_invuln_trigger}
          <div class="trigger-box">
            <strong>Touch Mechanic / Trigger:</strong> {mc.de_invuln_trigger}
          </div>
        {/if}

        {#if mc.dungeon_achievements && mc.dungeon_achievements.length > 0}
          <div class="ach-box">
            <h2>Dungeon Achievements</h2>
            <ul class="ach-list">
              {#each mc.dungeon_achievements as ach}
                <li><strong>{ach.name}:</strong> {ach.tip}</li>
              {/each}
            </ul>
          </div>
        {/if}

        <div class="note-box">
          <div class="note-head">
            <h2>Personal Notes</h2>
            {#if noteSavedID === mc.monster.id}<span class="saved-ok">Saved</span>{/if}
          </div>
          <textarea
            rows="2"
            placeholder="Your turn-order, idol-free Touch comp, or positioning notes..."
            bind:value={noteDrafts[mc.monster.id]}
          ></textarea>
          <div class="note-actions">
            <button onclick={() => saveNote(mc.monster.id, mc.monster.name)}>Save Note</button>
          </div>
        </div>
      </section>
    {/each}

    <!-- Optional Ask Tactics LLM button -->
    <section class="card tactics-card">
      <div class="tactics-head">
        <strong>Optional AI Tactics</strong>
        <button onclick={() => (tacticsOpen = !tacticsOpen)}>
          {tacticsOpen ? 'Hide' : 'Ask Tactics'}
        </button>
      </div>
      {#if tacticsOpen}
        <div class="tactics-body">
          <div class="tactics-input">
            <input
              type="text"
              placeholder="Optional question (leave blank for 30s turn summary)..."
              bind:value={tacticsQuestion}
            />
            <button class="primary" disabled={tacticsLoading} onclick={askTactics}>
              {tacticsLoading ? 'Thinking...' : 'Run'}
            </button>
          </div>
          {#if tacticsError}
            <div class="scan-err">{tacticsError}</div>
          {/if}
          {#if tacticsResp}
            <div class="tactics-ans">
              <div class="scan-meta">{tacticsResp.model} · {tacticsResp.latency_ms}ms</div>
              <pre>{tacticsResp.answer}</pre>
            </div>
          {/if}
        </div>
      {/if}
    </section>
  {:else}
    <section class="card">
      <p class="muted">Search for a monster/boss above or press <strong>{fightHotkey} / F9</strong> in-game to scan.</p>
    </section>
  {/if}
</div>

<CapturesDrawer
  open={drawerOpen}
  {captures}
  onClose={() => (drawerOpen = false)}
  onRefresh={loadCaptures}
  onScanFight={scanFromFilename}
/>

<style>
  .fight-wrap {
    display: grid;
    gap: 10px;
  }
  .controls {
    display: grid;
    gap: 8px;
  }
  .search-row {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  .search-box {
    position: relative;
    flex: 1;
  }
  .search-box input {
    width: 100%;
  }
  .dropdown {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    right: 0;
    z-index: 30;
    display: grid;
    gap: 4px;
    max-height: 260px;
    overflow-y: auto;
    padding: 6px;
  }
  .drop-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 6px;
    text-align: left;
    padding: 5px 8px;
  }
  .drop-main {
    display: grid;
    font-size: 12px;
  }
  .drop-badges {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
  }
  .drop-close {
    font-size: 11px;
    color: var(--muted);
  }
  .chk {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    white-space: nowrap;
  }
  .action-row {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 8px;
    border-radius: 999px;
    border: 1px solid var(--line);
    font-size: 11px;
    background: var(--bg);
  }
  .chip-x {
    border: none;
    background: transparent;
    padding: 0 2px;
    font-weight: 700;
  }
  .scan-meta {
    font-size: 11px;
    color: var(--muted);
  }
  .scan-err {
    font-size: 12px;
    color: var(--bad);
  }
  .scan-warn {
    font-size: 12px;
    color: var(--warn);
  }
  .summary-bar {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    padding: 8px 12px;
  }
  .rec-pill {
    padding: 3px 8px;
    border-radius: 999px;
    background: rgba(61, 122, 58, 0.16);
    color: var(--accent);
    font-size: 12px;
  }
  .monster-card {
    display: grid;
    gap: 8px;
  }
  .m-head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 6px;
  }
  .m-name {
    font-size: 15px;
    margin-right: 6px;
  }
  .stats-pills {
    display: flex;
    gap: 6px;
    font-size: 11px;
    color: var(--muted);
  }
  .stats-pills span {
    padding: 2px 6px;
    border: 1px solid var(--line);
    border-radius: 6px;
  }
  .danger-row {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .badge {
    font-size: 10px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: 999px;
    text-transform: uppercase;
  }
  .badge.boss {
    background: rgba(181, 101, 29, 0.18);
    color: var(--warn);
  }
  .badge.danger-b {
    background: rgba(176, 58, 46, 0.18);
    color: var(--bad);
    border: 1px solid rgba(176, 58, 46, 0.4);
  }
  .matrix {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: 5px;
  }
  .cell {
    border: 1px solid var(--line);
    border-radius: 7px;
    padding: 6px 4px;
    text-align: center;
    display: grid;
    gap: 2px;
  }
  .el-name {
    font-size: 10px;
    color: var(--muted);
    font-weight: 600;
  }
  .el-val {
    font-size: 13px;
    font-weight: 700;
  }
  .tier-weak {
    background: rgba(61, 122, 58, 0.16);
    color: var(--accent);
  }
  .tier-neutral {
    background: var(--bg);
  }
  .tier-resist {
    background: rgba(181, 101, 29, 0.14);
    color: var(--warn);
  }
  .tier-heavy {
    background: rgba(176, 58, 46, 0.16);
    color: var(--bad);
  }
  .prof-hit {
    border: 2px solid var(--accent);
  }
  .trigger-box {
    padding: 7px 9px;
    border-left: 3px solid var(--warn);
    background: rgba(181, 101, 29, 0.08);
    border-radius: 4px;
    font-size: 12px;
  }
  .ach-list {
    margin: 0;
    padding-left: 16px;
    font-size: 12px;
    display: grid;
    gap: 3px;
  }
  .note-box {
    display: grid;
    gap: 5px;
  }
  .note-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .saved-ok {
    font-size: 11px;
    color: var(--accent);
    font-weight: 600;
  }
  .note-actions {
    display: flex;
    justify-content: flex-end;
  }
  .tactics-card {
    display: grid;
    gap: 8px;
  }
  .tactics-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .tactics-body {
    display: grid;
    gap: 8px;
  }
  .tactics-input {
    display: flex;
    gap: 6px;
  }
  .tactics-input input {
    flex: 1;
  }
  .tactics-ans pre {
    margin: 4px 0 0;
    white-space: pre-wrap;
    font: inherit;
    font-size: 12px;
  }
  .muted {
    color: var(--muted);
    font-size: 12px;
  }
</style>
