<script>
  // @ts-nocheck
  import { onMount, onDestroy } from 'svelte';

  let items = [];
  let loading = true;
  let title = '';
  let author = '';
  let preferredFormat = 'EPUB';
  let adding = false;
  let checking = false;
  let msg = '';
  let sse = null;

  onMount(() => {
    loadWishlist();
    if (typeof EventSource !== 'undefined') {
      sse = new EventSource('/api/events');
      sse.addEventListener('wishlist.grabbed', () => {
        loadWishlist();
      });
    }
  });

  onDestroy(() => {
    if (sse) sse.close();
  });

  async function loadWishlist() {
    loading = true;
    try {
      const res = await fetch('/api/wishlist');
      if (res.ok) {
        const data = await res.json();
        items = data.items || [];
      } else {
        msg = 'Autenticação necessária para aceder à Lista de Desejos.';
      }
    } catch (_) {
      msg = 'Erro ao carregar Lista de Desejos.';
    } finally {
      loading = false;
    }
  }

  async function addItem() {
    if (!title.trim()) return;
    adding = true;
    msg = '';
    try {
      const res = await fetch('/api/wishlist', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          title: title.trim(),
          author: author.trim(),
          preferred_format: preferredFormat
        })
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        title = '';
        author = '';
        msg = '✓ Livro adicionado à Lista de Desejos!';
        await loadWishlist();
      } else {
        msg = data.error || 'Erro ao adicionar livro.';
      }
    } catch (_) {
      msg = 'Erro de comunicação.';
    } finally {
      adding = false;
    }
  }

  async function removeItem(id) {
    try {
      const res = await fetch(`/api/wishlist/${id}`, { method: 'DELETE' });
      if (res.ok) {
        items = items.filter(i => i.id !== id);
      }
    } catch (_) {}
  }

  async function checkNow() {
    checking = true;
    msg = 'A procurar livros desejados nas fontes ativas...';
    try {
      const res = await fetch('/api/wishlist/check', { method: 'POST' });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        msg = `✓ Verificação concluída: ${data.grabbed || 0} livro(s) enviado(s) para a fila de download.`;
        await loadWishlist();
      } else {
        msg = data.error || 'Erro ao verificar fontes.';
      }
    } catch (_) {
      msg = 'Erro de comunicação.';
    } finally {
      checking = false;
    }
  }
</script>

<div class="wishlist-view" style="max-width: 960px; margin: 0 auto; padding: 24px;">
  <div class="glass" style="padding: 24px; border-radius: 16px; margin-bottom: 20px;">
    <div style="display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 12px; margin-bottom: 16px;">
      <div>
        <h2 style="margin: 0; font-size: 20px;">Lista de Desejos &amp; Auto-Grab</h2>
        <p style="margin: 4px 0 0; color: var(--text-secondary); font-size: 13px;">
          Monitoriza automaticamente Z-Library, Anna's Archive, Standard Ebooks, OPDS e Prowlarr a cada 30 minutos.
        </p>
      </div>
      <button class="btn btn-primary" on:click={checkNow} disabled={checking}>
        {checking ? 'A procurar...' : 'Procurar Agora'}
      </button>
    </div>

    <div style="display: flex; gap: 10px; flex-wrap: wrap;">
      <input type="text" class="form-control" placeholder="Título do livro..." bind:value={title} style="flex: 2; min-width: 200px;" />
      <input type="text" class="form-control" placeholder="Autor (opcional)" bind:value={author} style="flex: 1.5; min-width: 160px;" />
      <select class="form-control" bind:value={preferredFormat} style="width: 110px;">
        <option value="EPUB">EPUB</option>
        <option value="PDF">PDF</option>
        <option value="MOBI">MOBI</option>
        <option value="CBZ">CBZ</option>
      </select>
      <button class="btn btn-primary" on:click={addItem} disabled={adding || !title.trim()}>
        {adding ? 'A guardar...' : '+ Adicionar'}
      </button>
    </div>

    {#if msg}
      <div style="margin-top: 12px; padding: 10px 14px; border-radius: 8px; background: var(--accent-glow); color: var(--accent); font-size: 13px;">
        {msg}
      </div>
    {/if}
  </div>

  <div class="glass" style="padding: 20px; border-radius: 16px;">
    {#if loading}
      <p style="color: var(--text-secondary); text-align: center; padding: 24px;">A carregar lista de desejos...</p>
    {:else if items.length === 0}
      <p style="color: var(--text-secondary); text-align: center; padding: 32px;">Nenhum livro na lista de desejos.</p>
    {:else}
      <div style="overflow-x: auto;">
      <table class="table" style="width: 100%; border-collapse: collapse;">
        <thead>
          <tr style="border-bottom: 1px solid var(--border-primary); text-align: left; font-size: 12px; color: var(--text-secondary);">
            <th style="padding: 10px;">Título</th>
            <th style="padding: 10px;">Autor</th>
            <th style="padding: 10px;">Formato</th>
            <th style="padding: 10px;">Estado</th>
            <th style="padding: 10px; text-align: right;">Ações</th>
          </tr>
        </thead>
        <tbody>
          {#each items as it (it.id)}
            <tr style="border-bottom: 1px solid var(--border-primary);">
              <td style="padding: 10px; font-weight: 600;">{it.title}</td>
              <td style="padding: 10px; color: var(--text-secondary);">{it.author || '—'}</td>
              <td style="padding: 10px;"><code>{it.preferred_format}</code></td>
              <td style="padding: 10px;">
                <span style="padding: 2px 8px; border-radius: 999px; font-size: 11px; background: {it.status === 'grabbed' ? 'rgba(16,185,129,0.2)' : 'rgba(245,158,11,0.2)'}; color: {it.status === 'grabbed' ? '#34d399' : '#fbbf24'};">
                  {it.status === 'grabbed' ? '✓ Capturado' : 'À procura'}
                </span>
              </td>
              <td style="padding: 10px; text-align: right;">
                <button class="btn btn-danger btn-sm" on:click={() => removeItem(it.id)}>Remover</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      </div>
    {/if}
  </div>
</div>
