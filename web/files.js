// User-selected files enter MyGo's ordinary read-only drop filesystem.
export function pickFiles(accept, multiple) {
  return new Promise((resolve, reject) => {
    const input = document.createElement('input')
    input.type = 'file'
    input.multiple = multiple
    input.accept = accept
    input.hidden = true
    input.oncancel = () => { input.remove(); resolve([]) }
    input.onchange = async () => {
      const files = [...input.files]
      input.remove()
      try {
        const total = files.reduce((sum, f) => sum + f.size, 0)
        if (total > 128 * 1024 * 1024) throw new Error('浏览器单次最多读取 128 MB 文件')
        const result = []
        for (const f of files) result.push({name: f.name, bytes: new Uint8Array(await f.arrayBuffer())})
        resolve(result)
      } catch (error) { reject(error) }
    }
    document.body.append(input)
    input.click()
  })
}
