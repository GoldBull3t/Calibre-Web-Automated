<script>
  // @ts-nocheck
  import { onMount, onDestroy } from 'svelte';
  import ePub from 'epubjs';
  import { toast } from './toast.js';
  import { isBookCachedOffline, toggleBookOfflineCache } from './offlineBooks.js';
  import { exportAnnotationsMarkdown, exportAnnotationsJSON } from './exportNotes.js';

  const HL_COLORS = {
    yellow: '#facc15',
    green:  '#4ade80',
    blue:   '#38bdf8',
    pink:   '#f472b6',
  };

  export let bookId;
  export let book = null;
  export let format = 'epub';
  export let onClose = () => { window.location.href = '/'; };

  const THEMES = {
    light:  { name: 'Claro',   bg: '#ffffff', fg: '#1c1917', uiBg: 'rgba(255,255,255,0.96)', uiBorder: '#e7e5e4', accent: '#b45309' },
    sepia:  { name: 'Sépia',   bg: '#f4ecd8', fg: '#433422', uiBg: 'rgba(244,236,216,0.96)', uiBorder: '#dfd3b8', accent: '#9a5b13' },
    slate:  { name: 'Ardósia', bg: '#1e1d1b', fg: '#ede9e0', uiBg: 'rgba(30,29,27,0.96)',   uiBorder: 'rgba(237,233,224,0.1)', accent: '#d97706' },
    dark:   { name: 'Noturno', bg: '#11100f', fg: '#ede9e0', uiBg: 'rgba(25,24,22,0.96)',   uiBorder: 'rgba(237,233,224,0.09)', accent: '#d97706' },
    amoled: { name: 'AMOLED',  bg: '#000000', fg: '#e5e7eb', uiBg: 'rgba(8,8,8,0.96)',      uiBorder: 'rgba(255,255,255,0.12)', accent: '#f59e0b' },
  };

  const FONTS = [
    { id: 'serif', label: 'Serif (Georgia)', css: 'Georgia, "Times New Roman", serif' },
    { id: 'sans',  label: 'Sans (Sistema)',  css: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif' },
    { id: 'human', label: 'Legível (Verdana)', css: 'Verdana, Geneva, sans-serif' },
    { id: 'dyslexic', label: 'OpenDyslexic / Alta Legibilidade', css: '"OpenDyslexic", "Comic Sans MS", Verdana, sans-serif' },
    { id: 'mono',  label: 'Monoespaço',     css: '"SFMono-Regular", Consolas, monospace' },
  ];

  function loadPrefs() {
    try {
      const raw = localStorage.getItem('cwa_epub_prefs');
      if (raw) return JSON.parse(raw);
    } catch {}
    return {};
  }

  const savedPrefs = loadPrefs();
  let readerTheme = savedPrefs.theme || 'dark';
  let fontSize = savedPrefs.fontSize || 110;
  let lineHeight = savedPrefs.lineHeight || 1.65;
  let fontFamily = savedPrefs.fontFamily || 'serif';
  let flowMode = savedPrefs.flowMode || 'paginated'; // 'paginated' | 'scrolled'
  let spreadMode = savedPrefs.spreadMode || 'auto';    // 'auto' | 'none'
  let marginSize = savedPrefs.marginSize || 'normal';  // 'compact' | 'normal' | 'wide'
  let textAlign = savedPrefs.textAlign || 'justify';   // 'justify' | 'left'

  let viewerEl;
  let epubBook = null;
  let rendition = null;
  let loading = true;
  let loadError = '';
  let locationsReady = false;

  let toc = [];
  let currentChapter = '';
  let currentCfi = '';
  let progressPct = 0;
  let atStart = true;
  let atEnd = false;

  let chromeVisible = true;
  let sidebarOpen = false;
  let sidebarTab = 'toc'; // 'toc' | 'bookmarks' | 'search'
  let settingsOpen = false;

  let searchQuery = '';
  let searching = false;
  let searchResults = [];

  let userBookmarks = [];
  let annotations = [];
  let pendingSelection = null; // { cfiRange, text }
  let pendingNote = '';
  let offlineCached = false;
  let offlineBusy = false;
  let markedReadPrompted = false;
  let ttsPlaying = false;
  let dictResult = '';
  let dictLoading = false;
  let touchStartX = 0;
  let autoScroll = false;
  let autoScrollTimer = null;
  let saveTimer = null;

  $: activeTheme = THEMES[readerTheme] || THEMES.dark;

  function persistPrefs() {
    try {
      localStorage.setItem('cwa_epub_prefs', JSON.stringify({
        theme: readerTheme,
        fontSize,
        lineHeight,
        fontFamily,
        flowMode,
        spreadMode,
        marginSize,
        textAlign,
      }));
    } catch {}
  }

  function loadLocalBookmarks() {
    try {
      const raw = localStorage.getItem(`cwa_epub_marks_${bookId}`);
      userBookmarks = raw ? JSON.parse(raw) : [];
    } catch {
      userBookmarks = [];
    }
  }

  function saveLocalBookmarks() {
    try {
      localStorage.setItem(`cwa_epub_marks_${bookId}`, JSON.stringify(userBookmarks));
    } catch {}
  }

  function addCurrentBookmark() {
    if (!currentCfi) return;
    const exists = userBookmarks.some(b => b.cfi === currentCfi);
    if (exists) {
      userBookmarks = userBookmarks.filter(b => b.cfi !== currentCfi);
      saveLocalBookmarks();
      toast.info('Marcador removido.');
      return;
    }
    userBookmarks = [
      {
        cfi: currentCfi,
        label: currentChapter || `Posição ${progressPct}%`,
        pct: progressPct,
        createdAt: new Date().toLocaleString('pt-PT', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
      },
      ...userBookmarks
    ];
    saveLocalBookmarks();
    toast.success('Marcador guardado!');
  }

  function removeBookmark(cfi) {
    userBookmarks = userBookmarks.filter(b => b.cfi !== cfi);
    saveLocalBookmarks();
  }

  async function fetchAnnotations() {
    try {
      const res = await fetch(`/api/books/${bookId}/annotations?format=${format}`);
      if (res.ok) {
        const data = await res.json();
        annotations = data.annotations || [];
        applyAllHighlights();
      }
    } catch {}
  }

  function applyHighlightToRendition(ann) {
    if (!rendition || !ann?.location) return;
    try {
      const fill = HL_COLORS[ann.color] || HL_COLORS.yellow;
      rendition.annotations.highlight(
        ann.location,
        { id: ann.id },
        () => {
          sidebarOpen = true;
          sidebarTab = 'notes';
        },
        'cwa-hl',
        { fill, 'fill-opacity': '0.32', 'mix-blend-mode': 'multiply' }
      );
    } catch {}
  }

  function applyAllHighlights() {
    if (!rendition) return;
    for (const ann of annotations) {
      applyHighlightToRendition(ann);
    }
  }

  async function saveHighlight(color = 'yellow') {
    if (!pendingSelection) return;
    const { cfiRange, text } = pendingSelection;
    try {
      const res = await fetch(`/api/books/${bookId}/annotations`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          format,
          location: cfiRange,
          text,
          note: pendingNote.trim(),
          color,
        }),
      });
      if (res.ok) {
        const data = await res.json();
        if (data.annotation) {
          annotations = [data.annotation, ...annotations];
          applyHighlightToRendition(data.annotation);
        }
        toast.success(pendingNote.trim() ? 'Nota guardada!' : 'Sublinhado guardado!');
      } else {
        toast.error('Inicia sessão para guardar sublinhados na nuvem.');
      }
    } catch {
      toast.error('Erro ao guardar anotação.');
    } finally {
      pendingSelection = null;
      pendingNote = '';
    }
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

  async function deleteAnnotation(ann) {
    try {
      const res = await fetch(`/api/books/${bookId}/annotations/${ann.id}`, { method: 'DELETE' });
      if (res.ok) {
        try { rendition?.annotations.remove(ann.location, 'highlight'); } catch {}
        annotations = annotations.filter(a => a.id !== ann.id);
        toast.info('Anotação removida.');
      }
    } catch {}
  }

  async function onToggleOffline() {
    if (offlineBusy) return;
    offlineBusy = true;
    try {
      offlineCached = await toggleBookOfflineCache(bookId, format);
      toast.success(offlineCached ? 'Livro guardado para leitura offline!' : 'Removido da cache offline.');
    } catch (e) {
      toast.error(e.message || 'Erro ao gerir cache offline.');
    } finally {
      offlineBusy = false;
    }
  }

  function stopTTS() {
    ttsPlaying = false;
    if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
      window.speechSynthesis.cancel();
    }
  }

  function toggleTTS() {
    if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
      toast.error('Leitura em voz alta não suportada neste navegador.');
      return;
    }
    if (ttsPlaying) {
      stopTTS();
      return;
    }
    try {
      const contents = rendition?.getContents?.() || [];
      const text = contents.map(c => c.document?.body?.innerText || '').join(' ').trim();
      if (!text) {
        toast.info('Sem texto visível nesta página.');
        return;
      }
      window.speechSynthesis.cancel();
      const utter = new SpeechSynthesisUtterance(text.slice(0, 4000));
      utter.lang = book?.languages?.[0] || 'pt-PT';
      utter.onend = () => {
        if (ttsPlaying && !atEnd) {
          nextPage();
          setTimeout(() => { if (ttsPlaying) { ttsPlaying = false; toggleTTS(); } }, 500);
        } else {
          ttsPlaying = false;
        }
      };
      utter.onerror = () => { ttsPlaying = false; };
      ttsPlaying = true;
      window.speechSynthesis.speak(utter);
    } catch {
      ttsPlaying = false;
    }
  }

  async function lookupWord(word) {
    const clean = (word || '').replace(/[^\p{L}-]/gu, '').trim();
    if (!clean) return;
    dictLoading = true;
    dictResult = '';
    try {
      const res = await fetch(`https://api.dictionaryapi.dev/api/v2/entries/en/${encodeURIComponent(clean)}`);
      if (res.ok) {
        const data = await res.json();
        const def = data?.[0]?.meanings?.[0]?.definitions?.[0]?.definition;
        dictResult = def ? `${clean}: ${def}` : `Sem definição encontrada para "${clean}".`;
      } else {
        dictResult = `Sem definição encontrada para "${clean}".`;
      }
    } catch {
      dictResult = 'Dicionário indisponível offline.';
    } finally {
      dictLoading = false;
    }
  }

  function applyTypography() {
    if (!rendition) return;
    const t = THEMES[readerTheme] || THEMES.dark;
    const f = FONTS.find(x => x.id === fontFamily) || FONTS[0];

    const padX = marginSize === 'compact' ? '2%' : marginSize === 'wide' ? '12%' : '6%';

    rendition.themes.default({
      'html, body': {
        background: `${t.bg} !important`,
        color: `${t.fg} !important`,
        'font-family': `${f.css} !important`,
        'line-height': `${lineHeight} !important`,
        'padding-left': `${padX} !important`,
        'padding-right': `${padX} !important`,
        'box-sizing': 'border-box !important',
      },
      'p, div, span, li, blockquote, dd, dt': {
        color: `${t.fg} !important`,
        'font-family': `${f.css} !important`,
        'line-height': `${lineHeight} !important`,
        'text-align': `${textAlign} !important`,
      },
      'h1, h2, h3, h4, h5, h6': {
        color: `${t.fg} !important`,
      },
      'a, a:link, a:visited': {
        color: `${t.accent} !important`,
      },
      'img, svg': {
        'max-width': '100% !important',
        height: 'auto !important',
      },
      'pre, code, pre *, code *': {
        'font-family': 'ui-monospace, "SFMono-Regular", Consolas, monospace !important',
        'text-align': 'left !important',
      }
    });
    rendition.themes.fontSize(`${fontSize}%`);
    persistPrefs();
  }

  function changeTheme(id) {
    readerTheme = id;
    applyTypography();
  }

  function changeFontSize(delta) {
    fontSize = Math.max(70, Math.min(200, fontSize + delta));
    applyTypography();
  }

  function changeLineHeight(val) {
    lineHeight = val;
    applyTypography();
  }

  function changeFont(id) {
    fontFamily = id;
    applyTypography();
  }

  async function reinitRendition(newFlow = flowMode, newSpread = spreadMode) {
    const cfi = currentCfi;
    flowMode = newFlow;
    spreadMode = newSpread;
    persistPrefs();
    if (rendition) {
      try { rendition.destroy(); } catch {}
      rendition = null;
    }
    if (!epubBook || !viewerEl) return;
    await mountRendition(cfi);
  }

  function flattenToc(items, level = 0) {
    const out = [];
    for (const item of items || []) {
      out.push({ label: (item.label || '').trim(), href: item.href, level });
      if (item.subitems && item.subitems.length) {
        out.push(...flattenToc(item.subitems, level + 1));
      }
    }
    return out;
  }

  function matchChapter(href) {
    if (!href || !toc.length) return '';
    const clean = href.split('#')[0];
    const hit = toc.find(item => item.href && (item.href === href || item.href.split('#')[0] === clean));
    return hit ? hit.label : '';
  }

  function saveServerBookmark(cfi) {
    if (!cfi) return;
    try {
      localStorage.setItem(`cwa_epub_cfi_${bookId}`, cfi);
    } catch {}
    clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      try {
        const body = new URLSearchParams({ bookmark: cfi });
        await fetch(`/ajax/bookmark/${bookId}/${format}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: body.toString(),
        });
        await fetch(`/api/reader/progress/${bookId}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            progress: cfi,
            percentage: Number(progressPct) || 0,
            device: 'Web Reader',
            format,
          }),
        });
      } catch {}
    }, 800);
  }

  async function mountRendition(initialCfi) {
    rendition = epubBook.renderTo(viewerEl, {
      width: '100%',
      height: '100%',
      flow: flowMode === 'scrolled' ? 'scrolled-doc' : 'paginated',
      spread: flowMode === 'scrolled' ? 'none' : spreadMode,
      allowScriptedContent: false,
    });

    applyTypography();
    applyAllHighlights();

    rendition.on('selected', (cfiRange, contents) => {
      try {
        const selText = contents?.window?.getSelection?.()?.toString?.().trim() || '';
        if (cfiRange && selText.length > 0) {
          pendingSelection = { cfiRange, text: selText.slice(0, 600) };
          pendingNote = '';
          dictResult = '';
        }
      } catch {}
    });

    rendition.on('touchstart', (e) => {
      touchStartX = e?.changedTouches?.[0]?.screenX || 0;
    });

    rendition.on('touchend', (e) => {
      if (!touchStartX || flowMode !== 'paginated') return;
      const dx = (e?.changedTouches?.[0]?.screenX || 0) - touchStartX;
      touchStartX = 0;
      if (Math.abs(dx) > 50) {
        if (dx < 0) nextPage();
        else prevPage();
      }
    });

    rendition.on('relocated', (location) => {
      if (!location?.start) return;
      currentCfi = location.start.cfi;
      atStart = !!location.atStart;
      atEnd = !!location.atEnd;
      if (location.start.href) {
        const ch = matchChapter(location.start.href);
        if (ch) currentChapter = ch;
      }
      if (locationsReady && epubBook.locations?.length() > 0) {
        const pct = epubBook.locations.percentageFromCfi(currentCfi);
        if (!Number.isNaN(pct)) {
          progressPct = Math.round(pct * 100);
        }
      } else if (typeof location.start.percentage === 'number') {
        progressPct = Math.round(location.start.percentage * 100);
      }
      if (progressPct >= 98 && !markedReadPrompted && book && !book.read_status) {
        markedReadPrompted = true;
        fetch(`/ajax/toggleread/${bookId}`, { method: 'POST' })
          .then(r => { if (r.ok) { book.read_status = true; toast.success('Livro marcado automaticamente como lido!'); } })
          .catch(() => {});
      }
      saveServerBookmark(currentCfi);
    });

    rendition.on('click', (e) => {
      // Ignorar cliques em links ou seleção de texto
      const sel = window.getSelection?.();
      if (sel && sel.toString().length > 0) return;
      if (e?.target?.tagName === 'A') return;
      if (sidebarOpen || settingsOpen) {
        sidebarOpen = false;
        settingsOpen = false;
        return;
      }
      chromeVisible = !chromeVisible;
    });

    rendition.on('keydown', handleKeydown);

    if (initialCfi) {
      await rendition.display(initialCfi).catch(() => rendition.display());
    } else {
      await rendition.display();
    }
  }

  function prevPage() {
    if (rendition) rendition.prev();
  }

  function nextPage() {
    if (rendition) rendition.next();
  }

  function goToHref(href) {
    if (!rendition || !href) return;
    rendition.display(href);
    if (window.innerWidth < 900) sidebarOpen = false;
  }

  function goToCfi(cfi) {
    if (!rendition || !cfi) return;
    rendition.display(cfi);
    if (window.innerWidth < 900) sidebarOpen = false;
  }

  function onScrub(e) {
    const val = Number(e.target.value);
    if (!epubBook?.locations || !locationsReady) return;
    const cfi = epubBook.locations.cfiFromPercentage(val / 100);
    if (cfi && rendition) rendition.display(cfi);
  }

  async function runSearch() {
    const q = searchQuery.trim();
    if (!q || !epubBook) return;
    searching = true;
    searchResults = [];
    try {
      const results = [];
      for (const item of epubBook.spine.spineItems) {
        await item.load(epubBook.load.bind(epubBook));
        const found = await item.find(q);
        item.unload();
        for (const match of found) {
          results.push({
            cfi: match.cfi,
            excerpt: match.excerpt,
            chapter: matchChapter(item.href) || 'Secção',
          });
          if (results.length >= 60) break;
        }
        if (results.length >= 60) break;
      }
      searchResults = results;
    } catch (e) {
      console.error('Erro na pesquisa EPUB:', e);
      toast.error('Falha ao pesquisar neste EPUB.');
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
    } else if (e.key === 'f' || e.key === 'F') {
      toggleFullscreen();
    } else if (e.key === 'Escape') {
      sidebarOpen = false;
      settingsOpen = false;
    }
  }

  onMount(async () => {
    window.addEventListener('keydown', handleKeydown);
    loadLocalBookmarks();
    isBookCachedOffline(bookId, format).then(v => { offlineCached = v; });
    fetchAnnotations();

    try {
      let initialCfi = '';
      try {
        const bmRes = await fetch(`/ajax/bookmark/${bookId}/${format}`);
        if (bmRes.ok) {
          const bmData = await bmRes.json();
          if (bmData.bookmark && bmData.bookmark.startsWith('epubcfi(')) {
            initialCfi = bmData.bookmark;
          }
        }
      } catch {}
      if (!initialCfi) {
        try {
          const pRes = await fetch(`/api/reader/progress/${bookId}`);
          if (pRes.ok) {
            const pData = await pRes.json();
            if (pData.progress && pData.progress.startsWith('epubcfi(')) {
              initialCfi = pData.progress;
            }
          }
        } catch {}
      }
      if (!initialCfi) {
        initialCfi = localStorage.getItem(`cwa_epub_cfi_${bookId}`) || '';
      }

      const url = `/show/${bookId}/${format}/book.${format}`;
      epubBook = ePub(url);
      await epubBook.ready;

      const nav = await epubBook.loaded.navigation;
      toc = flattenToc(nav?.toc || []);

      await mountRendition(initialCfi);
      loading = false;

      // Gerar mapa de localizações em background para percentagem precisa e scrubber
      epubBook.locations.generate(1024).then(() => {
        locationsReady = true;
        if (currentCfi) {
          const pct = epubBook.locations.percentageFromCfi(currentCfi);
          if (!Number.isNaN(pct)) progressPct = Math.round(pct * 100);
        }
      }).catch(() => {});
    } catch (err) {
      console.error('Erro ao carregar EPUB:', err);
      loadError = 'Não foi possível abrir este ficheiro EPUB no navegador.';
      loading = false;
    }
  });

  function stopAutoScroll() {
    autoScroll = false;
    clearInterval(autoScrollTimer);
    autoScrollTimer = null;
  }

  function toggleAutoScroll() {
    if (autoScroll) {
      stopAutoScroll();
      return;
    }
    autoScroll = true;
    autoScrollTimer = setInterval(() => {
      if (!viewerEl) return;
      viewerEl.scrollBy({ top: 1, behavior: 'auto' });
    }, 35);
  }

  onDestroy(() => {
    stopTTS();
    stopAutoScroll();
    window.removeEventListener('keydown', handleKeydown);
    clearTimeout(saveTimer);
    if (rendition) {
      try { rendition.destroy(); } catch {}
    }
    if (epubBook) {
      try { epubBook.destroy(); } catch {}
    }
  });
