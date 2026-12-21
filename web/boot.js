import {prepareStorage} from './storage.js'
import {pickFiles} from './files.js'
import {legacyOutput} from './audio.js'
import {fitBrowserViewport} from './viewport.js'
import {runSinglePlayer} from './single-player.js'

const status = document.getElementById('status')
async function launch() {
  const root = document.getElementById('mygo')
  if (fitBrowserViewport(root)) {
    status.hidden = true
    return
  }
  await runSinglePlayer(() => startPlayer(root), () => {
    status.textContent = 'Cloudy 已在另一个标签页打开。关闭原标签页后，这里会自动打开。'
  })
}

async function startPlayer(root) {
  status.textContent = '正在打开 Cloudy…'
  await import('./wasm_exec.js')
  window.cloudyLegacyAudio = legacyOutput
  window.cloudyPickFiles = pickFiles
  const go = new Go()
  go.argv = ['cloudy']
  go.env.CLOUDY_BASE = new URL('./', import.meta.url).href
  await prepareStorage(go)
  const response = await fetch(new URL('./cloudy.wasm', import.meta.url))
  if (!response.ok) throw new Error('未能读取播放器程序')
  const {instance} = await WebAssembly.instantiateStreaming(response, go.importObject)
  const firstWindow = new MutationObserver(() => {
    if (root.querySelector('canvas')) {
      status.hidden = true
      firstWindow.disconnect()
    }
  })
  firstWindow.observe(root, {childList: true, subtree:true})
  go.exit = code => {
    status.hidden = false
    status.textContent = code ? '播放器已停止，请刷新页面重试。' : '播放器已退出。刷新页面可重新打开。'
  }
  await go.run(instance)
}
launch().catch(error => {
  status.hidden = false
  status.textContent = 'Cloudy 启动失败 · ' + error.message
  console.error(error)
})
