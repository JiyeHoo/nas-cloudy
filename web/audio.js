// AudioWorklet is only exposed on secure origins. Keep the same MyGo mixer,
// decoders and effects when the listener opens a plain HTTP LAN address.
export function legacyOutput(context, ahead) {
  const queue = []
  let position = 0
  const {port1, port2} = new MessageChannel()
  const processor = context.createScriptProcessor(2048, 0, 2)
  port2.onmessage = event => queue.push(event.data)
  processor.onaudioprocess = event => {
    const left = event.outputBuffer.getChannelData(0)
    const right = event.outputBuffer.getChannelData(1)
    left.fill(0)
    right.fill(0)
    for (let i = 0; i < left.length && queue.length; i++) {
      left[i] = queue[0][position++]
      right[i] = queue[0][position++]
      if (position === queue[0].length) {
        queue.shift()
        position = 0
        port2.postMessage(0)
      }
    }
  }
  processor.connect(context.destination)
  for (let n = 0; n < ahead; n++) port2.postMessage(0)
  return port1
}
