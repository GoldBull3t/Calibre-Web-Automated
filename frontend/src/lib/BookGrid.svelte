<script>
  // @ts-nocheck
  import { createEventDispatcher } from 'svelte';
  import BookCard from './BookCard.svelte';
  import SkeletonGrid from './SkeletonGrid.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import { toast } from './toast.js';

  export let books = [];
  export let totalBooks = 0;
  export let currentPage = 1;
  export let pageSize = 30;
  export let currentSort = 'new';
  export let currentFilter = 'all'; // 'all', 'read', 'unread', 'hot', 'random'
  export let currentFilterTitle = '';
  export let loading = false;
  export let continueReading = [];

  function formatReadingPos(item) {
    if (!item?.bookmark_key) return (item?.format || 'EPUB').toUpperCase();
    if (item.bookmark_key.startsWith('page:')) {
      return `PDF • Pág. ${item.bookmark_key.replace('page:', '')}`;
    }
    return `${(item.format || 'EPUB').toUpperCase()} • Em curso`;
  }

  const dispatch = createEventDispatcher();

  let selectMode = false;
  let selectedIds = new Set();
  let batchLoading = false;
  let shelves = [];
  let confirmBatchDeleteOpen = false;
  let targetShelfId = '';
  let viewMode = (typeof localStorage !== 'undefined' && localStorage.getItem('cwa_grid_mode')) || 'grid';

  async function loadShelves() {
    if (shelves.length > 0) return;
    try {
      const res = await fetch('/api/shelves');
      if (res.ok) {
        const d = await res.json();
        shelves = (d.custom || d.shelves || (Array.isArray(d) ? d : [])).filter(s => !s.is_magic);
        if (shelves.length > 0 && !targetShelfId) targetShelfId = String(shelves[0].id);
      }
    } catch {}
  }

  async function addSelectedToShelf() {
    if (!targetShelfId || selectedIds.size === 0) return;
    batchLoading = true;
    try {
      await Promise.all(
        Array.from(selectedIds).map(id =>
          fetch(`/shelf/add/${targetShelfId}/${id}`, { method: 'POST' })
        )
      );
      clearSelection();
      selectMode = false;
      dispatch('refresh');
    } catch {} finally {
      batchLoading = false;
    }
  }

  function setViewMode(mode) {
    viewMode = mode;
    try { localStorage.setItem('cwa_grid_mode', mode); } catch {}
  }

  async function quickToggleRead(book) {
    try {
      const res = await fetch(`/ajax/toggleread/${book.id}`, { method: 'POST' });
      if (res.ok) {
        book.read_status = !book.read_status;
        books = [...books];
        dispatch('refresh');
      }
    } catch {}
  }

  $: totalPages = Math.ceil(totalBooks / pageSize) || 1;
  $: progressMap = (continueReading || []).reduce((acc, item) => {
    const id = item?.book_id || item?.id;
    if (id) acc[id] = item.percentage > 0 ? item.percentage : 15;
    return acc;
  }, {});

  function onSortChange(e) {
    dispatch('sortChange', { sort: e.target.value });
  }

  function onFilterChange(filter) {
    dispatch('filterChange', { filter });
  }

  function onPageChange(page) {
    if (page >= 1 && page <= totalPages) {
      dispatch('pageChange', { page });
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  }

  function handleSelectBook(event) {
    dispatch('selectBook', event.detail);
  }

  function toggleBookSelect(event) {
    const id = event.detail.id;
    if (selectedIds.has(id)) {
      selectedIds.delete(id);
    } else {
      selectedIds.add(id);
    }
    selectedIds = new Set(selectedIds);
  }

  function toggleSelectMode() {
    selectMode = !selectMode;
    if (selectMode) loadShelves();
    if (!selectMode) {
      selectedIds = new Set();
    }
  }

  function selectAllCurrent() {
    books.forEach(b => selectedIds.add(b.id));
    selectedIds = new Set(selectedIds);
  }

  function clearSelection() {
    selectedIds = new Set();
  }

  async function bulkEnrichSelected() {
    if (selectedIds.size === 0) return;
    batchLoading = true;
    let ok = 0;
    let fail = 0;
    try {
      for (const id of Array.from(selectedIds)) {
        const res = await fetch(`/api/books/${id}/enrich/auto`, { method: 'POST' });
        const d = await res.json().catch(() => ({}));
        if (res.ok && d.status !== 'error') ok++;
        else fail++;
      }
      clearSelection();
      selectMode = false;
      dispatch('refresh');
      if (fail === 0) toast.success(`${ok} livro(s) enriquecidos automaticamente!`);
      else toast.warning(`Enriquecidos: ${ok}. Sem resultados: ${fail}.`);
    } catch {} finally {
      batchLoading = false;
    }
  }

  async function bulkSendToKindle() {
    if (selectedIds.size === 0) return;
    batchLoading = true;
    let ok = 0;
    let fail = 0;
    try {
      for (const id of Array.from(selectedIds)) {
        const b = books.find(x => x.id === id);
        const fmts = (b?.formats || []).map(f => (typeof f === 'string' ? f : f.format || '').toLowerCase()).filter(Boolean);
        const fmt = fmts.includes('epub') ? 'epub' : (fmts[0] || 'epub');
        const res = await fetch(`/send/${id}/${fmt}/0`, { method: 'POST' });
        if (res.ok) ok++;
        else fail++;
      }
      clearSelection();
      selectMode = false;
      if (fail === 0) toast.success(`${ok} livro(s) enviados para o teu e-Reader!`);
      else toast.warning(`Enviados: ${ok}. Falhas: ${fail} (verifica o email Kindle/SMTP nas definições).`);
    } catch {} finally {
      batchLoading = false;
    }
  }

  async function handleBatchAction(action, skipConfirm = false) {
    if (selectedIds.size === 0) return;
    if (action === 'delete' && !skipConfirm) {
      confirmBatchDeleteOpen = true;
      return;
    }

    batchLoading = true;
    try {
      const res = await fetch('/api/books/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          action,
          book_ids: Array.from(selectedIds)
        })
      });
      if (res.ok) {
        clearSelection();
        selectMode = false;
        dispatch('refresh');
      } else {
        const errData = await res.json().catch(() => ({}));
        toast.error(errData.error || 'Sem permissão ou erro ao executar ação em lote.');
      }
    } catch (e) {
      console.error(e);
    } finally {
      batchLoading = false;
    }
  }
