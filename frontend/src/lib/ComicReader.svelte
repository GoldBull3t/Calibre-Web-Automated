<script>
  // @ts-nocheck
  import { onMount, onDestroy } from 'svelte';

  export let bookId;
  export let book = null;
  export let format = 'cbz';
  export let onClose = () => { window.location.href = '/'; };

  function loadPrefs() {
    try {
      const raw = localStorage.getItem('cwa_comic_prefs');
      if (raw) return JSON.parse(raw);
    } catch {}
    return {};
  }

  const prefs = loadPrefs();
  let viewMode = prefs.viewMode || 'single'; // 'single' | 'webtoon'
  let mangaRtl = !!prefs.mangaRtl;         // Direita -> Esquerda
  let fitMode = prefs.fitMode || 'contain';  // 'contain' | 'width'
  let zoom = 100;

  let totalPages = 0;
  let currentPage = 1; // 1-indexed for UI, 0-indexed for API
  let loading = true;
  let loadError = '';
  let touchStartX = 0;
  let saveTimer = null;

  function persistPrefs() {
    try {
      localStorage.setItem('cwa_comic_prefs', JSON.stringify({ viewMode, mangaRtl, fitMode }));
    } catch {}
  }

  function saveProgress(page) {
    try { localStorage.setItem(`cwa_comic_page_${bookId}`, String(page)); } catch {}
    clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      try {
        const body = new URLSearchParams({ bookmark: `page:${page}` });
        await fetch(`/ajax/bookmark/${bookId}/${format}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: body.toString(),
        });
        const pct = totalPages > 0 ? Math.round((page / totalPages) * 100) : 0;
        await fetch(`/api/reader/progress/${bookId}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            progress: `page:${page}`,
            percentage: pct,
            device: 'Web Reader (Comic)',
            format,
          }),
        });
      } catch {}
    }, 600);
  }

  function goToPage(p) {
    if (!totalPages) return;
    const target = Math.max(1, Math.min(totalPages, Math.round(p)));
    currentPage = target;
    saveProgress(target);
    if (target < totalPages) {
      const pre = new Image();
      pre.src = `/api/comic/${bookId}/page/${target}`; // target is 0-indexed next page!
    }
  }

  function stepLeft() {
    if (mangaRtl) goToPage(currentPage + 1);
    else goToPage(currentPage - 1);
  }

  function stepRight() {
    if (mangaRtl) goToPage(currentPage - 1);
    else goToPage(currentPage + 1);
  }

  function toggleFullscreen() {
    if (!document.fullscreenElement) document.documentElement.requestFullscreen?.().catch(() => {});
    else document.exitFullscreen?.().catch(() => {});
  }

  function handleKeydown(e) {
    if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA')) return;
    if (e.key === 'Escape') { e.preventDefault(); onClose(); }
    else if (e.key === 'ArrowLeft') { e.preventDefault(); stepLeft(); }
    else if (e.key === 'ArrowRight' || e.key === ' ') { e.preventDefault(); stepRight(); }
    else if (e.key === '+' || e.key === '=') { e.preventDefault(); zoom = Math.min(250, zoom + 25); }
    else if (e.key === '-') { e.preventDefault(); zoom = Math.max(50, zoom - 25); }
    else if (e.key === '0') { e.preventDefault(); zoom = 100; }
    else if (e.key === 'f' || e.key === 'F') toggleFullscreen();
  }

  onMount(async () => {
    window.addEventListener('keydown', handleKeydown);
    try {
      let startPage = 1;
      try {
        const bmRes = await fetch(`/ajax/bookmark/${bookId}/${format}`);
        if (bmRes.ok) {
          const bmData = await bmRes.json();
          const parsed = parseInt((bmData.bookmark || '').replace('page:', ''), 10);
          if (!Number.isNaN(parsed) && parsed >= 1) startPage = parsed;
        }
      } catch {}
      if (startPage === 1) {
        const local = parseInt(localStorage.getItem(`cwa_comic_page_${bookId}`) || '1', 10);
        if (!Number.isNaN(local) && local >= 1) startPage = local;
      }

      const res = await fetch(`/api/comic/${bookId}/pages`);
      if (!res.ok) throw new Error('Falha ao listar páginas');
      const data = await res.json();
      totalPages = data.total_pages || 0;
      if (totalPages === 0) throw new Error('Arquivo sem páginas de imagem');
      goToPage(Math.min(startPage, totalPages));
      loading = false;
    } catch (e) {
      loadError = e.message || 'Erro ao abrir banda desenhada.';
      loading = false;
    }
  });

  onDestroy(() => {
    window.removeEventListener('keydown', handleKeydown);
    clearTimeout(saveTimer);
  });

  function onWebtoonScroll(e) {
    if (viewMode !== 'webtoon' || !totalPages) return;
    const el = e.currentTarget;
    const maxScroll = el.scrollHeight - el.clientHeight;
    if (maxScroll <= 0) return;
    const ratio = Math.max(0, Math.min(1, el.scrollTop / maxScroll));
    const est = Math.max(1, Math.min(totalPages, Math.round(ratio * (totalPages - 1)) + 1));
    if (est !== currentPage) {
      currentPage = est;
      saveProgress(est);
    }
  }
