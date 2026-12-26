<script>
  // @ts-nocheck
  import { onMount, onDestroy, tick } from 'svelte';
  import * as pdfjsLib from 'pdfjs-dist';
  import pdfWorkerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url';
  import { toast } from './toast.js';
  import { isBookCachedOffline, toggleBookOfflineCache } from './offlineBooks.js';
  import { exportAnnotationsMarkdown, exportAnnotationsJSON } from './exportNotes.js';

  pdfjsLib.GlobalWorkerOptions.workerSrc = pdfWorkerUrl;

  export let bookId;
  export let book = null;
  export let onClose = () => { window.location.href = '/'; };

  function loadPrefs() {
    try {
      const raw = localStorage.getItem('cwa_pdf_prefs');
      if (raw) return JSON.parse(raw);
    } catch {}
    return {};
  }

  const savedPrefs = loadPrefs();
  let visualMode = savedPrefs.visualMode || 'normal'; // 'normal' | 'sepia' | 'dark'
  let fitMode = savedPrefs.fitMode || 'fit-width';     // 'fit-width' | 'fit-page' | 'manual'
  let zoomScale = savedPrefs.zoomScale || 1.2;
  let twoPage = !!savedPrefs.twoPage;
  let continuousScroll = !!savedPrefs.continuousScroll;
  let autoCrop = !!savedPrefs.autoCrop;
  let touchStartX = 0;

  let pdfDoc = null;
  let totalPages = 0;
  let currentPage = 1;
  let pageInput = '1';
  let loading = true;
  let rendering = false;
  let loadError = '';

  let stageEl;
  let canvasLeft;
  let canvasRight;
  let textLeftEl;
  let textRightEl;
  let renderSeq = 0;

  let sidebarOpen = false;
  let sidebarTab = 'outline'; // 'outline' | 'pages' | 'notes' | 'search'
  let settingsOpen = false;
  let outline = [];

  let annotations = [];
  let pendingSelection = null; // { page, text }
  let pendingNote = '';
  let offlineCached = false;
  let offlineBusy = false;
  let markedReadPrompted = false;

  let searchQuery = '';
  let searching = false;
  let searchResults = [];

  let saveTimer = null;

  function persistPrefs() {
    try {
      localStorage.setItem('cwa_pdf_prefs', JSON.stringify({
        visualMode,
        fitMode,
        zoomScale,
        twoPage,
        continuousScroll,
        autoCrop,
      }));
    } catch {}
  }

  function saveServerPage(page) {
    try {
      localStorage.setItem(`cwa_pdf_page_${bookId}`, String(page));
    } catch {}
    clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      try {
        const body = new URLSearchParams({ bookmark: `page:${page}` });
        await fetch(`/ajax/bookmark/${bookId}/pdf`, {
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
            device: 'Web Reader (PDF)',
            format: 'pdf',
          }),
        });
      } catch {}
    }, 700);
  }

  async function computeScale(page) {
    const baseViewport = page.getViewport({ scale: 1 });
    if (!stageEl) return zoomScale;
    const availW = Math.max(320, stageEl.clientWidth - (twoPage ? 72 : 48));
    const availH = Math.max(320, stageEl.clientHeight - 36);
    const targetW = twoPage ? availW / 2 : availW;

    if (fitMode === 'fit-width') {
      return Math.max(0.4, Math.min(3.0, targetW / baseViewport.width));
    }
    if (fitMode === 'fit-page') {
      const sW = targetW / baseViewport.width;
      const sH = availH / baseViewport.height;
      return Math.max(0.4, Math.min(3.0, Math.min(sW, sH)));
    }
    return zoomScale;
  }

  async function renderSinglePage(pageNum, canvas, seq) {
    if (!pdfDoc || !canvas || pageNum < 1 || pageNum > totalPages) return;
    const page = await pdfDoc.getPage(pageNum);
    if (seq !== renderSeq) return;

    const scale = await computeScale(page);
    if (fitMode !== 'manual') zoomScale = Number(scale.toFixed(2));
    const dpr = Math.min(window.devicePixelRatio || 1, 2.5);
    const viewport = page.getViewport({ scale });

    if (autoCrop) {
      const off = document.createElement('canvas');
      off.width = Math.floor(viewport.width * dpr);
      off.height = Math.floor(viewport.height * dpr);
      const offCtx = off.getContext('2d');
      offCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
      await page.render({ canvasContext: offCtx, viewport }).promise;
      if (seq !== renderSeq) return;

      const imgData = offCtx.getImageData(0, 0, off.width, off.height).data;
      let minX = off.width, minY = off.height, maxX = 0, maxY = 0;
      const step = 4;
      for (let y = 0; y < off.height; y += step) {
        for (let x = 0; x < off.width; x += step) {
          const i = (y * off.width + x) * 4;
          if (imgData[i] < 245 || imgData[i + 1] < 245 || imgData[i + 2] < 245) {
            if (x < minX) minX = x;
            if (y < minY) minY = y;
            if (x > maxX) maxX = x;
            if (y > maxY) maxY = y;
          }
        }
      }
      if (maxX > minX && maxY > minY) {
        const pad = Math.floor(14 * dpr);
        minX = Math.max(0, minX - pad);
        minY = Math.max(0, minY - pad);
        maxX = Math.min(off.width, maxX + pad);
        maxY = Math.min(off.height, maxY + pad);
        const cw = maxX - minX;
        const ch = maxY - minY;
        canvas.width = cw;
        canvas.height = ch;
        canvas.style.width = `${Math.floor(cw / dpr)}px`;
        canvas.style.height = `${Math.floor(ch / dpr)}px`;
        const ctx = canvas.getContext('2d');
        ctx.drawImage(off, minX, minY, cw, ch, 0, 0, cw, ch);
        const textEl = canvas === canvasLeft ? textLeftEl : textRightEl;
        if (textEl) textEl.innerHTML = '';
        return;
      }
    }

    canvas.width = Math.floor(viewport.width * dpr);
    canvas.height = Math.floor(viewport.height * dpr);
    canvas.style.width = `${Math.floor(viewport.width)}px`;
    canvas.style.height = `${Math.floor(viewport.height)}px`;

    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    await page.render({ canvasContext: ctx, viewport }).promise;

    const textEl = canvas === canvasLeft ? textLeftEl : textRightEl;
    if (textEl && pdfjsLib.TextLayer) {
      try {
        textEl.innerHTML = '';
        textEl.style.width = `${Math.floor(viewport.width)}px`;
        textEl.style.height = `${Math.floor(viewport.height)}px`;
        textEl.style.setProperty('--scale-factor', String(scale));
        const textLayer = new pdfjsLib.TextLayer({
          textContentSource: page.streamTextContent(),
          container: textEl,
          viewport,
        });
        await textLayer.render();
        applyPdfHighlights(textEl, pageNum);
      } catch {}
    }
  }

  async function renderCurrentView() {
    if (!pdfDoc) return;
    const seq = ++renderSeq;
    rendering = true;
    await tick();
    try {
      await renderSinglePage(currentPage, canvasLeft, seq);
      if (twoPage && currentPage + 1 <= totalPages && canvasRight) {
        await renderSinglePage(currentPage + 1, canvasRight, seq);
      }
      if (seq === renderSeq && stageEl) {
        stageEl.scrollTop = 0;
      }
    } catch (e) {
      if (seq === renderSeq) console.error('Erro ao renderizar página PDF:', e);
    } finally {
      if (seq === renderSeq) rendering = false;
    }
  }

  function goToPage(num) {
    const target = Math.max(1, Math.min(totalPages || 1, Math.round(num)));
    currentPage = target;
    pageInput = String(target);
    saveServerPage(target);
    if (totalPages > 1 && target >= totalPages && !markedReadPrompted && book && !book.read_status) {
      markedReadPrompted = true;
      fetch(`/ajax/toggleread/${bookId}`, { method: 'POST' })
        .then(r => { if (r.ok) { book.read_status = true; toast.success('PDF marcado automaticamente como lido!'); } })
        .catch(() => {});
    }
    renderCurrentView();
  }

  function lazyThumb(canvas, pageNum) {
    let rendered = false;
    const observer = new IntersectionObserver(async (entries) => {
      if (rendered || !entries[0]?.isIntersecting || !pdfDoc) return;
      rendered = true;
      observer.disconnect();
      try {
        const page = await pdfDoc.getPage(pageNum);
        const vp = page.getViewport({ scale: 0.22 });
        canvas.width = Math.floor(vp.width);
        canvas.height = Math.floor(vp.height);
        const ctx = canvas.getContext('2d');
        await page.render({ canvasContext: ctx, viewport: vp }).promise;
      } catch {}
    }, { threshold: 0.1 });
    observer.observe(canvas);
    return {
      destroy() { observer.disconnect(); }
    };
  }

  const PDF_HL_BG = {
    yellow: 'rgba(250, 204, 21, 0.35)',
    green:  'rgba(74, 222, 128, 0.35)',
    blue:   'rgba(96, 165, 250, 0.35)',
    pink:   'rgba(244, 114, 182, 0.35)',
  };

  function applyPdfHighlights(textEl, pageNum) {
    if (!textEl) return;
    const pageAnns = annotations.filter(a => a.location === `page:${pageNum}` && a.text);
    const spans = textEl.querySelectorAll('span');
    spans.forEach(sp => {
      sp.style.backgroundColor = '';
      sp.style.borderRadius = '';
    });
    if (pageAnns.length === 0) return;
    spans.forEach(sp => {
      const sTxt = (sp.textContent || '').trim().toLowerCase();
      if (sTxt.length < 3) return;
      for (const ann of pageAnns) {
        if (ann.text.toLowerCase().includes(sTxt)) {
          sp.style.backgroundColor = PDF_HL_BG[ann.color] || PDF_HL_BG.yellow;
          sp.style.borderRadius = '2px';
          break;
        }
      }
    });
  }

  let noteSearch = '';
  let editingAnnId = null;
  let editingNoteText = '';

  async function updateAnnotation(ann) {
    try {
      const res = await fetch(`/api/books/${bookId}/annotations/${ann.id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ note: editingNoteText, color: ann.color }),
      });
      if (res.ok) {
        annotations = annotations.map(a => a.id === ann.id ? { ...a, note: editingNoteText } : a);
        editingAnnId = null;
        editingNoteText = '';
        toast.success('Nota atualizada.');
      }
    } catch {}
  }

  async function fetchAnnotations() {
    try {
      const res = await fetch(`/api/books/${bookId}/annotations?format=pdf`);
      if (res.ok) {
        const data = await res.json();
        annotations = data.annotations || [];
      }
    } catch {}
  }

  function onStageMouseUp() {
    try {
      const txt = window.getSelection?.()?.toString?.().trim() || '';
      if (txt.length > 2) {
        pendingSelection = { page: currentPage, text: txt.slice(0, 600) };
        pendingNote = '';
      }
    } catch {}
  }

  async function savePdfNote() {
    if (!pendingSelection) return;
    try {
      const res = await fetch(`/api/books/${bookId}/annotations`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          format: 'pdf',
          location: `page:${pendingSelection.page}`,
          text: pendingSelection.text,
          note: pendingNote.trim(),
          color: 'yellow',
        }),
      });
      if (res.ok) {
        const data = await res.json();
        if (data.annotation) annotations = [data.annotation, ...annotations];
        applyPdfHighlights(textLeftEl, currentPage);
        if (twoPage && textRightEl) applyPdfHighlights(textRightEl, currentPage + 1);
        toast.success('Nota guardada na página!');
      } else {
        toast.error('Inicia sessão para guardar notas.');
      }
    } catch {
      toast.error('Erro ao guardar nota.');
    } finally {
      pendingSelection = null;
      pendingNote = '';
    }
  }

  async function deleteAnnotation(ann) {
    try {
      const res = await fetch(`/api/books/${bookId}/annotations/${ann.id}`, { method: 'DELETE' });
      if (res.ok) {
        annotations = annotations.filter(a => a.id !== ann.id);
        applyPdfHighlights(textLeftEl, currentPage);
        if (twoPage && textRightEl) applyPdfHighlights(textRightEl, currentPage + 1);
        toast.info('Nota removida.');
      }
    } catch {}
  }

  async function onToggleOffline() {
    if (offlineBusy) return;
    offlineBusy = true;
    try {
      offlineCached = await toggleBookOfflineCache(bookId, 'pdf');
      toast.success(offlineCached ? 'PDF guardado para leitura offline!' : 'Removido da cache offline.');
    } catch (e) {
      toast.error(e.message || 'Erro ao gerir cache offline.');
    } finally {
      offlineBusy = false;
    }
  }

  function prevPage() {
    if (currentPage <= 1) return;
    goToPage(currentPage - (twoPage ? 2 : 1));
  }

  function nextPage() {
    if (currentPage >= totalPages) return;
    goToPage(currentPage + (twoPage ? 2 : 1));
  }

  function setFit(mode) {
    fitMode = mode;
    persistPrefs();
    renderCurrentView();
  }

  function adjustZoom(delta) {
    fitMode = 'manual';
    zoomScale = Math.max(0.5, Math.min(3.0, Number((zoomScale + delta).toFixed(2))));
    persistPrefs();
    renderCurrentView();
  }

  function toggleTwoPage() {
    continuousScroll = false;
    twoPage = !twoPage;
    persistPrefs();
    renderCurrentView();
  }

  function setContinuousScroll(val) {
    continuousScroll = val;
    if (val) twoPage = false;
    persistPrefs();
    if (!val) renderCurrentView();
  }

  function lazyFullPage(canvas, params) {
    let lastScale = 0;
    const renderIfVisible = async (scaleVal) => {
      if (!pdfDoc || lastScale === scaleVal) return;
      lastScale = scaleVal;
      try {
        const page = await pdfDoc.getPage(params.pageNum);
        const vp = page.getViewport({ scale: scaleVal });
        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        canvas.width = Math.floor(vp.width * dpr);
        canvas.height = Math.floor(vp.height * dpr);
        canvas.style.width = `${Math.floor(vp.width)}px`;
        canvas.style.height = `${Math.floor(vp.height)}px`;
        const ctx = canvas.getContext('2d');
        ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
        await page.render({ canvasContext: ctx, viewport: vp }).promise;
      } catch {}
    };
    const observer = new IntersectionObserver((entries) => {
      if (entries[0]?.isIntersecting) {
        currentPage = params.pageNum;
        pageInput = String(params.pageNum);
        saveServerPage(params.pageNum);
        renderIfVisible(params.scale);
      }
    }, { rootMargin: '300px 0px', threshold: 0.15 });
    observer.observe(canvas);
    return {
      update(newParams) {
        params = newParams;
        if (lastScale !== 0 && lastScale !== newParams.scale) {
          renderIfVisible(newParams.scale);
        }
      },
      destroy() { observer.disconnect(); }
    };
  }

  function setVisualMode(mode) {
    visualMode = mode;
    persistPrefs();
  }

  async function flattenOutline(items, level = 0) {
    const out = [];
    for (const item of items || []) {
      let pageNum = null;
      try {
        let dest = item.dest;
        if (typeof dest === 'string') {
          dest = await pdfDoc.getDestination(dest);
        }
        if (Array.isArray(dest) && dest[0]) {
          const idx = await pdfDoc.getPageIndex(dest[0]);
          pageNum = idx + 1;
        }
      } catch {}
      out.push({ title: item.title || 'Secção', pageNum, level });
      if (item.items && item.items.length) {
        out.push(...(await flattenOutline(item.items, level + 1)));
      }
    }
    return out;
  }

  async function runSearch() {
    const q = searchQuery.trim().toLowerCase();
    if (!q || !pdfDoc) return;
    searching = true;
    searchResults = [];
    try {
      const hits = [];
      for (let p = 1; p <= totalPages; p++) {
        const page = await pdfDoc.getPage(p);
        const content = await page.getTextContent();
        const text = content.items.map(i => i.str).join(' ');
        const idx = text.toLowerCase().indexOf(q);
        if (idx !== -1) {
          const start = Math.max(0, idx - 45);
          const end = Math.min(text.length, idx + q.length + 75);
          hits.push({
            page: p,
            excerpt: (start > 0 ? '...' : '') + text.slice(start, end) + (end < text.length ? '...' : ''),
          });
          if (hits.length >= 60) break;
        }
      }
      searchResults = hits;
    } catch (e) {
      console.error('Erro na pesquisa PDF:', e);
      toast.error('Falha ao pesquisar neste PDF.');
    } finally {
      searching = false;
    }
  }

  function toggleFullscreen() {
    if (!document.fullscreenElement) {
      document.documentElement.requestFullscreen?.().catch(() => {});
    } else {
      document.exitFullscreen?.().catch(() => {});
    }
  }

  function handleKeydown(e) {
    if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA')) return;
    if (e.key === 'ArrowLeft' || e.key === 'PageUp') {
      e.preventDefault();
      prevPage();
    } else if (e.key === 'ArrowRight' || e.key === 'PageDown' || e.key === ' ') {
      e.preventDefault();
      nextPage();
    } else if (e.key === '+' || e.key === '=') {
      adjustZoom(0.15);
    } else if (e.key === '-') {
      adjustZoom(-0.15);
    } else if (e.key === 'f' || e.key === 'F') {
      toggleFullscreen();
    } else if (e.key === 'd' || e.key === 'D') {
      const order = ['normal', 'sepia', 'dark'];
      setVisualMode(order[(order.indexOf(visualMode) + 1) % order.length]);
    } else if (e.key === 'Escape') {
      sidebarOpen = false;
      settingsOpen = false;
    }
  }

  function onResize() {
    if (fitMode !== 'manual') {
      renderCurrentView();
    }
  }

  onMount(async () => {
    window.addEventListener('keydown', handleKeydown);
    window.addEventListener('resize', onResize);
    window.addEventListener('mouseup', onStageMouseUp);
    isBookCachedOffline(bookId, 'pdf').then(v => { offlineCached = v; });
    fetchAnnotations();

    try {
      let startPage = 1;
      try {
        const bmRes = await fetch(`/ajax/bookmark/${bookId}/pdf`);
        if (bmRes.ok) {
          const bmData = await bmRes.json();
          const raw = (bmData.bookmark || '').replace('page:', '').trim();
          const parsed = parseInt(raw, 10);
          if (!Number.isNaN(parsed) && parsed >= 1) startPage = parsed;
        }
      } catch {}
      if (startPage === 1) {
        const local = parseInt(localStorage.getItem(`cwa_pdf_page_${bookId}`) || '1', 10);
        if (!Number.isNaN(local) && local >= 1) startPage = local;
      }

      const task = pdfjsLib.getDocument({
        url: `/show/${bookId}/pdf/book.pdf`,
        withCredentials: true,
      });
      pdfDoc = await task.promise;
      totalPages = pdfDoc.numPages;
      currentPage = Math.min(startPage, totalPages);
      pageInput = String(currentPage);
      loading = false;

      await renderCurrentView();

      pdfDoc.getOutline().then(async (rawOutline) => {
        if (rawOutline && rawOutline.length) {
          outline = await flattenOutline(rawOutline);
        }
      }).catch(() => {});
    } catch (err) {
      console.error('Erro ao abrir PDF:', err);
      loadError = 'Não foi possível renderizar este PDF no navegador.';
      loading = false;
    }
  });

  onDestroy(() => {
    window.removeEventListener('keydown', handleKeydown);
    window.removeEventListener('resize', onResize);
    window.removeEventListener('mouseup', onStageMouseUp);
    clearTimeout(saveTimer);
    if (pdfDoc) {
      try { pdfDoc.destroy(); } catch {}
    }
  });
</script>

<div class="pdf-shell" class:mode-dark={visualMode === 'dark'} class:mode-sepia={visualMode === 'sepia'}>
  <!-- Top Toolbar -->
  <header class="pdf-topbar">
    <div class="bar-left">
      <button type="button" class="icon-btn" on:click={onClose} title="Voltar à Biblioteca">
        <svg viewBox="0 0 24 24"><path d="M19 12H5M12 19l-7-7 7-7"/></svg>
        <span class="btn-label">Biblioteca</span>
      </button>
      <button type="button" class="icon-btn" class:active={sidebarOpen} on:click={() => { sidebarOpen = !sidebarOpen; settingsOpen = false; }} title="Índice, Páginas e Pesquisa">
        <svg viewBox="0 0 24 24"><path d="M4 6h16M4 12h16M4 18h10"/></svg>
      </button>
    </div>

    <div class="bar-center">
      <div class="book-title">{book?.title || 'Leitor de PDF'}</div>
    </div>

    <div class="bar-right">
      <div class="zoom-group">
        <button type="button" class="icon-btn" on:click={() => adjustZoom(-0.15)} title="Reduzir zoom (-)">−</button>
        <span class="zoom-pct">{Math.round(zoomScale * 100)}%</span>
        <button type="button" class="icon-btn" on:click={() => adjustZoom(0.15)} title="Aumentar zoom (+)">+</button>
      </div>

      <button type="button" class="icon-btn" class:active={settingsOpen} on:click={() => { settingsOpen = !settingsOpen; sidebarOpen = false; }} title="Modo Visual e Disposição">
        <svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>
      </button>

      <button type="button" class="icon-btn" class:active={offlineCached} disabled={offlineBusy} on:click={onToggleOffline} title={offlineCached ? 'Disponível offline (clicar para remover)' : 'Guardar para leitura offline'}>
        <svg viewBox="0 0 24 24"><path d="M12 3v12m0 0l-4-4m4 4l4-4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/></svg>
        <span class="btn-label">{offlineCached ? 'Offline ✓' : 'Offline'}</span>
      </button>

      <a href={`/download/${bookId}/pdf`} class="icon-btn" download title="Descarregar PDF">
        <svg viewBox="0 0 24 24"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3"/></svg>
      </a>

      <button type="button" class="icon-btn" on:click={toggleFullscreen} title="Ecrã Completo (F)">
        <svg viewBox="0 0 24 24"><path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/></svg>
      </button>
    </div>
  </header>

  <!-- Sidebar Drawer -->
  {#if sidebarOpen}
    <aside class="pdf-drawer">
      <div class="drawer-tabs">
        <button type="button" class:active={sidebarTab === 'outline'} on:click={() => sidebarTab = 'outline'}>Índice</button>
        <button type="button" class:active={sidebarTab === 'pages'} on:click={() => sidebarTab = 'pages'}>Miniaturas</button>
        <button type="button" class:active={sidebarTab === 'notes'} on:click={() => sidebarTab = 'notes'}>Notas ({annotations.length})</button>
        <button type="button" class:active={sidebarTab === 'search'} on:click={() => sidebarTab = 'search'}>Pesquisa</button>
      </div>

      <div class="drawer-body">
        {#if sidebarTab === 'outline'}
          {#if outline.length === 0}
            <p class="empty-hint">Este PDF não possui índice embutido.</p>
          {:else}
            <ul class="toc-list">
              {#each outline as item}
                <li>
                  <button
                    type="button"
                    class="toc-item"
                    class:current={item.pageNum === currentPage}
                    style="padding-left: {14 + item.level * 14}px;"
                    on:click={() => { if (item.pageNum) { goToPage(item.pageNum); if (window.innerWidth < 900) sidebarOpen = false; } }}
                  >
                    <span>{item.title}</span>
                    {#if item.pageNum}<span class="toc-pg">{item.pageNum}</span>{/if}
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        {:else if sidebarTab === 'pages'}
          <div class="thumb-grid">
            {#each Array.from({ length: totalPages }, (_, i) => i + 1) as p}
              <button
                type="button"
                class="thumb-card"
                class:active={p === currentPage || (twoPage && p === currentPage + 1)}
                on:click={() => { goToPage(p); if (window.innerWidth < 900) sidebarOpen = false; }}
              >
                <canvas class="thumb-canvas" use:lazyThumb={p}></canvas>
                <span class="thumb-num">{p}</span>
              </button>
            {/each}
          </div>
        {:else if sidebarTab === 'notes'}
          {#if annotations.length === 0}
            <p class="empty-hint">Seleciona texto em qualquer página do PDF para guardar uma nota.</p>
          {:else}
            <div style="padding: 0 12px 8px; display:flex; flex-direction:column; gap:8px;">
              <input
                type="search"
                bind:value={noteSearch}
                placeholder="Filtrar notas..."
                style="width:100%; padding:6px 10px; border-radius:6px; border:1px solid rgba(255,255,255,0.12); background:transparent; color:inherit; font-size:12px;"
              />
              <div style="display:flex; justify-content:flex-end; gap:6px;">
                <button type="button" class="pdf-export-btn" on:click={() => exportAnnotationsMarkdown(book?.title, 'pdf', annotations)}>
                  Exportar .md
                </button>
                <button type="button" class="pdf-export-btn" on:click={() => exportAnnotationsJSON(book?.title, 'pdf', annotations)}>
                  Exportar .json
                </button>
              </div>
            </div>
            <div class="search-results">
              {#each annotations.filter(a => !noteSearch.trim() || (a.text + ' ' + (a.note || '')).toLowerCase().includes(noteSearch.toLowerCase())) as ann}
                <div class="search-hit" style="display:flex; align-items:flex-start; gap:8px;">
                  <div style="flex:1; min-width:0;">
                    <button type="button" style="width:100%; background:transparent; border:none; color:inherit; text-align:left; cursor:pointer; padding:0;" on:click={() => { const p = parseInt((ann.location || '').replace('page:', ''), 10); if (p) goToPage(p); }}>
                      <div class="hit-chap">Página {(ann.location || '').replace('page:', '')}</div>
                      <div class="hit-excerpt" style="font-style:italic;">"{ann.text}"</div>
                      {#if ann.note && editingAnnId !== ann.id}<div class="hit-excerpt" style="color:#d97706; margin-top:4px;">{ann.note}</div>{/if}
                    </button>
                    {#if editingAnnId === ann.id}
                      <div style="margin-top:6px; display:flex; gap:4px;">
                        <input type="text" bind:value={editingNoteText} placeholder="Editar nota..." style="flex:1; padding:4px 8px; border-radius:4px; border:1px solid rgba(255,255,255,0.15); background:transparent; color:inherit; font-size:12px;" />
                        <button type="button" class="pdf-export-btn" on:click={() => updateAnnotation(ann)}>Guardar</button>
                      </div>
                    {/if}
                  </div>
                  <div style="display:flex; flex-direction:column; gap:2px;">
                    <button type="button" style="background:transparent; border:none; color:#94a3b8; cursor:pointer; font-size:13px;" title="Editar nota" on:click={() => { editingAnnId = ann.id; editingNoteText = ann.note || ''; }}>✎</button>
                    <button type="button" style="background:transparent; border:none; color:#94a3b8; cursor:pointer; font-size:16px;" title="Remover" on:click={() => deleteAnnotation(ann)}>×</button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {:else if sidebarTab === 'search'}
          <form class="search-form" on:submit|preventDefault={runSearch}>
            <input type="search" bind:value={searchQuery} placeholder="Pesquisar no PDF..." />
            <button type="submit" disabled={searching}>{searching ? '...' : 'Ir'}</button>
          </form>
          {#if searching}
            <p class="empty-hint">A extrair texto das páginas...</p>
          {:else if searchResults.length > 0}
            <div class="search-results">
              {#each searchResults as hit}
                <button type="button" class="search-hit" on:click={() => { goToPage(hit.page); if (window.innerWidth < 900) sidebarOpen = false; }}>
                  <div class="hit-chap">Página {hit.page}</div>
                  <div class="hit-excerpt">{hit.excerpt}</div>
                </button>
              {/each}
            </div>
          {:else if searchQuery.trim()}
            <p class="empty-hint">Sem resultados ou pressiona Enter.</p>
          {/if}
        {/if}
      </div>
    </aside>
  {/if}

  <!-- Visual & Layout Popover -->
  {#if settingsOpen}
    <div class="settings-popover">
      <div class="setting-group">
        <div class="setting-label">Modo Visual (Atalho: D)</div>
        <div class="stepper-row">
          <button type="button" class:active={visualMode === 'normal'} on:click={() => setVisualMode('normal')}>Original</button>
          <button type="button" class:active={visualMode === 'sepia'} on:click={() => setVisualMode('sepia')}>Sépia</button>
          <button type="button" class:active={visualMode === 'dark'} on:click={() => setVisualMode('dark')}>Noturno</button>
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Ajuste ao Ecrã</div>
        <div class="stepper-row">
          <button type="button" class:active={fitMode === 'fit-width'} on:click={() => setFit('fit-width')}>Largura</button>
          <button type="button" class:active={fitMode === 'fit-page'} on:click={() => setFit('fit-page')}>Página</button>
          <button type="button" class:active={fitMode === 'manual'} on:click={() => setFit('manual')}>Manual</button>
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Disposição</div>
        <div class="stepper-row">
          <button type="button" class:active={!twoPage && !continuousScroll} on:click={() => { setContinuousScroll(false); if (twoPage) toggleTwoPage(); }}>1 Página</button>
          <button type="button" class:active={twoPage && !continuousScroll} on:click={() => { if (!twoPage) toggleTwoPage(); }}>2 Páginas</button>
          <button type="button" class:active={continuousScroll} on:click={() => setContinuousScroll(true)}>Contínuo</button>
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Margens</div>
        <div class="stepper-row">
          <button type="button" class:active={!autoCrop} on:click={() => { autoCrop = false; persistPrefs(); renderCurrentView(); }}>Originais</button>
          <button type="button" class:active={autoCrop} on:click={() => { autoCrop = true; persistPrefs(); renderCurrentView(); }}>Recortar Margens</button>
        </div>
      </div>
    </div>
  {/if}

  <!-- Canvas Stage -->
  <main
    class="pdf-stage"
    bind:this={stageEl}
    on:touchstart={(e) => { touchStartX = e?.changedTouches?.[0]?.screenX || 0; }}
    on:touchend={(e) => {
      if (!touchStartX || continuousScroll) return;
      const dx = (e?.changedTouches?.[0]?.screenX || 0) - touchStartX;
      touchStartX = 0;
      if (Math.abs(dx) > 55) {
        if (dx < 0) nextPage();
        else prevPage();
      }
    }}
  >
    {#if loading}
      <div class="center-state">
        <div class="spinner"></div>
        <p>A carregar PDF...</p>
      </div>
    {:else if loadError}
      <div class="center-state">
        <p>{loadError}</p>
        <div style="display:flex; gap:10px; margin-top:12px;">
          <a href={`/download/${bookId}/pdf`} class="fallback-btn" download>Descarregar PDF</a>
          <a href={`/read/${bookId}/pdf?classic=1`} class="fallback-btn">Abrir no Browser</a>
        </div>
      </div>
    {:else if continuousScroll}
      <div class="canvas-continuous" class:visual-dark={visualMode === 'dark'} class:visual-sepia={visualMode === 'sepia'}>
        {#each Array.from({ length: totalPages }, (_, i) => i + 1) as p (p)}
          <div class="page-wrap">
            <canvas class="pdf-canvas" use:lazyFullPage={{ pageNum: p, scale: zoomScale }}></canvas>
          </div>
        {/each}
      </div>
    {:else}
      <div class="canvas-spread" class:visual-dark={visualMode === 'dark'} class:visual-sepia={visualMode === 'sepia'}>
        <div class="page-wrap">
          <canvas bind:this={canvasLeft} class="pdf-canvas"></canvas>
          <div bind:this={textLeftEl} class="pdf-text-layer"></div>
        </div>
        {#if twoPage && currentPage + 1 <= totalPages}
          <div class="page-wrap">
            <canvas bind:this={canvasRight} class="pdf-canvas"></canvas>
            <div bind:this={textRightEl} class="pdf-text-layer"></div>
          </div>
        {/if}
      </div>
    {/if}

    {#if pendingSelection}
      <div class="pdf-selection-bar">
        <div class="sel-quote">"{pendingSelection.text.slice(0, 90)}{pendingSelection.text.length > 90 ? '...' : ''}"</div>
        <div style="display:flex; gap:8px;">
          <input type="text" class="sel-note-input" bind:value={pendingNote} placeholder="Nota na página {pendingSelection.page}..." />
          <button type="button" class="sel-save" on:click={savePdfNote}>Guardar</button>
          <button type="button" class="sel-cancel" on:click={() => { pendingSelection = null; pendingNote = ''; }}>×</button>
        </div>
      </div>
    {/if}
  </main>

  <!-- Bottom Navigation & Progress Bar -->
  <footer class="pdf-bottombar">
    <button type="button" class="icon-btn" on:click={prevPage} disabled={currentPage <= 1}>‹ Anterior</button>

    <div class="page-jump">
      <input
        type="number"
        min="1"
        max={totalPages || 1}
        bind:value={pageInput}
        on:change={() => goToPage(Number(pageInput))}
      />
      <span>/ {totalPages}</span>
    </div>

    <input
      type="range"
      min="1"
      max={totalPages || 1}
      value={currentPage}
      on:input={(e) => goToPage(Number(e.target.value))}
      class="progress-slider"
    />

    <button type="button" class="icon-btn" on:click={nextPage} disabled={currentPage >= totalPages}>Seguinte ›</button>
  </footer>
</div>

<style>
  .pdf-shell {
    position: fixed;
    inset: 0;
    z-index: 2000;
    display: flex;
    flex-direction: column;
    background: #11100f;
    color: #ede9e0;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  }

  .pdf-shell.mode-dark { background: #0b0a09; }
  .pdf-shell.mode-sepia { background: #292218; }

  .pdf-topbar, .pdf-bottombar {
    height: 50px;
    background: #191816;
    border-bottom: 1px solid rgba(237, 233, 224, 0.09);
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 14px;
    flex-shrink: 0;
    z-index: 20;
  }

  .pdf-bottombar {
    height: 46px;
    border-bottom: none;
    border-top: 1px solid rgba(255, 255, 255, 0.08);
    gap: 10px;
  }

  .bar-left, .bar-right, .zoom-group {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .bar-center {
    flex: 1;
    min-width: 0;
    text-align: center;
    padding: 0 12px;
  }

  .book-title {
    font-size: 13px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .zoom-pct {
    font-size: 12px;
    font-weight: 600;
    min-width: 42px;
    text-align: center;
    color: #94a3b8;
  }

  .icon-btn {
    background: transparent;
    border: 1px solid transparent;
    color: #e2e8f0;
    border-radius: 8px;
    height: 34px;
    padding: 0 10px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    font-size: 12px;
    font-weight: 500;
    text-decoration: none;
    transition: background 0.15s, border-color 0.15s;
  }

  .icon-btn:hover:not(:disabled), .icon-btn.active {
    background: rgba(255, 255, 255, 0.09);
    border-color: rgba(255, 255, 255, 0.12);
  }

  .icon-btn.active { color: #d97706; }
  .icon-btn:disabled { opacity: 0.35; cursor: default; }

  .icon-btn svg {
    width: 16px;
    height: 16px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .pdf-stage {
    flex: 1;
    overflow: auto;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding: 18px;
    position: relative;
  }

  .canvas-spread {
    display: flex;
    gap: 14px;
    align-items: flex-start;
    justify-content: center;
    margin: auto 0;
  }

  .canvas-continuous {
    display: flex;
    flex-direction: column;
    gap: 16px;
    align-items: center;
    margin: 0 auto;
  }

  .canvas-continuous.visual-dark .pdf-canvas {
    filter: invert(0.91) hue-rotate(180deg) contrast(0.95);
  }

  .canvas-continuous.visual-sepia .pdf-canvas {
    filter: sepia(0.38) brightness(0.94) contrast(0.97);
  }

  .pdf-canvas {
    display: block;
    background: #ffffff;
    border-radius: 4px;
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.45);
  }

  .canvas-spread.visual-dark .pdf-canvas {
    filter: invert(0.91) hue-rotate(180deg) contrast(0.95);
  }

  .canvas-spread.visual-sepia .pdf-canvas {
    filter: sepia(0.38) brightness(0.94) contrast(0.97);
  }

  .pdf-drawer {
    position: absolute;
    top: 50px;
    bottom: 46px;
    left: 0;
    width: 320px;
    max-width: 88vw;
    background: rgba(25, 24, 22, 0.98);
    border-right: 1px solid rgba(255, 255, 255, 0.1);
    backdrop-filter: blur(16px);
    z-index: 25;
    display: flex;
    flex-direction: column;
  }

  .drawer-tabs {
    display: flex;
    border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  }

  .drawer-tabs button {
    flex: 1;
    background: transparent;
    border: none;
    color: #94a3b8;
    padding: 11px 6px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }

  .drawer-tabs button.active {
    color: #d97706;
    border-bottom-color: #d97706;
  }

  .drawer-body {
    flex: 1;
    overflow-y: auto;
    padding: 10px 0;
  }

  .toc-list { list-style: none; margin: 0; padding: 0; }

  .toc-item {
    width: 100%;
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
    text-align: left;
    background: transparent;
    border: none;
    color: #e2e8f0;
    padding: 8px 14px;
    font-size: 13px;
    cursor: pointer;
  }

  .toc-item:hover { background: rgba(255, 255, 255, 0.07); }
  .toc-item.current { color: #d97706; font-weight: 600; }
  .toc-pg { font-size: 11px; opacity: 0.6; flex-shrink: 0; }

  .search-form {
    display: flex;
    gap: 6px;
    padding: 0 12px 10px;
  }

  .search-form input {
    flex: 1;
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid rgba(255, 255, 255, 0.12);
    border-radius: 8px;
    padding: 7px 10px;
    color: #f8fafc;
    font-size: 13px;
  }

  .search-form button {
    background: #d97706;
    color: #fff;
    border: none;
    border-radius: 8px;
    padding: 0 12px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .search-results {
    padding: 0 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .search-hit {
    text-align: left;
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px;
    padding: 8px 10px;
    color: #e2e8f0;
    cursor: pointer;
  }

  .hit-chap { font-size: 11px; font-weight: 600; color: #d97706; margin-bottom: 3px; }
  .hit-excerpt { font-size: 12px; opacity: 0.85; line-height: 1.4; }

  .empty-hint {
    padding: 18px 16px;
    font-size: 13px;
    opacity: 0.65;
    text-align: center;
  }

  .settings-popover {
    position: absolute;
    top: 56px;
    right: 14px;
    width: 280px;
    background: rgba(25, 24, 22, 0.98);
    border: 1px solid rgba(255, 255, 255, 0.12);
    border-radius: 14px;
    padding: 14px;
    backdrop-filter: blur(16px);
    z-index: 30;
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.45);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .setting-label {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: #94a3b8;
    margin-bottom: 6px;
  }

  .stepper-row {
    display: flex;
    gap: 6px;
  }

  .stepper-row button {
    flex: 1;
    background: rgba(255, 255, 255, 0.06);
    border: 1px solid rgba(255, 255, 255, 0.1);
    color: #e2e8f0;
    border-radius: 8px;
    padding: 7px 8px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
  }

  .stepper-row button.active {
    border-color: #d97706;
    color: #d97706;
    background: rgba(217, 119, 6, 0.14);
  }

  .page-jump {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
  }

  .page-jump input {
    width: 54px;
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid rgba(255, 255, 255, 0.14);
    border-radius: 6px;
    color: #f8fafc;
    padding: 4px 6px;
    text-align: center;
    font-size: 12px;
  }

  .progress-slider {
    flex: 1;
    accent-color: #d97706;
    cursor: pointer;
  }

  .center-state {
    margin: auto;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
  }

  .spinner {
    width: 32px;
    height: 32px;
    border: 3px solid rgba(255, 255, 255, 0.15);
    border-top-color: #d97706;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  .fallback-btn {
    padding: 8px 14px;
    border-radius: 8px;
    background: #d97706;
    color: #fff;
    text-decoration: none;
    font-size: 13px;
    font-weight: 600;
  }

  @keyframes spin { to { transform: rotate(360deg); } }

  .page-wrap {
    position: relative;
    display: inline-block;
  }

  .pdf-text-layer {
    position: absolute;
    inset: 0;
    overflow: hidden;
    line-height: 1;
    text-align: initial;
    user-select: text;
    -webkit-user-select: text;
  }

  .pdf-text-layer :global(span),
  .pdf-text-layer :global(br) {
    color: transparent;
    position: absolute;
    white-space: pre;
    cursor: text;
    transform-origin: 0% 0%;
  }

  .pdf-text-layer :global(::selection) {
    background: rgba(217, 119, 6, 0.35);
  }

  .thumb-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 10px;
    padding: 8px 12px;
  }

  .thumb-card {
    background: rgba(255, 255, 255, 0.04);
    border: 2px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px;
    padding: 6px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    color: #e2e8f0;
  }

  .thumb-card.active {
    border-color: #d97706;
    background: rgba(217, 119, 6, 0.14);
  }

  .thumb-canvas {
    max-width: 100%;
    height: auto;
    background: #fff;
    border-radius: 3px;
  }

  .thumb-num { font-size: 11px; font-weight: 600; }

  .pdf-selection-bar {
    position: fixed;
    bottom: 58px;
    left: 50%;
    transform: translateX(-50%);
    width: min(440px, calc(100vw - 32px));
    background: rgba(25, 24, 22, 0.98);
    border: 1px solid rgba(255, 255, 255, 0.14);
    border-radius: 12px;
    padding: 10px 12px;
    backdrop-filter: blur(16px);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.45);
    z-index: 35;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .sel-quote { font-size: 12px; font-style: italic; color: #cbd5e1; }
  .sel-note-input {
    flex: 1;
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid rgba(255, 255, 255, 0.14);
    border-radius: 8px;
    padding: 6px 10px;
    color: #f8fafc;
    font-size: 12px;
  }
  .sel-save {
    background: #d97706;
    color: #fff;
    border: none;
    border-radius: 8px;
    padding: 0 12px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .sel-cancel {
    background: transparent;
    border: 1px solid rgba(255, 255, 255, 0.15);
    color: #cbd5e1;
    border-radius: 8px;
    padding: 0 10px;
    font-size: 14px;
    cursor: pointer;
  }

  .pdf-export-btn {
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid rgba(255, 255, 255, 0.14);
    color: #ede9e0;
    border-radius: 6px;
    padding: 5px 10px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  @media (max-width: 640px) {
    .btn-label, .zoom-pct { display: none; }
    .pdf-stage { padding: 10px; }
  }
</style>
