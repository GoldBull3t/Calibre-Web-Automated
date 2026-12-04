<script>
  // @ts-nocheck
  import { onMount, createEventDispatcher } from 'svelte';
  import { toast } from './toast.js';
  import { listOfflineBooks, toggleBookOfflineCache, clearAllOfflineBooks } from './offlineBooks.js';

  export let currentUser = null;
  const dispatch = createEventDispatcher();

  let email = '';
  let kindleMail = '';
  let locale = 'pt';
  let defaultLang = '';
  let newPassword = '';
  let saving = false;

  let passkeys = [];
  let loadingPasskeys = false;
  let offlineBooks = [];
  $: offlineTotalMB = (offlineBooks.reduce((acc, b) => acc + (b.sizeBytes || 0), 0) / (1024 * 1024)).toFixed(1);

  let readingGoal = Number((typeof localStorage !== 'undefined' && localStorage.getItem('cwa_reading_goal')) || 24);
  let monthlyGoal = 2;
  let booksReadCount = 0;
  let booksReadMonth = 0;
  let inProgressCount = 0;
  let completedBooks = [];
  $: goalPct = readingGoal > 0 ? Math.min(100, Math.round((booksReadCount / readingGoal) * 100)) : 0;
  $: monthGoalPct = monthlyGoal > 0 ? Math.min(100, Math.round((booksReadMonth / monthlyGoal) * 100)) : 0;

  async function saveGoal() {
    try { localStorage.setItem('cwa_reading_goal', String(readingGoal)); } catch {}
    try {
      const res = await fetch('/api/me/reading-goals', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ annual_goal: Number(readingGoal) || 24, monthly_goal: Number(monthlyGoal) || 2 })
      });
      if (res.ok) {
        toast.success(`Metas atualizadas (${readingGoal}/ano, ${monthlyGoal}/mês)!`);
        return;
      }
    } catch {}
    toast.success(`Meta anual atualizada para ${readingGoal} livros!`);
  }

  async function loadStats() {
    try {
      const res = await fetch('/api/stats/reading');
      if (res.ok) {
        const d = await res.json();
        readingGoal = d.annual_goal || readingGoal;
        monthlyGoal = d.monthly_goal || monthlyGoal;
        booksReadCount = d.books_read_year ?? d.books_read_total ?? 0;
        booksReadMonth = d.books_read_month ?? 0;
        inProgressCount = d.in_progress_count ?? 0;
        completedBooks = d.completed_books || [];
      }
    } catch {}
  }

  function copySyncUrl(path = '') {
    const url = (typeof window !== 'undefined' ? window.location.origin : '') + path;
    navigator.clipboard?.writeText(url).then(() => toast.success('URL copiado!')).catch(() => {});
  }

  async function loadOfflineBooks() {
    offlineBooks = await listOfflineBooks();
  }

  async function removeOfflineItem(b) {
    await toggleBookOfflineCache(b.bookId, b.format);
    await loadOfflineBooks();
    toast.info('Removido da cache offline.');
  }

  async function clearOfflineStorage() {
    await clearAllOfflineBooks();
    offlineBooks = [];
    toast.info('Cache offline limpa.');
  }

  $: if (currentUser) {
    if (!email && currentUser.email) email = currentUser.email;
    if (!kindleMail && currentUser.kindle_mail) kindleMail = currentUser.kindle_mail;
    if (currentUser.locale) locale = currentUser.locale;
    if (currentUser.default_language) defaultLang = currentUser.default_language;
  }

  async function loadUser() {
    try {
      const res = await fetch('/api/me');
      if (res.ok) {
        const u = await res.json();
        email = u.email || '';
        kindleMail = u.kindle_mail || '';
        locale = u.locale || 'pt';
        defaultLang = u.default_language || '';
        currentUser = u;
      }
    } catch {}
  }

  async function loadPasskeys() {
    loadingPasskeys = true;
    try {
      const res = await fetch('/api/auth/passkeys');
      if (res.ok) {
        const data = await res.json();
        passkeys = data.passkeys || [];
      }
    } catch {} finally {
      loadingPasskeys = false;
    }
  }

  async function saveProfile() {
    saving = true;
    try {
      const body = new URLSearchParams({
        email: email.trim(),
        kindle_mail: kindleMail.trim(),
        locale,
        default_language: defaultLang.trim(),
      });
      if (newPassword) {
        body.set('password', newPassword);
      }
      const res = await fetch('/me', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/x-www-form-urlencoded',
          'X-Requested-With': 'XMLHttpRequest',
        },
        body: body.toString(),
      });
      if (res.ok) {
        newPassword = '';
        toast.success('Perfil atualizado com sucesso!');
        await loadUser();
      } else {
        toast.error('Falha ao guardar alterações do perfil.');
      }
    } catch {
      toast.error('Erro de rede ao guardar perfil.');
    } finally {
      saving = false;
    }
  }

  async function deletePasskey(id) {
    try {
      const res = await fetch(`/api/auth/passkeys/${id}`, { method: 'DELETE' });
      if (res.ok) {
        passkeys = passkeys.filter(p => p.id !== id);
        toast.info('Passkey removida.');
      }
    } catch {}
  }

  onMount(() => {
    loadUser();
    loadPasskeys();
    loadOfflineBooks();
    loadStats();
  });
