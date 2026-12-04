<script>
  // @ts-nocheck
  import { onMount, onDestroy } from 'svelte';
  import { toast } from './toast.js';

  // Sub-abas: 'search' | 'settings'
  let activeSubTab = 'search';

  let sources = [];
  let isAdmin = false;
  let loadingSources = true;

  // Pesquisa
  let query = '';
  let selectedSource = '';
  let selectedFormat = 'all';
  let results = [];
  let errors = {};
  let searching = false;
  let searched = false;

  // Estado de download e Fila SSE
  let downloadingMap = {};
  let downloadErrorMap = {};
  let queueJobs = [];
  let sseSource = null;

  // Z-Library Login & Quota
  let zlibQuota = null;
  let zlibEmail = '';
  let zlibPassword = '';
  let zlibLoggingIn = false;

  // Configuração das fontes
  let configForms = {};
  let isSaving = {};
  let saveFeedback = {};
  let isTesting = {};
  let testFeedback = {};
  let showSecretMap = {};

  // Alerta global do CWA
  let alertMessage = '';
  let alertType = 'success';
  let alertTimer = null;

  let tgConfig = { enabled: false, has_token: false, allowed_chat_id: 0, running: false, ingested_count: 0, last_error: '' };
  let tgTokenInput = '';
  let tgSaving = false;

  // Vitrine automática Z-Library (sem pesquisa)
  let browseFeed = 'popular';
  let selectedLang = '';
  let browsePage = 1;
  let browsing = false;
  let browseConfigured = true;
  let browseError = '';
  const BROWSE_FEEDS = [
    ['popular', '🔥 Populares'],
    ['recent', '🆕 Recentes'],
    ['portuguese', '🇵🇹 Português'],
    ['psychology', '🧠 Psicologia'],
    ['fiction', '📖 Ficção'],
    ['technology', '💻 Tecnologia'],
    ['business', '💼 Negócios'],
  ];

  async function loadBrowse(feed = browseFeed, append = false) {
    browseFeed = feed;
    const nextPage = append ? browsePage + 1 : 1;
    browsing = true;
    browseError = '';
    try {
      const params = new URLSearchParams({ feed, page: String(nextPage) });
      if (selectedLang) params.set('lang', selectedLang);
      const res = await fetch('/api/sources/zlibrary/browse?' + params.toString());
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        browseError = data.error || 'Falha ao carregar catálogo do Z-Library.';
        return;
      }
      browseConfigured = Boolean(data.configured);
      browsePage = nextPage;
      const incoming = data.results || [];
      if (append) {
        const seen = new Set(results.map(x => `${x.source}:${x.id}`));
        results = [...results, ...incoming.filter(x => !seen.has(`${x.source}:${x.id}`))];
      } else {
        results = incoming;
      }
    } catch {
      browseError = 'Erro de rede ao carregar catálogo Z-Library.';
    } finally {
      browsing = false;
    }
  }

  async function fetchTelegramConfig() {
    try {
      const res = await fetch('/api/telegram/config');
      if (res.ok) {
        tgConfig = await res.json();
      }
    } catch {}
  }

  async function saveTelegramConfig() {
    tgSaving = true;
    try {
      const res = await fetch('/api/telegram/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          enabled: tgConfig.enabled,
          bot_token: tgTokenInput.trim(),
          allowed_chat_id: Number(tgConfig.allowed_chat_id) || 0,
        }),
      });
      if (res.ok) {
        tgConfig = await res.json();
        tgTokenInput = '';
        toast.success('Ponte Telegram atualizada!');
      } else {
        toast.error('Erro ao guardar configuração Telegram.');
      }
    } catch {
      toast.error('Erro de rede.');
    } finally {
      tgSaving = false;
    }
  }

  function showAlert(msg, type = 'success') {
    alertMessage = msg;
    alertType = type;
    if (alertTimer) clearTimeout(alertTimer);
    alertTimer = setTimeout(() => { alertMessage = ''; }, 4500);
  }

  onMount(async () => {
    await Promise.all([fetchSources(), fetchQueue(), fetchZLibQuota(), fetchTelegramConfig(), loadBrowse('popular', false)]);
    try {
      sseSource = new EventSource('/api/events');
      sseSource.addEventListener('source.download', (ev) => {
        try {
          const parsed = JSON.parse(ev.data);
          if (parsed && parsed.payload) {
            const job = parsed.payload;
            const idx = queueJobs.findIndex(j => j.id === job.id);
            if (idx >= 0) {
              queueJobs[idx] = job;
              queueJobs = [...queueJobs];
            } else {
              queueJobs = [job, ...queueJobs].slice(0, 20);
            }
            const k = `${job.source}:${job.book_id}`;
            if (job.status === 'completed') {
              downloadingMap = { ...downloadingMap, [k]: 'done' };
              toast.success(`✓ "${job.title}" descarregado para ingestão!`);
              fetchZLibQuota();
            } else if (job.status === 'failed') {
              downloadingMap = { ...downloadingMap, [k]: 'error' };
              downloadErrorMap = { ...downloadErrorMap, [k]: job.error || 'Falhou' };
              toast.error(`Erro ao descarregar "${job.title}": ${job.error || 'Falhou'}`);
            }
          }
        } catch (_) {}
      });
    } catch (_) {}
  });

  onDestroy(() => {
    if (sseSource) sseSource.close();
    if (alertTimer) clearTimeout(alertTimer);
  });

  async function fetchQueue() {
    try {
      const res = await fetch('/api/sources/queue');
      if (res.ok) {
        const data = await res.json();
        queueJobs = data.jobs || [];
      }
    } catch (_) {}
  }

  async function addToWishlist(title, author = '', format = 'EPUB') {
    if (!title || !title.trim()) return;
    try {
      const res = await fetch('/api/wishlist', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          title: title.trim(),
          author: (author || '').trim(),
          preferred_format: (format || 'EPUB').toUpperCase()
        })
      });
      if (res.ok) {
        toast.success(`✓ "${title}" adicionado à Lista de Desejos!`);
      } else {
        const d = await res.json().catch(() => ({}));
        toast.error(d.error || 'Autenticação necessária para usar a Lista de Desejos.');
      }
    } catch (_) {
      toast.error('Erro de rede ao adicionar à Lista de Desejos.');
    }
  }

  async function fetchZLibQuota() {
    try {
      const res = await fetch('/api/sources/zlibrary/quota');
      if (res.ok) {
        zlibQuota = await res.json();
      }
    } catch (_) {}
  }

  async function loginZLibrary() {
    const base = configForms['zlibrary']?.values?.base_url || '';
    if (!base || !zlibEmail.trim() || !zlibPassword) {
      showAlert('Preencha o domínio, email e palavra-passe do Z-Library.', 'danger');
      return;
    }
    zlibLoggingIn = true;
    try {
      const res = await fetch('/api/sources/zlibrary/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ base_url: base, email: zlibEmail.trim(), password: zlibPassword })
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        showAlert(data.error || 'Falha ao autenticar no Z-Library.', 'danger');
        return;
      }
      zlibPassword = '';
      showAlert('✓ Autenticado no Z-Library e cookies guardados automaticamente!', 'success');
      await Promise.all([fetchSources(), fetchZLibQuota()]);
    } catch (_) {
      showAlert('Erro de rede ao autenticar no Z-Library.', 'danger');
    } finally {
      zlibLoggingIn = false;
    }
  }

  async function fetchSources() {
    loadingSources = true;
    try {
      const res = await fetch('/api/sources');
      if (res.ok) {
        const data = await res.json();
        sources = data.sources || [];
        isAdmin = Boolean(data.is_admin);

        const forms = {};
        for (const s of sources) {
          forms[s.id] = {
            enabled: s.enabled,
            values: { ...(s.values || {}) }
          };
        }
        configForms = forms;
      }
    } catch (e) {
      showAlert('Failed to connect to backend sources API.', 'danger');
    } finally {
      loadingSources = false;
    }
  }

  $: isDirectMd5 = /^[0-9a-fA-F]{32}$/.test(query.trim()) || /annas-archive[^\/]*\/md5\/([0-9a-fA-F]{32})/i.test(query.trim());

  let searchEventSource = null;

  async function executeSearch() {
    const q = query.trim();
    if (q.length < 2) {
      showAlert('Escreve pelo menos 2 caracteres para pesquisar.', 'warning');
      return;
    }

    if (searchEventSource) {
      searchEventSource.close();
      searchEventSource = null;
    }

    searching = true;
    searched = true;
    results = [];
    errors = {};

    const params = new URLSearchParams({ q });
    if (selectedSource) {
      params.set('source', selectedSource);
    }
    if (selectedLang) {
      params.set('lang', selectedLang);
    }

    if (typeof EventSource !== 'undefined') {
      try {
        const es = new EventSource('/api/sources/search/stream?' + params.toString());
        searchEventSource = es;

        es.addEventListener('results', (ev) => {
          try {
            const payload = JSON.parse(ev.data);
            if (Array.isArray(payload.results) && payload.results.length > 0) {
              const seen = new Set(results.map(x => `${x.source}:${x.id}`));
              const fresh = payload.results.filter(x => !seen.has(`${x.source}:${x.id}`));
              results = [...results, ...fresh];
            }
            if (payload.error && payload.provider) {
              errors = { ...errors, [payload.provider]: payload.error };
            }
          } catch {}
        });

        es.addEventListener('done', () => {
          searching = false;
          es.close();
          if (searchEventSource === es) searchEventSource = null;
        });

        es.onerror = () => {
          es.close();
          if (searchEventSource === es) searchEventSource = null;
          searching = false;
        };
        return;
      } catch {}
    }

    try {
      const res = await fetch('/api/sources/search?' + params.toString());
      const data = await res.json();

      if (!res.ok) {
        showAlert(data.error || 'Falha na pesquisa.', 'danger');
        results = [];
        return;
      }

      results = data.results || [];
      errors = data.errors || {};
    } catch (e) {
      showAlert('Erro de rede ao consultar fontes de livros.', 'danger');
    } finally {
      searching = false;
    }
  }

  function onKeyDown(e) {
    if (e.key === 'Enter') executeSearch();
  }

  async function triggerDownload(item) {
    const key = `${item.source}:${item.id}`;
    downloadingMap = { ...downloadingMap, [key]: 'downloading' };
    downloadErrorMap = { ...downloadErrorMap, [key]: null };

    try {
      const res = await fetch('/api/sources/download', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          source: item.source,
          id: item.id,
          title: item.title,
          format: item.format || 'EPUB',
          async: true
        })
      });
      const data = await res.json().catch(() => ({}));

      if (!res.ok) {
        downloadingMap = { ...downloadingMap, [key]: 'error' };
        downloadErrorMap = { ...downloadErrorMap, [key]: data.error || 'Download failed' };
        showAlert(data.error || 'Failed to download book.', 'danger');
        return;
      }

      if (data.job) {
        queueJobs = [data.job, ...queueJobs.filter(j => j.id !== data.job.id)].slice(0, 20);
        showAlert(`⏳ "${item.title}" adicionado à fila de download!`, 'success');
      } else {
        downloadingMap = { ...downloadingMap, [key]: 'done' };
        showAlert(`✓ "${item.title}" successfully sent to continuous ingest directory!`, 'success');
      }
    } catch (e) {
      downloadingMap = { ...downloadingMap, [key]: 'error' };
      downloadErrorMap = { ...downloadErrorMap, [key]: 'Network error' };
      showAlert('Network error while requesting download.', 'danger');
    }
  }

  async function testConnection(sourceId) {
    isTesting = { ...isTesting, [sourceId]: true };
    testFeedback = { ...testFeedback, [sourceId]: null };

    const form = configForms[sourceId] || { values: {} };

    try {
      const res = await fetch(`/api/sources/${sourceId}/test`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ values: form.values })
      });
      const data = await res.json();

      if (res.ok) {
        testFeedback = { ...testFeedback, [sourceId]: { ok: true, msg: data.message || 'Connection successful!' } };
      } else {
        testFeedback = { ...testFeedback, [sourceId]: { ok: false, msg: data.error || 'Connection failed.' } };
      }
    } catch (e) {
      testFeedback = { ...testFeedback, [sourceId]: { ok: false, msg: 'Network error during connection test.' } };
    } finally {
      isTesting = { ...isTesting, [sourceId]: false };
    }
  }

  async function saveConfig(sourceId) {
    isSaving = { ...isSaving, [sourceId]: true };
    saveFeedback = { ...saveFeedback, [sourceId]: null };

    const form = configForms[sourceId] || { values: {}, enabled: true };

    try {
      const res = await fetch(`/api/sources/${sourceId}/config`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ values: form.values, enabled: form.enabled })
      });
      const data = await res.json();

      if (res.ok) {
        saveFeedback = { ...saveFeedback, [sourceId]: { ok: true, msg: 'Configuration saved successfully.' } };
        sources = data.sources || sources;
        showAlert(`Settings for ${sourceName(sourceId)} saved.`, 'success');
      } else {
        saveFeedback = { ...saveFeedback, [sourceId]: { ok: false, msg: data.error || 'Failed to save settings.' } };
        showAlert(data.error || 'Failed to save settings.', 'danger');
      }
    } catch (e) {
      saveFeedback = { ...saveFeedback, [sourceId]: { ok: false, msg: 'Network communication error.' } };
      showAlert('Network error while saving.', 'danger');
    } finally {
      isSaving = { ...isSaving, [sourceId]: false };
    }
  }

  function sourceName(id) {
    const s = sources.find(item => item.id === id);
    return s ? s.name : id;
  }

  function scoreResultRelevance(r, qRaw) {
    const q = (qRaw || '').trim().toLowerCase();
    const title = (r.title || '').toLowerCase();
    const author = (r.author || '').toLowerCase();
    let sc = 0;
    if (q) {
      const esc = q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      const numeric = /^\d+$/.test(q);
      const wordRe = numeric ? new RegExp(`(^|[^0-9])${esc}([^0-9]|$)`) : new RegExp(`\\b${esc}\\b`, 'i');
      if (title === q) sc += 120;
      else if (title.startsWith(q) && !(numeric && /^\d/.test(title.slice(q.length)))) sc += 90;
      else if (wordRe.test(title)) sc += 65;
      else if (title.includes(q)) sc += numeric ? -40 : 25;
      else if (author.includes(q)) sc += 15;
      else sc -= 50;
    }
    const fmt = (r.format || '').toLowerCase();
    if (fmt.includes('epub')) sc += 10;
    else if (fmt.includes('pdf')) sc += 3;
    if (r.cover) sc += 3;
    if (r.author) sc += 2;
    return sc;
  }

  $: filteredResults = results
    .filter(r => {
      if (selectedFormat === 'all') return true;
      const fmt = (r.format || '').toLowerCase();
      if (selectedFormat === 'epub') return fmt.includes('epub');
      if (selectedFormat === 'pdf') return fmt.includes('pdf');
      if (selectedFormat === 'mobi') return fmt.includes('mobi') || fmt.includes('azw');
      return true;
    })
    .slice()
    .sort((a, b) => scoreResultRelevance(b, query) - scoreResultRelevance(a, query));

  $: activeCount = sources.filter(s => s.configured && s.enabled).length;
