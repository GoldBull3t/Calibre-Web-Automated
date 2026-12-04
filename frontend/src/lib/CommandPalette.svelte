<script>
  // @ts-nocheck
  import { createEventDispatcher, onMount } from 'svelte';

  export let isAdmin = false;

  const dispatch = createEventDispatcher();
  let query = '';
  let inputEl;
  let activeIndex = 0;
  let bookResults = [];
  let searchingBooks = false;
  let timer = null;

  const baseActions = [
    { id: 'tab:library',   label: 'Ir para Biblioteca',     hint: 'Navegação', action: () => dispatch('navigate', { tab: 'library' }) },
    { id: 'tab:browse',    label: 'Ir para Explorar',       hint: 'Navegação', action: () => dispatch('navigate', { tab: 'browse' }) },
    { id: 'tab:shelves',   label: 'Ir para Estantes',       hint: 'Navegação', action: () => dispatch('navigate', { tab: 'shelves' }) },
    { id: 'tab:sources',   label: 'Obter Livros (Fontes)',  hint: 'Aquisição', action: () => dispatch('navigate', { tab: 'sources' }) },
    { id: 'tab:wishlist',  label: 'Lista de Desejos',       hint: 'Aquisição', action: () => dispatch('navigate', { tab: 'wishlist' }) },
    { id: 'tab:profile',   label: 'Perfil e Metas',         hint: 'Conta',     action: () => dispatch('navigate', { tab: 'profile' }) },
    { id: 'act:upload',    label: 'Adicionar / Enviar Livro', hint: 'Ação',    action: () => dispatch('openUpload') },
    { id: 'act:theme',     label: 'Alternar Tema Claro/Escuro', hint: 'Ação',  action: () => dispatch('toggleTheme') },
    { id: 'act:shortcuts', label: 'Ver Atalhos de Teclado', hint: 'Ajuda',     action: () => dispatch('openShortcuts') },
  ];

  const adminActions = [
    { id: 'tab:fts',       label: 'Pesquisa Texto Integral (FTS)', hint: 'Sistema', action: () => dispatch('navigate', { tab: 'fts' }) },
    { id: 'tab:duplicates',label: 'Gerir Duplicados',            hint: 'Sistema', action: () => dispatch('navigate', { tab: 'duplicates' }) },
    { id: 'tab:stats',     label: 'Estatísticas do Sistema',     hint: 'Sistema', action: () => dispatch('navigate', { tab: 'stats' }) },
  ];

  $: actions = [...baseActions, ...(isAdmin ? adminActions : [])];
  $: filteredActions = query.trim()
    ? actions.filter(a => a.label.toLowerCase().includes(query.trim().toLowerCase()))
    : actions;

  $: combinedItems = [
    ...bookResults.map(b => ({
      id: `book:${b.id}`,
      label: b.title,
      hint: b.authors?.length ? b.authors.join(', ') : 'Livro',
      action: () => dispatch('openBook', { id: b.id }),
    })),
    ...filteredActions,
  ];

  $: if (activeIndex >= combinedItems.length) {
    activeIndex = Math.max(0, combinedItems.length - 1);
  }

  onMount(() => {
    inputEl?.focus();
  });

  function onInput() {
    activeIndex = 0;
    clearTimeout(timer);
    const q = query.trim();
    if (q.length < 2) {
      bookResults = [];
      return;
    }
    timer = setTimeout(async () => {
      searchingBooks = true;
      try {
        const res = await fetch(`/api/books?query=${encodeURIComponent(q)}&page_size=6`);
        if (res.ok) {
          const data = await res.json();
          bookResults = data.items || [];
        }
      } catch {} finally {
        searchingBooks = false;
      }
    }, 180);
  }

  function runItem(item) {
    if (!item) return;
    item.action();
    dispatch('close');
  }

  function onKeydown(e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      dispatch('close');
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (combinedItems.length > 0) activeIndex = (activeIndex + 1) % combinedItems.length;
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (combinedItems.length > 0) activeIndex = (activeIndex - 1 + combinedItems.length) % combinedItems.length;
    } else if (e.key === 'Enter') {
      e.preventDefault();
      runItem(combinedItems[activeIndex]);
    }
  }
</script>

<div class="cmd-overlay" on:click={() => dispatch('close')} on:keydown={onKeydown} role="presentation">
  <div class="cmd-box" on:click|stopPropagation on:keydown|stopPropagation role="dialog" aria-modal="true" tabindex="-1">
    <div class="cmd-input-row">
      <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2">
        <circle cx="11" cy="11" r="8"></circle>
        <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
      </svg>
      <input
        bind:this={inputEl}
        bind:value={query}
        on:input={onInput}
        on:keydown={onKeydown}
        type="text"
        placeholder="Pesquisar livros ou saltar para uma secção..."
        class="cmd-input"
      />
      <kbd class="cmd-kbd">Esc</kbd>
    </div>

    <div class="cmd-list">
      {#if searchingBooks}
        <div class="cmd-empty">A procurar livros...</div>
      {:else if combinedItems.length === 0}
        <div class="cmd-empty">Sem resultados para "{query}"</div>
      {:else}
        {#each combinedItems as item, idx (item.id)}
          <button
            type="button"
            class="cmd-item"
            class:active={idx === activeIndex}
            on:mouseenter={() => { activeIndex = idx; }}
            on:click={() => runItem(item)}
          >
            <span class="cmd-label">{item.label}</span>
            <span class="cmd-hint">{item.hint}</span>
          </button>
        {/each}
      {/if}
    </div>
  </div>
</div>

<style>
  .cmd-overlay {
    position: fixed;
    inset: 0;
    z-index: 9999;
    background: rgba(0, 0, 0, 0.65);
    backdrop-filter: blur(4px);
    display: flex;
    align-items: flex-start;
    justify-content: center;
    padding-top: 12vh;
  }
  .cmd-box {
    width: min(600px, 92vw);
    background: var(--bg-secondary, #18181b);
    border: 1px solid var(--border-secondary, rgba(255,255,255,0.14));
    border-radius: 14px;
    box-shadow: 0 24px 60px rgba(0, 0, 0, 0.5);
    overflow: hidden;
  }
  .cmd-input-row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--border-primary, rgba(255,255,255,0.08));
    color: var(--text-secondary, #94a3b8);
  }
  .cmd-input {
    flex: 1;
    background: transparent;
    border: none;
    outline: none;
    color: var(--text-primary, #f8fafc);
    font-size: 15px;
  }
  .cmd-kbd {
    font-size: 11px;
    padding: 2px 6px;
    border-radius: 5px;
    background: rgba(255, 255, 255, 0.08);
    color: var(--text-secondary, #94a3b8);
  }
  .cmd-list {
    max-height: 360px;
    overflow-y: auto;
    padding: 6px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .cmd-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    width: 100%;
    text-align: left;
    padding: 10px 12px;
    border-radius: 8px;
    background: transparent;
    border: none;
    color: var(--text-primary, #f8fafc);
    cursor: pointer;
    font-size: 13.5px;
  }
  .cmd-item.active {
    background: rgba(217, 119, 6, 0.18);
    color: #fbbf24;
  }
  .cmd-label {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cmd-hint {
    font-size: 11.5px;
    color: var(--text-secondary, #94a3b8);
    flex-shrink: 0;
  }
  .cmd-empty {
    padding: 20px;
    text-align: center;
    font-size: 13px;
    color: var(--text-secondary, #94a3b8);
  }
</style>
