<script>
  // @ts-nocheck
  import { createEventDispatcher, onDestroy } from 'svelte';
  import { toast } from './toast.js';
  import ConfirmDialog from './ConfirmDialog.svelte';
  let pendingDeleteUser = null;
  import CWASettingsView from './CWASettingsView.svelte';
  import FTSView from './FTSView.svelte';
  import DuplicatesView from './DuplicatesView.svelte';
  import PluginsView from './PluginsView.svelte';
  import StatsView from './StatsView.svelte';

  export let subTab = 'cwa_settings'; // 'cwa_settings' | 'fts' | 'duplicates' | 'plugins' | 'users' | 'stats'
  const dispatch = createEventDispatcher();

  let users = [];
  let loadingUsers = false;
  let usersError = '';
  let showNewUser = false;
  let newUserName = '';
  let newUserEmail = '';
  let newUserPass = '';
  let newUserAdmin = false;
  let creatingUser = false;

  let editingUser = null;
  let editRole = 0;
  let editPassword = '';
  let savingUser = false;

  const ROLE_FLAGS = [
    { flag: 1, label: 'Admin' },
    { flag: 2, label: 'Download' },
    { flag: 4, label: 'Upload' },
    { flag: 8, label: 'Editar' },
    { flag: 64, label: 'Apagar Livros' },
    { flag: 128, label: 'Leitor Web' },
  ];

  function openEditUser(u) {
    editingUser = { ...u };
    editRole = u.role || 0;
    editPassword = '';
  }

  function toggleRoleFlag(flag) {
    editRole = (editRole & flag) ? (editRole & ~flag) : (editRole | flag);
  }

  async function saveEditUser() {
    if (!editingUser) return;
    savingUser = true;
    try {
      const res = await fetch(`/api/admin/users/${editingUser.id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          email: editingUser.email || '',
          kindle_mail: editingUser.kindle_mail || '',
          role: editRole,
          password: editPassword,
        }),
      });
      if (res.ok) {
        toast.success('Permissões atualizadas!');
        editingUser = null;
        await loadUsers();
      } else {
        toast.error('Erro ao atualizar utilizador.');
      }
    } catch {
      toast.error('Erro de rede.');
    } finally {
      savingUser = false;
    }
  }

  async function createUser() {
    if (!newUserName.trim() || !newUserPass) return;
    creatingUser = true;
    try {
      const res = await fetch('/api/admin/users', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: newUserName.trim(),
          email: newUserEmail.trim(),
          password: newUserPass,
          is_admin: newUserAdmin,
        }),
      });
      if (res.ok) {
        toast.success(`Utilizador "${newUserName.trim()}" criado!`);
        newUserName = '';
        newUserEmail = '';
        newUserPass = '';
        newUserAdmin = false;
        showNewUser = false;
        await loadUsers();
      } else {
        const d = await res.json().catch(() => ({}));
        toast.error(d.error || 'Erro ao criar utilizador.');
      }
    } catch {
      toast.error('Erro de rede ao criar utilizador.');
    } finally {
      creatingUser = false;
    }
  }

  async function deleteUser(u, skipConfirm = false) {
    if (!skipConfirm) {
      pendingDeleteUser = u;
      return;
    }
    try {
      const res = await fetch(`/api/admin/users/${u.id}`, { method: 'DELETE' });
      if (res.ok) {
        users = users.filter(x => x.id !== u.id);
        toast.info('Utilizador removido.');
      } else {
        const d = await res.json().catch(() => ({}));
        toast.error(d.error || 'Não foi possível remover.');
      }
    } catch {}
  }

  async function loadUsers() {
    loadingUsers = true;
    usersError = '';
    try {
      const res = await fetch('/api/admin/users');
      if (res.ok) {
        const data = await res.json();
        users = data.users || [];
      } else {
        usersError = 'Acesso reservado a administradores.';
      }
    } catch {
      usersError = 'Erro ao carregar utilizadores.';
    } finally {
      loadingUsers = false;
    }
  }

  $: if (subTab === 'users' && users.length === 0 && !loadingUsers && !usersError) {
    loadUsers();
  }

  let liveEvents = [];
  let eventSource = null;
  let tasks = [];
  let loadingTasks = false;

  let smtp = { server: '', port: 587, use_ssl: 1, login: '', password: '', from: '', has_password: false };
  let savingSmtp = false;

  async function loadTasks() {
    loadingTasks = true;
    try {
      const res = await fetch('/api/admin/tasks');
      if (res.ok) {
        const d = await res.json();
        tasks = d.tasks || [];
      }
    } catch {} finally {
      loadingTasks = false;
    }
  }

  async function loadSMTP() {
    try {
      const res = await fetch('/api/admin/smtp');
      if (res.ok) {
        const d = await res.json();
        smtp = { ...smtp, ...d, password: '' };
      }
    } catch {}
  }

  async function saveSMTP() {
    savingSmtp = true;
    try {
      const res = await fetch('/api/admin/smtp', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(smtp),
      });
      if (res.ok) {
        toast.success('Configuração SMTP guardada!');
        await loadSMTP();
      } else {
        toast.error('Erro ao guardar SMTP.');
      }
    } catch {
      toast.error('Erro de rede.');
    } finally {
      savingSmtp = false;
    }
  }

  let testingSmtp = false;
  let smtpTestRecipient = '';
  async function testSMTP() {
    testingSmtp = true;
    try {
      const res = await fetch('/api/admin/smtp/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ recipient: smtpTestRecipient.trim() }),
      });
      const d = await res.json().catch(() => ({}));
      if (res.ok && d.success) {
        toast.success(d.message || 'Email de teste enviado!');
      } else {
        toast.error(d.error || 'Falha ao enviar email de teste.');
      }
    } catch {
      toast.error('Erro de rede ao testar SMTP.');
    } finally {
      testingSmtp = false;
    }
  }

  let serverLogs = [];
  let loadingLogs = false;
  async function loadServerLogs() {
    loadingLogs = true;
    try {
      const res = await fetch('/api/admin/logs');
      if (res.ok) {
        const d = await res.json();
        serverLogs = (d.lines || []).slice().reverse();
      }
    } catch {} finally {
      loadingLogs = false;
    }
  }

  function startEventStream() {
    if (eventSource || typeof EventSource === 'undefined') return;
    eventSource = new EventSource('/api/events');
    const record = (type, e) => {
      let msg = e.data;
      try {
        const parsed = JSON.parse(e.data);
        msg = parsed.message || parsed.title || e.data;
      } catch {}
      liveEvents = [{ time: new Date().toLocaleTimeString('pt-PT'), type, msg }, ...liveEvents].slice(0, 80);
    };
    ['book.ingested', 'book.cover_updated', 'source.download', 'cwa.convert', 'cwa.fixer'].forEach(ev => {
      eventSource.addEventListener(ev, (e) => record(ev, e));
    });
    eventSource.onmessage = (e) => record('evento', e);
  }

  $: if (subTab === 'events') {
    startEventStream();
    loadTasks();
  }

  $: if (subTab === 'smtp' && !smtp.server) {
    loadSMTP();
  }

  $: if (subTab === 'logs') {
    loadServerLogs();
  }

  onDestroy(() => {
    if (eventSource) {
      eventSource.close();
      eventSource = null;
    }
  });
</script>

<div class="hub-container">
  <div class="hub-tabs">
    <button type="button" class="hub-tab" class:active={subTab === 'cwa_settings'} on:click={() => subTab = 'cwa_settings'}>
      Automação CWA
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'fts'} on:click={() => subTab = 'fts'}>
      Pesquisa FTS
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'duplicates'} on:click={() => subTab = 'duplicates'}>
      Duplicados
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'plugins'} on:click={() => subTab = 'plugins'}>
      Plugins
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'users'} on:click={() => subTab = 'users'}>
      Utilizadores
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'events'} on:click={() => subTab = 'events'}>
      Tarefas & Eventos
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'smtp'} on:click={() => subTab = 'smtp'}>
      Email (SMTP)
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'logs'} on:click={() => subTab = 'logs'}>
      Logs do Servidor
    </button>
    <button type="button" class="hub-tab" class:active={subTab === 'stats'} on:click={() => subTab = 'stats'}>
      Estatísticas
    </button>
  </div>

  <div class="hub-body">
    {#if subTab === 'cwa_settings'}
      <CWASettingsView />
    {:else if subTab === 'fts'}
      <FTSView on:selectBook={(e) => dispatch('selectBook', e.detail)} on:readBook={(e) => dispatch('readBook', e.detail)} />
    {:else if subTab === 'duplicates'}
      <DuplicatesView />
    {:else if subTab === 'plugins'}
      <PluginsView />
    {:else if subTab === 'users'}
      <div class="users-panel">
        <div class="users-head">
          <div>
            <h2 class="editorial-title">Administração de Utilizadores</h2>
            <p>Contas registadas e permissões de acesso.</p>
          </div>
          <div style="display:flex; gap:8px;">
            <button type="button" class="btn btn-primary btn-sm" on:click={() => showNewUser = !showNewUser}>
              {showNewUser ? 'Cancelar' : '+ Novo Utilizador'}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" on:click={loadUsers} disabled={loadingUsers}>
              {loadingUsers ? 'A carregar...' : 'Atualizar'}
            </button>
          </div>
        </div>

        {#if showNewUser}
          <form class="new-user-form" on:submit|preventDefault={createUser}>
            <input type="text" bind:value={newUserName} placeholder="Nome de utilizador" required />
            <input type="email" bind:value={newUserEmail} placeholder="Email (opcional)" />
            <input type="password" bind:value={newUserPass} placeholder="Palavra-passe" required />
            <label class="admin-check">
              <input type="checkbox" bind:checked={newUserAdmin} />
              <span>Admin</span>
            </label>
            <button type="submit" class="btn btn-primary btn-sm" disabled={creatingUser}>
              {creatingUser ? 'A criar...' : 'Criar'}
            </button>
          </form>
        {/if}

        {#if usersError}
          <p class="users-msg">{usersError}</p>
        {:else if loadingUsers && users.length === 0}
          <p class="users-msg">A carregar utilizadores...</p>
        {:else if users.length === 0}
          <p class="users-msg">Nenhum utilizador encontrado.</p>
        {:else}
          <div class="users-table-wrap">
            <table class="users-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Utilizador</th>
                  <th>Email</th>
                  <th>Email Kindle</th>
                  <th>Perfil</th>
                  <th>Ações</th>
                </tr>
              </thead>
              <tbody>
                {#each users as u}
                  <tr>
                    <td>#{u.id}</td>
                    <td><strong>{u.name}</strong></td>
                    <td>{u.email || '—'}</td>
                    <td>{u.kindle_mail || '—'}</td>
                    <td>
                      {#if u.is_admin}
                        <span class="badge badge-accent">Admin</span>
                      {:else}
                        <span class="badge badge-warning">Leitor</span>
                      {/if}
                    </td>
                    <td>
                      <div style="display:flex; gap:6px;">
                        <button type="button" class="btn btn-secondary btn-sm" style="height:28px; padding:0 10px; font-size:12px;" on:click={() => openEditUser(u)}>
                          Permissões
                        </button>
                        {#if u.id !== 1}
                          <button type="button" class="btn btn-danger btn-sm" style="height:28px; padding:0 10px; font-size:12px;" on:click={() => deleteUser(u)}>
                            Remover
                          </button>
                        {/if}
                      </div>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}

        {#if editingUser}
          <div class="new-user-form" style="margin-top:16px; flex-direction:column; align-items:stretch;">
            <div style="display:flex; justify-content:space-between; align-items:center;">
              <strong>Editar Permissões — {editingUser.name}</strong>
              <button type="button" class="btn btn-secondary btn-sm" on:click={() => editingUser = null}>Fechar</button>
            </div>
            <div style="display:flex; gap:12px; flex-wrap:wrap; padding:6px 0;">
              {#each ROLE_FLAGS as rf}
                <label class="admin-check">
                  <input type="checkbox" checked={(editRole & rf.flag) !== 0} on:change={() => toggleRoleFlag(rf.flag)} />
                  <span>{rf.label}</span>
                </label>
              {/each}
            </div>
            <div style="display:flex; gap:8px; flex-wrap:wrap;">
              <input type="password" bind:value={editPassword} placeholder="Nova palavra-passe (opcional)" />
              <button type="button" class="btn btn-primary btn-sm" on:click={saveEditUser} disabled={savingUser}>
                {savingUser ? 'A guardar...' : 'Guardar Permissões'}
              </button>
            </div>
          </div>
        {/if}
      </div>
    {:else if subTab === 'events'}
      <div class="users-panel" style="margin-bottom: 16px;">
        <div class="users-head">
          <div>
            <h2 class="editorial-title">Estado das Tarefas em Background</h2>
            <p>Conversão, reparação de EPUB e fila de transferências.</p>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" on:click={loadTasks} disabled={loadingTasks}>
            {loadingTasks ? 'A atualizar...' : 'Atualizar'}
          </button>
        </div>
        <div style="display:grid; grid-template-columns:repeat(auto-fit, minmax(220px, 1fr)); gap:12px;">
          {#each tasks as t}
            <div style="padding:12px; border-radius:8px; background:var(--bg-primary); border:1px solid var(--border-primary);">
              <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:4px;">
                <strong style="font-size:13px;">{t.name}</strong>
                <span class="badge {t.running ? 'badge-accent' : 'badge-success'}">{t.running ? 'Ativa' : 'Inativa'}</span>
              </div>
              <div style="font-size:12px; color:var(--text-secondary);">{t.message || (t.total ? `${t.progress}/${t.total}` : 'Sem atividade recente')}</div>
            </div>
          {/each}
        </div>
      </div>

      <div class="users-panel">
        <div class="users-head">
          <div>
            <h2 class="editorial-title">Monitor de Eventos em Tempo Real (SSE)</h2>
            <p>Acompanhar ingestão, capas, transferências e conversões em direto.</p>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" on:click={() => liveEvents = []}>Limpar</button>
        </div>
        {#if liveEvents.length === 0}
          <p class="users-msg">Ligado a <code>/api/events</code>. À espera de novos eventos do servidor...</p>
        {:else}
          <div style="display:flex; flex-direction:column; gap:6px; max-height:420px; overflow-y:auto;">
            {#each liveEvents as ev}
              <div style="display:flex; gap:10px; padding:8px 12px; border-radius:8px; background:var(--bg-primary); border:1px solid var(--border-primary); font-size:12px;">
                <span style="color:var(--text-muted); font-family:var(--font-mono);">{ev.time}</span>
                <span class="badge badge-accent">{ev.type}</span>
                <span style="color:var(--text-primary);">{ev.msg}</span>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {:else if subTab === 'smtp'}
      <form class="users-panel" on:submit|preventDefault={saveSMTP}>
        <div class="users-head">
          <div>
            <h2 class="editorial-title">Servidor de Email (SMTP / Send-to-Kindle)</h2>
            <p>Configuração usada para enviar livros por email para Kindle ou Kobo.</p>
          </div>
          <div style="display:flex; gap:8px; align-items:center; flex-wrap:wrap;">
            <input type="email" bind:value={smtpTestRecipient} placeholder="Email para teste (opcional)" style="height:32px; padding:0 10px; border-radius:6px; border:1px solid var(--border-secondary); background:var(--bg-primary); color:var(--text-primary); font-size:12px;" />
            <button type="button" class="btn btn-secondary btn-sm" on:click={testSMTP} disabled={testingSmtp}>
              {testingSmtp ? 'A testar...' : 'Testar SMTP'}
            </button>
            <button type="submit" class="btn btn-primary btn-sm" disabled={savingSmtp}>
              {savingSmtp ? 'A guardar...' : 'Guardar SMTP'}
            </button>
          </div>
        </div>
        <div style="display:grid; grid-template-columns:repeat(auto-fit, minmax(220px, 1fr)); gap:12px;">
          <label class="smtp-field">
            <span>Servidor SMTP</span>
            <input type="text" bind:value={smtp.server} placeholder="smtp.gmail.com" />
          </label>
          <label class="smtp-field">
            <span>Porta</span>
            <input type="number" bind:value={smtp.port} placeholder="587" />
          </label>
          <label class="smtp-field">
            <span>Segurança</span>
            <select bind:value={smtp.use_ssl}>
              <option value={1}>TLS / STARTTLS</option>
              <option value={2}>SSL Direto (465)</option>
              <option value={0}>Sem encriptação</option>
            </select>
          </label>
          <label class="smtp-field">
            <span>Utilizador / Login</span>
            <input type="text" bind:value={smtp.login} placeholder="utilizador@exemplo.com" />
          </label>
          <label class="smtp-field">
            <span>Palavra-passe {smtp.has_password ? '(configurada)' : ''}</span>
            <input type="password" bind:value={smtp.password} placeholder={smtp.has_password ? 'Manter atual' : 'Palavra-passe'} />
          </label>
          <label class="smtp-field">
            <span>Remetente (From)</span>
            <input type="email" bind:value={smtp.from} placeholder="biblioteca@exemplo.com" />
          </label>
        </div>
      </form>
    {:else if subTab === 'logs'}
      <div class="users-panel">
        <div class="users-head">
          <div>
            <h2 class="editorial-title">Logs do Servidor em Tempo Real</h2>
            <p>Últimas {serverLogs.length} linhas registadas pelo servidor (Bot Telegram, Watcher, Z-Library e HTTP).</p>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" on:click={loadServerLogs} disabled={loadingLogs}>
            {loadingLogs ? 'A atualizar...' : 'Atualizar Logs'}
          </button>
        </div>
        <div style="background: rgba(0,0,0,0.45); border: 1px solid var(--border-primary); border-radius: 10px; padding: 12px; max-height: 460px; overflow-y: auto; font-family: monospace; font-size: 12px; line-height: 1.5; color: #cbd5e1;">
          {#if serverLogs.length === 0}
            <span style="color: #64748b;">Sem logs registados nesta sessão ainda.</span>
          {:else}
            {#each serverLogs as line}
              <div style="border-bottom: 1px solid rgba(255,255,255,0.04); padding: 2px 0; word-break: break-word;">{line}</div>
            {/each}
          {/if}
        </div>
      </div>
    {:else}
      <StatsView />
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

  .users-panel {
    background: var(--bg-card);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-lg);
    padding: 20px;
  }

  .users-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    margin-bottom: 16px;
  }

  .users-head h2 {
    font-size: 18px;
    color: var(--text-primary);
  }

  .users-head p, .users-msg {
    font-size: 13px;
    color: var(--text-secondary);
  }

  .users-table-wrap {
    overflow-x: auto;
  }

  .users-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }

  .users-table th, .users-table td {
    text-align: left;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border-primary);
  }

  .users-table th {
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-muted);
  }

  .new-user-form {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    align-items: center;
    padding: 12px;
    margin-bottom: 16px;
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    border-radius: var(--radius-md);
  }

  .new-user-form input[type="text"],
  .new-user-form input[type="email"],
  .new-user-form input[type="password"] {
    height: 34px;
    background: var(--bg-card);
    border: 1px solid var(--border-secondary);
    border-radius: 6px;
    padding: 0 10px;
    color: var(--text-primary);
    font-size: 13px;
    flex: 1;
    min-width: 150px;
  }

  .admin-check {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    color: var(--text-secondary);
    cursor: pointer;
    padding: 0 6px;
  }

  .smtp-field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .smtp-field input, .smtp-field select {
    height: 36px;
    background: var(--bg-primary);
    border: 1px solid var(--border-secondary);
    border-radius: 6px;
    padding: 0 10px;
    color: var(--text-primary);
    font-size: 13px;
  }

  @media (max-width: 640px) {
    .hub-container { padding: 0 12px 48px; }
  }
</style>

<ConfirmDialog
  open={Boolean(pendingDeleteUser)}
  title="Remover utilizador"
  message={pendingDeleteUser ? `Remover o utilizador "${pendingDeleteUser.name}"?` : ''}
  confirmText="Remover"
  danger={true}
  onConfirm={() => { const u = pendingDeleteUser; pendingDeleteUser = null; if (u) deleteUser(u, true); }}
  onCancel={() => { pendingDeleteUser = null; }}
/>