</script>

<div class="grid-view">
  {#if continueReading.length > 0 && currentPage === 1 && currentFilter === 'all' && !currentFilterTitle}
    <section class="continue-section" aria-label="A Ler Agora">
      <div class="continue-header">
        <h2 class="editorial-title">A Ler Agora</h2>
        <span class="continue-sub">Retoma exatamente onde ficaste</span>
      </div>
      <div class="continue-strip">
        {#each continueReading as item (item.book_id)}
          <div class="continue-card">
            <img
              src="/cover/{item.book_id}"
              alt={item.title}
              class="continue-cover"
              on:error={(e) => { e.target.src = '/static/generic_cover.svg'; }}
            />
            <div class="continue-meta">
              <div class="continue-title editorial-title" title={item.title}>{item.title}</div>
              <div class="continue-author">{item.authors?.length ? item.authors.join(', ') : 'Autor Desconhecido'}</div>
              <div class="continue-pos">{formatReadingPos(item)}</div>
              <button
                type="button"
                class="btn btn-primary btn-sm continue-btn"
                on:click={() => dispatch('readBook', { bookId: item.book_id, format: item.format })}
              >
                Continuar
              </button>
            </div>
          </div>
        {/each}
      </div>
    </section>
  {/if}

  <!-- Editorial Library Header & Breadcrumb -->
  <div class="lib-header">
    {#if currentFilterTitle}
      <div class="lib-breadcrumb">
        <button type="button" class="crumb-back" on:click={() => dispatch('clearCustomFilter')}>← Biblioteca</button>
        <span class="crumb-sep">/</span>
        <h1 class="editorial-title">{currentFilterTitle}</h1>
      </div>
    {:else}
      <h1 class="editorial-title">Biblioteca</h1>
    {/if}
    <span class="lib-count">{totalBooks} {totalBooks === 1 ? 'livro' : 'livros'}</span>
  </div>

  <!-- Controls Bar -->
  <div class="controls-bar glass">
    <div class="controls-left">
      <!-- Quick Filter Pills -->
      <div class="filter-pills">
        <button 
          class="pill-btn" 
          class:active={currentFilter === 'all'} 
          on:click={() => onFilterChange('all')}>
          Todos
        </button>
        <button 
          class="pill-btn" 
          class:active={currentFilter === 'read'} 
          on:click={() => onFilterChange('read')}>
          Lidos
        </button>
        <button 
          class="pill-btn" 
          class:active={currentFilter === 'unread'} 
          on:click={() => onFilterChange('unread')}>
          Não Lidos
        </button>
        <button 
          class="pill-btn" 
          class:active={currentFilter === 'hot'} 
          on:click={() => onFilterChange('hot')}>
          Destaques
        </button>
        <button 
          class="pill-btn" 
          class:active={currentFilter === 'random'} 
          on:click={() => onFilterChange('random')}>
          Aleatório
        </button>
      </div>

      {#if currentFilterTitle}
        <div class="active-filter-badge">
          <span>{currentFilterTitle}</span>
          <button class="clear-filter" on:click={() => dispatch('clearCustomFilter')}>✕</button>
        </div>
      {/if}
    </div>

    <div class="controls-right">
      <div class="view-toggle" role="group" aria-label="Modo de visualização">
        <button type="button" class="pill-btn" class:active={viewMode === 'grid'} on:click={() => setViewMode('grid')} title="Vista em Grelha">Grelha</button>
        <button type="button" class="pill-btn" class:active={viewMode === 'list'} on:click={() => setViewMode('list')} title="Vista em Lista">Lista</button>
      </div>

      <!-- Multi-select toggle -->
      <button 
        class="btn btn-secondary btn-sm" 
        class:btn-primary={selectMode} 
        on:click={toggleSelectMode}>
        <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><polyline points="9 11 12 14 22 4"></polyline><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"></path></svg>
        <span>{selectMode ? 'Concluir Seleção' : 'Seleção Múltipla'}</span>
      </button>

      <label class="sort-label">
        <span>Ordenar:</span>
        <select class="sort-select" value={currentSort} on:change={onSortChange}>
          <option value="new">Mais Recentes</option>
          <option value="old">Mais Antigos</option>
          <option value="abc">Título (A-Z)</option>
          <option value="zyx">Título (Z-A)</option>
          <option value="authaz">Autor (A-Z)</option>
          <option value="pubnew">Data de Publicação</option>
          <option value="series">Ordem da Série</option>
          <option value="random">Aleatório</option>
        </select>
      </label>
    </div>
  </div>

  <!-- Loading State (Skeleton Screen) -->
  {#if loading}
    <SkeletonGrid count={pageSize || 30} />
  {:else if books.length === 0}
    <!-- Empty State -->
    <div class="empty-state glass">
      <div class="empty-icon">
        <svg viewBox="0 0 24 24" width="40" height="40" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z"></path><path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z"></path></svg>
      </div>
      <h3>Nenhum livro encontrado</h3>
      <p>Experimenta alterar os termos de pesquisa ou o filtro selecionado.</p>
    </div>
  {:else}
    <!-- Books Grid / List -->
    {#if viewMode === 'list'}
      <div class="books-table-wrap">
        <table class="books-table">
          <thead>
            <tr>
              <th>Livro</th>
              <th>Autor</th>
              <th>Série</th>
              <th>Formatos</th>
              <th>Estado</th>
              <th>Ações</th>
            </tr>
          </thead>
          <tbody>
            {#each books as book (book.id)}
              <tr on:click={() => dispatch('selectBook', { book })} style="cursor:pointer;">
                <td class="tbl-title-cell">
                  <img src="/cover/{book.id}" alt={book.title} class="tbl-cover" on:error={(e) => { e.target.src = '/static/generic_cover.svg'; }} />
                  <span class="tbl-title">{book.title}</span>
                </td>
                <td>{book.authors?.length ? book.authors.join(', ') : 'Desconhecido'}</td>
                <td>{book.series ? `${book.series} #${book.series_index}` : '—'}</td>
                <td>
                  {#if book.formats?.length}
                    {book.formats.map(f => f.format).join(', ')}
                  {:else}
                    —
                  {/if}
                </td>
                <td>
                  <button
                    type="button"
                    class="badge {book.read_status ? 'badge-success' : 'badge-warning'}"
                    style="cursor:pointer;"
                    on:click|stopPropagation={() => quickToggleRead(book)}
                    title="Alternar estado Lido / Por ler"
                  >
                    {book.read_status ? 'Lido' : 'Por ler'}
                  </button>
                </td>
                <td on:click|stopPropagation>
                  <button type="button" class="btn btn-primary btn-sm" style="height:28px !important; padding:0 10px !important; font-size:12px !important;" on:click={() => dispatch('readBook', { bookId: book.id, book })}>Ler</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <div class="books-grid">
        {#each books as book (book.id)}
          <BookCard 
            {book} 
            {selectMode} 
            isSelected={selectedIds.has(book.id)}
            progressPct={progressMap[book.id] || 0}
            on:select={handleSelectBook} 
            on:toggleSelect={toggleBookSelect}
            on:read={(e) => dispatch('readBook', { bookId: e.detail.book.id, book: e.detail.book })}
          />
        {/each}
      </div>
    {/if}

    <!-- Pagination -->
    {#if totalPages > 1}
      <div class="pagination-bar">
        <button 
          class="btn btn-secondary" 
          disabled={currentPage <= 1} 
          on:click={() => onPageChange(currentPage - 1)}>
          ← Anterior
        </button>

        <span class="page-indicator">
          Página <strong>{currentPage}</strong> de <strong>{totalPages}</strong>
          <span class="total-books-indicator">({totalBooks} livros)</span>
        </span>

        <button 
          class="btn btn-secondary" 
          disabled={currentPage >= totalPages} 
          on:click={() => onPageChange(currentPage + 1)}>
          Seguinte →
        </button>
      </div>
    {/if}
  {/if}

  <!-- Floating Batch Action Bar -->
  {#if selectMode && selectedIds.size > 0}
    <div class="batch-bar glass">
      <div class="batch-count">
        <strong>{selectedIds.size}</strong> {selectedIds.size === 1 ? 'livro selecionado' : 'livros selecionados'}
      </div>

      <div class="batch-actions">
        <button class="btn btn-secondary btn-sm" on:click={selectAllCurrent}>
          Selecionar Página
        </button>
        <button class="btn btn-secondary btn-sm" on:click={() => handleBatchAction('mark_read')} disabled={batchLoading}>
          Marcar Lido
        </button>
        <button class="btn btn-secondary btn-sm" on:click={() => handleBatchAction('mark_unread')} disabled={batchLoading}>
          Marcar Não Lido
        </button>
        <button class="btn btn-secondary btn-sm" on:click={() => handleBatchAction('archive')} disabled={batchLoading}>
          Arquivar
        </button>
        {#if shelves.length > 0}
          <select class="sort-select" bind:value={targetShelfId} style="height:32px;">
            {#each shelves as s}
              <option value={String(s.id)}>{s.name}</option>
            {/each}
          </select>
          <button class="btn btn-secondary btn-sm" on:click={addSelectedToShelf} disabled={batchLoading}>
            + Estante
          </button>
        {/if}
        <button class="btn btn-secondary btn-sm" on:click={bulkEnrichSelected} disabled={batchLoading} title="Preencher capas e sinopses automaticamente">
          ✨ Enriquecer
        </button>
        <button class="btn btn-secondary btn-sm" on:click={bulkSendToKindle} disabled={batchLoading} title="Enviar selecionados para o e-Reader/Kindle">
          Enviar e-Reader
        </button>
        <button class="btn btn-danger btn-sm" on:click={() => handleBatchAction('delete')} disabled={batchLoading}>
          Eliminar
        </button>
        <button class="btn btn-secondary btn-sm" on:click={clearSelection}>
          ✕
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .grid-view {
    max-width: 1440px;
    margin: 0 auto;
    padding: 20px 24px 72px;
    display: flex;
    flex-direction: column;
    gap: 18px;
    position: relative;
  }

  .lib-header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .lib-header h1 {
    font-size: 24px;
    font-weight: 700;
    color: var(--text-primary);
  }

  .lib-count {
    font-size: 13px;
    color: var(--text-muted);
    font-weight: 500;
  }

  .lib-breadcrumb {
    display: flex;
    align-items: baseline;
    gap: 8px;
    flex-wrap: wrap;
  }

  .crumb-back {
    background: transparent;
    border: none;
    color: var(--accent);
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
    padding: 0;
  }

  .crumb-sep {
    color: var(--text-muted);
  }

  .continue-section { margin-bottom: 4px; }
  .continue-header { display: flex; align-items: baseline; gap: 12px; margin-bottom: 12px; }
  .continue-header h2 { font-size: 20px; font-weight: 700; color: var(--text-primary); }
  .continue-sub { font-size: 12px; color: var(--text-muted); }

  .continue-strip {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 14px;
  }

  .continue-card {
    display: flex;
    gap: 12px;
    padding: 12px;
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-lg);
    align-items: center;
    transition: border-color 0.15s ease, transform 0.15s ease;
  }

  .continue-card:hover {
    border-color: var(--border-secondary);
    transform: translateY(-2px);
  }

  .continue-cover {
    width: 60px;
    height: 90px;
    object-fit: cover;
    border-radius: 5px;
    flex-shrink: 0;
    box-shadow: var(--shadow-sm);
  }

  .continue-meta { min-width: 0; flex: 1; display: flex; flex-direction: column; gap: 4px; }
  .continue-title { font-size: 14px; font-weight: 700; color: var(--text-primary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .continue-author { font-size: 12px; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .continue-pos { font-size: 11px; font-weight: 600; color: var(--accent); }
  .continue-btn { margin-top: 4px; height: 28px !important; padding: 0 12px !important; font-size: 12px !important; align-self: flex-start; }

  .controls-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 10px 16px;
    border-radius: var(--radius-md);
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    flex-wrap: wrap;
    gap: 12px;
  }

  .controls-left {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }

  .filter-pills {
    display: flex;
    gap: 4px;
    background: rgba(255, 255, 255, 0.04);
    padding: 3px;
    border-radius: 6px;
  }

  .pill-btn {
    background: transparent;
    border: 1px solid transparent;
    color: #94a3b8;
    font-size: 12px;
    font-weight: 500;
    padding: 5px 12px;
    border-radius: 4px;
    cursor: pointer;
    transition: all 0.15s ease;
    font-family: inherit;
  }
  .pill-btn:hover {
    color: #ffffff;
    background: rgba(255, 255, 255, 0.06);
  }
  .pill-btn.active {
    background: var(--accent-glow);
    border-color: var(--accent);
    color: var(--accent);
    font-weight: 600;
  }

  .active-filter-badge {
    display: flex;
    align-items: center;
    gap: 6px;
    background: var(--accent-glow);
    border: 1px solid var(--border-secondary);
    color: var(--accent);
    padding: 2px 10px;
    border-radius: 6px;
    font-size: 12px;
    font-weight: 600;
  }
  .clear-filter {
    background: transparent;
    border: none;
    color: var(--accent);
    cursor: pointer;
    font-size: 11px;
  }

  .view-toggle { display: flex; gap: 4px; }

  .books-table-wrap {
    overflow-x: auto;
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-lg);
  }

  .books-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }

  .books-table th, .books-table td {
    text-align: left;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border-primary);
    vertical-align: middle;
  }

  .books-table th {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-muted);
  }

  .books-table tbody tr:hover {
    background: var(--bg-card-hover);
  }

  .tbl-title-cell {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 220px;
  }

  .tbl-cover {
    width: 32px;
    height: 48px;
    object-fit: cover;
    border-radius: 3px;
    flex-shrink: 0;
  }

  .tbl-title { font-weight: 600; color: var(--text-primary); }

  .controls-right {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .sort-label {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: #94a3b8;
  }

  .sort-select {
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 6px;
    color: #f8fafc;
    padding: 5px 10px;
    font-size: 12px;
    outline: none;
    cursor: pointer;
    font-family: inherit;
  }

  .books-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
    gap: 18px;
  }

  .empty-state {
    text-align: center;
    padding: 60px 20px;
    border-radius: var(--radius-lg);
  }
  .empty-icon {
    font-size: 48px;
    margin-bottom: 12px;
  }
  .empty-state h3 {
    font-size: 18px;
    font-weight: 600;
    margin-bottom: 6px;
    color: var(--text-primary);
  }
  .empty-state p {
    color: var(--text-secondary);
    font-size: 13px;
  }


  .pagination-bar {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 16px;
    margin-top: 16px;
  }
  .page-indicator {
    font-size: 13px;
    color: var(--text-secondary);
  }
  .page-indicator strong {
    color: var(--text-primary);
  }
  .total-books-indicator {
    color: var(--text-muted);
    font-size: 11px;
    margin-left: 4px;
  }

  /* Floating Batch Bar */
  .batch-bar {
    position: fixed;
    bottom: 24px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 1000;
    padding: 12px 24px;
    border-radius: var(--radius-full);
    display: flex;
    align-items: center;
    gap: 20px;
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.6);
    border: 1px solid var(--border-secondary);
    animation: slideUp 0.2s cubic-bezier(0.16, 1, 0.3, 1);
  }
  @keyframes slideUp {
    from { transform: translate(-50%, 40px); opacity: 0; }
    to { transform: translate(-50%, 0); opacity: 1; }
  }

  .batch-count {
    font-size: 13px;
    color: var(--text-primary);
    white-space: nowrap;
  }
  .batch-count strong {
    color: var(--accent);
  }

  .batch-actions {
    display: flex;
    gap: 8px;
    align-items: center;
  }

  @media (max-width: 640px) {
    .books-grid {
      grid-template-columns: repeat(2, 1fr);
      gap: 12px;
    }
    .batch-bar {
      bottom: 72px;
      flex-direction: column;
      border-radius: var(--radius-lg);
      width: 92%;
      padding: 10px 14px;
      gap: 10px;
    }
    .batch-actions {
      flex-wrap: wrap;
      justify-content: center;
    }
  }
</style>

<ConfirmDialog
  open={confirmBatchDeleteOpen}
  title="Eliminar livros selecionados"
  message={`Eliminar ${selectedIds.size} livros selecionados? Esta ação não pode ser desfeita.`}
  confirmText="Eliminar"
  danger={true}
  onConfirm={() => { confirmBatchDeleteOpen = false; handleBatchAction('delete', true); }}
  onCancel={() => { confirmBatchDeleteOpen = false; }}
/>
