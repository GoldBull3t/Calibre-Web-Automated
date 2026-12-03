<script>
  // @ts-nocheck
  import SourcesView from './SourcesView.svelte';
  import WishlistView from './WishlistView.svelte';
  import MAMView from './MAMView.svelte';

  export let mamStatus = null;
  export let subTab = 'sources'; // 'sources' | 'wishlist' | 'mam'
</script>

<div class="hub-container">
  <div class="hub-tabs">
    <button type="button" class="hub-tab" class:active={subTab === 'sources'} on:click={() => subTab = 'sources'}>
      Fontes & Transferências
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'wishlist'} on:click={() => subTab = 'wishlist'}>
      Lista de Desejos
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'mam'} on:click={() => subTab = 'mam'}>
      MAM Torrents
    </button>
  </div>

  <div class="hub-body">
    {#if subTab === 'sources'}
      <SourcesView />
    {:else if subTab === 'wishlist'}
      <WishlistView />
    {:else}
      <MAMView {mamStatus} />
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
