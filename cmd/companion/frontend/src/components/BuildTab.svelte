<script lang="ts">
  import { onMount } from 'svelte';
  import {
    api,
    type BuildShoppingList,
    type BuildTemplate,
    type CaptureItem,
    type ClassGuide,
    type ClassRoadmap,
    type GoalBuild,
    type RoadmapStage,
    type UpgradeReport,
    type UpgradeSuggestion,
  } from '../lib/wails';

  let templates = $state<BuildTemplate[]>([]);
  let classGuides = $state<ClassGuide[]>([]);
  let roadmap = $state<ClassRoadmap | null>(null);
  let selectedClassId = $state('');
  let selectedVariationId = $state('');
  let builds = $state<GoalBuild[]>([]);
  let captures = $state<CaptureItem[]>([]);
  let selectedBuildId = $state<number>(0);
  let shopping = $state<BuildShoppingList | null>(null);

  let importMode = $state<'roadmap' | 'templates' | 'paste' | 'screenshot'>('roadmap');
  let pasteName = $state('');
  let pasteLevel = $state(105);
  let pasteText = $state('');
  let selectedShot = $state('');
  let busy = $state(false);
  let statusMsg = $state('');
  let errorMsg = $state('');

  let upgradeReport = $state<UpgradeReport | null>(null);
  let upgradeSlot = $state('');
  let upgradeBudget = $state<string>('');
  let includeUnsafe = $state(false);
  let upgradeBusy = $state(false);

  function fmtK(n: number | undefined): string {
    if (!n) return '0 k';
    return `${n.toLocaleString()} k`;
  }

  const elementBadges: Record<string, string> = {
    water: '💧 Chance',
    earth: '🪨 Strength',
    fire: '🔥 Intel',
    air: '💨 Agility',
    wisdom: '🦉 Wisdom',
    multi: '✨ Omni',
  };

  async function loadRoadmap(classQuery: string, variationID: string) {
    try {
      const rm = await api.getClassRoadmap(classQuery, variationID, 0);
      roadmap = rm;
      selectedClassId = rm.class.id;
      selectedVariationId = rm.variation.id;
    } catch (e) {
      errorMsg = String(e);
    }
  }

  function findSavedStageBuild(st: RoadmapStage): GoalBuild | undefined {
    if (!roadmap) return undefined;
    const newName = `${roadmap.class.name} · ${roadmap.variation.name}`.toLowerCase();
    const legacyName = `${roadmap.class.name} ${roadmap.variation.name} (Lv ${st.target_level})`.toLowerCase();
    return builds.find(
      (b) =>
        b.target_level === st.target_level &&
        (b.name.trim().toLowerCase() === newName || b.name.trim().toLowerCase() === legacyName),
    );
  }

  function findSavedTemplateBuild(tpl: BuildTemplate): GoalBuild | undefined {
    const want = tpl.name.trim().toLowerCase();
    return builds.find((b) => b.target_level === tpl.level && b.name.trim().toLowerCase() === want);
  }

  async function applyRoadmapStage(st: RoadmapStage) {
    if (!roadmap) return;
    const existing = findSavedStageBuild(st);
    if (existing?.is_pinned) return;
    if (existing) {
      await pinBuild(existing.id);
      return;
    }
    busy = true;
    errorMsg = '';
    statusMsg = '';
    try {
      const res = await api.applyClassStageBuild(
        roadmap.class.id,
        roadmap.variation.id,
        st.target_level,
        true,
      );
      shopping = res;
      statusMsg = `Loaded & pinned ${res.build_name}`;
      await loadAll(res.build_id);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      busy = false;
    }
  }

  async function loadAll(selectId?: number) {
    const [tpls, blds, caps, guides] = await Promise.all([
      api.listBuildTemplates(),
      api.listGoalBuilds(),
      api.listCaptures(),
      api.listClassGuides(),
    ]);
    templates = tpls;
    builds = blds;
    captures = caps;
    classGuides = guides;
    if (!roadmap) {
      await loadRoadmap('', '');
    }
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
    upgradeReport = null;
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

  async function findUpgrades() {
    if (!shopping) return;
    upgradeBusy = true;
    errorMsg = '';
    try {
      const budgetNum = Number(upgradeBudget) || 0;
      upgradeReport = await api.findBuildUpgrades(
        shopping.build_id,
        upgradeSlot,
        budgetNum,
        includeUnsafe,
      );
    } catch (e) {
      errorMsg = String(e);
    } finally {
      upgradeBusy = false;
    }
  }

  async function applyUpgrade(s: UpgradeSuggestion) {
    if (!shopping || !s.safe) return;
    upgradeBusy = true;
    errorMsg = '';
    try {
      shopping = await api.applyBuildUpgrade(shopping.build_id, s.slot, s.candidate_name);
      statusMsg = `Upgraded ${s.slot_label} -> ${s.candidate_name}`;
      await findUpgrades();
    } catch (e) {
      errorMsg = String(e);
    } finally {
      upgradeBusy = false;
    }
  }

  function formatDeltas(delta: Record<string, number> | undefined): [string, number][] {
    if (!delta) return [];
    return Object.entries(delta).sort(([a], [b]) => a.localeCompare(b));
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
        <button class:active={importMode === 'roadmap'} onclick={() => (importMode = 'roadmap')}>
          Class Roadmap
        </button>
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

    {#if importMode === 'roadmap'}
      <div class="roadmap-wrap">
        <div class="class-grid">
          {#each classGuides as cls}
            <button
              class="class-btn"
              class:active={selectedClassId === cls.id}
              onclick={() => loadRoadmap(cls.id, '')}
            >
              {cls.name}
            </button>
          {/each}
        </div>

        {#if roadmap}
          <div class="var-row">
            {#each roadmap.class.variations as v}
              <button
                class="var-btn"
                class:active={selectedVariationId === v.id}
                onclick={() => loadRoadmap(roadmap!.class.id, v.id)}
              >
                <span>{v.recommended ? '★ ' : ''}{elementBadges[v.element] ?? v.element}</span>
                <span class="small">{v.name}</span>
              </button>
            {/each}
          </div>

          <div class="var-card">
            <div class="row-between">
              <strong>{roadmap.class.name} · {roadmap.variation.name}</strong>
              <span class="pill">{roadmap.variation.difficulty}</span>
            </div>
            <p class="small muted">{roadmap.variation.summary}</p>
            <div class="meta-line small">
              <span><strong>Stats:</strong> {roadmap.variation.stat_allocation}</span>
              <span><strong>Playstyle:</strong> {roadmap.variation.playstyle}</span>
            </div>
            <div class="spell-row">
              {#each roadmap.variation.key_spells as sp}
                <span class="pill">{sp}</span>
              {/each}
            </div>
          </div>

          <div class="progress-bar-head">
            <strong class="small">Lv 1 → 200 Progression</strong>
            <span class="small muted">
              Your Level: {roadmap.current_level} · Next Spike: Lv {roadmap.next_target_level}
            </span>
          </div>

          <div class="stage-list">
            {#each roadmap.stages as st}
              {@const savedStage = findSavedStageBuild(st)}
              <div class="stage-card" class:current={st.status === 'current'} class:next={st.status === 'next'} class:done={st.status === 'completed'}>
                <div class="row-between">
                  <div>
                    <span class="stage-badge {st.status}">
                      {st.status === 'completed' ? 'Done' : st.status === 'current' ? 'Current' : st.status === 'next' ? 'Next' : 'Upcoming'}
                    </span>
                    <strong>Lv {st.min_level}–{st.max_level}</strong>
                    <span class="muted small">· {st.target_ap_mp}</span>
                  </div>
                  <button
                    class="primary mini"
                    disabled={busy || Boolean(savedStage?.is_pinned)}
                    onclick={() => applyRoadmapStage(st)}
                  >
                    {savedStage?.is_pinned
                      ? '📌 Pinned'
                      : savedStage
                        ? `Pin (Lv ${st.target_level})`
                        : `Load & Pin (Lv ${st.target_level})`}
                  </button>
                </div>
                <div class="small"><strong>{st.title}</strong></div>
                <div class="small muted">Sets: {st.key_sets.join(', ')}</div>
                <div class="small muted">{st.progression_tip}</div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {:else if importMode === 'templates'}
      <div class="tpl-grid">
        {#each templates as tpl}
          {@const savedTpl = findSavedTemplateBuild(tpl)}
          <button class="tpl-btn" disabled={busy || Boolean(savedTpl?.is_pinned)} onclick={() => applyTemplate(tpl)}>
            <strong>Lv {tpl.level} {savedTpl?.is_pinned ? '📌' : ''}</strong>
            <span class="small">{tpl.name}</span>
            <span class="muted small">{savedTpl?.is_pinned ? 'Pinned' : tpl.target_ap_mp}</span>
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

    <section class="card">
      <div class="row-between">
        <div>
          <h3>Set-Bonus & Condition-Guarded Upgrade Finder</h3>
          <p class="muted small">Single-slot upgrades under budget that respect set bonuses &lt; 2 set bonus trophy rules</p>
        </div>
        <button class="primary" disabled={upgradeBusy} onclick={findUpgrades}>
          {upgradeBusy ? 'Searching...' : 'Find Upgrades'}
        </button>
      </div>

      <div class="upgrade-controls">
        <select bind:value={upgradeSlot}>
          <option value="">All slots</option>
          <option value="hat">Hat</option>
          <option value="cape">Cape</option>
          <option value="amulet">Amulet</option>
          <option value="ring1">Ring 1</option>
          <option value="ring2">Ring 2</option>
          <option value="belt">Belt</option>
          <option value="boots">Boots</option>
          <option value="weapon">Weapon</option>
          <option value="shield">Shield</option>
          <option value="pet">Pet / Mount</option>
          <option value="dofus1">Dofus / Trophy 1</option>
          <option value="dofus2">Dofus / Trophy 2</option>
          <option value="dofus3">Dofus / Trophy 3</option>
          <option value="dofus4">Dofus / Trophy 4</option>
          <option value="dofus5">Dofus / Trophy 5</option>
          <option value="dofus6">Dofus / Trophy 6</option>
        </select>
        <input
          type="number"
          min="0"
          placeholder="Max budget (kamas, 0 = profile)"
          bind:value={upgradeBudget}
        />
        <label class="small check-label">
          <input type="checkbox" bind:checked={includeUnsafe} />
          Include unsafe
        </label>
      </div>

      {#if upgradeReport}
        <div class="set-summary">
          <span class="pill">Set Bonuses: {upgradeReport.current_eval.total_set_bonus_count}</span>
          {#each Object.entries(upgradeReport.current_eval.set_counts || {}) as [setName, cnt]}
            <span class="pill">{setName}: {cnt}pc</span>
          {/each}
          {#if upgradeReport.rejected_count > 0}
            <span class="muted small">({upgradeReport.rejected_count} filtered by budget/conditions)</span>
          {/if}
        </div>

        {#if upgradeReport.current_violations && upgradeReport.current_violations.length > 0}
          <div class="warn-box">
            <strong class="warn small">Current Build Condition Violations:</strong>
            {#each upgradeReport.current_violations as v}
              <div class="warn small">• {v.message}</div>
            {/each}
          </div>
        {/if}

        {#if upgradeReport.suggestions.length === 0}
          <p class="muted small">No matching single-slot upgrades found.</p>
        {:else}
          <div class="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Slot</th>
                  <th>Current → Candidate</th>
                  <th>Cost</th>
                  <th>Net Delta</th>
                  <th>Warnings</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {#each upgradeReport.suggestions as s}
                  <tr class:unsafe-row={!s.safe}>
                    <td class="muted small">{s.slot_label}</td>
                    <td>
                      <span class="muted small">{s.current_item || '(empty)'} → </span>
                      <strong>{s.candidate_name}</strong>
                      <span class="muted small">Lv.{s.candidate_level}</span>
                    </td>
                    <td>
                      {#if s.missing_price}
                        <span class="muted small">unpriced</span>
                      {:else}
                        {fmtK(s.cost)} <span class="muted small">({s.cost_source})</span>
                      {/if}
                    </td>
                    <td>
                      <div class="delta-pills">
                        {#each formatDeltas(s.net_stat_delta) as [stat, val]}
                          <span class="pill" class:ok={val > 0} class:warn={val < 0}>
                            {val > 0 ? `+${val}` : val} {stat}
                          </span>
                        {/each}
                      </div>
                    </td>
                    <td>
                      {#if s.breaks_set_ap || s.breaks_set_mp}
                        <span class="warn small">⚠ {s.warnings?.join('; ')}</span>
                      {:else if s.warnings && s.warnings.length > 0}
                        <span class="muted small">{s.warnings.join('; ')}</span>
                      {/if}
                      {#if s.violations && s.violations.length > 0}
                        {#each s.violations as v}
                          <div class="warn small">⛔ {v.message}</div>
                        {/each}
                      {/if}
                    </td>
                    <td>
                      <button
                        class="mini"
                        disabled={!s.safe || upgradeBusy}
                        title={s.safe ? 'Apply upgrade to build' : 'Blocked by item/trophy condition'}
                        onclick={() => applyUpgrade(s)}
                      >
                        Apply
                      </button>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      {/if}
    </section>
  {/if}
</div>

<style>
  .stack { display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; }
  .form-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin-top: 8px; min-width: 0; }
  .row-2 { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: 6px; min-width: 0; }
  .form-grid input:not([type="checkbox"]), .form-grid select { width: 100%; min-width: 0; }
  .row-between { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
  .pill-group { display: flex; gap: 4px; flex-wrap: wrap; }
  .pill-group button.active, .class-btn.active, .var-btn.active { background: var(--accent, #d97706); color: var(--accent-fg, #111); border-color: var(--accent, #d97706); }
  .roadmap-wrap { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin-top: 8px; }
  .class-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 4px; }
  .class-btn { padding: 4px 6px; font-size: 11px; text-align: center; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .var-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; }
  .var-btn { display: grid; gap: 2px; text-align: left; padding: 6px 8px; min-width: 0; }
  .var-card { border: 1px solid var(--line); border-radius: 8px; padding: 8px; display: grid; gap: 6px; background: var(--bg); }
  .var-card p { margin: 0; }
  .meta-line { display: grid; gap: 2px; }
  .spell-row { display: flex; flex-wrap: wrap; gap: 4px; }
  .progress-bar-head { display: flex; justify-content: space-between; align-items: center; gap: 6px; flex-wrap: wrap; padding-top: 2px; }
  .stage-list { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; }
  .stage-card { border: 1px solid var(--line); border-radius: 8px; padding: 8px; display: grid; gap: 4px; }
  .stage-card.current { border-color: var(--accent); }
  .stage-card.next { border-color: var(--warn); }
  .stage-card.done { opacity: 0.7; }
  .stage-badge { font-size: 10px; text-transform: uppercase; padding: 1px 6px; border-radius: 999px; border: 1px solid var(--line); margin-right: 4px; }
  .stage-badge.current { border-color: var(--accent); color: var(--accent); font-weight: 600; }
  .stage-badge.next { border-color: var(--warn); color: var(--warn); font-weight: 600; }
  .stage-badge.completed { color: var(--muted); }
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
  .upgrade-controls { display: grid; grid-template-columns: 1fr 1fr auto; gap: 6px; align-items: center; margin: 8px 0; }
  .check-label { display: flex; align-items: center; gap: 4px; white-space: nowrap; }
  .set-summary { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-bottom: 8px; }
  .delta-pills { display: flex; flex-wrap: wrap; gap: 4px; }
  .unsafe-row { opacity: 0.7; }
</style>
