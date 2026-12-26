/**
 * Svelte action to trap keyboard focus inside a modal/dialog and restore focus on close.
 * @param {HTMLElement} node
 * @param {{ active?: boolean, onEscape?: () => void }} [options]
 */
export function focusTrap(node, options = {}) {
  let opts = options;
  const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;

  const FOCUSABLE_SELECTOR = [
    'a[href]',
    'button:not([disabled])',
    'input:not([disabled]):not([type="hidden"])',
    'select:not([disabled])',
    'textarea:not([disabled])',
    '[tabindex]:not([tabindex="-1"])'
  ].join(', ');

  function getFocusable() {
    return Array.from(node.querySelectorAll(FOCUSABLE_SELECTOR)).filter(
      (el) => el instanceof HTMLElement && el.offsetParent !== null
    );
  }

  function focusInitial() {
    if (opts.active === false) return;
    const focusable = getFocusable();
    if (focusable.length > 0) {
      focusable[0].focus();
    } else {
      if (!node.hasAttribute('tabindex')) node.setAttribute('tabindex', '-1');
      node.focus();
    }
  }

  function handleKeydown(e) {
    if (opts.active === false) return;
    if (e.key === 'Escape' && typeof opts.onEscape === 'function') {
      e.preventDefault();
      e.stopPropagation();
      opts.onEscape();
      return;
    }
    if (e.key !== 'Tab') return;
    const focusable = getFocusable();
    if (focusable.length === 0) {
      e.preventDefault();
      return;
    }
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (e.shiftKey) {
      if (document.activeElement === first || !node.contains(document.activeElement)) {
        e.preventDefault();
        last.focus();
      }
    } else if (document.activeElement === last || !node.contains(document.activeElement)) {
      e.preventDefault();
      first.focus();
    }
  }

  requestAnimationFrame(focusInitial);
  node.addEventListener('keydown', handleKeydown);

  return {
    update(newOptions = {}) {
      opts = newOptions;
    },
    destroy() {
      node.removeEventListener('keydown', handleKeydown);
      if (previousFocus && typeof previousFocus.focus === 'function') {
        previousFocus.focus();
      }
    }
  };
}
