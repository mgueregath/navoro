// One scheduler per logical connection. The driver owns physical sessions.
const pools = new Map()
const MAX_ACTIVE = 4
const MAX_BACKGROUND = 2

function drain(pool) {
  while (pool.active < MAX_ACTIVE) {
    // Keep the last slot available for SQL even during a metadata burst.
    if (!pool.query.length && pool.active === MAX_ACTIVE - 1) break
    const job = pool.query.shift() || pool.read.shift() ||
      (pool.backgroundActive < MAX_BACKGROUND && pool.background.shift())
    if (!job) break
    job.start()
  }
  if (!pool.active) pools.delete(pool.connId)
}

export function enqueue(connId, load, priority = 'read', signal) {
  if (signal?.aborted) return Promise.reject(signal.reason)
  let pool = pools.get(connId)
  if (!pool) {
    pool = { connId, active: 0, backgroundActive: 0, query: [], read: [], background: [] }
    pools.set(connId, pool)
  }

  return new Promise((resolve, reject) => {
    const queue = pool[priority]
    const cancel = () => {
      const index = queue.indexOf(job)
      if (index !== -1) queue.splice(index, 1)
      signal?.removeEventListener('abort', cancel)
      reject(new DOMException('Request cancelled', 'AbortError'))
    }
    const job = {
      cancel,
      async start() {
        signal?.removeEventListener('abort', cancel)
        pool.active++
        if (priority === 'background') pool.backgroundActive++
        try {
          resolve(await load())
        } catch (error) {
          reject(error)
        } finally {
          pool.active--
          if (priority === 'background') pool.backgroundActive--
          drain(pool)
        }
      },
    }
    signal?.addEventListener('abort', cancel, { once: true })
    queue.push(job)
    drain(pool)
  })
}

export function cancelPending(connId) {
  for (const pool of pools.values()) {
    if (connId != null && connId !== pool.connId) continue
    for (const queue of [pool.query, pool.read, pool.background]) {
      for (const job of [...queue]) job.cancel()
    }
  }
}
