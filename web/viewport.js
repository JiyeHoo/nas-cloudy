// Some phone browsers apply a desktop layout viewport even to pages with
// width=device-width. Render in a same-origin frame at the visible device
// width in that mode. The browser maps touches, text input and popups into
// the frame's coordinate system along with the canvas.
export function fitBrowserViewport(root) {
  if (window.frameElement?.id === 'cloudy-device-view') return false

  const layout = document.documentElement
  const deviceWidth = () => window.outerWidth > 0 ? window.outerWidth : screen.width
  const desktopScale = () => {
    const width = deviceWidth()
    return navigator.maxTouchPoints > 0 && width > 0 && layout.clientWidth > width * 1.15
      ? layout.clientWidth / width : 1
  }

  const viewport = window.visualViewport
  let frame
  // A tablet requesting desktop sites can start at its native width in
  // landscape, then switch to a 980px viewport when rotated to portrait.
  const desktopOnTouch = navigator.maxTouchPoints > 0 && !/Mobi/i.test(navigator.userAgent)
  if (desktopScale() > 1 || desktopOnTouch) {
    frame = document.createElement('iframe')
    frame.id = 'cloudy-device-view'
    frame.title = 'Cloudy 音乐播放器'
    frame.allow = 'autoplay; fullscreen'
    const url = new URL(location.href)
    url.searchParams.set('device-view', '1')
    frame.src = url.href
  }

  function resize() {
    const scale = frame ? desktopScale() : 1
    // The on-screen keyboard can shorten the visual viewport without
    // resizing the layout. Leave the browser in control during pinch zoom.
    const atRest = viewport && Math.abs(viewport.scale * scale - 1) < 0.04
    const inset = atRest ? Math.max(0, layout.clientHeight - viewport.height) : 0
    root.style.bottom = `max(env(safe-area-inset-bottom, 0px), ${inset}px)`
    if (frame) {
      frame.style.width = `${root.clientWidth / scale}px`
      frame.style.height = `${root.clientHeight / scale}px`
      frame.style.transform = `scale(${scale})`
    }
  }
  resize()
  window.addEventListener('resize', resize)
  window.addEventListener('pageshow', resize)
  viewport?.addEventListener('resize', resize)
  if (frame) {
    // Desktop-mode browsers can settle on the wider layout after the first
    // measurement, without dispatching a window resize.
    new ResizeObserver(resize).observe(root)
    frame.addEventListener('load', resize)
    root.append(frame)
  }
  return Boolean(frame)
}
