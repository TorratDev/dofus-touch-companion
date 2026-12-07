<script lang="ts">
  import { api, type CaptureItem } from '../lib/wails';

  let {
    open,
    captures,
    onClose,
    onRefresh,
    onScanFight,
  }: {
    open: boolean;
    captures: CaptureItem[];
    onClose: () => void;
    onRefresh: () => void;
    onScanFight: (filename: string) => void;
  } = $props();

  let filterTag = $state<'all' | 'fight' | 'market' | 'pinned'>('all');
  let copiedFile = $state('');
  let statusMsg = $state('');

  let unpinnedCount = $derived(captures.filter((c) => !c.pinned).length);
  let filtered = $derived(
    captures.filter((c) => {
      if (filterTag === 'pinned') return c.pinned;
      if (filterTag === 'fight') return c.tag === 'fight';
      if (filterTag === 'market') return c.tag === 'market';
      return true;
    }),
  );

  function formatTime(ts: string): string {
    const d = new Date(ts);
    if (Number.isNaN(d.getTime())) return ts;
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  }

  async function copyShot(filename: string) {
    statusMsg = '';
    try {
      await api.copyCaptureToClipboard(filename);
      copiedFile = filename;
      setTimeout(() => {
        if (copiedFile === filename) copiedFile = '';
      }, 1800);
    } catch (e) {
      statusMsg = String(e);
    }
  }

  async function togglePin(item: CaptureItem) {
    statusMsg = '';
    try {
      await api.setCapturePinned(item.filename, !item.pinned);
      onRefresh();
    } catch (e) {
      statusMsg = String(e);
    }
  }

  async function removeShot(filename: string) {
    statusMsg = '';
    try {
      await api.deleteCapture(filename);
      onRefresh();
    } catch (e) {
      statusMsg = String(e);
    }
  }
</script>

{#if open}
  <div class="drawer-backdrop" role="presentation" onclick={onClose}>
    <aside
      class="drawer card"
      role="dialog"
      aria-label="Captures"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => {
        if (e.key === 'Escape') onClose();
      }}
    >
      <header class="drawer-head">
        <div>
          <strong>Captures</strong>
          <span class="cap-badge">{unpinnedCount} / 30 unpinned</span>
        </div>
        <div class="head-actions">
          <button onclick={onRefresh}>Refresh</button>
          <button onclick={onClose}>Close</button>
        </div>
      </header>

      <div class="filters">
        <button class={filterTag === 'all' ? 'primary' : ''} onclick={() => (filterTag = 'all')}>
          All ({captures.length})
        </button>
        <button class={filterTag === 'fight' ? 'primary' : ''} onclick={() => (filterTag = 'fight')}>
          Fight
        </button>
        <button class={filterTag === 'market' ? 'primary' : ''} onclick={() => (filterTag = 'market')}>
          Market
        </button>
        <button class={filterTag === 'pinned' ? 'primary' : ''} onclick={() => (filterTag = 'pinned')}>
          Pinned
        </button>
      </div>

      {#if statusMsg}
        <div class="err-msg">{statusMsg}</div>
      {/if}

      <div class="grid">
        {#if filtered.length === 0}
          <p class="empty">No captures in this filter yet.</p>
        {:else}
          {#each filtered as item (item.filename)}
            <div class="thumb-card">
              {#if item.thumb_data_url}
                <img src={item.thumb_data_url} alt={item.filename} loading="lazy" />
              {:else}
                <div class="thumb-placeholder">No preview</div>
              {/if}
              <div class="thumb-meta">
                <span class="tag-pill tag-{item.tag}">{item.tag}</span>
                <span class="ts">{formatTime(item.timestamp)}</span>
              </div>
              <div class="fname" title={item.filename}>{item.filename}</div>
              <div class="thumb-actions">
                <button onclick={() => copyShot(item.filename)}>
                  {copiedFile === item.filename ? 'Copied!' : 'Copy'}
                </button>
                <button
                  class={item.pinned ? 'primary' : ''}
                  title="Pin to exempt from 30-capture auto-prune"
                  onclick={() => togglePin(item)}
                >
                  {item.pinned ? 'Pinned' : 'Pin'}
                </button>
                {#if item.tag !== 'market'}
                  <button onclick={() => { onScanFight(item.filename); onClose(); }}>Scan</button>
                {/if}
                <button class="danger" onclick={() => removeShot(item.filename)}>Del</button>
              </div>
            </div>
          {/each}
        {/if}
      </div>
    </aside>
  </div>
{/if}

<style>
  .drawer-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.48);
    display: flex;
    justify-content: flex-end;
    z-index: 55;
  }
  .drawer {
    width: min(410px, 95vw);
    height: 100vh;
    border-radius: 0;
    border-right: none;
    display: grid;
    grid-template-rows: auto auto auto 1fr;
    gap: 8px;
    padding: 12px;
    overflow: hidden;
  }
  .drawer-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
  }
  .cap-badge {
    margin-left: 6px;
    font-size: 11px;
    padding: 2px 6px;
    border-radius: 999px;
    border: 1px solid var(--line);
    color: var(--muted);
  }
  .head-actions {
    display: flex;
    gap: 4px;
  }
  .filters {
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
  }
  .filters button {
    font-size: 11px;
    padding: 4px 8px;
  }
  .err-msg {
    font-size: 11px;
    color: var(--bad);
  }
  .grid {
    overflow-y: auto;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
    gap: 8px;
    align-content: start;
  }
  .empty {
    grid-column: 1 / -1;
    color: var(--muted);
    font-size: 12px;
  }
  .thumb-card {
    border: 1px solid var(--line);
    border-radius: 8px;
    padding: 6px;
    background: var(--bg);
    display: grid;
    gap: 5px;
  }
  .thumb-card img {
    width: 100%;
    height: 96px;
    object-fit: cover;
    border-radius: 5px;
    background: #000;
  }
  .thumb-placeholder {
    height: 96px;
    display: grid;
    place-items: center;
    font-size: 11px;
    color: var(--muted);
    border: 1px dashed var(--line);
    border-radius: 5px;
  }
  .thumb-meta {
    display: flex;
    justify-content: space-between;
    align-items: center;
    font-size: 10px;
  }
  .tag-pill {
    padding: 1px 6px;
    border-radius: 999px;
    font-weight: 600;
    text-transform: uppercase;
  }
  .tag-fight {
    background: rgba(176, 58, 46, 0.16);
    color: var(--bad);
  }
  .tag-market {
    background: rgba(61, 122, 58, 0.16);
    color: var(--accent);
  }
  .tag-general {
    background: rgba(128, 128, 128, 0.16);
    color: var(--muted);
  }
  .ts {
    color: var(--muted);
  }
  .fname {
    font-size: 10px;
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .thumb-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .thumb-actions button {
    font-size: 11px;
    padding: 3px 6px;
  }
</style>
