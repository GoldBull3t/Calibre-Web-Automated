<script>
  import { focusTrap } from './focusTrap.js';

  let {
    open = false,
    title = 'Confirmar ação',
    message = '',
    confirmText = 'Confirmar',
    cancelText = 'Cancelar',
    danger = false,
    onConfirm = () => {},
    onCancel = () => {}
  } = $props();
</script>

{#if open}
  <div
    class="modal-overlay confirm-overlay"
    role="presentation"
    onclick={(e) => { if (e.target === e.currentTarget) onCancel(); }}
  >
    <div
      class="modal-content confirm-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="confirm-dialog-title"
      aria-describedby="confirm-dialog-desc"
      use:focusTrap={{ onEscape: onCancel }}
    >
      <h3 id="confirm-dialog-title" class="confirm-title">{title}</h3>
      {#if message}
        <p id="confirm-dialog-desc" class="confirm-message">{message}</p>
      {/if}
      <div class="confirm-actions">
        <button type="button" class="btn btn-secondary" onclick={onCancel}>{cancelText}</button>
        <button
          type="button"
          class={danger ? 'btn btn-danger' : 'btn btn-primary'}
          onclick={onConfirm}
        >{confirmText}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .confirm-overlay {
    z-index: 2000;
  }
  .confirm-dialog {
    max-width: 440px;
    padding: 22px 24px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .confirm-title {
    font-size: 16px;
    font-weight: 600;
    color: var(--text-primary);
  }
  .confirm-message {
    font-size: 13px;
    line-height: 1.5;
    color: var(--text-secondary);
  }
  .confirm-actions {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 4px;
  }
</style>
