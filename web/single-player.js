// An exclusive upgrade is also a tab lock on plain HTTP LAN origins, where
// Web Locks can be unavailable. Only the opener that performed the upgrade
// owns the player. Keeping that connection open queues the next upgrade.
function claimWithIndexedDB(name) {
  return new Promise((resolve, reject) => {
    function open(version) {
      let upgraded = false
      const request = version === undefined ? indexedDB.open(name) : indexedDB.open(name, version)
      request.onupgradeneeded = () => { upgraded = true }
      request.onerror = () => {
        if (request.error.name === 'VersionError') open()
        else reject(request.error)
      }
      request.onsuccess = () => {
        const db = request.result
        if (upgraded) return resolve(db)
        const next = db.version + 1
        db.close()
        open(next)
      }
    }
    open()
  })
}

export async function runSinglePlayer(start, waiting) {
  const name = 'cloudy-player:' + new URL('./', import.meta.url).pathname
  const timer = setTimeout(waiting, 350)
  const run = async () => {
    clearTimeout(timer)
    // A discarded document releases its locks automatically. A document in
    // the back/forward cache must release ownership and reacquire on return.
    let leave
    const left = new Promise(resolve => { leave = resolve })
    const restore = e => { if (e.persisted) location.reload() }
    window.addEventListener('pageshow', restore)
    window.addEventListener('pagehide', leave, {once:true})
    try { await Promise.race([start(), left]) }
    finally { window.removeEventListener('pagehide', leave) }
  }
  try {
    if (navigator.locks) {
      await navigator.locks.request(name, run)
      return
    }
    const db = await claimWithIndexedDB(name)
    db.onclose = () => location.reload()
    try { await run() } finally { db.close() }
  } finally {
    clearTimeout(timer)
  }
}
