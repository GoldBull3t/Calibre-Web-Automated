<script>
  // @ts-nocheck
  import { createEventDispatcher, onMount, onDestroy } from 'svelte';
  import { isOnline, canInstall, promptInstallPWA } from './pwa.js';
  export let activeTab = 'library';
  export let searchQuery = '';
  export let mamStatus = null;
  export let theme = 'dark';
  export let currentUser = null;

  const dispatch = createEventDispatcher();
  let searchInputEl;

  function onSearch(e) {
    if (e.key === 'Enter') {
      dispatch('search', { query: searchQuery });
    }
  }

  function toggleTheme() {
    dispatch('toggleTheme');
  }

  function setTab(tab) {
    dispatch('navigate', { tab });
  }

  function onGlobalKey(e) {
    if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.isContentEditable)) {
      return;
    }
    if (e.key === '/') {
      e.preventDefault();
      searchInputEl?.focus();
    }
  }

  onMount(() => {
    window.addEventListener('keydown', onGlobalKey);
  });

  onDestroy(() => {
    if (typeof window !== 'undefined') {
      window.removeEventListener('keydown', onGlobalKey);
    }
  });
</script>

<header class="navbar cwa-navbar">
  <div class="nav-container">
    <!-- Brand -->
    <a href="/#" class="brand" on:click|preventDefault={() => setTab('library')}>
      <span class="brand-title editorial-title">Calibre-Web</span>
      <span class="cwa-badge-cwa">CWA</span>
    </a>

    <!-- Desktop Navigation: 5 Core Areas -->
    <nav class="nav-links" aria-label="Navegação principal">
      <button type="button" class="cwa-nav-btn" class:active={activeTab === 'library'} on:click={() => setTab('library')}>
        <svg viewBox="0 0 24 24"><path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z"></path><path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z"></path></svg>
        <span>Biblioteca</span>
      </button>

      <button type="button" class="cwa-nav-btn" class:active={activeTab === 'browse'} on:click={() => setTab('browse')}>
        <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"></circle><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"></polygon></svg>
        <span>Explorar</span>
      </button>

      <button type="button" class="cwa-nav-btn" class:active={activeTab === 'shelves'} on:click={() => setTab('shelves')}>
        <svg viewBox="0 0 24 24"><path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"></path></svg>
        <span>Estantes</span>
      </button>

      <button type="button" class="cwa-nav-btn" class:active={activeTab === 'acquire' || activeTab === 'sources' || activeTab === 'wishlist' || activeTab === 'mam'} aria-current={(activeTab === 'acquire' || activeTab === 'sources' || activeTab === 'wishlist' || activeTab === 'mam') ? 'page' : undefined} on:click={() => setTab('acquire')}>
        <svg viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>
        <span>Obter Livros</span>
      </button>

      <button type="button" class="cwa-nav-btn" class:active={activeTab === 'system' || activeTab === 'cwa_settings' || activeTab === 'fts' || activeTab === 'duplicates' || activeTab === 'plugins' || activeTab === 'stats'} aria-current={(activeTab === 'system' || activeTab === 'cwa_settings' || activeTab === 'fts' || activeTab === 'duplicates' || activeTab === 'plugins' || activeTab === 'stats') ? 'page' : undefined} on:click={() => setTab('system')}>
        <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>
        <span>{currentUser?.is_admin ? 'Sistema' : 'Pesquisa FTS'}</span>
      </button>
    </nav>

    <!-- Search Bar (Ctrl+K / /) -->
    <div class="search-wrap">
      <svg class="search-icon" viewBox="0 0 24 24">
        <circle cx="11" cy="11" r="8"></circle>
        <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
      </svg>
      <input
        bind:this={searchInputEl}
        type="text"
        placeholder="Pesquisar livros, autores... (/)"
        bind:value={searchQuery}
        on:keydown={onSearch}
        on:input={() => dispatch('search', { query: searchQuery })}
      />
      {#if searchQuery}
        <button type="button" class="clear-btn" aria-label="Limpar pesquisa" on:click={() => { searchQuery = ''; dispatch('search', { query: '' }); }}>✕</button>
      {/if}
    </div>

    <!-- Right Header Actions -->
    <div class="nav-actions">
      {#if mamStatus && mamStatus.configured && mamStatus.account}
        <div class="cwa-mam-badge hidden-xs" title="Rácio MAM: {mamStatus.account.ratio}">
          <span>MAM {mamStatus.account.ratio}</span>
        </div>
      {/if}

      {#if !$isOnline}
        <div class="cwa-offline-badge" title="Modo offline">
          <span>Offline</span>
        </div>
      {/if}

      {#if $canInstall}
        <button type="button" class="cwa-btn-icon hidden-xs" on:click={promptInstallPWA} title="Instalar PWA">
          <svg viewBox="0 0 24 24" width="14" height="14"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>
        </button>
      {/if}

      {#if currentUser && currentUser.authenticated}
        <a href="/me" class="cwa-btn-icon user-btn" class:active={activeTab === 'profile'} on:click|preventDefault={() => setTab('profile')} title="Perfil ({currentUser.name})">
          <svg viewBox="0 0 24 24" width="15" height="15"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"></path><circle cx="12" cy="7" r="4"></circle></svg>
          <span class="user-name hidden-sm">{currentUser.name}</span>
        </a>
        <a href="/logout" class="cwa-btn-icon hidden-xs" title="Terminar Sessão">
          <svg viewBox="0 0 24 24" width="14" height="14"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"></path><polyline points="16 17 21 12 16 7"></polyline><line x1="21" y1="12" x2="9" y2="12"></line></svg>
        </a>
      {:else}
        <a href="/login" class="cwa-btn-icon" title="Entrar">
          <svg viewBox="0 0 24 24" width="14" height="14"><path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4"></path><polyline points="10 17 15 12 10 7"></polyline><line x1="15" y1="12" x2="3" y2="12"></line></svg>
        </a>
      {/if}

      <button type="button" class="cwa-btn-icon" on:click={toggleTheme} title="Alternar Tema" aria-label="Alternar tema claro/escuro">
        {#if theme === 'dark'}
          <svg viewBox="0 0 24 24" width="14" height="14"><circle cx="12" cy="12" r="5"></circle><line x1="12" y1="1" x2="12" y2="3"></line><line x1="12" y1="21" x2="12" y2="23"></line><line x1="4.22" y1="4.22" x2="5.64" y2="5.64"></line><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"></line><line x1="1" y1="12" x2="3" y2="12"></line><line x1="21" y1="12" x2="23" y2="12"></line><line x1="4.22" y1="19.78" x2="5.64" y2="18.36"></line><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"></line></svg>
        {:else}
          <svg viewBox="0 0 24 24" width="14" height="14"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"></path></svg>
        {/if}
      </button>

      <button type="button" class="cwa-upload-btn" on:click={() => dispatch('openUpload')} title="Adicionar Livro" aria-label="Adicionar livro">
        <svg viewBox="0 0 24 24" width="13" height="13"><line x1="12" y1="5" x2="12" y2="19"></line><line x1="5" y1="12" x2="19" y2="12"></line></svg>
        <span class="hidden-xs">Adicionar</span>
      </button>
    </div>
  </div>
</header>

<!-- Mobile Bottom Navigation Bar -->
<nav class="mobile-bottom-nav" aria-label="Navegação móvel">
  <button type="button" class="bottom-nav-item" class:active={activeTab === 'library'} on:click={() => setTab('library')}>
    <svg viewBox="0 0 24 24"><path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z"></path><path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z"></path></svg>
    <span>Biblioteca</span>
  </button>

  <button type="button" class="bottom-nav-item" class:active={activeTab === 'browse'} on:click={() => setTab('browse')}>
    <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"></circle><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"></polygon></svg>
    <span>Explorar</span>
  </button>

  <button type="button" class="bottom-nav-item" class:active={activeTab === 'shelves'} on:click={() => setTab('shelves')}>
    <svg viewBox="0 0 24 24"><path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"></path></svg>
    <span>Estantes</span>
  </button>

  <button type="button" class="bottom-nav-item" class:active={activeTab === 'acquire' || activeTab === 'sources' || activeTab === 'wishlist' || activeTab === 'mam'} on:click={() => setTab('acquire')}>
    <svg viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>
    <span>Obter</span>
  </button>

  <button type="button" class="bottom-nav-item" class:active={activeTab === 'system' || activeTab === 'cwa_settings' || activeTab === 'fts' || activeTab === 'duplicates' || activeTab === 'plugins' || activeTab === 'stats'} on:click={() => setTab('system')}>
    <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"></path></svg>
    <span>{currentUser?.is_admin ? 'Sistema' : 'FTS'}</span>
  </button>
</nav>

<style>
  .cwa-navbar {
    position: sticky;
    top: 0;
    height: 54px;
    background: var(--bg-secondary);
    border-bottom: 1px solid var(--border-primary);
    padding: 0 20px;
    z-index: 1000;
  }

  .nav-container {
    width: 100%;
    max-width: 1440px;
    margin: 0 auto;
    height: 54px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .brand {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    text-decoration: none;
    color: var(--text-primary);
    flex-shrink: 0;
  }

  .brand-title {
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .nav-links {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  .cwa-nav-btn {
    background: transparent;
    border: 1px solid transparent;
    color: var(--text-secondary);
    height: 34px;
    padding: 0 11px;
    border-radius: var(--radius-md);
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .cwa-nav-btn:hover {
    color: var(--text-primary);
    background: var(--bg-card-hover);
  }

  .cwa-nav-btn.active {
    color: var(--accent);
    background: var(--accent-glow);
    font-weight: 600;
  }

  .cwa-nav-btn svg, .cwa-btn-icon svg, .cwa-upload-btn svg {
    width: 15px;
    height: 15px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .search-wrap {
    position: relative;
    flex: 1;
    max-width: 320px;
    min-width: 140px;
  }

  .search-icon {
    position: absolute;
    left: 10px;
    top: 50%;
    transform: translateY(-50%);
    width: 14px;
    height: 14px;
    fill: none;
    stroke: var(--text-muted);
    stroke-width: 2;
    pointer-events: none;
  }

  .search-wrap input {
    width: 100%;
    height: 34px;
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-md);
    padding: 0 28px 0 32px;
    color: var(--text-primary);
    font-size: 13px;
    outline: none;
    transition: border-color 0.15s ease;
  }

  .search-wrap input:focus {
    border-color: var(--accent);
  }

  .clear-btn {
    position: absolute;
    right: 6px;
    top: 50%;
    transform: translateY(-50%);
    background: transparent;
    border: none;
    color: var(--text-muted);
    cursor: pointer;
    font-size: 12px;
    padding: 4px;
  }

  .nav-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .cwa-btn-icon {
    height: 34px;
    min-width: 34px;
    padding: 0 8px;
    border-radius: var(--radius-md);
    background: transparent;
    border: 1px solid var(--border-primary);
    color: var(--text-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    text-decoration: none;
    cursor: pointer;
    font-size: 12px;
    font-weight: 500;
  }

  .cwa-btn-icon:hover {
    color: var(--text-primary);
    background: var(--bg-card-hover);
  }

  .cwa-upload-btn {
    height: 34px;
    padding: 0 12px;
    border-radius: var(--radius-md);
    background: var(--accent);
    border: none;
    color: #ffffff;
    font-size: 12px;
    font-weight: 600;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    cursor: pointer;
  }

  .cwa-upload-btn:hover {
    background: var(--accent-hover);
  }

  .cwa-mam-badge, .cwa-offline-badge {
    font-size: 11px;
    font-weight: 600;
    padding: 4px 8px;
    border-radius: var(--radius-sm);
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    color: var(--text-secondary);
  }

  .mobile-bottom-nav {
    display: none;
  }

  @media (max-width: 960px) {
    .nav-links { display: none; }
    .cwa-navbar { padding: 0 12px; }
    .mobile-bottom-nav {
      display: flex;
      position: fixed;
      bottom: 0;
      left: 0;
      right: 0;
      height: 54px;
      background: var(--bg-secondary);
      border-top: 1px solid var(--border-primary);
      z-index: 1000;
    }
    .bottom-nav-item {
      flex: 1;
      background: transparent;
      border: none;
      color: var(--text-secondary);
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      gap: 3px;
      font-size: 10px;
      font-weight: 500;
      cursor: pointer;
    }
    .bottom-nav-item.active {
      color: var(--accent);
      font-weight: 600;
    }
    .bottom-nav-item svg {
      width: 18px;
      height: 18px;
      fill: none;
      stroke: currentColor;
      stroke-width: 2;
    }
  }

  @media (max-width: 640px) {
    .hidden-xs { display: none !important; }
    .hidden-sm { display: none !important; }
  }
</style>
