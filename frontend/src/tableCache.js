// Entries hold the original promise so concurrent metadata readers share one
// request. Preview requests have their own abort signal and only share results.
function createCache(limit, ttl, sharePending) {
  const entries = new Map()

  function lookup(key) {
    const hit = entries.get(key)
    if (hit && hit.expires > Date.now() && (sharePending || hit.ready)) {
      entries.delete(key)
      entries.set(key, hit)
      return hit.promise
    }

    entries.delete(key)
  }

  function read(connId, key, load, signal) {
    const hit = lookup(key)
    if (hit) return hit
    const entry = { connId, expires: Infinity, ready: false }
    entries.set(key, entry)
    if (entries.size > limit) entries.delete(entries.keys().next().value)
    entry.promise = load().then((value) => {
      if (entries.get(key) !== entry) return value
      if (signal?.aborted || (!sharePending && (value?.error || JSON.stringify(value)?.length > 1_000_000))) {
        entries.delete(key)
      } else {
        entry.ready = true
        entry.expires = Date.now() + ttl
      }
      return value
    }).catch((error) => {
      if (entries.get(key) === entry) entries.delete(key)
      throw error
    })
    return entry.promise
  }

  function clear(connId) {
    for (const [key, entry] of entries) {
      if (connId == null || entry.connId === connId) entries.delete(key)
    }
  }

  return { read, lookup, clear }
}

export const catalogCache = createCache(32, 300_000, true)
export const treeCache = createCache(600, 300_000, true)
export const metadataCache = createCache(600, 300_000, true)
export const previewCache = createCache(20, 30_000, false)

export function clearTableCaches(connId) {
  catalogCache.clear(connId)
  treeCache.clear(connId)
  metadataCache.clear(connId)
  previewCache.clear(connId)
}
