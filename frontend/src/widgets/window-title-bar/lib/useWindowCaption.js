import { onBeforeUnmount, onMounted, ref } from 'vue'
import { Events, System, Window } from '@wailsio/runtime'

// How far (CSS px) a pressed pointer may move before the press becomes a
// window drag: Windows' SM_CXDRAG at 96 DPI.
const DRAG_THRESHOLD = 4

/**
 * Makes `captionRef` behave like a Windows title bar and tracks the maximised
 * state of the window.
 *
 * A press that moves more than DRAG_THRESHOLD starts the native window move
 * (the same `wails:drag` message `--wails-draggable` sends: Aero Snap, and a
 * maximised window restores under the pointer); a double press toggles
 * maximise/restore. `--wails-draggable` itself starts the move on the first
 * pixel of movement: a real mouse jitters by a pixel or two during a
 * double-click, the first click becomes a tiny drag, the OS move loop eats it
 * and the double-click is lost. WebView2's `app-region: drag` loses it the
 * same way (measured in #47).
 */
export function useWindowCaption(captionRef) {
  const isMaximised = ref(false)

  let press = null // screen position of a press that may still become a drag
  let dragged = false // the last press became a drag: the next one is not its double

  const onMouseDown = event => {
    if (event.button !== 0) return
    // On the window edge the Wails runtime resizes the window (it sets a resize
    // cursor on body there); a maximised window has no resize edge.
    if (!isMaximised.value && document.body.style.cursor.endsWith('resize')) return
    // detail counts presses within the system double-click time and distance.
    if (event.detail % 2 === 0 && !dragged) {
      press = null
      Window.ToggleMaximise()
      return
    }
    dragged = false
    press = { x: event.screenX, y: event.screenY }
  }

  const onMouseMove = event => {
    if (!press) return
    if (!(event.buttons & 1)) {
      press = null
      return
    }
    if (Math.abs(event.screenX - press.x) > DRAG_THRESHOLD || Math.abs(event.screenY - press.y) > DRAG_THRESHOLD) {
      press = null
      dragged = true
      // The OS move loop owns the mouse until the button is released; the
      // page does not get that mouseup.
      System.invoke('wails:drag')
    }
  }

  const onMouseUp = () => {
    press = null
  }

  // The window emits Maximise on SIZE_MAXIMIZED and Restore on every other
  // non-minimised resize, so the events alone keep the state right;
  // minimising changes nothing.
  const offs = [
    Events.On(Events.Types.Common.WindowMaximise, () => (isMaximised.value = true)),
    Events.On(Events.Types.Common.WindowUnMaximise, () => (isMaximised.value = false)),
    Events.On(Events.Types.Common.WindowRestore, () => (isMaximised.value = false)),
  ]

  onMounted(async () => {
    captionRef.value.addEventListener('mousedown', onMouseDown)
    window.addEventListener('mousemove', onMouseMove)
    window.addEventListener('mouseup', onMouseUp)
    isMaximised.value = await Window.IsMaximised()
  })

  onBeforeUnmount(() => {
    captionRef.value?.removeEventListener('mousedown', onMouseDown)
    window.removeEventListener('mousemove', onMouseMove)
    window.removeEventListener('mouseup', onMouseUp)
    offs.forEach(off => off())
  })

  return { isMaximised }
}
