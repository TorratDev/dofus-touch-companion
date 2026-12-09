<script lang="ts">
  import { api, type AppSettings, type Profile } from '../lib/wails';

  let {
    open,
    profiles,
    active,
    settings,
    onClose,
    onChanged,
  }: {
    open: boolean;
    profiles: Profile[];
    active: Profile | null;
    settings: AppSettings | null;
    onClose: () => void;
    onChanged: () => Promise<void>;
  } = $props();

  const DOFUS_TOUCH_CLASSES = [
    'Feca', 'Osamodas', 'Enutrof', 'Sram',
    'Xelor', 'Ecaflip', 'Eniripsa', 'Iop',
    'Cra', 'Sadida', 'Sacrier', 'Pandawa',
    'Rogue', 'Masqueraider', 'Foggernaut', 'Bellade',
  ];

  const DOFUS_TOUCH_SERVERS = [
    'Talok', 'Oshimo', 'Terra Cogita', 'Herdegrize',
    'Tiliwan', 'Kelerog', 'Blair', 'Epsilon',
  ];

  const DOFUS_TOUCH_PROFESSIONS = [
    'Alchemist', 'Baker', 'Blacksmith',
    'Butcher', 'Carver', 'Farmer',
    'Fisherman', 'Fishmonger', 'Handyman',
    'Hunter', 'Jeweller', 'Lumberjack',
    'Miner', 'Shoemaker', 'Tailor',
    'Costumagus', 'Jewelmagus', 'Shoemagus',
  ];

  const DOFUS_TOUCH_ELEMENTS = [
    { id: 'water', label: 'Chance' },
    { id: 'earth', label: 'Strength' },
    { id: 'fire', label: 'Intel' },
    { id: 'air', label: 'Agility' },
    { id: 'wisdom', label: 'Wisdom' },
  ];

  let newName = $state('');
  let newClass = $state('Cra');
  let newLevel = $state(1);
  let newServer = $state('Talok');
  let selectedProfessions = $state<string[]>([]);
  let selectedElements = $state<string[]>([]);
  let msg = $state('');
  let confirmDeleteId = $state<number | null>(null);

  $effect(() => {
    if (active) {
      selectedProfessions = [...(active.professions ?? [])];
      selectedElements = [...(active.elements ?? [])];
    }
  });

  function toggleItem(list: string[], value: string): string[] {
    return list.includes(value) ? list.filter((x) => x !== value) : [...list, value];
  }

  async function switchTo(id: number) {
    confirmDeleteId = null;
    await api.switchProfile(id);
    await onChanged();
    msg = 'Switched active character';
  }

  async function deleteCharacter(p: Profile) {
    if (confirmDeleteId !== p.id) {
      confirmDeleteId = p.id;
      return;
    }
    await api.deleteProfile(p.id);
    confirmDeleteId = null;
    await onChanged();
    msg = `Deleted ${p.name}`;
  }

  async function createCharacter(e: Event) {
    e.preventDefault();
    await api.saveProfile({
      id: 0,
      name: newName,
      class: newClass,
      elements: [],
      level: Number(newLevel),
      server: newServer,
      budget: 0,
      playtime: 60,
      professions: [],
      wisdom: 0,
      prospection: 100,
      bonus_pack: false,
      locale: 'en',
      watchlist: [],
    });
    newName = '';
    await onChanged();
    msg = 'Character created';
  }

  async function saveActive() {
    if (!active) return;
    active.professions = [...selectedProfessions];
    active.elements = [...selectedElements];
    await api.saveProfile(active);
    await onChanged();
    msg = 'Profile updated';
  }

  async function saveSettings() {
    if (!settings) return;
    await api.saveSettings(settings);
    await onChanged();
    msg = 'Settings saved';
  }
</script>

