<script>
  // @ts-nocheck
  export let sources = [];
  export let isAdmin = false;
  export let tgConfig = {};
  export let tgTokenInput = '';
  export let tgSaving = false;
  export let configForms = {};
  export let isSaving = {};
  export let saveFeedback = {};
  export let isTesting = {};
  export let testFeedback = {};
  export let showSecretMap = {};
  export let zlibQuota = null;
  export let zlibEmail = '';
  export let zlibPassword = '';
  export let zlibLoggingIn = false;

  export let saveTelegramConfig = () => {};
  export let saveConfig = () => {};
  export let testConnection = () => {};
  export let loginZLibrary = () => {};
</script>

<div class="cwa-settings-section">
  <h2 class="cwa-panel-title">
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
            Encaminha ficheiros EPUB/PDF/MOBI/CBZ enviados para o teu bot do Telegram diretamente para a pasta de ingestão.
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
          class="cwa-input"
          placeholder={tgConfig.has_token ? 'Token guardado (deixar vazio para manter)' : 'Token do @BotFather (ex: 123456:ABC...)'}
          bind:value={tgTokenInput}
          style="flex: 2; min-width: 220px;"
        />
        <input
          type="number"
          class="cwa-input"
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

      <div class="cwa-setting-row" style="flex-direction: column; align-items: stretch; gap: 14px; margin-bottom: 20px; padding-bottom: 20px; border-bottom: 1px solid var(--border-primary);">
        <div style="display: flex; justify-content: space-between; align-items: flex-start;">
          <div class="cwa-setting-info">
            <div class="cwa-setting-title">
              {s.name}
              <span class="cwa-badge {s.enabled && s.configured ? 'cwa-badge-info' : 'cwa-badge-warning'}" style="margin-left: 8px;">
                {s.enabled && s.configured ? 'Ativo' : s.configured ? 'Desativado' : 'Requer Chave API'}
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
                  <label for="input-{s.id}-{f.key}" style="font-size: 12px; font-weight: 600; color: var(--text-secondary);">
                    {f.label}
                  </label>
                  {#if f.secret}
                    <button type="button" on:click={() => { showSecretMap[s.id + '_' + f.key] = !showSecretMap[s.id + '_' + f.key]; }} style="font-size: 11px; color: var(--accent); background: none; border: none; padding: 0; cursor: pointer;">
                      {showSecretMap[s.id + '_' + f.key] ? 'Ocultar' : 'Mostrar'}
                    </button>
                  {/if}
                </div>

                <input
                  id="input-{s.id}-{f.key}"
                  type={f.secret && !showSecretMap[s.id + '_' + f.key] ? 'password' : 'text'}
                  class="cwa-input"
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
                  <input type="email" class="cwa-input" placeholder="Email Z-Library" bind:value={zlibEmail} style="flex: 1; min-width: 160px;" />
                  <input type="password" class="cwa-input" placeholder="Palavra-passe" bind:value={zlibPassword} style="flex: 1; min-width: 140px;" />
                  <button type="button" class="btn btn-primary btn-sm" on:click={loginZLibrary} disabled={zlibLoggingIn}>
                    {zlibLoggingIn ? 'A entrar...' : 'Entrar e Guardar Cookies'}
                  </button>
                </div>
              </div>
            {/if}

            {#if s.id === 'annas'}
              <div class="cwa-hint-box">
                <strong>Mirrors Recomendados:</strong>
                <div style="display: flex; gap: 6px; margin-top: 4px; flex-wrap: wrap;">
                  {#each ['https://annas-archive.li', 'https://annas-archive.se', 'https://annas-archive.org'] as mirror}
                    <button class="btn btn-secondary btn-sm" type="button" on:click={() => { form.values.base_url = mirror; configForms = { ...configForms }; }}>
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
                <button class="btn btn-secondary" type="button" on:click={() => testConnection(s.id)} disabled={testing || saving}>
                  {testing ? 'A testar ligação...' : 'Testar Ligação'}
                </button>
                <button class="btn btn-primary" type="button" on:click={() => saveConfig(s.id)} disabled={saving}>
                  {saving ? 'A guardar...' : 'Guardar Definições'}
                </button>
              </div>
            {/if}
          </div>
        {:else}
          <div style="font-size: 13px; color: var(--text-muted); padding-top: 6px;">
            Serviço público sem necessidade de chave API ou credenciais.
          </div>
        {/if}
      </div>
    {/each}
  </div>
</div>

<style>
  .cwa-panel-title {
    font-size: 18px;
    font-weight: 700;
    letter-spacing: -0.3px;
    color: var(--text-primary);
    margin: 0 0 16px;
    padding-bottom: 12px;
    border-bottom: 1px solid var(--border-primary);
  }
  .cwa-setting-row {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .cwa-setting-title {
    font-size: 14.5px;
    font-weight: 600;
    color: var(--text-primary);
    margin-bottom: 3px;
    display: flex;
    align-items: center;
  }
  .cwa-setting-desc {
    font-size: 12.5px;
    color: var(--text-secondary);
    line-height: 1.4;
  }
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
    inset: 0;
    background-color: var(--border-secondary);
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
    background-color: #ffffff;
    transition: 0.25s ease;
    border-radius: 50%;
  }
  .cwa-switch input:checked + .cwa-slider {
    background-color: var(--accent);
  }
  .cwa-switch input:checked + .cwa-slider:before {
    transform: translateX(20px);
  }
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
    background: rgba(22, 163, 74, 0.14);
    border: 1px solid rgba(22, 163, 74, 0.3);
    color: #22c55e;
  }
  .cwa-alert-warning {
    background: rgba(217, 119, 6, 0.14);
    border: 1px solid rgba(217, 119, 6, 0.3);
    color: var(--accent);
  }
  .cwa-hint-box {
    background: var(--accent-glow);
    border: 1px solid var(--border-secondary);
    border-radius: 6px;
    padding: 8px 12px;
    font-size: 12px;
    color: var(--text-primary);
  }
  .cwa-fields-group {
    background: var(--bg-primary);
    border: 1px solid var(--border-primary);
    border-radius: 10px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .cwa-field-row {
    max-width: 540px;
  }
</style>