</script>

<div class="cwa-container">
  <!-- CWA Page Header (Identical to /me & /cwa-settings) -->
  <div class="cwa-page-header">
    <div>
      <h1 class="cwa-page-title">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="margin-right: 8px; vertical-align: middle;">
          <circle cx="12" cy="12" r="10"></circle>
          <line x1="2" y1="12" x2="22" y2="12"></line>
          <path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"></path>
        </svg>
        Fontes de Livros &amp; Aquisição
      </h1>
      <p class="cwa-page-subtitle">
        Pesquisa e download automático via Z-Library (EAPI) e Bot do Telegram.
      </p>
    </div>
    <div style="display: flex; gap: 8px; align-items: center; flex-wrap: wrap;">
      {#if zlibQuota && zlibQuota.configured}
        <span class="cwa-badge cwa-badge-info" title="Downloads restantes hoje no Z-Library">
          Z-Library: {zlibQuota.downloads_left}/{zlibQuota.downloads_limit} hoje
        </span>
      {/if}
      <span class="cwa-badge cwa-badge-info">Motor de Ingestão CWA</span>
    </div>
  </div>

  <!-- Global Alert Bar -->
  {#if alertMessage}
    <div class="cwa-alert cwa-alert-{alertType}">
      <span>{alertMessage}</span>
      <button class="cwa-alert-close" on:click={() => { alertMessage = ''; }}>✕</button>
    </div>
  {/if}

  <!-- CWA Metrics Grid (Matching /me pattern) -->
  <div class="cwa-metrics-grid">
    <div class="cwa-metric-box">
      <div class="cwa-metric-label">Fontes Ativas</div>
      <div class="cwa-metric-value cyan">{activeCount} / {sources.length}</div>
    </div>
    <div class="cwa-metric-box">
      <div class="cwa-metric-label">Formatos Suportados</div>
      <div class="cwa-metric-value green">EPUB • PDF • MOBI</div>
    </div>
    <div class="cwa-metric-box">
      <div class="cwa-metric-label">Destino do Pipeline</div>
      <div class="cwa-metric-value amber">Monitor de Ingestão</div>
    </div>
  </div>

  <!-- Main CWA Panel -->
  <div class="cwa-panel">
    <!-- Sub-navigation Tabs matching CWA design -->
    <div class="cwa-subnav">
      <button 
        class="cwa-tab-btn" 
        class:active={activeSubTab === 'search'} 
        on:click={() => { activeSubTab = 'search'; }}>
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="11" cy="11" r="8"></circle>
          <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
        </svg>
        <span>Pesquisar &amp; Descarregar</span>
        {#if results.length > 0}
          <span class="cwa-badge cwa-badge-info" style="margin-left: 6px;">{results.length}</span>
        {/if}
      </button>

      <button 
        class="cwa-tab-btn" 
        class:active={activeSubTab === 'settings'} 
        on:click={() => { activeSubTab = 'settings'; }}>
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="3"></circle>
          <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path>
        </svg>
        <span>Definições das Fontes</span>
      </button>
    </div>

    <!-- =================================================================== -->
    <!-- SUB-TAB 1: SEARCH & ACQUISITION                                      -->
    <!-- =================================================================== -->
    {#if activeSubTab === 'search'}
      <div class="cwa-search-section">
        <!-- Search Controls -->
        <div class="cwa-search-bar-row">
          <div class="search-input-wrap">
            <input 
              type="text" 
              class="form-control cwa-input" 
              placeholder="Pesquisar por título, autor ou tema..." 
              bind:value={query} 
              on:keydown={onKeyDown}
            />
            {#if query}
              <button class="clear-btn" on:click={() => { query = ''; searched = false; loadBrowse(browseFeed, false); }}>✕</button>
            {/if}
          </div>

          <div class="search-select-wrap">
            <select class="form-control cwa-select" bind:value={selectedSource}>
              <option value="">Todas as Fontes Ativas</option>
              {#each sources as s}
                <option value={s.id}>{s.name} {!s.configured ? '(Sem API key)' : ''}</option>
              {/each}
            </select>
          </div>

          <div class="search-select-wrap" style="max-width: 160px;">
            <select class="form-control cwa-select" bind:value={selectedLang} on:change={() => { if (searched) executeSearch(); else loadBrowse(browseFeed, false); }}>
              <option value="">Todos os Idiomas</option>
              <option value="portuguese">Português</option>
              <option value="english">Inglês</option>
              <option value="spanish">Espanhol</option>
              <option value="french">Francês</option>
            </select>
          </div>

          <div class="search-select-wrap" style="max-width: 155px;">
            <select class="form-control cwa-select" bind:value={selectedFormat}>
              <option value="all">Todos os Formatos</option>
              <option value="epub">EPUB</option>
              <option value="pdf">PDF</option>
              <option value="mobi">MOBI / AZW3</option>
            </select>
          </div>

          <button class="btn btn-primary" on:click={executeSearch} disabled={searching} style="height: 38px;">
            {#if searching}
              <span>A pesquisar...</span>
            {:else}
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="margin-right: 4px; vertical-align: middle;">
                <circle cx="11" cy="11" r="8"></circle>
                <line x1="21" y1="21" x2="16.65" y2="16.65"></line>
              </svg>
              <span>Pesquisar</span>
            {/if}
          </button>
        </div>

        {#if isDirectMd5}
          <div class="cwa-hint-box" style="margin-top: 12px;">
            <strong>MD5 Direct Download Detected:</strong> The query matches an MD5 hash. The book will be downloaded directly via Anna's Archive Fast Download API.
          </div>
        {/if}

        <!-- Error messages if sources failed -->
        {#if Object.keys(errors).length > 0}
          <div style="margin-top: 14px;">
            {#each Object.entries(errors) as [srcId, errMsg]}
              <div class="cwa-alert cwa-alert-warning" style="margin-bottom: 8px;">
                <strong>{sourceName(srcId)}:</strong> {errMsg}
                {#if isAdmin}
                  <button type="button" on:click={() => { activeSubTab = 'settings'; }} style="margin-left: 10px; text-decoration: underline; color: inherit; background: none; border: none; padding: 0; cursor: pointer; font: inherit;">Configure</button>
                {/if}
              </div>
            {/each}
          </div>
        {/if}

        <!-- Vitrine Z-Library / Resultados -->
        <div style="margin-top: 24px;">
          {#if !searched}
            <div style="display: flex; gap: 6px; flex-wrap: wrap; margin-bottom: 16px;">
              {#each BROWSE_FEEDS as [feedId, feedLabel]}
                <button
                  type="button"
                  class="btn btn-sm"
                  class:btn-primary={browseFeed === feedId}
                  class:btn-secondary={browseFeed !== feedId}
                  disabled={browsing}
                  on:click={() => loadBrowse(feedId, false)}>
                  {feedLabel}
                </button>
              {/each}
            </div>
          {/if}

          {#if (searching || browsing) && filteredResults.length === 0}
            <div class="src-results-grid">
              {#each [1, 2, 3, 4, 5, 6] as _}
                <div class="src-result-card" style="opacity: 0.55; pointer-events: none;">
                  <div class="src-cover-wrap" style="background: rgba(255,255,255,0.06);"></div>
                  <div class="src-result-body">
                    <div style="height: 18px; width: 70%; border-radius: 6px; background: rgba(255,255,255,0.08); margin-bottom: 10px;"></div>
                    <div style="height: 12px; width: 45%; border-radius: 6px; background: rgba(255,255,255,0.06); margin-bottom: 14px;"></div>
                    <div style="height: 36px; width: 92%; border-radius: 6px; background: rgba(255,255,255,0.05);"></div>
                  </div>
                </div>
              {/each}
            </div>
          {:else if filteredResults.length > 0}
            <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px; margin-bottom: 14px;">
              <h2 class="cwa-panel-title" style="margin: 0; font-size: 16px;">
                {searched ? `Resultados da Pesquisa (${filteredResults.length})` : `Catálogo Z-Library (${filteredResults.length})`}
                {#if searching || browsing}
                  <span style="font-size: 12px; font-weight: 400; color: #94a3b8; margin-left: 8px;">• A carregar...</span>
                {/if}
              </h2>
              <div style="display: flex; gap: 6px;">
                {#each [['all', 'Todos'], ['epub', 'EPUB'], ['pdf', 'PDF']] as [fmt, label]}
                  <button
                    type="button"
                    class="btn btn-sm"
                    class:btn-primary={selectedFormat === fmt}
                    class:btn-secondary={selectedFormat !== fmt}
                    on:click={() => { selectedFormat = fmt; }}>
                    {label}
                  </button>
                {/each}
              </div>
            </div>
            <div class="src-results-grid">
              {#each filteredResults as r (r.source + ':' + r.id)}
                {@const key = `${r.source}:${r.id}`}
                {@const state = downloadingMap[key]}
                <div class="src-result-card">
                  <div class="src-cover-wrap">
                    {#if r.cover}
                      <img
                        src={r.cover}
                        alt={r.title}
                        class="src-cover-img"
                        loading="lazy"
                        referrerpolicy="no-referrer"
                        on:error={(e) => { e.target.style.display = 'none'; e.target.nextElementSibling?.removeAttribute('hidden'); }}
                      />
                      <div class="src-cover-fallback" hidden>
                        <span class="src-fb-fmt">{(r.format || 'EPUB').toUpperCase()}</span>
                        <span class="src-fb-title editorial-title">{r.title}</span>
                      </div>
                    {:else}
                      <div class="src-cover-fallback">
                        <span class="src-fb-fmt">{(r.format || 'EPUB').toUpperCase()}</span>
                        <span class="src-fb-title editorial-title">{r.title}</span>
                      </div>
                    {/if}
                  </div>

                  <div class="src-result-body">
                    <div class="src-result-head">
                      <div>
                        <h3 class="src-result-title editorial-title">
                          {r.title}
                          {#if r.in_library}
                            <span class="cwa-badge" style="background: rgba(16, 185, 129, 0.2); color: #34d399; border: 1px solid rgba(16, 185, 129, 0.4); margin-left: 6px; font-size: 10px;">✓ Já na Biblioteca</span>
                          {/if}
                        </h3>
                        <div class="src-result-meta">
                          <span>{r.author || 'Autor Desconhecido'}</span>
                          {#if r.year}<span>• {r.year}</span>{/if}
                          {#if r.language}<span>• {r.language}</span>{/if}
                          {#if r.size}<span>• {r.size}</span>{/if}
                        </div>
                      </div>
                      <div style="display: flex; gap: 6px; align-items: center; flex-shrink: 0;">
                        <span class="cwa-badge cwa-badge-info">{sourceName(r.source)}</span>
                        <span class="cwa-tag-format">{(r.format || 'EPUB').toUpperCase()}</span>
                      </div>
                    </div>

                    {#if r.description}
                      <p class="src-result-desc">{r.description}</p>
                    {/if}

                    <div class="src-result-actions">
                      {#if r.url}
                        <a href={r.url} target="_blank" rel="noopener noreferrer" class="btn btn-secondary btn-sm" title="Abrir página na fonte original">
                          Ver Fonte ↗
                        </a>
                      {/if}
                      <button
                        type="button"
                        class="btn btn-secondary btn-sm"
                        title="Adicionar à Lista de Desejos"
                        on:click={() => addToWishlist(r.title, r.author, r.format || 'EPUB')}>
                        ♡ Lista de Desejos
                      </button>
                      <button 
                        class="btn btn-primary btn-sm"
                        class:btn-success={state === 'done'}
                        class:btn-danger={state === 'error'}
                        on:click={() => triggerDownload(r)}
                        disabled={state === 'downloading' || state === 'done'}>
                        {#if state === 'downloading'}
                          <span>A descarregar...</span>
                        {:else if state === 'done'}
                          <span>✓ Ingerido</span>
                        {:else if state === 'error'}
                          <span>Tentar de novo</span>
                        {:else}
                          <span>Descarregar</span>
                        {/if}
                      </button>
                    </div>
                    {#if state === 'error' && downloadErrorMap[key]}
                      <div style="margin-top: 6px; font-size: 12px; color: #f87171;">
                        {downloadErrorMap[key]}
                      </div>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
            {#if !searched && browseConfigured}
              <div style="text-align: center; margin-top: 20px;">
                <button type="button" class="btn btn-secondary" disabled={browsing} on:click={() => loadBrowse(browseFeed, true)}>
                  {browsing ? 'A carregar...' : 'Carregar mais livros'}
                </button>
              </div>
            {/if}
          {:else if searched}
            <div style="text-align: center; padding: 48px 20px; color: #94a3b8;">
              <p style="font-size: 15px; color: #ffffff; margin-bottom: 6px;">Nenhum livro encontrado</p>
              <p style="margin-bottom: 16px;">Sem resultados para "{query}". Experimenta ajustar os termos ou adiciona à Lista de Desejos para captura automática.</p>
              <button type="button" class="btn btn-primary btn-sm" on:click={() => addToWishlist(query, '', selectedFormat === 'all' ? 'EPUB' : selectedFormat)}>
                + Adicionar "{query}" à Lista de Desejos
              </button>
            </div>
          {:else}
            {#if browseError}
              <div class="cwa-alert cwa-alert-warning" style="margin-bottom: 14px;">{browseError}</div>
            {/if}
            {#if !browseConfigured}
              <div class="cwa-alert cwa-alert-info" style="margin-bottom: 16px; display: flex; justify-content: space-between; align-items: center; gap: 12px; flex-wrap: wrap;">
                <span>Configura a tua conta Z-Library para carregar automaticamente a vitrine de livros populares e recentes.</span>
                <button type="button" class="btn btn-primary btn-sm" on:click={() => { activeSubTab = 'settings'; }}>Configurar Z-Library</button>
              </div>
            {/if}
            <!-- Empty initial state with CWA Operation Cards -->
            <div style="padding: 10px 0;">
              <p style="color: #94a3b8; font-size: 13.5px; margin-bottom: 16px;">
                Escreve um título, autor ou hash MD5 acima para pesquisar nas fontes ativas. Os livros escolhidos entram automaticamente na pasta de ingestão do CWA.
              </p>
              
              <div class="cwa-quick-providers-overview">
                {#each sources as s}
                  <button type="button" class="cwa-op-card" style="width: 100%; text-align: left; margin-bottom: 10px; cursor: pointer;" on:click={() => { selectedSource = s.id; }}>
                    <div>
                      <div class="op-title">
                        <span class="glyphicon glyphicon-book" style="color: var(--accent); margin-right: 8px;"></span>
                        {s.name}
                      </div>
                      <div class="op-desc">{s.description}</div>
                    </div>
                    <span class="cwa-badge {s.enabled && s.configured ? 'cwa-badge-info' : 'cwa-badge-warning'}">
                      {s.enabled && s.configured ? 'Ativo' : 'Requer Configuração'}
                    </span>
                  </button>
                {/each}
              </div>
            </div>
          {/if}

          {#if queueJobs.length > 0}
            <div style="margin-top: 24px; padding-top: 18px; border-top: 1px solid rgba(255,255,255,0.08);">
              <h3 class="cwa-panel-title" style="font-size: 14px; margin-bottom: 10px;">
                Fila de Downloads em Tempo Real ({queueJobs.length})
              </h3>
              <div style="display: flex; flex-direction: column; gap: 8px;">
                {#each queueJobs.slice(0, 8) as job (job.id)}
                  <div style="display: flex; justify-content: space-between; align-items: center; padding: 8px 12px; background: var(--bg-primary); border-radius: 8px; border: 1px solid var(--border-primary); font-size: 12px;">
                    <div>
                      <strong>{job.title}</strong>
                      <span style="color: #94a3b8; margin-left: 8px;">[{sourceName(job.source)}]</span>
                      {#if job.error}
                        <span style="color: #f87171; margin-left: 8px;">{job.error}</span>
                      {/if}
                    </div>
                    <span class="cwa-badge {job.status === 'completed' ? 'cwa-badge-info' : job.status === 'failed' ? 'cwa-badge-warning' : ''}">
                      {job.status === 'completed' ? '✓ Concluído' : job.status === 'failed' ? '✗ Erro' : job.status === 'downloading' ? `⏳ ${job.progress}%` : 'Em fila'}
                    </span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        </div>
      </div>
    {/if}

    <!-- =================================================================== -->
    <!-- SUB-TAB 2: PROVIDER SETTINGS & API KEYS                             -->
    <!-- =================================================================== -->
    {#if activeSubTab === 'settings'}
      <div class="cwa-settings-section">
        <h2 class="cwa-panel-title">
          <span class="glyphicon glyphicon-cog"></span>
          Credenciais &amp; Serviços de Livros
        </h2>

        {#if !isAdmin}
          <div class="cwa-alert cwa-alert-warning">
            São necessárias permissões de Administrador para alterar definições e credenciais.
          </div>
        {/if}

        {#if isAdmin}
          <div class="cwa-setting-row" style="flex-direction: column; align-items: stretch; gap: 12px; margin-bottom: 24px; padding: 18px; border-radius: 12px; background: var(--bg-primary); border: 1px solid var(--border-secondary);">
            <div style="display: flex; justify-content: space-between; align-items: center; gap: 12px;">
              <div>
                <div class="cwa-setting-title">
                  Ponte Telegram → Ingestão Automática
                  <span class="cwa-badge {tgConfig.running ? 'cwa-badge-info' : 'cwa-badge-warning'}" style="margin-left: 10px;">
                    {tgConfig.running ? `Ativo • ${tgConfig.ingested_count} livros` : 'Inativo'}
                  </span>
                </div>
                <div class="cwa-setting-desc">
                  Encaminha qualquer EPUB/PDF/MOBI/CBZ (ex.: do bot oficial da Z-Library no Telegram) para o teu bot do <code>@BotFather</code> e ele entra automaticamente na biblioteca.
                </div>
              </div>
              <label class="cwa-switch">
                <input type="checkbox" bind:checked={tgConfig.enabled} />
                <span class="cwa-slider"></span>
              </label>
            </div>

            <div style="display: flex; gap: 10px; flex-wrap: wrap;">
              <input
                type="password"
                class="form-control cwa-input"
                placeholder={tgConfig.has_token ? 'Token guardado (deixar vazio para manter)' : 'Token do @BotFather (ex: 123456:ABC...)'}
                bind:value={tgTokenInput}
                style="flex: 2; min-width: 220px;"
              />
              <input
                type="number"
                class="form-control cwa-input"
                placeholder="Chat ID (0 = qualquer / enviar /id)"
                bind:value={tgConfig.allowed_chat_id}
                style="flex: 1; min-width: 160px;"
              />
              <button type="button" class="btn btn-primary btn-sm" on:click={saveTelegramConfig} disabled={tgSaving}>
                {tgSaving ? 'A guardar...' : 'Guardar Telegram'}
              </button>
            </div>
            {#if tgConfig.last_error}
              <div class="cwa-alert cwa-alert-warning" style="margin: 0;">{tgConfig.last_error}</div>
            {/if}
          </div>
        {/if}

        <div class="cwa-providers-config-list">
          {#each sources as s}
            {@const form = configForms[s.id] || { values: {}, enabled: true }}
            {@const test = testFeedback[s.id]}
            {@const save = saveFeedback[s.id]}
            {@const testing = isTesting[s.id]}
            {@const saving = isSaving[s.id]}

            <div class="cwa-setting-row" style="flex-direction: column; align-items: stretch; gap: 14px; margin-bottom: 20px; padding-bottom: 20px; border-bottom: 1px solid rgba(255,255,255,0.06);">
              <div style="display: flex; justify-content: space-between; align-items: flex-start;">
                <div class="cwa-setting-info">
                  <div class="cwa-setting-title">
                    <span class="glyphicon glyphicon-cloud" style="color: var(--accent); margin-right: 6px;"></span>
                    {s.name}
                    <span class="cwa-badge {s.enabled && s.configured ? 'cwa-badge-info' : 'cwa-badge-warning'}" style="margin-left: 8px;">
                      {s.enabled && s.configured ? 'Active' : s.configured ? 'Disabled' : 'Requires API Key'}
                    </span>
                  </div>
                  <div class="cwa-setting-desc">{s.description}</div>
                </div>

                {#if isAdmin}
                  <div class="cwa-setting-control">
                    <label class="cwa-switch" for="switch-{s.id}">
                      <input 
                        id="switch-{s.id}" 
                        type="checkbox" 
                        bind:checked={form.enabled} 
                        on:change={() => saveConfig(s.id)} 
                      />
                      <span class="cwa-slider"></span>
                    </label>
                  </div>
                {/if}
              </div>

              {#if s.fields && s.fields.length > 0}
                <div class="cwa-fields-group">
                  {#each s.fields as f}
                    <div class="cwa-field-row">
                      <div style="display: flex; justify-content: space-between; margin-bottom: 4px;">
                        <label for="input-{s.id}-{f.key}" style="font-size: 12px; font-weight: 600; color: #cbd5e1;">
                          {f.label}
                        </label>
                        {#if f.secret}
                          <button type="button" on:click={() => { showSecretMap[s.id + '_' + f.key] = !showSecretMap[s.id + '_' + f.key]; }} style="font-size: 11px; color: var(--accent); background: none; border: none; padding: 0; cursor: pointer;">
                            {showSecretMap[s.id + '_' + f.key] ? 'Hide' : 'Show'}
                          </button>
                        {/if}
                      </div>

                      <input 
                        id="input-{s.id}-{f.key}"
                        type={f.secret && !showSecretMap[s.id + '_' + f.key] ? 'password' : 'text'}
                        class="form-control cwa-input"
                        placeholder={f.default || ''}
                        bind:value={form.values[f.key]}
                        disabled={!isAdmin || saving}
                      />
                    </div>
                  {/each}

                  {#if s.id === 'zlibrary' && isAdmin}
                    <div class="cwa-hint-box" style="margin-top: 6px;">
                      <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px;">
                        <strong>Login Direto Z-Library (obtém cookies automaticamente)</strong>
                        {#if zlibQuota && zlibQuota.configured}
                          <span class="cwa-badge cwa-badge-info">Quota hoje: {zlibQuota.downloads_left} / {zlibQuota.downloads_limit} restantes</span>
                        {/if}
                      </div>
                      <div style="display: flex; gap: 8px; flex-wrap: wrap;">
                        <input type="email" class="form-control cwa-input" placeholder="Email Z-Library" bind:value={zlibEmail} style="flex: 1; min-width: 160px;" />
                        <input type="password" class="form-control cwa-input" placeholder="Palavra-passe" bind:value={zlibPassword} style="flex: 1; min-width: 140px;" />
                        <button type="button" class="btn btn-primary btn-sm" on:click={loginZLibrary} disabled={zlibLoggingIn}>
                          {zlibLoggingIn ? 'A entrar...' : 'Entrar e Guardar Cookies'}
                        </button>
                      </div>
                    </div>
                  {/if}

                  {#if s.id === 'annas'}
                    <div class="cwa-hint-box">
                      <strong>Recommended Mirrors:</strong>
                      <div style="display: flex; gap: 6px; margin-top: 4px;">
                        {#each ['https://annas-archive.li', 'https://annas-archive.se', 'https://annas-archive.org'] as mirror}
                          <button class="btn btn-default btn-xs" type="button" on:click={() => { form.values.base_url = mirror; configForms = { ...configForms }; }}>
                            {mirror.replace('https://', '')}
                          </button>
                        {/each}
                      </div>
                    </div>
                  {/if}

                  {#if s.id === 'zlibrary'}
                    <div class="cwa-hint-box">
                      <strong>Credenciais Z-Library (EAPI):</strong> Usa <code>https://z-lib.gd</code> (ou o teu domínio pessoal) no URL base e inicia sessão acima com o teu Email e Palavra-passe para guardar automaticamente os cookies <code>remix_userid</code> e <code>remix_userkey</code>.
                    </div>
                  {/if}

                  {#if test}
                    <div class="cwa-alert {test.ok ? 'cwa-alert-success' : 'cwa-alert-warning'}" style="margin: 8px 0;">
                      {test.msg}
                    </div>
                  {/if}

                  {#if save}
                    <div class="cwa-alert {save.ok ? 'cwa-alert-success' : 'cwa-alert-warning'}" style="margin: 8px 0;">
                      {save.msg}
                    </div>
                  {/if}

                  {#if isAdmin}
                    <div style="display: flex; gap: 10px; margin-top: 10px;">
                      <button class="btn btn-default" type="button" on:click={() => testConnection(s.id)} disabled={testing || saving}>
                        {testing ? 'A testar ligação...' : 'Testar Ligação'}
                      </button>
                      <button class="btn btn-primary" type="button" on:click={() => saveConfig(s.id)} disabled={saving}>
                        {saving ? 'A guardar...' : 'Guardar Definições'}
                      </button>
                    </div>
                  {/if}
                </div>
              {:else}
                <div style="font-size: 13px; color: #94a3b8; padding-top: 6px;">
                  Serviço público sem necessidade de chave API ou credenciais.
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </div>
    {/if}
  </div>
</div>

<style>
  /* ========================================================================= */
  /* CALIBRE-WEB AUTOMATED (CWA) 2026 DESIGN SYSTEM                            */
  /* Fully unified with /me, /admin, /cwa-settings & /cwa-stats                */
  /* ========================================================================= */
  .cwa-container {
    max-width: 1200px;
    margin: 0 auto;
    padding: 24px 20px 80px;
  }

  .src-results-grid {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .src-result-card {
    display: flex;
    gap: 16px;
    padding: 14px;
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    border-radius: 12px;
    align-items: flex-start;
    transition: border-color 0.15s ease;
  }

  .src-result-card:hover {
    border-color: var(--border-secondary);
  }

  .src-cover-wrap {
    width: 78px;
    height: 116px;
    flex-shrink: 0;
    border-radius: 6px;
    overflow: hidden;
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.3);
  }

  .src-cover-img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .src-cover-fallback {
    width: 100%;
    height: 100%;
    padding: 8px;
    background: #27221d;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    text-align: center;
  }

  .src-cover-fallback[hidden] { display: none; }

  .src-fb-fmt {
    font-size: 9px;
    font-weight: 700;
    color: var(--accent);
    letter-spacing: 0.08em;
  }

  .src-fb-title {
    font-size: 11px;
    font-weight: 700;
    color: #f5f2eb;
    line-height: 1.25;
    display: -webkit-box;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .src-result-body {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .src-result-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    flex-wrap: wrap;
  }

  .src-result-title {
    font-size: 16px;
    font-weight: 700;
    color: var(--text-primary);
    margin: 0;
    line-height: 1.3;
  }

  .src-result-meta {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    font-size: 12.5px;
    color: var(--text-secondary);
    margin-top: 3px;
  }

  .src-result-desc {
    font-size: 13px;
    color: var(--text-secondary);
    line-height: 1.5;
    margin: 0;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .src-result-actions {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    margin-top: 2px;
  }

  /* Page Header matching /me */
  .cwa-page-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    margin-bottom: 24px;
    flex-wrap: wrap;
    gap: 16px;
  }

  .cwa-page-title {
    font-size: 22px;
    font-weight: 700;
    letter-spacing: -0.3px;
    color: #ffffff;
    margin: 0 0 4px;
  }

  .cwa-page-subtitle {
    font-size: 13px;
    color: #94a3b8;
    margin: 0;
    max-width: 720px;
    line-height: 1.5;
  }

  /* Badges */
  .cwa-badge {
    font-size: 11px;
    font-weight: 700;
    padding: 3px 8px;
    border-radius: 6px;
    letter-spacing: 0.4px;
    text-transform: uppercase;
  }

  .cwa-badge-info {
    background: var(--accent-glow);
    color: var(--accent);
    border: 1px solid var(--border-secondary);
  }

  .cwa-badge-warning {
    background: rgba(245, 158, 11, 0.15);
    color: #f59e0b;
    border: 1px solid rgba(245, 158, 11, 0.3);
  }

  /* Metrics Grid (Identical to /me) */
  .cwa-metrics-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 16px;
    margin-bottom: 24px;
  }

  .cwa-metric-box {
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: 12px;
    padding: 16px 20px;
  }

  .cwa-metric-label {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    color: var(--text-secondary);
    margin-bottom: 6px;
    font-weight: 600;
  }

  .cwa-metric-value {
    font-size: 22px;
    font-weight: 800;
    letter-spacing: -0.5px;
  }

  .cwa-metric-value.cyan { color: var(--accent); }
  .cwa-metric-value.green { color: var(--success); }
  .cwa-metric-value.amber { color: var(--warning); }

  /* CWA Panel Surface */
  .cwa-panel {
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: 14px;
    padding: 24px;
    box-shadow: var(--shadow-md);
  }

  .cwa-panel-title {
    font-size: 18px;
    font-weight: 700;
    letter-spacing: -0.3px;
    color: var(--text-primary);
    margin: 0 0 16px;
    padding-bottom: 12px;
    border-bottom: 1px solid var(--border-primary);
  }

  /* Sub-tabs inside CWA panel */
  .cwa-subnav {
    display: flex;
    gap: 10px;
    margin-bottom: 20px;
    border-bottom: 1px solid var(--border-primary);
    padding-bottom: 12px;
  }

  .cwa-tab-btn {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 8px 16px;
    background: transparent;
    border: 1px solid transparent;
    border-radius: 8px;
    color: var(--text-secondary);
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .cwa-tab-btn:hover {
    color: var(--text-primary);
    background: var(--bg-card-hover);
  }

  .cwa-tab-btn.active {
    background: var(--accent-glow);
    border-color: var(--border-secondary);
    color: var(--accent);
  }

  /* Search row */
  .cwa-search-bar-row {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
    align-items: center;
  }

  .search-input-wrap {
    flex: 1;
    min-width: 280px;
    position: relative;
  }

  .cwa-input, .cwa-select {
    height: 38px;
    background: var(--bg-primary) !important;
    border: 1px solid var(--border-secondary) !important;
    border-radius: 8px !important;
    color: var(--text-primary) !important;
    font-size: 13.5px !important;
    padding: 0 12px !important;
    outline: none;
  }

  .cwa-input:focus, .cwa-select:focus {
    border-color: var(--accent) !important;
    box-shadow: 0 0 0 2px var(--accent-glow) !important;
  }

  .clear-btn {
    position: absolute;
    right: 10px;
    top: 50%;
    transform: translateY(-50%);
    background: transparent;
    border: none;
    color: #64748b;
    cursor: pointer;
  }

  /* CWA Table Style (Matching /me tables) */
  .cwa-table {
    width: 100%;
    border-collapse: collapse;
    margin-bottom: 0;
  }

  .cwa-book-thumb {
    width: 32px;
    height: 46px;
    object-fit: cover;
    border-radius: 4px;
    border: 1px solid rgba(255, 255, 255, 0.1);
  }

  .cwa-book-thumb-empty {
    width: 32px;
    height: 46px;
    background: rgba(255, 255, 255, 0.05);
    border-radius: 4px;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 13px;
  }

  .cwa-row-title {
    font-weight: 600;
    color: #ffffff;
  }

  .cwa-row-author {
    font-size: 12px;
    color: #94a3b8;
  }

  .cwa-tag-format, .cwa-mono-cell {
    font-family: var(--font-mono, monospace);
    font-size: 12px;
  }

  /* Operation Cards matching /me */
  .cwa-op-card {
    background: rgba(19, 27, 42, 0.6);
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 10px;
    padding: 14px 18px;
    display: flex;
    justify-content: space-between;
    align-items: center;
    transition: all 0.2s ease;
    text-decoration: none;
    color: inherit;
  }

  .cwa-op-card:hover {
    background: var(--bg-card-hover);
    border-color: var(--accent);
    text-decoration: none;
    transform: translateY(-1px);
  }

  .op-title {
    font-size: 14px;
    font-weight: 600;
    color: #ffffff;
    margin-bottom: 2px;
  }

  .op-desc {
    font-size: 12px;
    color: #94a3b8;
  }

  /* Settings rows matching /cwa-settings */
  .cwa-setting-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .cwa-setting-title {
    font-size: 14.5px;
    font-weight: 600;
    color: #ffffff;
    margin-bottom: 3px;
    display: flex;
    align-items: center;
  }

  .cwa-setting-desc {
    font-size: 12.5px;
    color: #94a3b8;
    line-height: 1.4;
  }

  /* CWA Native Switch Slider (Exact match to /cwa-settings) */
  .cwa-switch {
    position: relative;
    display: inline-block;
    width: 44px;
    height: 24px;
    margin: 0;
    cursor: pointer;
  }

  .cwa-switch input {
    opacity: 0;
    width: 0;
    height: 0;
  }

  .cwa-slider {
    position: absolute;
    cursor: pointer;
    top: 0; left: 0; right: 0; bottom: 0;
    background-color: rgba(255, 255, 255, 0.15);
    transition: 0.25s ease;
    border-radius: 24px;
  }

  .cwa-slider:before {
    position: absolute;
    content: "";
    height: 18px;
    width: 18px;
    left: 3px;
    bottom: 3px;
    background-color: white;
    transition: 0.25s ease;
    border-radius: 50%;
  }

  .cwa-switch input:checked + .cwa-slider {
    background-color: var(--accent);
  }

  .cwa-switch input:checked + .cwa-slider:before {
    transform: translateX(20px);
  }

  /* Alert banners */
  .cwa-alert {
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 16px;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .cwa-alert-success {
    background: rgba(34, 197, 94, 0.12);
    border: 1px solid rgba(34, 197, 94, 0.3);
    color: #4ade80;
  }

  .cwa-alert-warning {
    background: rgba(245, 158, 11, 0.12);
    border: 1px solid rgba(245, 158, 11, 0.3);
    color: #fcd34d;
  }

  .cwa-alert-danger {
    background: rgba(239, 68, 68, 0.12);
    border: 1px solid rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .cwa-alert-close {
    background: transparent;
    border: none;
    color: inherit;
    cursor: pointer;
    font-size: 12px;
  }

  .cwa-hint-box {
    background: rgba(56, 189, 248, 0.08);
    border: 1px solid rgba(56, 189, 248, 0.2);
    border-radius: 6px;
    padding: 8px 12px;
    font-size: 12px;
    color: #bae6fd;
  }

  .cwa-fields-group {
    background: rgba(11, 15, 25, 0.4);
    border: 1px solid rgba(255, 255, 255, 0.05);
    border-radius: 10px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .cwa-field-row {
    max-width: 540px;
  }

  /* Buttons matching cwa.css */
  .btn-xs {
    padding: 2px 8px !important;
    font-size: 11px !important;
  }
</style>
