// BrowserFS provides synchronous file operations inside MyGo's render callback.
// Only settings/history survive reloads. Audio spools never enter the settings database.
export async function prepareStorage(go) {
  const script = document.createElement('script')
  script.src = new URL('./vendor/browserfs.min.js', import.meta.url)
  await new Promise((resolve, reject) => {
    script.onload = resolve
    script.onerror = () => reject(new Error('无法加载浏览器存储组件'))
    document.head.append(script)
  })
  const bfs = globalThis.BrowserFS
  const memory = { fs: 'InMemory' }
  const configure = options => new Promise((resolve, reject) =>
    bfs.configure(options, err => err ? reject(err) : resolve()))
  const disk = { fs: 'IndexedDB', options: {storeName: 'cloudy-' + location.pathname} }
  try {
    await configure({fs:'MountableFileSystem', options: {
      '/prefs': {fs:'AsyncMirror', options:{sync:memory, async:disk}},
      '/tmp':memory, '/cache':memory
    }})
  } catch {
    // Private browsing may disable IndexedDB.
    await configure({fs:'MountableFileSystem', options:{'/prefs':memory,'/tmp':memory,'/cache':memory}})
    console.warn('当前浏览器仅在本次打开期间保存 Cloudy 偏好')
  }
  const files = bfs.BFSRequire('fs')
  const Buffer = bfs.BFSRequire('buffer').Buffer
  const original = globalThis.fs
  const dirs = new Map()
  let nextDirectory = 10000000
  const sync = (fn) => (...args) => {
    const callback = args.pop()
    let result
    try { result = fn(...args) }
    catch (err) { callback(err); return }
    callback(null, result)
  }
  const stats = st => Object.assign(st, {
    atimeMs: +st.atime, mtimeMs: +st.mtime, ctimeMs: +st.ctime,
    blocks: Math.ceil(st.size / 512), blksize: 4096,
    dev: 0, ino: 1, nlink: 1, uid: 0, gid: 0, rdev: 0
  })
  const bridge = {...original, constants: {
    O_WRONLY:1,O_RDWR:2,O_CREAT:64,O_EXCL:128,O_TRUNC:512,O_APPEND:1024,O_DIRECTORY:65536
  }}
  for (const method of ['mkdir','readdir','rmdir','rename','unlink','truncate','ftruncate','fsync','utimes','readlink','chmod']) {
    bridge[method] = sync((...args) => files[method+'Sync'](...args))
  }
  for (const method of ['stat','lstat']) bridge[method] = sync(p => stats(files[method+'Sync'](p)))
  bridge.open = sync((p, flags, mode) => {
    if (!(flags & 3) && files.existsSync(p) && files.statSync(p).isDirectory()) {
      const fd = nextDirectory++
      dirs.set(fd, p)
      return fd
    }
    const flag = flags & 1024 ? 'a' : flags & 512 || (flags & 64 && !files.existsSync(p)) ? 'w' : 'r'
    if (flags & 128 && files.existsSync(p)) throw Object.assign(new Error('file exists'), {code:'EEXIST'})
    return files.openSync(p, flag + ((flags & 2 || (flag === 'r' && flags & 1)) ? '+' : ''), mode)
  })
  bridge.fstat = sync(fd => stats(dirs.has(fd) ? files.statSync(dirs.get(fd)) : files.fstatSync(fd)))
  bridge.close = sync(fd => { if (!dirs.delete(fd)) files.closeSync(fd) })
  bridge.read = sync((fd, dest, off, len, pos) => {
    const buf = Buffer.alloc(len)
    const n = files.readSync(fd, buf, 0, len, pos)
    dest.set(buf.subarray(0,n), off)
    return n
  })
  bridge.write = sync((fd, data, off, len, pos) => fd <= 2
    ? original.writeSync(fd, data.subarray(off,off+len))
    : files.writeSync(fd, Buffer.from(data.buffer, data.byteOffset+off, len), 0, len, pos))
  globalThis.fs = bridge
  globalThis.process.cwd = () => '/'
  globalThis.path = bfs.BFSRequire('path')
  Object.assign(go.env, {HOME:'/prefs', TMPDIR:'/tmp', CLOUDY_BASE:new URL('./',document.baseURI).href})
}
