<script>
  // @ts-nocheck
  import { createEventDispatcher } from 'svelte';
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
    <button type="button" class="hub-tab" class:active={subTab === 'stats'} on:click={() => subTab = 'stats'}>
      Estatísticas
    </button>
  </div>

  <div class="hub-body">
    {#if subTab === 'cwa_settings'}
      <CWASettingsView />
    {:else if subTab === 'fts'}
      <FTSView on:selectBook={(e) => dispatch('selectBook', e.detail)} />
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
          <button type="button" class="btn btn-secondary btn-sm" on:click={loadUsers} disabled={loadingUsers}>
            {loadingUsers ? 'A carregar...' : 'Atualizar'}
          </button>
        </div>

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
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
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

  @media (max-width: 640px) {
    .hub-container { padding: 0 12px 48px; }
  }
</style>