</script>

<div class="profile-container">
  <div class="profile-header">
    <div>
      <h1 class="editorial-title">Perfil & Conta</h1>
      <p class="profile-sub">
        {#if currentUser?.authenticated}
          Sessão iniciada como <strong>{currentUser.name}</strong>
          {#if currentUser.is_admin}
            <span class="badge badge-accent" style="margin-left: 8px;">Administrador</span>
          {/if}
        {:else}
          A carregar dados da conta...
        {/if}
      </p>
    </div>

    <div class="profile-actions">
      {#if currentUser?.is_admin}
        <button type="button" class="btn btn-secondary" on:click={() => dispatch('openSystem')}>
          Definições do Sistema
        </button>
      {/if}
      <a href="/logout" class="btn btn-danger">Terminar Sessão</a>
    </div>
  </div>

  <div class="profile-grid">
    <!-- Account Form -->
    <form class="profile-card" on:submit|preventDefault={saveProfile}>
      <h2 class="editorial-title">Dados Pessoais & Leitor</h2>

      <label class="field">
        <span>Email</span>
        <input type="email" bind:value={email} placeholder="email@exemplo.com" />
      </label>

      <label class="field">
        <span>Email Kindle / E-Reader</span>
        <input type="email" bind:value={kindleMail} placeholder="nome@kindle.com" />
      </label>

      <div class="field-row">
        <label class="field">
          <span>Idioma da Interface</span>
          <select bind:value={locale}>
            <option value="pt">Português</option>
            <option value="en">English</option>
            <option value="es">Español</option>
            <option value="fr">Français</option>
          </select>
        </label>

        <label class="field">
          <span>Idioma Preferido dos Livros</span>
          <input type="text" bind:value={defaultLang} placeholder="por, eng..." />
        </label>
      </div>

      <label class="field">
        <span>Nova Palavra-passe (opcional)</span>
        <input type="password" bind:value={newPassword} placeholder="Deixar vazio para manter a atual" />
      </label>

      <div class="form-footer">
        <button type="submit" class="btn btn-primary" disabled={saving}>
          {saving ? 'A guardar...' : 'Guardar Alterações'}
        </button>
      </div>
    </form>

    <!-- Security & Sync Summary -->
    <div class="profile-side">
      <div class="profile-card">
        <h2 class="editorial-title">Passkeys & Segurança</h2>
        {#if loadingPasskeys}
          <p class="muted">A carregar passkeys...</p>
        {:else if passkeys.length === 0}
          <p class="muted">Nenhuma passkey registada nesta conta. Podes registar uma em <strong>Sistema → Automação CWA</strong>.</p>
        {:else}
          <div class="pk-list">
            {#each passkeys as pk}
              <div class="pk-row">
                <span>{pk.name || 'Passkey'}</span>
                <button type="button" class="btn btn-secondary btn-sm" on:click={() => deletePasskey(pk.id)}>Remover</button>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="profile-card">
        <h2 class="editorial-title">Metas de Leitura</h2>
        <div style="display:flex; align-items:center; gap:10px; flex-wrap:wrap;">
          <input type="number" min="1" max="500" bind:value={readingGoal} style="width:72px; height:34px; background:var(--bg-primary); border:1px solid var(--border-secondary); border-radius:6px; color:var(--text-primary); padding:0 8px; text-align:center;" />
          <span class="muted" style="flex:1;">livros/ano ({booksReadCount} lidos • {goalPct}%)</span>
          <input type="number" min="1" max="100" bind:value={monthlyGoal} style="width:64px; height:34px; background:var(--bg-primary); border:1px solid var(--border-secondary); border-radius:6px; color:var(--text-primary); padding:0 8px; text-align:center;" />
          <span class="muted">livros/mês ({booksReadMonth}/{monthlyGoal})</span>
          <button type="button" class="btn btn-secondary btn-sm" on:click={saveGoal}>Guardar</button>
        </div>
        <div style="height:8px; border-radius:999px; background:var(--bg-primary); overflow:hidden; border:1px solid var(--border-primary); margin-top:8px;">
          <div style="height:100%; width:{goalPct}%; background:var(--accent); transition:width 0.3s ease;"></div>
        </div>
        <div style="height:6px; border-radius:999px; background:var(--bg-primary); overflow:hidden; border:1px solid var(--border-primary); margin-top:6px;">
          <div style="height:100%; width:{monthGoalPct}%; background:#10b981; transition:width 0.3s ease;"></div>
        </div>
        <div class="muted" style="font-size:12px; margin-top:8px;">
          Em leitura ativa: <strong>{inProgressCount}</strong> • Concluídos recentes: <strong>{completedBooks.length}</strong>
        </div>
        {#if completedBooks.length > 0}
          <div style="margin-top:8px; display:flex; flex-direction:column; gap:4px; max-height:130px; overflow-y:auto;">
            {#each completedBooks.slice(0, 5) as cb}
              <div style="font-size:12px; display:flex; justify-content:space-between; gap:8px; color:var(--text-secondary);">
                <span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">✓ {cb.title}{cb.author ? ` — ${cb.author}` : ''}</span>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <div class="profile-card">
        <h2 class="editorial-title">KOReader, Kobo & OPDS</h2>
        <p class="muted">
          Configura o teu e-reader com os endereços abaixo para sincronizar progresso e catálogo automaticamente:
        </p>
        <div class="pk-list">
          <div class="pk-row">
            <span><strong>KOReader Sync</strong></span>
            <button type="button" class="btn btn-secondary btn-sm" on:click={() => copySyncUrl('')}>Copiar URL</button>
          </div>
          <div class="pk-row">
            <span><strong>Catálogo OPDS</strong></span>
            <button type="button" class="btn btn-secondary btn-sm" on:click={() => copySyncUrl('/opds')}>Copiar /opds</button>
          </div>
        </div>
        {#if currentUser?.downloads !== undefined}
          <div class="stat-pill">Transferências registadas: <strong>{currentUser.downloads}</strong></div>
        {/if}
      </div>

      <div class="profile-card">
        <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
          <h2 class="editorial-title">Armazenamento Offline</h2>
          {#if offlineBooks.length > 0}
            <button type="button" class="btn btn-secondary btn-sm" on:click={clearOfflineStorage}>Limpar Tudo</button>
          {/if}
        </div>
        {#if offlineBooks.length === 0}
          <p class="muted">Nenhum livro guardado offline neste dispositivo. Abre um livro e clica em <strong>Offline</strong> no leitor.</p>
        {:else}
          <p class="muted">{offlineBooks.length} {offlineBooks.length === 1 ? 'livro guardado' : 'livros guardados'} ({offlineTotalMB} MB)</p>
          <div class="pk-list">
            {#each offlineBooks as ob}
              <div class="pk-row">
                <a href={`/read/${ob.bookId}/${ob.format}`} style="color:var(--text-primary); text-decoration:none; font-weight:500;">
                  {ob.title} <span style="color:var(--accent); font-size:11px;">({ob.format.toUpperCase()})</span>
                </a>
                <button type="button" class="btn btn-secondary btn-sm" on:click={() => removeOfflineItem(ob)}>Remover</button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
</div>

<style>
  .profile-container {
    max-width: 1120px;
    margin: 0 auto;
    padding: 8px 24px 72px;
  }

  .profile-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    gap: 16px;
    flex-wrap: wrap;
    margin-bottom: 24px;
    padding-bottom: 16px;
    border-bottom: 1px solid var(--border-primary);
  }

  .profile-header h1 {
    font-size: 26px;
    font-weight: 700;
    color: var(--text-primary);
  }

  .profile-sub {
    font-size: 13px;
    color: var(--text-secondary);
    margin-top: 4px;
  }

  .profile-actions {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
  }

  .profile-grid {
    display: grid;
    grid-template-columns: 1.4fr 1fr;
    gap: 20px;
    align-items: start;
  }

  .profile-side {
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .profile-card {
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-lg);
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .profile-card h2 {
    font-size: 18px;
    font-weight: 700;
    color: var(--text-primary);
    margin-bottom: 2px;
  }

  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .field input, .field select {
    height: 38px;
    background: var(--bg-primary);
    border: 1px solid var(--border-secondary);
    border-radius: var(--radius-md);
    padding: 0 12px;
    color: var(--text-primary);
    font-size: 13px;
    outline: none;
  }

  .field input:focus, .field select:focus {
    border-color: var(--accent);
  }

  .field-row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }

  .form-footer {
    display: flex;
    justify-content: flex-end;
    margin-top: 4px;
  }

  .muted {
    font-size: 13px;
    color: var(--text-secondary);
    line-height: 1.5;
  }

  .pk-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .pk-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 8px 12px;
    border-radius: var(--radius-md);
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    font-size: 13px;
  }

  .stat-pill {
    font-size: 12px;
    color: var(--text-secondary);
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-md);
    padding: 8px 12px;
    align-self: flex-start;
  }

  @media (max-width: 820px) {
    .profile-container { padding: 8px 14px 72px; }
    .profile-grid, .field-row { grid-template-columns: 1fr; }
  }
</style>
