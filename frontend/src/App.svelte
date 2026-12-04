<script>
  // @ts-nocheck
  import { onMount, onDestroy } from 'svelte';
  import Navbar from './lib/Navbar.svelte';
  import BookGrid from './lib/BookGrid.svelte';
  import BookModal from './lib/BookModal.svelte';
  import BrowseView from './lib/BrowseView.svelte';
  import ShelvesView from './lib/ShelvesView.svelte';
  import AcquireView from './lib/AcquireView.svelte';
  import SystemView from './lib/SystemView.svelte';
  import ProfileView from './lib/ProfileView.svelte';
  import CommandPalette from './lib/CommandPalette.svelte';
  import Toast from './lib/Toast.svelte';
  import { toast } from './lib/toast.js';
  
  const VALID_TABS = ['library', 'browse', 'shelves', 'acquire', 'system', 'profile', 'fts', 'mam', 'sources', 'wishlist', 'duplicates', 'cwa_settings', 'plugins', 'stats'];

  const ACQUIRE_TABS = ['sources', 'wishlist', 'mam'];
  const SYSTEM_TABS = ['cwa_settings', 'fts', 'duplicates', 'plugins', 'stats'];

  function getTabFromHash() {
    if (typeof window === 'undefined') return 'library';
    const h = window.location.hash.replace(/^#\/?/, '').trim();
    return VALID_TABS.includes(h) ? h : 'library';
  }

  let activeTab = getTabFromHash();
  let acquireSubTab = ACQUIRE_TABS.includes(activeTab) ? activeTab : 'sources';
  let systemSubTab = SYSTEM_TABS.includes(activeTab) ? activeTab : 'cwa_settings';
  if (ACQUIRE_TABS.includes(activeTab)) activeTab = 'acquire';
  if (SYSTEM_TABS.includes(activeTab)) activeTab = 'system';
  let continueReading = [];
  let searchQuery = '';
  let theme = localStorage.getItem('cwa_theme') || 'dark';
  let currentUser = null;

  // SSE state
  let sseSource = null;

  // Library query parameters
  let books = [];
  let totalBooks = 0;
  let currentPage = 1;
  let currentSort = 'new';
  let currentFilter = 'all'; // 'all', 'read', 'unread', 'hot', 'random'
  let currentShelf = '';
  let currentAuthorId = 0;
  let currentSeriesId = 0;
  let currentTagId = 0;
  let currentFormat = '';
  let currentFilterTitle = '';
  let loadingBooks = true;

  let selectedBookId = null;
  let readerState = null;
  let showShortcutsModal = false;
  let showCommandPalette = false;
  let mamStatus = null;
  let showUploadModal = false;
  let uploadFiles = null;
  let uploading = false;
  let uploadMsg = '';

  // Theme application
  $: {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem('cwa_theme', theme);
  }

  function toggleTheme() {
    theme = theme === 'dark' ? 'light' : 'dark';
  }

  function onHashChange() {
    const tab = getTabFromHash();
    if (ACQUIRE_TABS.includes(tab)) {
      acquireSubTab = tab;
      activeTab = 'acquire';
    } else if (SYSTEM_TABS.includes(tab)) {
      systemSubTab = tab;
      activeTab = 'system';
    } else if (tab !== activeTab) {
      activeTab = tab;
    }
  }

  async function fetchContinueReading() {
    try {
      const res = await fetch('/api/books/continue-reading');
      if (res.ok) {
        const data = await res.json();
        continueReading = data.items || [];
      }
    } catch {}
  }

  async function fetchCurrentUser() {
    try {
      const res = await fetch('/api/me');
      if (res.ok) {
        currentUser = await res.json();
      }
    } catch (e) {
      console.warn('Utilizador não autenticado ou modo anónimo:', e);
    }
  }

  function syncReaderFromPath() {
    if (typeof window === 'undefined') return;
    if (window.location.pathname === '/me') {
      activeTab = 'profile';
      readerState = null;
      window.history.replaceState({}, '', '/#profile');
      return;
    }
    if (window.location.pathname.startsWith('/admin')) {
      activeTab = 'system';
      readerState = null;
      window.history.replaceState({}, '', '/#system');
      return;
    }
    const m = window.location.pathname.match(/^\/read\/(\d+)(?:\/([a-zA-Z0-9]+))?/);
    if (m) {
      openReader(Number(m[1]), (m[2] || '').toLowerCase(), null, false);
    } else if (readerState) {
      readerState = null;
    }
  }

  async function openReader(bookId, fmt = '', bookObj = null, pushUrl = true) {
    let bookData = bookObj;
    if (!bookData) {
      try {
        const res = await fetch(`/api/books/${bookId}`);
        if (res.ok) bookData = await res.json();
      } catch {}
    }

    let resolvedFmt = (fmt || '').toLowerCase();
    if (!resolvedFmt && bookData?.formats?.length) {
      const fmts = bookData.formats.map(f => (f.format || '').toLowerCase());
      if (fmts.includes('epub')) resolvedFmt = 'epub';
      else if (fmts.includes('pdf')) resolvedFmt = 'pdf';
      else resolvedFmt = fmts[0];
    }
    if (!resolvedFmt) resolvedFmt = 'epub';

    if (pushUrl && typeof window !== 'undefined') {
      window.history.pushState({}, '', `/read/${bookId}/${resolvedFmt}`);
    }
    selectedBookId = null;
    readerState = { bookId, format: resolvedFmt, book: bookData };
  }

  function closeReader() {
    readerState = null;
    if (typeof window !== 'undefined' && window.location.pathname.startsWith('/read/')) {
      window.history.pushState({}, '', '/');
    }
    fetchContinueReading();
  }

  function handleGlobalShortcuts(e) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k' && !readerState) {
      e.preventDefault();
      showCommandPalette = !showCommandPalette;
      return;
    }
    if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA' || e.target.isContentEditable)) return;
    if (e.key === '?' && !readerState) {
      e.preventDefault();
      showShortcutsModal = !showShortcutsModal;
    } else if (e.key === 'Escape' && showShortcutsModal) {
      showShortcutsModal = false;
    }
  }

  onMount(async () => {
    window.addEventListener('hashchange', onHashChange);
    window.addEventListener('popstate', syncReaderFromPath);
    window.addEventListener('keydown', handleGlobalShortcuts);
    syncReaderFromPath();
    await Promise.all([
      fetchBooks(),
      fetchContinueReading(),
      fetchMAMStatus(),
      fetchCurrentUser()
    ]);
    initSSE();
  });

  onDestroy(() => {
    if (typeof window !== 'undefined') {
      window.removeEventListener('hashchange', onHashChange);
      window.removeEventListener('popstate', syncReaderFromPath);
      window.removeEventListener('keydown', handleGlobalShortcuts);
    }
    if (sseSource) {
      sseSource.close();
    }
  });

  function initSSE() {
    try {
      sseSource = new EventSource('/api/events');
      sseSource.addEventListener('book.ingested', (e) => {
        try {
          const data = JSON.parse(e.data);
          toast.success(data.message || 'Novo livro adicionado à biblioteca!');
          fetchBooks();
        } catch (_) {}
      });
      sseSource.addEventListener('book.cover_updated', (e) => {
        try {
          const data = JSON.parse(e.data);
          toast.info(data.message || 'Capa do livro atualizada!');
          fetchBooks();
        } catch (_) {}
      });
      sseSource.addEventListener('backup.created', (e) => {
        try {
          const data = JSON.parse(e.data);
          toast.success(data.message || 'Backup criado com sucesso!');
        } catch (_) {}
      });
      sseSource.addEventListener('convert.progress', (e) => {
        try {
          const data = JSON.parse(e.data);
          toast.info(data.message || 'Conversão atualizada!');
          fetchBooks();
        } catch (_) {}
      });
      sseSource.addEventListener('fixer.progress', (e) => {
        try {
          const data = JSON.parse(e.data);
          toast.info(data.message || 'Reparação de EPUB atualizada!');
          fetchBooks();
        } catch (_) {}
      });
      sseSource.addEventListener('book.enriched', () => {
        fetchBooks();
      });
      sseSource.addEventListener('source.download', (e) => {
        try {
          const data = JSON.parse(e.data);
          if (data?.payload?.status === 'completed') {
            fetchBooks();
            fetchContinueReading();
          }
        } catch (_) {}
      });
    } catch (e) {
      console.warn('SSE broker connection failed:', e);
    }
  }

  let booksAbortCtrl = null;
  let searchDebounceTimer = null;

  async function fetchBooks() {
    if (booksAbortCtrl) {
      booksAbortCtrl.abort();
    }
    const ctrl = new AbortController();
    booksAbortCtrl = ctrl;
    loadingBooks = true;
    try {
      const url = new URL('/api/books', window.location.origin);
      url.searchParams.set('page', currentPage.toString());
      url.searchParams.set('limit', '30');
      url.searchParams.set('sort', currentSort);

      if (searchQuery.trim()) {
        url.searchParams.set('query', searchQuery.trim());
      }
      if (currentFilter === 'read') {
        url.searchParams.set('read_status', '1');
      } else if (currentFilter === 'unread') {
        url.searchParams.set('read_status', '2');
      } else if (currentFilter === 'hot') {
        url.searchParams.set('sort', 'hotdesc');
      } else if (currentFilter === 'random') {
        url.searchParams.set('sort', 'random');
      }

      if (currentShelf) {
        url.searchParams.set('shelf', currentShelf);
      }
      if (currentAuthorId > 0) {
        url.searchParams.set('author_id', currentAuthorId.toString());
      }
      if (currentSeriesId > 0) {
        url.searchParams.set('series_id', currentSeriesId.toString());
      }
      if (currentTagId > 0) {
        url.searchParams.set('tag_id', currentTagId.toString());
      }
      if (currentFormat) {
        url.searchParams.set('format', currentFormat);
      }

      const res = await fetch(url, { signal: ctrl.signal });
      if (!res.ok) {
        return;
      }
      const data = await res.json();
      if (ctrl === booksAbortCtrl) {
        books = data.items || [];
        totalBooks = data.total || 0;
      }
    } catch (e) {
      if (e.name !== 'AbortError') {
        console.error('Erro ao carregar livros:', e);
      }
    } finally {
      if (ctrl === booksAbortCtrl) {
        loadingBooks = false;
      }
    }
  }

  async function fetchMAMStatus() {
    try {
      const res = await fetch('/api/mam/status');
      mamStatus = await res.json();
    } catch (e) {
      console.error(e);
    }
  }

  function navigateToTab(tab) {
    activeTab = tab;
    if (typeof window !== 'undefined') {
      if (window.location.pathname !== '/') {
        window.history.replaceState({}, '', `/#${activeTab}`);
      } else if (window.location.hash !== `#${activeTab}`) {
        window.location.hash = `#${activeTab}`;
      }
    }
  }

  function handleNavigate(event) {
    navigateToTab(event.detail.tab);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  function handleSearch(event) {
    searchQuery = event.detail.query;
    currentPage = 1;
    if (activeTab !== 'library') {
      navigateToTab('library');
    }
    clearTimeout(searchDebounceTimer);
    searchDebounceTimer = setTimeout(() => {
      fetchBooks();
    }, 250);
  }

  function handleSortChange(event) {
    currentSort = event.detail.sort;
    if (currentFilter === 'hot' || currentFilter === 'random') {
      currentFilter = 'all';
    }
    currentPage = 1;
    fetchBooks();
  }

  function handleFilterChange(event) {
    currentFilter = event.detail.filter;
    currentPage = 1;
    fetchBooks();
  }

  function handlePageChange(event) {
    currentPage = event.detail.page;
    fetchBooks();
  }

  function handleSelectBook(event) {
    if (event.detail && event.detail.book) {
      selectedBookId = event.detail.book.id;
    }
  }

  function handleFilterSelect(event) {
    const { type, item } = event.detail;
    clearCustomFilters();
    if (type === 'author') {
      currentAuthorId = item.id;
      currentFilterTitle = `Autor: ${item.name}`;
    } else if (type === 'series') {
      currentSeriesId = item.id;
      currentFilterTitle = `Série: ${item.name}`;
      currentSort = 'series';
    } else if (type === 'tag') {
      currentTagId = item.id;
      currentFilterTitle = `Categoria: ${item.name}`;
    } else if (type === 'format') {
      currentFormat = item.name || item.format;
      currentFilterTitle = `Formato: ${currentFormat}`;
    }
    activeTab = 'library';
    currentPage = 1;
    fetchBooks();
  }

  function handleShelfSelect(event) {
    const { id, name, isMagic } = event.detail;
    clearCustomFilters();
    if (isMagic) {
      currentShelf = `magic_${id}`;
      currentFilterTitle = `Estante Mágica: ${name}`;
    } else {
      currentShelf = id.toString();
      currentFilterTitle = `Estante: ${name}`;
    }
    activeTab = 'library';
    currentPage = 1;
    fetchBooks();
  }

  function clearCustomFilters() {
    currentShelf = '';
    currentAuthorId = 0;
    currentSeriesId = 0;
    currentTagId = 0;
    currentFormat = '';
    currentFilterTitle = '';
  }

  async function handleUploadSubmit(e) {
    e.preventDefault();
    if (!uploadFiles || uploadFiles.length === 0) return;
    uploading = true;
    uploadMsg = '';

    const formData = new FormData();
    formData.append('file', uploadFiles[0]);

    try {
      const res = await fetch('/upload', {
        method: 'POST',
        body: formData
      });
      if (res.ok) {
        uploadMsg = '✓ Livro enviado com sucesso!';
        setTimeout(() => {
          showUploadModal = false;
          uploadFiles = null;
          uploadMsg = '';
          fetchBooks();
        }, 1200);
      } else {
        uploadMsg = 'Erro ao enviar o ficheiro.';
      }
    } catch (err) {
      uploadMsg = 'Falha de comunicação no envio.';
    } finally {
      uploading = false;
    }
  }
</script>

<div class="app-root">
  <!-- Toast Notifications -->
  <Toast />

  <!-- Top Navigation Bar -->
  <Navbar 
    {activeTab} 
    {searchQuery} 
    {mamStatus} 
    {theme}
    {currentUser}
    on:navigate={handleNavigate}
    on:search={handleSearch}
    on:toggleTheme={toggleTheme}
    on:openUpload={() => { showUploadModal = true; }}
  />

  <!-- Main View Container -->
  <main class="main-content">
    {#if activeTab === 'library'}
      <BookGrid 
        {books} 
        {totalBooks} 
        {currentPage} 
        {currentSort} 
        {currentFilter}
        {currentFilterTitle}
        {continueReading}
        loading={loadingBooks}
        on:sortChange={handleSortChange}
        on:filterChange={handleFilterChange}
        on:pageChange={handlePageChange}
        on:selectBook={handleSelectBook}
        on:readBook={(e) => openReader(e.detail.bookId, e.detail.format || '', e.detail.book || null)}
        on:clearCustomFilter={() => { clearCustomFilters(); fetchBooks(); }}
        on:refresh={fetchBooks}
      />
    {:else if activeTab === 'browse'}
      <BrowseView on:filterSelect={handleFilterSelect} />
    {:else if activeTab === 'shelves'}
      <ShelvesView on:shelfSelect={handleShelfSelect} />
    {:else if activeTab === 'acquire'}
      <AcquireView {mamStatus} bind:subTab={acquireSubTab} />
    {:else if activeTab === 'system'}
      <SystemView
        bind:subTab={systemSubTab}
        on:selectBook={handleSelectBook}
        on:readBook={(e) => openReader(e.detail.bookId, e.detail.format || '', e.detail.book || null)}
      />
    {:else if activeTab === 'profile'}
      <ProfileView {currentUser} on:openSystem={() => navigateToTab('system')} />
    {/if}
  </main>

  <!-- Book Detail Modal -->
  {#if selectedBookId}
    {#key selectedBookId}
      <BookModal 
        bookId={selectedBookId} 
        on:close={() => { selectedBookId = null; }} 
        on:read={(e) => openReader(e.detail.bookId, e.detail.format, e.detail.book)}
        on:refresh={fetchBooks}
      />
    {/key}
  {/if}

  <!-- Modern EPUB / PDF Reader Overlay (Lazy Code-Split) -->
  {#if readerState}
    {#key `${readerState.bookId}-${readerState.format}`}
      {#if readerState.format === 'pdf'}
        {#await import('./lib/PdfReader.svelte') then { default: PdfReader }}
          <PdfReader bookId={readerState.bookId} book={readerState.book} onClose={closeReader} />
        {/await}
      {:else if readerState.format === 'cbz' || readerState.format === 'cbr'}
        {#await import('./lib/ComicReader.svelte') then { default: ComicReader }}
          <ComicReader bookId={readerState.bookId} book={readerState.book} format={readerState.format} onClose={closeReader} />
        {/await}
      {:else}
        {#await import('./lib/EpubReader.svelte') then { default: EpubReader }}
          <EpubReader bookId={readerState.bookId} book={readerState.book} format={readerState.format} onClose={closeReader} />
        {/await}
      {/if}
    {/key}
  {/if}

  <!-- Global Command Palette (Ctrl+K) -->
  {#if showCommandPalette}
    <CommandPalette
      isAdmin={Boolean(currentUser?.is_admin)}
      on:close={() => { showCommandPalette = false; }}
      on:navigate={(e) => handleNavigate(e)}
      on:openBook={(e) => { selectedBookId = e.detail.id; }}
      on:openUpload={() => { showUploadModal = true; }}
      on:toggleTheme={toggleTheme}
      on:openShortcuts={() => { showShortcutsModal = true; }}
    />
  {/if}

  <!-- Global Keyboard Shortcuts Modal (?) -->
  {#if showShortcutsModal}
    <div class="modal-overlay" on:click={() => showShortcutsModal = false} on:keydown={(e) => { if (e.key === 'Escape') showShortcutsModal = false; }} role="presentation">
      <div class="modal-content" style="max-width: 480px; padding: 24px;" on:click|stopPropagation on:keydown={() => {}} role="dialog" aria-modal="true" tabindex="-1">
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:16px;">
          <h3 class="editorial-title" style="font-size:19px;">Atalhos de Teclado</h3>
          <button type="button" class="btn btn-secondary btn-sm" on:click={() => showShortcutsModal = false}>Esc</button>
        </div>
        <div style="display:flex; flex-direction:column; gap:10px; font-size:13px;">
          <div style="display:flex; justify-content:space-between; padding:6px 0; border-bottom:1px solid var(--border-primary);"><span>Pesquisa rápida</span><kbd>/</kbd> ou <kbd>Ctrl+K</kbd></div>
          <div style="display:flex; justify-content:space-between; padding:6px 0; border-bottom:1px solid var(--border-primary);"><span>Abrir esta ajuda</span><kbd>?</kbd></div>
          <div style="display:flex; justify-content:space-between; padding:6px 0; border-bottom:1px solid var(--border-primary);"><span>Página anterior / seguinte (Leitor)</span><span><kbd>←</kbd> <kbd>→</kbd></span></div>
          <div style="display:flex; justify-content:space-between; padding:6px 0; border-bottom:1px solid var(--border-primary);"><span>Ecrã completo (Leitor)</span><kbd>F</kbd></div>
          <div style="display:flex; justify-content:space-between; padding:6px 0; border-bottom:1px solid var(--border-primary);"><span>Alternar modo visual PDF</span><kbd>D</kbd></div>
          <div style="display:flex; justify-content:space-between; padding:6px 0;"><span>Zoom PDF</span><span><kbd>+</kbd> <kbd>-</kbd></span></div>
        </div>
      </div>
    </div>
  {/if}

  <!-- Upload Modal -->
  {#if showUploadModal}
    <div class="modal-overlay" on:click={() => { showUploadModal = false; }} on:keydown={(e) => { if (e.key === 'Escape') showUploadModal = false; }} role="presentation">
      <div class="modal-content upload-modal" on:click|stopPropagation on:keydown={() => {}} role="dialog" aria-modal="true" tabindex="-1">
        <h3>Adicionar Livro à Biblioteca</h3>
        <p class="upload-desc">Formatos suportados: .epub, .pdf, .mobi, .azw3, .cbr, .cbz. O ficheiro passará automaticamente pelo motor de ingestão, normalização de metadados e DeDRM.</p>

        <form on:submit={handleUploadSubmit} class="upload-form">
          <label class="upload-dropzone">
            <input 
              type="file" 
              accept=".epub,.pdf,.mobi,.azw3,.cbr,.cbz" 
              on:change={(e) => { uploadFiles = e.target.files; }} 
            />
            <div class="dropzone-inner">
              <svg viewBox="0 0 24 24" width="32" height="32" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="3" x2="12" y2="15"></line></svg>
              <span>{uploadFiles && uploadFiles.length ? uploadFiles[0].name : 'Clica para escolher ou arrasta um livro para aqui'}</span>
            </div>
          </label>

          {#if uploadMsg}
            <div class="upload-msg">{uploadMsg}</div>
          {/if}

          <div class="upload-actions">
            <button type="button" class="btn btn-secondary" on:click={() => { showUploadModal = false; }}>
              Cancelar
            </button>
            <button type="submit" class="btn btn-primary" disabled={!uploadFiles || uploading}>
              {uploading ? 'A enviar...' : 'Enviar para Ingest'}
            </button>
          </div>
        </form>
      </div>
    </div>
  {/if}
</div>

<style>
  .app-root {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    background-color: var(--bg-primary);
  }

  .main-content {
    flex: 1;
    padding-bottom: 60px;
  }

  @media (max-width: 768px) {
    .main-content {
      padding-bottom: 90px;
    }
  }

  .upload-modal {
    max-width: 500px;
    padding: 28px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .upload-modal h3 {
    font-size: 18px;
    font-weight: 700;
    color: var(--text-primary);
  }

  .upload-desc {
    font-size: 12px;
    color: var(--text-secondary);
    line-height: 1.4;
  }

  .upload-form {
    display: flex;
    flex-direction: column;
    gap: 16px;
    margin-top: 6px;
  }

  .upload-dropzone {
    border: 2px dashed var(--border-secondary);
    border-radius: var(--radius-md);
    padding: 32px 20px;
    cursor: pointer;
    background: rgba(255, 255, 255, 0.02);
    transition: all 0.2s ease;
  }

  .upload-dropzone:hover {
    border-color: var(--accent);
    background: var(--accent-glow);
  }

  .upload-dropzone input {
    display: none;
  }

  .dropzone-inner {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
    color: var(--text-secondary);
    font-size: 13px;
    text-align: center;
  }

  .upload-actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }

  .upload-msg {
    font-size: 13px;
    color: var(--accent);
    text-align: center;
  }
</style>
