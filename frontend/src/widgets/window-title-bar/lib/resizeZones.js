import { Flags } from '@wailsio/runtime'

const flag = key => {
  try {
    return Number(Flags.GetFlag(key)) || 0
  } catch {
    return 0 // no Wails runtime (a bare `npm run dev`)
  }
}

/**
 * The frameless window's resize zones, in CSS px: `edge` is the width of the zone along the right side, `corner` the
 * size of the zone at the bottom-right corner.
 *
 * The Wails runtime (@wailsio/runtime, drag.js) resizes the window from the page: over these zones it sets a resize
 * cursor on body, and a press there starts the native resize on the next mousemove. It moves them off the document's
 * scrollbar only; the pages scroll in div.wrapper, whose scrollbar runs along the right window edge. A press on a
 * scrollbar belongs to the scrollbar (it pages even when the mousedown is cancelled) and the page gets no mousemove
 * until the release, so the right edge and the bottom-right corner showed the resize cursor and did not resize
 * (measured in #75). WindowTitleBar covers those two zones.
 *
 * The same lookups and fallbacks as drag.js. In Wails v3.1.0 the flags are nested (`flags.system.resizeHandleWidth`)
 * while GetFlag reads a flat key, so all of them take the fallbacks: 5 px, and 5 + 10 px at the corner.
 */
export function resizeZones() {
  const width = flag('system.resizeHandleWidth') || 5
  const height = flag('system.resizeHandleHeight') || 5
  const extra = flag('resizeCornerExtra') || 10
  return { edge: width, corner: { width: width + extra, height: height + extra } }
}