</script>

<div
  class="reader-shell"
  style="background: {activeTheme.bg}; color: {activeTheme.fg}; --ui-bg: {activeTheme.uiBg}; --ui-border: {activeTheme.uiBorder}; --ui-accent: {activeTheme.accent}; --ui-fg: {activeTheme.fg};"
>
  <!-- Top Toolbar -->
  <header class="reader-topbar" class:hidden-bar={!chromeVisible && !sidebarOpen && !settingsOpen}>
    <div class="bar-left">
      <button type="button" class="icon-btn" on:click={onClose} title="Voltar à Biblioteca">
        <svg viewBox="0 0 24 24"><path d="M19 12H5M12 19l-7-7 7-7"/></svg>
        <span class="btn-label">Biblioteca</span>
      </button>
      <button type="button" class="icon-btn" class:active={sidebarOpen} on:click={() => { sidebarOpen = !sidebarOpen; settingsOpen = false; }} title="Índice, Marcadores e Pesquisa">
        <svg viewBox="0 0 24 24"><path d="M4 6h16M4 12h16M4 18h10"/></svg>
      </button>
    </div>

    <div class="bar-center">
      <div class="book-title">{book?.title || 'A carregar livro...'}</div>
      {#if currentChapter}
        <div class="chapter-sub">{currentChapter}</div>
      {/if}
    </div>

    <div class="bar-right">
      <button type="button" class="icon-btn" class:active={ttsPlaying} on:click={toggleTTS} title={ttsPlaying ? 'Parar leitura em voz alta' : 'Ouvir página (TTS)'}>
        <svg viewBox="0 0 24 24"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/></svg>
        <span class="btn-label">{ttsPlaying ? 'Parar' : 'Ouvir'}</span>
      </button>
      <button type="button" class="icon-btn" class:active={offlineCached} disabled={offlineBusy} on:click={onToggleOffline} title={offlineCached ? 'Disponível offline (clicar para remover)' : 'Guardar para leitura offline'}>
        <svg viewBox="0 0 24 24"><path d="M12 3v12m0 0l-4-4m4 4l4-4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/></svg>
        <span class="btn-label">{offlineCached ? 'Offline ✓' : 'Offline'}</span>
      </button>
      <button type="button" class="icon-btn" class:active={userBookmarks.some(b => b.cfi === currentCfi)} on:click={addCurrentBookmark} title="Adicionar/Remover Marcador">
        <svg viewBox="0 0 24 24"><path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/></svg>
      </button>
      <button type="button" class="icon-btn" class:active={settingsOpen} on:click={() => { settingsOpen = !settingsOpen; sidebarOpen = false; }} title="Aparência e Tipografia">
        <span style="font-weight:700; font-size:14px;">Aa</span>
      </button>
      <button type="button" class="icon-btn" on:click={toggleFullscreen} title="Ecrã Completo (F)">
        <svg viewBox="0 0 24 24"><path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/></svg>
      </button>
    </div>
  </header>

  <!-- Sidebar Drawer (TOC / Bookmarks / Search) -->
  {#if sidebarOpen}
    <aside class="reader-drawer">
      <div class="drawer-tabs">
        <button type="button" class:active={sidebarTab === 'toc'} on:click={() => sidebarTab = 'toc'}>Índice</button>
        <button type="button" class:active={sidebarTab === 'notes'} on:click={() => sidebarTab = 'notes'}>Notas ({annotations.length})</button>
        <button type="button" class:active={sidebarTab === 'bookmarks'} on:click={() => sidebarTab = 'bookmarks'}>Marc. ({userBookmarks.length})</button>
        <button type="button" class:active={sidebarTab === 'search'} on:click={() => sidebarTab = 'search'}>Pesquisa</button>
      </div>

      <div class="drawer-body">
        {#if sidebarTab === 'toc'}
          {#if toc.length === 0}
            <p class="empty-hint">Sem índice disponível neste EPUB.</p>
          {:else}
            <ul class="toc-list">
              {#each toc as item}
                <li>
                  <button
                    type="button"
                    class="toc-item"
                    class:current={currentChapter && item.label === currentChapter}
                    style="padding-left: {14 + item.level * 14}px;"
                    on:click={() => goToHref(item.href)}
                  >
                    {item.label}
                  </button>
                </li>
              {/each}
            </ul>
          {/if}
        {:else if sidebarTab === 'notes'}
          {#if annotations.length === 0}
            <p class="empty-hint">Seleciona qualquer texto no livro para sublinhar ou adicionar uma nota pessoal.</p>
          {:else}
            <div style="padding: 0 12px 8px; display:flex; flex-direction:column; gap:8px;">
              <input
                type="search"
                bind:value={noteSearch}
                placeholder="Filtrar notas..."
                style="width:100%; padding:6px 10px; border-radius:6px; border:1px solid var(--ui-border); background:transparent; color:inherit; font-size:12px;"
              />
              <div style="display:flex; justify-content:flex-end; gap:6px;">
                <button type="button" class="bm-export-btn" on:click={() => exportAnnotationsMarkdown(book?.title, format, annotations)}>
                  Exportar .md
                </button>
                <button type="button" class="bm-export-btn" on:click={() => exportAnnotationsJSON(book?.title, format, annotations)}>
                  Exportar .json
                </button>
              </div>
            </div>
            <div class="bm-list">
              {#each annotations.filter(a => !noteSearch.trim() || (a.text + ' ' + (a.note || '')).toLowerCase().includes(noteSearch.toLowerCase())) as ann}
                <div class="bm-card" style="border-left: 4px solid {HL_COLORS[ann.color] || HL_COLORS.yellow};">
                  <div style="flex:1; min-width:0;">
                    <button type="button" class="bm-go" on:click={() => goToCfi(ann.location)}>
                      <div class="bm-label" style="font-weight:500; font-style:italic;">"{ann.text}"</div>
                      {#if ann.note && editingAnnId !== ann.id}
                        <div class="bm-meta" style="opacity:0.95; color:var(--ui-accent); margin-top:4px;">{ann.note}</div>
                      {/if}
                    </button>
                    {#if editingAnnId === ann.id}
                      <div style="margin-top:6px; display:flex; gap:4px;">
                        <input
                          type="text"
                          bind:value={editingNoteText}
                          placeholder="Editar nota..."
                          style="flex:1; padding:4px 8px; border-radius:4px; border:1px solid var(--ui-border); background:transparent; color:inherit; font-size:12px;"
                        />
                        <button type="button" class="bm-export-btn" on:click={() => updateAnnotation(ann)}>Guardar</button>
                      </div>
                    {/if}
                  </div>
                  <div style="display:flex; flex-direction:column; gap:2px;">
                    <button type="button" class="bm-del" on:click={() => { editingAnnId = ann.id; editingNoteText = ann.note || ''; }} title="Editar nota">✎</button>
                    <button type="button" class="bm-del" on:click={() => deleteAnnotation(ann)} title="Remover">×</button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        {:else if sidebarTab === 'bookmarks'}
          {#if userBookmarks.length === 0}
            <p class="empty-hint">Ainda sem marcadores. Clica no ícone de marcador no topo para guardar esta página.</p>
          {:else}
            <div class="bm-list">
              {#each userBookmarks as bm}
                <div class="bm-card">
                  <button type="button" class="bm-go" on:click={() => goToCfi(bm.cfi)}>
                    <div class="bm-label">{bm.label}</div>
                    <div class="bm-meta">{bm.pct}% • {bm.createdAt}</div>
                  </button>
                  <button type="button" class="bm-del" on:click={() => removeBookmark(bm.cfi)} title="Remover">×</button>
                </div>
              {/each}
            </div>
          {/if}
        {:else if sidebarTab === 'search'}
          <form class="search-form" on:submit|preventDefault={runSearch}>
            <input type="search" bind:value={searchQuery} placeholder="Pesquisar no livro..." />
            <button type="submit" disabled={searching}>{searching ? '...' : 'Ir'}</button>
          </form>
          {#if searching}
            <p class="empty-hint">A pesquisar nos capítulos...</p>
          {:else if searchResults.length > 0}
            <div class="search-results">
              {#each searchResults as res}
                <button type="button" class="search-hit" on:click={() => goToCfi(res.cfi)}>
                  <div class="hit-chap">{res.chapter}</div>
                  <div class="hit-excerpt">{res.excerpt}</div>
                </button>
              {/each}
            </div>
          {:else if searchQuery.trim() && !searching}
            <p class="empty-hint">Sem resultados ou pressiona Enter para pesquisar.</p>
          {/if}
        {/if}
      </div>
    </aside>
  {/if}

  <!-- Appearance Popover -->
  {#if settingsOpen}
    <div class="settings-popover">
      <div class="setting-group">
        <div class="setting-label">Tema de Leitura</div>
        <div class="theme-pills">
          {#each Object.entries(THEMES) as [id, t]}
            <button
              type="button"
              class="theme-chip"
              class:active={readerTheme === id}
              style="background: {t.bg}; color: {t.fg}; border-color: {readerTheme === id ? t.accent : 'rgba(128,128,128,0.3)'};"
              on:click={() => changeTheme(id)}
            >
              {t.name}
            </button>
          {/each}
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Tamanho do Texto ({fontSize}%)</div>
        <div class="stepper-row">
          <button type="button" on:click={() => changeFontSize(-10)}>A-</button>
          <input type="range" min="70" max="200" step="10" value={fontSize} on:input={(e) => { fontSize = Number(e.target.value); applyTypography(); }} />
          <button type="button" on:click={() => changeFontSize(10)}>A+</button>
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Tipo de Letra</div>
        <div class="font-grid">
          {#each FONTS as f}
            <button type="button" class:active={fontFamily === f.id} on:click={() => changeFont(f.id)}>{f.label}</button>
          {/each}
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Espaçamento entre Linhas ({lineHeight})</div>
        <div class="stepper-row">
          {#each [1.35, 1.55, 1.75, 1.95] as lh}
            <button type="button" class:active={Math.abs(lineHeight - lh) < 0.05} on:click={() => changeLineHeight(lh)}>{lh}</button>
          {/each}
        </div>
      </div>

      <div class="setting-group">
        <div class="setting-label">Disposição</div>
        <div class="stepper-row">
          <button type="button" class:active={flowMode === 'paginated'} on:click={() => reinitRendition('paginated', spreadMode)}>Paginado</button>
          <button type="button" class:active={flowMode === 'scrolled'} on:click={() => reinitRendition('scrolled', 'none')}>Scroll Contínuo</button>
        </div>
        {#if flowMode === 'paginated'}
          <div class="stepper-row" style="margin-top:6px;">
            <button type="button" class:active={spreadMode === 'auto'} on:click={() => reinitRendition('paginated', 'auto')}>Auto (2 pág.)</button>
            <button type="button" class:active={spreadMode === 'none'} on:click={() => reinitRendition('paginated', 'none')}>1 Página</button>
          </div>
        {/if}
      </div>

      <div class="setting-group">
        <div class="setting-label">Margens &amp; Alinhamento</div>
        <div class="stepper-row">
          <button type="button" class:active={marginSize === 'compact'} on:click={() => { marginSize = 'compact'; applyTypography(); }}>Estreita</button>
          <button type="button" class:active={marginSize === 'normal'} on:click={() => { marginSize = 'normal'; applyTypography(); }}>Normal</button>
          <button type="button" class:active={marginSize === 'wide'} on:click={() => { marginSize = 'wide'; applyTypography(); }}>Larga</button>
        </div>
        <div class="stepper-row" style="margin-top:6px;">
          <button type="button" class:active={textAlign === 'justify'} on:click={() => { textAlign = 'justify'; applyTypography(); }}>Justificado</button>
          <button type="button" class:active={textAlign === 'left'} on:click={() => { textAlign = 'left'; applyTypography(); }}>À Esquerda</button>
        </div>
      </div>
    </div>
  {/if}

  <!-- Main Reader Viewport -->
  <main class="reader-stage">
    {#if loading}
      <div class="center-state">
        <div class="spinner"></div>
        <p>A abrir EPUB...</p>
      </div>
    {:else if loadError}
      <div class="center-state">
        <p>{loadError}</p>
        <div style="display:flex; gap:10px; margin-top:12px;">
          <a href={`/download/${bookId}/${format}`} class="fallback-btn" download>Descarregar</a>
          <a href={`/read/${bookId}/${format}?classic=1`} class="fallback-btn">Tentar Leitor Clássico</a>
        </div>
      </div>
    {/if}

    {#if flowMode === 'paginated' && !loading && !loadError}
      <button type="button" class="nav-zone nav-prev" on:click={prevPage} disabled={atStart} aria-label="Página anterior">
        <span>‹</span>
      </button>
    {/if}

    <div class="epub-mount" class:scrolled-mount={flowMode === 'scrolled'} bind:this={viewerEl}></div>

    {#if flowMode === 'paginated' && !loading && !loadError}
      <button type="button" class="nav-zone nav-next" on:click={nextPage} disabled={atEnd} aria-label="Página seguinte">
        <span>›</span>
      </button>
    {/if}

    {#if pendingSelection}
      <div class="selection-bar">
        <div class="sel-quote">"{pendingSelection.text.slice(0, 90)}{pendingSelection.text.length > 90 ? '...' : ''}"</div>
        {#if dictResult}
          <div style="font-size:12px; color:var(--ui-accent); line-height:1.4;">{dictResult}</div>
        {/if}
        <input type="text" class="sel-note-input" bind:value={pendingNote} placeholder="Nota opcional..." />
        <div class="sel-actions">
          {#each Object.entries(HL_COLORS) as [cname, hex]}
            <button type="button" class="swatch-btn" style="background:{hex};" on:click={() => saveHighlight(cname)} title={`Sublinhar (${cname})`}></button>
          {/each}
          {#if pendingSelection.text.split(/\s+/).length <= 2}
            <button type="button" class="sel-cancel" on:click={() => lookupWord(pendingSelection.text)} disabled={dictLoading}>
              {dictLoading ? '...' : 'Definir'}
            </button>
          {/if}
          <button type="button" class="sel-cancel" on:click={() => { pendingSelection = null; pendingNote = ''; dictResult = ''; }}>Cancelar</button>
        </div>
      </div>
    {/if}
  </main>

  <!-- Bottom Progress Bar -->
  <footer class="reader-bottombar" class:hidden-bar={!chromeVisible && !sidebarOpen && !settingsOpen}>
    <span class="pct-label">{progressPct}%</span>
    <input
      type="range"
      min="0"
      max="100"
      value={progressPct}
      disabled={!locationsReady}
      on:change={onScrub}
      class="progress-slider"
      title={locationsReady ? 'Arrastar para saltar no livro' : 'A indexar posições...'}
    />
    {#if flowMode === 'scrolled'}
      <button type="button" class="icon-btn" class:active={autoScroll} on:click={toggleAutoScroll} style="height:28px; font-size:11px;">
        {autoScroll ? 'Pausar Scroll' : 'Auto-Scroll'}
      </button>
    {/if}
    <span class="loc-hint">{locationsReady ? 'Pronto' : 'A indexar...'}</span>
  </footer>
</div>

<style>
  .reader-shell {
    position: fixed;
    inset: 0;
    z-index: 2000;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  }

  .reader-topbar, .reader-bottombar {
    height: 52px;
    background: var(--ui-bg);
    border-bottom: 1px solid var(--ui-border);
    backdrop-filter: blur(14px);
    -webkit-backdrop-filter: blur(14px);
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 14px;
    z-index: 20;
    transition: transform 0.22s ease, opacity 0.22s ease;
    flex-shrink: 0;
  }

  .reader-bottombar {
    height: 44px;
    border-bottom: none;
    border-top: 1px solid var(--ui-border);
    gap: 12px;
  }

  .reader-topbar.hidden-bar {
    position: absolute;
    top: 0;
    left: 0;
    right: 0;
    transform: translateY(-100%);
    opacity: 0;
    pointer-events: none;
  }

  .reader-bottombar.hidden-bar {
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    transform: translateY(100%);
    opacity: 0;
    pointer-events: none;
  }

  .bar-left, .bar-right {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .bar-center {
    text-align: center;
    min-width: 0;
    padding: 0 12px;
    flex: 1;
  }

  .book-title {
    font-size: 13px;
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chapter-sub {
    font-size: 11px;
    opacity: 0.7;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .icon-btn {
    background: transparent;
    border: 1px solid transparent;
    color: var(--ui-fg);
    border-radius: 8px;
    height: 34px;
    padding: 0 10px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    font-size: 12px;
    font-weight: 500;
    transition: background 0.15s, border-color 0.15s, color 0.15s;
  }

  .icon-btn:hover, .icon-btn.active {
    background: rgba(128, 128, 128, 0.16);
    border-color: var(--ui-border);
  }

  .icon-btn.active {
    color: var(--ui-accent);
  }

  .icon-btn svg {
    width: 17px;
    height: 17px;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .reader-stage {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: stretch;
  }

  .epub-mount {
    flex: 1;
    width: 100%;
    height: 100%;
    padding: 12px 44px;
    box-sizing: border-box;
    overflow: hidden;
  }

  .epub-mount.scrolled-mount {
    overflow-y: auto;
    padding: 12px 16px;
  }

  .nav-zone {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 44px;
    background: transparent;
    border: none;
    color: var(--ui-fg);
    opacity: 0.35;
    font-size: 32px;
    cursor: pointer;
    z-index: 10;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: opacity 0.15s, background 0.15s;
  }

  .nav-zone:hover:not(:disabled) {
    opacity: 0.95;
    background: rgba(128, 128, 128, 0.08);
  }

  .nav-zone:disabled {
    opacity: 0.1;
    cursor: default;
  }

  .nav-prev { left: 0; }
  .nav-next { right: 0; }

  .reader-drawer {
    position: absolute;
    top: 52px;
    bottom: 44px;
    left: 0;
    width: 320px;
    max-width: 88vw;
    background: var(--ui-bg);
    border-right: 1px solid var(--ui-border);
    backdrop-filter: blur(18px);
    z-index: 25;
    display: flex;
    flex-direction: column;
    box-shadow: 8px 0 24px rgba(0, 0, 0, 0.25);
  }

  .drawer-tabs {
    display: flex;
    border-bottom: 1px solid var(--ui-border);
  }

  .drawer-tabs button {
    flex: 1;
    background: transparent;
    border: none;
    color: var(--ui-fg);
    opacity: 0.7;
    padding: 11px 6px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    border-bottom: 2px solid transparent;
  }

  .drawer-tabs button.active {
    opacity: 1;
    color: var(--ui-accent);
    border-bottom-color: var(--ui-accent);
  }

  .drawer-body {
    flex: 1;
    overflow-y: auto;
    padding: 10px 0;
  }

  .toc-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .toc-item {
    width: 100%;
    text-align: left;
    background: transparent;
    border: none;
    color: var(--ui-fg);
    padding: 9px 14px;
    font-size: 13px;
    cursor: pointer;
    line-height: 1.35;
  }

  .toc-item:hover {
    background: rgba(128, 128, 128, 0.12);
  }

  .toc-item.current {
    color: var(--ui-accent);
    font-weight: 600;
    background: rgba(217, 119, 6, 0.12);
  }

  .bm-list, .search-results {
    padding: 0 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .bm-card {
    display: flex;
    align-items: center;
    border: 1px solid var(--ui-border);
    border-radius: 8px;
    overflow: hidden;
  }

  .bm-go {
    flex: 1;
    text-align: left;
    background: transparent;
    border: none;
    color: var(--ui-fg);
    padding: 8px 10px;
    cursor: pointer;
  }

  .bm-label { font-size: 13px; font-weight: 600; }
  .bm-meta { font-size: 11px; opacity: 0.65; margin-top: 2px; }

  .bm-del {
    background: transparent;
    border: none;
    color: var(--ui-fg);
    opacity: 0.6;
    padding: 8px 12px;
    font-size: 16px;
    cursor: pointer;
  }

  .bm-export-btn {
    background: rgba(128, 128, 128, 0.14);
    border: 1px solid var(--ui-border);
    color: var(--ui-fg);
    border-radius: 6px;
    padding: 5px 10px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }

  .search-form {
    display: flex;
    gap: 6px;
    padding: 0 12px 10px;
  }

  .search-form input {
    flex: 1;
    background: rgba(128, 128, 128, 0.12);
    border: 1px solid var(--ui-border);
    border-radius: 8px;
    padding: 7px 10px;
    color: var(--ui-fg);
    font-size: 13px;
  }

  .search-form button {
    background: var(--ui-accent);
    color: #fff;
    border: none;
    border-radius: 8px;
    padding: 0 12px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .search-hit {
    text-align: left;
    background: rgba(128, 128, 128, 0.07);
    border: 1px solid var(--ui-border);
    border-radius: 8px;
    padding: 8px 10px;
    color: var(--ui-fg);
    cursor: pointer;
  }

  .hit-chap { font-size: 11px; font-weight: 600; color: var(--ui-accent); margin-bottom: 3px; }
  .hit-excerpt { font-size: 12px; opacity: 0.85; line-height: 1.4; }

  .empty-hint {
    padding: 18px 16px;
    font-size: 13px;
    opacity: 0.65;
    text-align: center;
    line-height: 1.45;
  }

  .settings-popover {
    position: absolute;
    top: 58px;
    right: 14px;
    width: 300px;
    max-width: calc(100vw - 28px);
    background: var(--ui-bg);
    border: 1px solid var(--ui-border);
    border-radius: 14px;
    padding: 14px;
    backdrop-filter: blur(18px);
    z-index: 30;
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.3);
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .setting-label {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    opacity: 0.7;
    margin-bottom: 6px;
  }

  .theme-pills, .font-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 6px;
  }

  .theme-chip {
    border: 2px solid;
    border-radius: 8px;
    padding: 7px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .stepper-row {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .stepper-row button, .font-grid button {
    flex: 1;
    background: rgba(128, 128, 128, 0.12);
    border: 1px solid var(--ui-border);
    color: var(--ui-fg);
    border-radius: 8px;
    padding: 6px 8px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
  }

  .stepper-row button.active, .font-grid button.active {
    border-color: var(--ui-accent);
    color: var(--ui-accent);
    background: rgba(217, 119, 6, 0.14);
  }

  .stepper-row input[type="range"] {
    flex: 2;
    accent-color: var(--ui-accent);
  }

  .pct-label { font-size: 12px; font-weight: 600; min-width: 38px; }
  .loc-hint { font-size: 11px; opacity: 0.65; min-width: 72px; text-align: right; }
  .progress-slider { flex: 1; accent-color: var(--ui-accent); cursor: pointer; }

  .center-state {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    z-index: 15;
  }

  .spinner {
    width: 32px;
    height: 32px;
    border: 3px solid rgba(128, 128, 128, 0.25);
    border-top-color: var(--ui-accent);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  .fallback-btn {
    padding: 8px 14px;
    border-radius: 8px;
    background: var(--ui-accent);
    color: #fff;
    text-decoration: none;
    font-size: 13px;
    font-weight: 600;
  }

  @keyframes spin { to { transform: rotate(360deg); } }

  .selection-bar {
    position: absolute;
    bottom: 18px;
    left: 50%;
    transform: translateX(-50%);
    width: min(420px, calc(100vw - 32px));
    background: var(--ui-bg);
    border: 1px solid var(--ui-border);
    border-radius: 14px;
    padding: 12px;
    backdrop-filter: blur(18px);
    box-shadow: 0 12px 32px rgba(0, 0, 0, 0.35);
    z-index: 35;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .sel-quote { font-size: 12px; font-style: italic; opacity: 0.85; }
  .sel-note-input {
    background: rgba(128, 128, 128, 0.12);
    border: 1px solid var(--ui-border);
    border-radius: 8px;
    padding: 7px 10px;
    color: var(--ui-fg);
    font-size: 12px;
  }
  .sel-actions { display: flex; align-items: center; gap: 8px; }
  .swatch-btn {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    border: 2px solid rgba(255, 255, 255, 0.6);
    cursor: pointer;
    transition: transform 0.12s;
  }
  .swatch-btn:hover { transform: scale(1.15); }
  .sel-cancel {
    margin-left: auto;
    background: transparent;
    border: 1px solid var(--ui-border);
    color: var(--ui-fg);
    border-radius: 8px;
    padding: 5px 10px;
    font-size: 12px;
    cursor: pointer;
  }

  @media (max-width: 640px) {
    .btn-label { display: none; }
    .epub-mount { padding: 8px 24px; }
    .nav-zone { width: 26px; font-size: 24px; }
  }
</style>