{#if open}
  <div class="backdrop" role="presentation" onclick={onClose}>
    <aside class="drawer" onclick={(e) => e.stopPropagation()}>
      <div class="row-between">
        <strong>Profile &amp; Settings</strong>
        <button onclick={onClose}>Close</button>
      </div>

      <section class="card">
        <h2>Characters</h2>
        <div class="char-list">
          {#each profiles as p}
            <div class="char-row">
              <button class={active?.id === p.id ? 'primary' : ''} onclick={() => switchTo(p.id)}>
                {p.name} (Lv.{p.level} {p.class} · {p.server})
              </button>
              <button
                type="button"
                class="danger del-btn"
                disabled={profiles.length <= 1}
                title={profiles.length <= 1 ? 'Create another character before deleting the last one' : 'Delete character'}
                onclick={() => deleteCharacter(p)}
              >
                {confirmDeleteId === p.id ? 'Confirm?' : '✕'}
              </button>
            </div>
          {/each}
        </div>
        <form class="form-grid" onsubmit={createCharacter}>
          <input placeholder="New character name" bind:value={newName} required />
          <div class="row-3">
            <select aria-label="Class" bind:value={newClass}>
              {#each DOFUS_TOUCH_CLASSES as cls}
                <option value={cls}>{cls}</option>
              {/each}
            </select>
            <input type="number" min="1" max="200" bind:value={newLevel} />
            <select aria-label="Server" bind:value={newServer}>
              {#each DOFUS_TOUCH_SERVERS as srv}
                <option value={srv}>{srv}</option>
              {/each}
            </select>
          </div>
          <button type="submit">Add Character</button>
        </form>
      </section>

      {#if active}
        <section class="card">
          <h2>Active Character ({active.name})</h2>
          <div class="form-grid">
            <div class="row-2">
              <label>
                Class
                <select bind:value={active.class}>
                  {#if active.class && !DOFUS_TOUCH_CLASSES.includes(active.class)}
                    <option value={active.class}>{active.class}</option>
                  {/if}
                  {#each DOFUS_TOUCH_CLASSES as cls}
                    <option value={cls}>{cls}</option>
                  {/each}
                </select>
              </label>
              <label>Level <input type="number" min="1" max="200" bind:value={active.level} /></label>
            </div>
            <div class="row-2">
              <label>
                Server
                <select bind:value={active.server}>
                  {#if active.server && !DOFUS_TOUCH_SERVERS.includes(active.server)}
                    <option value={active.server}>{active.server}</option>
                  {/if}
                  {#each DOFUS_TOUCH_SERVERS as srv}
                    <option value={srv}>{srv}</option>
                  {/each}
                </select>
              </label>
              <label>Budget <input type="number" min="0" bind:value={active.budget} /></label>
            </div>
            <div class="field-group">
              <span class="field-title">Elements</span>
              <div class="elem-grid">
                {#each DOFUS_TOUCH_ELEMENTS as el}
                  <button
                    type="button"
                    class="opt-pill"
                    class:active={selectedElements.includes(el.id)}
                    onclick={() => (selectedElements = toggleItem(selectedElements, el.id))}
                  >
                    {el.label}
                  </button>
                {/each}
              </div>
            </div>
            <div class="field-group">
              <span class="field-title">Professions ({selectedProfessions.length})</span>
              <div class="pill-grid">
                {#each DOFUS_TOUCH_PROFESSIONS as prof}
                  <button
                    type="button"
                    class="opt-pill"
                    class:active={selectedProfessions.includes(prof)}
                    onclick={() => (selectedProfessions = toggleItem(selectedProfessions, prof))}
                  >
                    {prof}
                  </button>
                {/each}
              </div>
            </div>
            <label class="inline"><input type="checkbox" bind:checked={active.bonus_pack} /> Bonus Pack active</label>
            <button class="primary" onclick={saveActive}>Save Character</button>
          </div>
        </section>
      {/if}

      {#if settings}
        <section class="card">
          <h2>Hotkeys, Vision Backend &amp; HDV Crop</h2>
          <div class="form-grid">
            <div class="row-2">
              <label>Fight Hotkey <input bind:value={settings.hotkeys.fight_screenshot} /></label>
              <label>Market Hotkey <input bind:value={settings.hotkeys.market_screenshot} /></label>
            </div>
            <label>
              Vision Provider
              <select bind:value={settings.ollama.provider}>
                <option value="ollama">Ollama (Local)</option>
                <option value="openai">OpenAI-Compatible Cloud</option>
              </select>
            </label>
            {#if (settings.ollama.provider || 'ollama') === 'ollama'}
              <label>Ollama Endpoint <input bind:value={settings.ollama.endpoint} placeholder="http://127.0.0.1:11434" /></label>
              <div class="row-2">
                <label>Chat Model <input bind:value={settings.ollama.model} /></label>
                <label>
                  Vision Model
                  <select bind:value={settings.ollama.vision_model}>
                    <option value="qwen3-vl:8b-instruct">qwen3-vl:8b-instruct (Recommended, Fast)</option>
                    <option value="qwen3-vl:4b-instruct">qwen3-vl:4b-instruct (Low VRAM, Fast)</option>
                    <option value="qwen3-vl:8b">qwen3-vl:8b (Default)</option>
                    <option value="qwen3-vl:4b">qwen3-vl:4b (Low VRAM)</option>
                  </select>
                </label>
              </div>
            {:else}
              <label>OpenAI-Compat Endpoint <input bind:value={settings.ollama.openai_endpoint} placeholder="https://api.openai.com/v1" /></label>
              <div class="row-2">
                <label>Model <input bind:value={settings.ollama.openai_model} placeholder="gpt-4o-mini" /></label>
                <label>API Key <input type="password" bind:value={settings.ollama.openai_api_key} placeholder="sk-..." /></label>
              </div>
            {/if}
            <div class="row-4">
              <label>Crop X <input type="number" min="0" bind:value={settings.hdv_crop_box.x} /></label>
              <label>Crop Y <input type="number" min="0" bind:value={settings.hdv_crop_box.y} /></label>
              <label>Crop W <input type="number" min="0" bind:value={settings.hdv_crop_box.width} /></label>
              <label>Crop H <input type="number" min="0" bind:value={settings.hdv_crop_box.height} /></label>
            </div>
            <p class="hint">Crop W/H = 0 captures the full emulator screenshot.</p>
            <button class="primary" onclick={saveSettings}>Save Settings</button>
          </div>
        </section>
      {/if}

      {#if msg}<p class="ok">{msg}</p>{/if}
    </aside>
  </div>
{/if}

<style>
  .backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.45); display: flex; justify-content: flex-end; z-index: 50; }
  .drawer { width: min(390px, 100vw); height: 100%; overflow-y: auto; overflow-x: hidden; background: var(--bg); padding: 14px; display: grid; grid-template-columns: minmax(0, 1fr); gap: 10px; align-content: start; border-left: 1px solid var(--line); }
  .row-between { display: flex; justify-content: space-between; align-items: center; min-width: 0; gap: 8px; }
  .char-list { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; margin-bottom: 10px; }
  .char-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px; align-items: center; }
  .char-row button:first-child { width: 100%; min-width: 0; text-align: left; overflow-wrap: anywhere; }
  .del-btn { padding: 6px 8px; font-size: 11px; white-space: nowrap; }
  .form-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; min-width: 0; }
  .row-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; min-width: 0; }
  .row-3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; min-width: 0; }
  .row-4 { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 6px; min-width: 0; }
  label { display: grid; grid-template-columns: minmax(0, 1fr); gap: 3px; font-size: 11px; color: var(--muted); min-width: 0; }
  label.inline { display: flex; align-items: center; gap: 6px; color: var(--fg); font-size: 12px; }
  .field-group { display: grid; gap: 4px; min-width: 0; }
  .field-title { font-size: 11px; color: var(--muted); }
  .elem-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 4px; }
  .pill-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 4px; }
  .opt-pill { padding: 4px 6px; font-size: 11px; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .opt-pill.active { background: var(--accent); border-color: var(--accent); color: var(--accent-fg); font-weight: 600; }
  .drawer input:not([type="checkbox"]), .drawer select { width: 100%; min-width: 0; }
  .hint { margin: 0; font-size: 11px; color: var(--muted); }
  .ok { color: var(--accent); font-size: 12px; margin: 0; }
</style>
