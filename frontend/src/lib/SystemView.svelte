<script>
  // @ts-nocheck
  import { createEventDispatcher } from 'svelte';
  import CWASettingsView from './CWASettingsView.svelte';
  import FTSView from './FTSView.svelte';
  import DuplicatesView from './DuplicatesView.svelte';
  import PluginsView from './PluginsView.svelte';
  import StatsView from './StatsView.svelte';

  export let subTab = 'cwa_settings'; // 'cwa_settings' | 'fts' | 'duplicates' | 'plugins' | 'stats'
  const dispatch = createEventDispatcher();
</script>

<div class="hub-container">
  <div class="hub-tabs">
    <button type="button" class="hub-tab" class:active={subTab === 'cwa_settings'} on:click={() => subTab = 'cwa_settings'}>
      Automação CWA
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'fts'} on:click={() => subTab = 'fts'}>
      Pesquisa FTS
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'duplicates'} on:click={() => subTab = 'duplicates'}>
      Duplicados
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'plugins'} on:click={() => subTab = 'plugins'}>
      Plugins
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'stats'} on:click={() => subTab = 'stats'}>
      Estatísticas
    </button>
  </div>

  <div class="hub-body">
    {#if subTab === 'cwa_settings'}
      <CWASettingsView />
    {:else if subTab === 'fts'}
      <FTSView on:selectBook={(e) => dispatch('selectBook', e.detail)} />
    {:else if subTab === 'duplicates'}
      <DuplicatesView />
    {:else if subTab === 'plugins'}
      <PluginsView />
    {:else}
      <StatsView />
    {/if}
  </div>
</div>

<style>
  .hub-container {
    max-width: 1400px;
    margin: 0 auto;
    padding: 0 24px 48px;
  }

  .hub-tabs {
    display: flex;
    gap: 6px;
    border-bottom: 1px solid var(--border-primary);
    padding-bottom: 12px;
    margin-bottom: 18px;
    flex-wrap: wrap;
  }

  .hub-tab {
    background: transparent;
    border: 1px solid transparent;
    color: var(--text-secondary);
    padding: 8px 14px;
    border-radius: var(--radius-md);
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .hub-tab:hover {
    color: var(--text-primary);
    background: var(--bg-card);
  }

  .hub-tab.active {
    color: var(--accent);
    background: var(--accent-glow);
    border-color: var(--border-secondary);
  }

  @media (max-width: 640px) {
    .hub-container { padding: 0 12px 48px; }
  }
</style>
