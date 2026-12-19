import { computed, shallowReactive, shallowRef, toValue, watch } from 'vue'
import { useRouter } from 'vue-router'

// Back in the app: the header button, the mouse back button and Alt+← all go through goBack.
//
// Vue Router keeps the path of the previous history entry in history.state.back. Moving from video to video
// (sidebar, autoplay) replaces the entry, which keeps its `back`, so on the video page it is the page the first
// video of the chain was opened from. It is null on the first page of a window (a route opened with a middle click
// in a new window); Back then replaces the entry with the page's parent (route meta `parent`), so it never loops
// back to where it came from.
//
// Route meta used here:
// - `label(route, title)`: how Back names that page; `title` is the document title it had when it was left, if any;
// - `parent(route)`: where Back goes from that page when there is no page behind it.

const historyBack = () => window.history.state?.back ?? null

// The document title of each page when it was left, by route full path: the playlist or video title for Back labels.
// Reactive, so a label shown while a title arrives (a video the mini-player moved on to) follows it.
const pageTitles = shallowReactive(new Map())

export function rememberPageTitle(fullPath, title) {
  pageTitles.set(fullPath, title)
}

// Where Back from the current entry really leads, when a feature replaces that entry on arrival: Back to the video
// page an overlay page was opened from returns to the video playing in the mini-player (features/mini-player).
// Called by the label's computed: a resolver that reads refs keeps the label in step with them.
let backRedirect = null

export function setBackRedirect(resolver) {
  backRedirect = resolver
  return () => {
    if (backRedirect === resolver) backRedirect = null
  }
}

const parentLocation = route => route.meta.parent?.(route) ?? null

export function goBack(router) {
  if (historyBack()) {
    router.back()
    return
  }
  const route = router.currentRoute.value
  const parent = parentLocation(route)
  if (parent) router.replace(parent)
}

// Alt+← / Alt+→, the keyboard Back/Forward keys and the mouse back/forward buttons. Wails turns WebView2's browser
// accelerator keys off, so Alt+← does nothing by itself; the mouse buttons are taken over as well, so all of them
// share the header button's way back (the chain's entry point, or the parent page).
export function installBackShortcuts(router) {
  window.addEventListener('keydown', e => {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.shiftKey) return
    const back = e.key === 'BrowserBack' || (e.altKey && e.key === 'ArrowLeft')
    const forward = e.key === 'BrowserForward' || (e.altKey && e.key === 'ArrowRight')
    if (!back && !forward) return
    e.preventDefault()
    if (back) goBack(router)
    else router.forward()
  })
  window.addEventListener('mouseup', e => {
    if (e.button !== 3 && e.button !== 4) return
    e.preventDefault()
    if (e.button === 3) goBack(router)
    else router.forward()
  })
}

const samePage = (a, b) => a.name === b.name && JSON.stringify(a.params) === JSON.stringify(b.params)

// The label next to the Back arrow: the name of the page goBack leads to. `parentTitle` names the parent page when
// the page knows it (the playlist title on the video page).
export function useBackLabel(parentTitle) {
  const router = useRouter()
  const pageRecord = router.currentRoute.value.matched.at(-1)
  const read = () => ({ route: router.currentRoute.value, back: historyBack() })
  const state = shallowRef(read())
  // history.state is not reactive: it is read again on navigations within this page (video to video). A page that
  // is being left keeps its label while it fades out.
  watch(router.currentRoute, route => {
    if (route.matched.at(-1) === pageRecord) state.value = read()
  })

  return computed(() => {
    const { route, back } = state.value
    const parent = parentLocation(route)
    const destination = back && (backRedirect?.(back) ?? back)
    const target = destination ? router.resolve(destination) : parent && router.resolve(parent)
    if (!target) return ''
    const title = toValue(parentTitle)
    if (title && parent && samePage(target, router.resolve(parent))) return title
    return target.meta.label?.(target, pageTitles.get(target.fullPath)) || ''
  })
}
