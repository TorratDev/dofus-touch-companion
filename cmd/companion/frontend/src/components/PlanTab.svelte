<script lang="ts">
  import { onMount } from 'svelte';
  import {
    api,
    type CoachResponse,
    type CoachSnapshot,
    type GoalMode,
    type SessionBrief,
    type TrackID,
  } from '../lib/wails';

  let goalMode = $state<GoalMode>('balanced');
  let sessionMin = $state<number>(60);
  let activeTrack = $state<TrackID>('dofus_quests');
  let brief = $state<SessionBrief | null>(null);
  let loading = $state(false);
  let errorMsg = $state('');

  // On-demand Local Coach state (never auto-runs on mount)
  let question = $state('');
  let coachLoading = $state(false);
  let coachError = $state('');
  let coachResp = $state<CoachResponse | null>(null);
  let snapshotPreview = $state<CoachSnapshot | null>(null);
  let showSnapshot = $state(false);

  const trackLabels: Record<TrackID, string> = {
    dofus_quests: 'Dofus & Quests',
    touch_accelerators: 'Touch Accelerators',
    daily_checklist: 'Daily Checklist',
    gear_breakpoints: 'Gear Spikes',
  };

  async function loadBrief() {
    loading = true;
    errorMsg = '';
    try {
      brief = await api.getSessionBrief(goalMode, sessionMin);
    } catch (e) {
      errorMsg = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }

  async function setMode(mode: GoalMode) {
    goalMode = mode;
    await loadBrief();
  }

  async function setDuration(min: number) {
    sessionMin = min;
    await loadBrief();
  }

  async function toggleMilestone(track: TrackID, id: string, completed: boolean) {
    await api.toggleCuratedMilestone(track, id, completed);
    await loadBrief();
  }

  async function toggleSnapshot() {
    showSnapshot = !showSnapshot;
    if (showSnapshot && !snapshotPreview) {
      try {
        snapshotPreview = await api.getCoachSnapshot(goalMode, sessionMin);
      } catch (e) {
        coachError = e instanceof Error ? e.message : String(e);
      }
    }
  }

  async function askCoach(promptOverride?: string) {
    const q = (promptOverride ?? question).trim();
    if (!q) return;
    if (promptOverride) question = promptOverride;
    coachLoading = true;
    coachError = '';
    try {
      coachResp = await api.askCoach(q, goalMode, sessionMin);
      snapshotPreview = coachResp.snapshot;
    } catch (e) {
      coachError = e instanceof Error ? e.message : String(e);
    } finally {
      coachLoading = false;
    }
  }

  function formatKamas(n: number | undefined): string {
    return (n ?? 0).toLocaleString('en-US') + ' k';
  }

  const currentTrack = $derived(
    brief?.tracks.find((t) => t.id === activeTrack) ?? brief?.tracks[0] ?? null,
  );

  onMount(loadBrief);
</script>

<div class="stack">
  {#if errorMsg}
    <section class="card err-card">{errorMsg}</section>
  {/if}

  {#if brief}
    <!-- Controls & Session Brief -->
    <section class="card">
      <div class="row-between">
        <div>
          <h2>Session Brief</h2>
          <p class="muted small">
            <strong>{brief.profile_name}</strong> · Lv {brief.level} {brief.class}
            {#if brief.elements?.length}
              ({brief.elements.join('/')})
            {/if}
            · {brief.total_completed}/{brief.total_milestones} done
          </p>
        </div>
        <span class="badge" title="Deterministic brief latency">
          {(brief.generated_in_micros / 1000).toFixed(2)} ms
        </span>
      </div>

      <div class="controls">
        <div class="seg" role="group" aria-label="Goal mode">
          <button class:active={goalMode === 'rush_xp'} onclick={() => setMode('rush_xp')}>Rush XP</button>
          <button class:active={goalMode === 'make_kamas'} onclick={() => setMode('make_kamas')}>Make Kamas</button>
          <button class:active={goalMode === 'balanced'} onclick={() => setMode('balanced')}>Balanced</button>
        </div>
        <div class="seg" role="group" aria-label="Session time">
          {#each [30, 60, 120] as m}
            <button class:active={sessionMin === m} onclick={() => setDuration(m)}>{m}m</button>
          {/each}
        </div>
      </div>

      <div class="rec-header">
        <span class="small muted">Top picks for {brief.session_min}m ({brief.recommended_min}m planned)</span>
      </div>
      {#if brief.recommended.length === 0}
        <p class="muted small">All in-bracket milestones completed! Check other tracks below.</p>
      {:else}
        <div class="rec-list">
          {#each brief.recommended as r, idx}
            <label class="rec-row">
              <input
                type="checkbox"
                checked={r.completed}
                onchange={(e) => toggleMilestone(r.track, r.id, (e.currentTarget as HTMLInputElement).checked)}
              />
              <div class="rec-body">
                <div class="rec-title">
                  <span class="num">{idx + 1}.</span>
                  <span>{r.title}</span>
                  <span class="pill">{r.est_minutes}m</span>
                </div>
                <div class="muted small">
                  Lv {r.min_level}-{r.max_level} · {r.reason || trackLabels[r.track]}
                  {#if r.almanax_offering && r.linked_item_name}
                    · HDV {r.linked_item_name}: {formatKamas(r.linked_item_price)} ({r.linked_item_freshness})
                  {/if}
                </div>
              </div>
            </label>
          {/each}
        </div>
      {/if}
    </section>

    <!-- Next Gear Breakpoint -->
    {#if brief.next_gear_breakpoint}
      {@const bp = brief.next_gear_breakpoint}
      <section class="card">
        <div class="row-between">
          <h3>Next Gear Spike · Lv {bp.breakpoint_level}</h3>
          <span class="pill">{bp.target_ap_mp}</span>
        </div>
        <p class="small"><strong>{bp.title}</strong></p>
        {#if bp.gear_sets?.length}
          <p class="muted small">{bp.gear_sets.join(' · ')}</p>
        {/if}
        <div class="gap-row small">
          <span>Est. Cost: <strong>{formatKamas(bp.live_cost)}</strong></span>
          <span>Budget: <strong>{formatKamas(brief.budget)}</strong></span>
          <span class={bp.budget_gap && bp.budget_gap > 0 ? 'warn' : 'ok'}>
            {bp.budget_gap && bp.budget_gap > 0 ? `Gap: ${formatKamas(bp.budget_gap)}` : 'Budget Ready!'}
          </span>
        </div>
        {#if brief.pinned_build}
          <p class="muted small" style="margin-top: 4px;">
            Pinned Goal: <strong>{brief.pinned_build.build_name}</strong> (Lv {brief.pinned_build.target_level} ·
            {brief.pinned_build.owned_count}/{brief.pinned_build.filled_slots} owned · Remaining {formatKamas(brief.pinned_build.remaining_cost)})
          </p>
        {/if}
      </section>
    {/if}

    <!-- 4 Curated Tracks -->
    <section class="card">
      <div class="track-tabs">
        {#each brief.tracks as tr}
          <button
            class="track-btn"
            class:active={activeTrack === tr.id}
            onclick={() => (activeTrack = tr.id)}
          >
            {trackLabels[tr.id]} ({tr.completed_count}/{tr.total_count})
          </button>
        {/each}
      </div>

      {#if currentTrack}
        <p class="muted small track-desc">
          {currentTrack.description}
          {#if currentTrack.id === 'daily_checklist'}
            <span> · Resets daily ({brief.daily_date} UTC)</span>
          {/if}
        </p>
        <div class="tasks">
          {#each currentTrack.items as it}
            <label class="task-row" class:locked={!it.unlocked && !it.completed}>
              <input
                type="checkbox"
                checked={it.completed}
                onchange={(e) => toggleMilestone(it.track, it.id, (e.currentTarget as HTMLInputElement).checked)}
              />
              <div class="task-body">
                <div class="task-top">
                  <span class:done={it.completed}>{it.title}</span>
                  <span class="kind">
                    {#if it.track === 'gear_breakpoints'}
                      Lv {it.breakpoint_level} · {formatKamas(it.live_cost)}
                    {:else}
                      Lv {it.min_level}-{it.max_level} · {it.est_minutes}m
                    {/if}
                  </span>
                </div>
                {#if it.almanax_offering && it.linked_item_name}
                  <div class="muted small">
                    HDV {it.linked_item_name}: {formatKamas(it.linked_item_price)} ({it.linked_item_freshness}) vs {formatKamas(it.reward_kamas)} reward
                  </div>
                {:else if it.track === 'gear_breakpoints' && it.budget_gap !== undefined}
                  <div class="muted small">
                    {it.target_ap_mp} · {it.budget_gap > 0 ? `Gap ${formatKamas(it.budget_gap)}` : 'Affordable now'}
                  </div>
                {:else if it.class_tip}
                  <div class="muted small">{it.class_tip}</div>
                {/if}
              </div>
            </label>
          {/each}
        </div>
      {/if}
    </section>

    <!-- On-Demand Local Coach (qwen3-vl:8b) -->
    <section class="card">
      <div class="row-between">
        <h3>Local Coach <span class="muted small">(on-demand · qwen3-vl:8b)</span></h3>
        <button class="link-btn" onclick={toggleSnapshot}>
          {showSnapshot ? 'Hide Snapshot' : 'Inspect Snapshot'}
        </button>
      </div>

      <div class="chips">
        <button class="chip" disabled={coachLoading} onclick={() => askCoach(`Best next step for my Lv ${brief?.level} ${brief?.class}?`)}>
          Best next step?
        </button>
        <button class="chip" disabled={coachLoading} onclick={() => askCoach('How should I close my next gear budget gap using fresh crafts or farm spots?')}>
          Close gear gap?
        </button>
        <button class="chip" disabled={coachLoading} onclick={() => askCoach(`Give me a ${sessionMin}m ${goalMode} plan.`)}>
          {sessionMin}m plan
        </button>
      </div>

      <form
        class="coach-form"
        onsubmit={(e) => {
          e.preventDefault();
          askCoach();
        }}
      >
        <input
          type="text"
          bind:value={question}
          placeholder="Ask your Dofus Touch coach..."
          disabled={coachLoading}
        />
        <button type="submit" disabled={coachLoading || !question.trim()}>
          {coachLoading ? 'Thinking...' : 'Ask Coach'}
        </button>
      </form>

      {#if coachError}
        <p class="warn small">{coachError}</p>
      {/if}

      {#if coachResp}
        <div class="coach-answer">
          <div class="muted small">
            {coachResp.model} ({coachResp.provider}) · {coachResp.latency_ms} ms
          </div>
          <pre>{coachResp.answer}</pre>
        </div>
      {/if}

      {#if showSnapshot && snapshotPreview}
        <pre class="snap-pre">{JSON.stringify(snapshotPreview, null, 2)}</pre>
      {/if}
    </section>
  {:else if loading}
    <section class="card muted small">Loading progression brief...</section>
  {/if}
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .row-between { display: flex; justify-content: space-between; align-items: flex-start; gap: 8px; }
  .small { font-size: 11px; }
  .muted { color: var(--muted); }
  .badge { font-size: 10px; padding: 2px 6px; border-radius: 4px; background: rgba(255,255,255,0.08); color: var(--muted); }
  .controls { display: flex; flex-wrap: wrap; gap: 8px; margin: 8px 0; }
  .seg { display: flex; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; background: transparent; color: var(--muted); padding: 4px 8px; font-size: 11px; cursor: pointer; }
  .seg button.active { background: var(--accent, #d97706); color: #fff; font-weight: 600; }
  .rec-header { margin: 4px 0 6px; }
  .rec-list, .tasks { display: grid; gap: 6px; }
  .rec-row, .task-row { display: flex; align-items: flex-start; gap: 8px; cursor: pointer; padding: 4px 0; border-bottom: 1px solid rgba(255,255,255,0.05); }
  .rec-body, .task-body { flex: 1; min-width: 0; }
  .rec-title, .task-top { display: flex; align-items: center; gap: 6px; justify-content: space-between; font-size: 12px; }
  .num { color: var(--muted); font-weight: 600; }
  .pill { font-size: 10px; padding: 1px 6px; border-radius: 999px; background: rgba(255,255,255,0.08); white-space: nowrap; }
  .gap-row { display: flex; justify-content: space-between; gap: 8px; margin-top: 6px; flex-wrap: wrap; }
  .warn { color: #f87171; font-weight: 600; }
  .ok { color: #4ade80; font-weight: 600; }
  .track-tabs { display: flex; flex-wrap: wrap; gap: 4px; margin-bottom: 6px; }
  .track-btn { border: 1px solid var(--border); background: transparent; color: var(--muted); border-radius: 6px; padding: 4px 7px; font-size: 11px; cursor: pointer; }
  .track-btn.active { border-color: var(--accent, #d97706); color: var(--text); font-weight: 600; }
  .track-desc { margin: 0 0 8px; }
  .done { text-decoration: line-through; color: var(--muted); }
  .locked { opacity: 0.72; }
  .kind { font-size: 10px; color: var(--muted); white-space: nowrap; }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; margin: 6px 0; }
  .chip { font-size: 11px; padding: 3px 8px; border-radius: 999px; border: 1px solid var(--border); background: transparent; color: var(--text); cursor: pointer; }
  .coach-form { display: flex; gap: 6px; margin-top: 6px; }
  .coach-form input { flex: 1; min-width: 0; }
  .link-btn { background: transparent; border: 0; color: var(--muted); font-size: 11px; cursor: pointer; text-decoration: underline; }
  .coach-answer { margin-top: 8px; padding: 8px; border-radius: 6px; background: rgba(255,255,255,0.04); }
  .coach-answer pre { white-space: pre-wrap; font-family: inherit; font-size: 12px; margin: 4px 0 0; }
  .snap-pre { max-height: 220px; overflow: auto; font-size: 10px; background: rgba(0,0,0,0.25); padding: 8px; border-radius: 6px; margin-top: 8px; }
  .err-card { color: #f87171; }
</style>