</script>

<div class="comic-shell">
  <header class="comic-topbar">
    <div class="bar-left">
      <button type="button" class="icon-btn" on:click={onClose} title="Voltar à Biblioteca">
        <svg viewBox="0 0 24 24"><path d="M19 12H5M12 19l-7-7 7-7"/></svg>
        <span class="btn-label">Biblioteca</span>
      </button>
    </div>

    <div class="bar-center">
      <div class="book-title">{book?.title || 'Leitor de BD / Mangá'}</div>
    </div>

    <div class="bar-right">
      <button
        type="button"
        class="icon-btn"
        class:active={mangaRtl}
        on:click={() => { mangaRtl = !mangaRtl; persistPrefs(); }}
        title="Modo Mangá (Direita para Esquerda)"
      >
        <span>{mangaRtl ? 'Mangá (D→E)' : 'Normal (E→D)'}</span>
      </button>
      <button
        type="button"
        class="icon-btn"
        class:active={viewMode === 'webtoon'}
        on:click={() => { viewMode = viewMode === 'single' ? 'webtoon' : 'single'; persistPrefs(); }}
        title="Alternar Página Única / Tira Vertical"
      >
        <span>{viewMode === 'webtoon' ? 'Tira Vertical' : 'Página'}</span>
      </button>
      <button
        type="button"
        class="icon-btn"
        on:click={() => { fitMode = fitMode === 'contain' ? 'width' : 'contain'; zoom = 100; persistPrefs(); }}
        title="Ajuste de Imagem"
      >
        <span>{fitMode === 'contain' ? 'Ecrã' : 'Largura'}</span>
      </button>
      <button type="button" class="icon-btn" on:click={() => { zoom = Math.max(50, zoom - 25); }} title="Diminuir zoom (-)" aria-label="Diminuir zoom">−</button>
      <button type="button" class="icon-btn" on:click={() => { zoom = 100; }} title="Repor zoom (0)" aria-label="Repor zoom">{zoom}%</button>
      <button type="button" class="icon-btn" on:click={() => { zoom = Math.min(250, zoom + 25); }} title="Aumentar zoom (+)" aria-label="Aumentar zoom">+</button>
      <button type="button" class="icon-btn" on:click={toggleFullscreen} title="Ecrã Completo (F)" aria-label="Ecrã completo">
        <svg viewBox="0 0 24 24"><path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/></svg>
      </button>
    </div>
  </header>

  <main
    class="comic-stage"
    class:webtoon-stage={viewMode === 'webtoon'}
    on:scroll={onWebtoonScroll}
    on:touchstart={(e) => { touchStartX = e?.changedTouches?.[0]?.screenX || 0; }}
    on:touchend={(e) => {
      if (!touchStartX || viewMode === 'webtoon') return;
      const dx = (e?.changedTouches?.[0]?.screenX || 0) - touchStartX;
      touchStartX = 0;
      if (Math.abs(dx) > 50) {
        if (dx < 0) stepRight();
        else stepLeft();
      }
    }}
  >
    {#if loading}
      <div class="center-state"><div class="spinner"></div><p>A abrir páginas...</p></div>
    {:else if loadError}
      <div class="center-state"><p>{loadError}</p></div>
    {:else if viewMode === 'webtoon'}
      <div class="webtoon-stack">
        {#each Array.from({ length: totalPages }, (_, i) => i) as idx}
          <img src="/api/comic/{bookId}/page/{idx}" alt="Página {idx + 1}" loading="lazy" class="comic-img fit-width" />
        {/each}
      </div>
    {:else}
      <button type="button" class="nav-zone nav-prev" on:click={stepLeft} aria-label="Anterior">‹</button>
      <img
        src="/api/comic/{bookId}/page/{currentPage - 1}"
        alt="Página {currentPage}"
        class="comic-img"
        class:fit-contain={fitMode === 'contain' && zoom === 100}
        class:fit-width={fitMode === 'width' && zoom === 100}
        style={zoom !== 100 ? `width: ${zoom}%; max-width: none; max-height: none;` : ''}
      />
      <button type="button" class="nav-zone nav-next" on:click={stepRight} aria-label="Seguinte">›</button>
    {/if}
  </main>

  <footer class="comic-bottombar">
    <button type="button" class="icon-btn" on:click={stepLeft}>‹</button>
    <span class="pg-txt">{currentPage} / {totalPages}</span>
    <input type="range" min="1" max={totalPages || 1} value={currentPage} on:input={(e) => goToPage(Number(e.target.value))} class="progress-slider" />
    <button type="button" class="icon-btn" on:click={stepRight}>›</button>
  </footer>
</div>

<style>
  .comic-shell {
    position: fixed;
    inset: 0;
    z-index: 2000;
    display: flex;
    flex-direction: column;
    background: #11100f;
    color: #ede9e0;
  }

  .comic-topbar, .comic-bottombar {
    height: 48px;
    background: #191816;
    border-bottom: 1px solid rgba(237, 233, 224, 0.09);
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 12px;
    gap: 8px;
    flex-shrink: 0;
  }

  .comic-bottombar {
    height: 44px;
    border-bottom: none;
    border-top: 1px solid rgba(237, 233, 224, 0.09);
  }

  .bar-left, .bar-right { display: flex; align-items: center; gap: 6px; }
  .bar-center { flex: 1; min-width: 0; text-align: center; }
  .book-title { font-size: 13px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  .icon-btn {
    background: transparent;
    border: 1px solid transparent;
    color: #ede9e0;
    border-radius: 8px;
    height: 32px;
    padding: 0 9px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
  }

  .icon-btn:hover, .icon-btn.active { background: rgba(255, 255, 255, 0.08); border-color: rgba(255, 255, 255, 0.12); }
  .icon-btn.active { color: #d97706; }
  .icon-btn svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 2; }

  .comic-stage {
    flex: 1;
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: auto;
    padding: 8px;
  }

  .comic-stage.webtoon-stage {
    align-items: flex-start;
  }

  .webtoon-stack {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    width: 100%;
  }

  .comic-img {
    display: block;
    user-select: none;
  }

  .comic-img.fit-contain {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }

  .comic-img.fit-width {
    width: min(920px, 100%);
    height: auto;
  }

  .nav-zone {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 56px;
    background: transparent;
    border: none;
    color: #ede9e0;
    opacity: 0.3;
    font-size: 34px;
    cursor: pointer;
  }
  .nav-zone:hover { opacity: 0.9; background: rgba(0, 0, 0, 0.2); }
  .nav-prev { left: 0; }
  .nav-next { right: 0; }

  .pg-txt { font-size: 12px; font-weight: 600; min-width: 58px; text-align: center; }
  .progress-slider { flex: 1; accent-color: #d97706; }

  .center-state { margin: auto; display: flex; flex-direction: column; align-items: center; gap: 10px; }
  .spinner { width: 30px; height: 30px; border: 3px solid rgba(255, 255, 255, 0.15); border-top-color: #d97706; border-radius: 50%; animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }

  @media (max-width: 640px) {
    .btn-label { display: none; }
    .comic-topbar { height: auto; min-height: 48px; flex-wrap: wrap; padding: 6px 10px; }
    .bar-right { flex-wrap: wrap; justify-content: flex-end; }
  }
</style>
