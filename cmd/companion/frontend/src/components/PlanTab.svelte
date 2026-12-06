<script lang="ts">
  import { onMount } from 'svelte';
  import { api, type PlanView } from '../lib/wails';

  let plan = $state<PlanView | null>(null);

  async function load() {
    plan = await api.getPlan();
  }

  async function toggle(taskID: string, completed: boolean) {
    if (!plan) return;
    await api.toggleMilestoneTask(plan.milestone_id, taskID, completed);
    await load();
  }

  onMount(load);
</script>

<div class="stack">
  {#if plan}
    <section class="card">
      <div class="row-between">
        <h2>{plan.milestone_title}</h2>
        <span class="muted small">{plan.completed_count}/{plan.total_count} done</span>
      </div>
      <p class="summary">
        <strong>{plan.profile_name}</strong> · Level {plan.level}
        {#if plan.levels_to_next > 0}
          <span class="muted">({plan.levels_to_next} levels to next bracket)</span>
        {/if}
      </p>
      {#if plan.gear_hints && plan.gear_hints.length > 0}
        <p class="hints">Gear hints: {plan.gear_hints.join(', ')}</p>
      {/if}
      <div class="tasks">
        {#each plan.tasks as t}
          <label class="task-row">
            <input type="checkbox" checked={t.completed} onchange={(e) => toggle(t.id, (e.currentTarget as HTMLInputElement).checked)} />
            <span class={t.completed ? 'done' : ''}>{t.title}</span>
            <span class="kind">{t.kind}</span>
          </label>
        {/each}
      </div>
    </section>
  {/if}
</div>

<style>
  .stack { display: grid; gap: 10px; }
  .row-between { display: flex; justify-content: space-between; align-items: center; }
  .small { font-size: 11px; }
  .muted { color: var(--muted); }
  .summary { margin: 4px 0; }
  .hints { font-size: 12px; color: var(--muted); margin: 4px 0 10px; }
  .tasks { display: grid; gap: 8px; }
  .task-row { display: flex; align-items: center; gap: 8px; cursor: pointer; }
  .done { text-decoration: line-through; color: var(--muted); }
  .kind { margin-left: auto; font-size: 10px; text-transform: uppercase; color: var(--muted); }
</style>
