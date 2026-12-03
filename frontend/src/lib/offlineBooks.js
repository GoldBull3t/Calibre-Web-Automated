// Helper partilhado para guardar/remover livros na CacheStorage PWA para leitura offline.
const OFFLINE_CACHE_NAME = 'cwa-offline-books-v1';

export function getBookStreamUrl(bookId, format) {
  const fmt = (format || 'epub').toLowerCase();
  return `/show/${bookId}/${fmt}/book.${fmt}`;
}

export async function isBookCachedOffline(bookId, format) {
  if (typeof caches === 'undefined') return false;
  try {
    const cache = await caches.open(OFFLINE_CACHE_NAME);
    const hit = await cache.match(getBookStreamUrl(bookId, format));
    return !!hit;
  } catch {
    return false;
  }
}

export async function toggleBookOfflineCache(bookId, format) {
  if (typeof caches === 'undefined') {
    throw new Error('CacheStorage não suportado neste navegador');
  }
  const cache = await caches.open(OFFLINE_CACHE_NAME);
  const streamUrl = getBookStreamUrl(bookId, format);
  const metaUrl = `/api/books/${bookId}`;

  const existing = await cache.match(streamUrl);
  if (existing) {
    await cache.delete(streamUrl);
    await cache.delete(metaUrl);
    return false;
  }

  const res = await fetch(streamUrl, { credentials: 'include' });
  if (!res.ok) {
    throw new Error(`Falha ao transferir ficheiro (${res.status})`);
  }
  await cache.put(streamUrl, res);

  try {
    const metaRes = await fetch(metaUrl, { credentials: 'include' });
    if (metaRes.ok) await cache.put(metaUrl, metaRes);
  } catch {}

  return true;
}
