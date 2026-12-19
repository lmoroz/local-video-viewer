import { nextTick, onActivated, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'

// The pages scroll inside div.wrapper (app/assets/css/styles.css), not the window, so Vue Router's scrollBehavior
// has nothing to scroll. installScrollRestoration keeps the wrapper's position per page instead: a page reached by
// Back/Forward gets its position back once its data is rendered (useScrollRestoration), any other page starts at
// the top.
//
// A bare scrollTop does not survive leaving the page: the cards use `content-visibility: auto`, so a card off screen
// is 2 px tall until it is rendered, and the same scrollTop lands rows away (measured in #52). The position is kept as
// an anchor as well: the first in-app link at the top of the view (its href and which of the links with that href it
// is) and its offset; restoring scrolls it back there.

const positions = new Map() // route full path -> { top, anchor } of the wrapper when that page was left
let pending = null // { path, position }: what the page a Back/Forward navigation leads to restores

const scroller = () => document.querySelector('div.wrapper')

const scrollWrapperTo = top => {
  const el = scroller()
  if (el) el.scrollTop = top
}

// Links of the page content; the sticky header has links too.
const contentLinks = el => [...el.querySelectorAll('a[href^="#/"]')].filter(a => !a.closest('.sticky'))

// A playlist can list the same video twice (same href), so the anchor keeps which of the links with its href it is.
const findAnchor = el => {
  const top = el.getBoundingClientRect().top
  const seen = new Map() // href -> links with it so far
  for (const link of contentLinks(el)) {
    const href = link.getAttribute('href')
    const occurrence = seen.get(href) ?? 0
    seen.set(href, occurrence + 1)
    const rect = link.getBoundingClientRect()
    if (rect.height > 0 && rect.bottom > top) return { href, occurrence, offset: rect.top - top }
  }
  return null
}

// Puts the anchor back at its offset. Rows around it render (and grow) after the scroll, so it is repeated over a few
// frames until it holds.
const alignAnchor = (el, anchor, frames = 10) => {
  const links = contentLinks(el).filter(a => a.getAttribute('href') === anchor.href)
  const link = links[anchor.occurrence] ?? links.at(-1)
  if (!link) return
  const delta = link.getBoundingClientRect().top - el.getBoundingClientRect().top - anchor.offset
  if (Math.abs(delta) >= 1) el.scrollTop += delta
  if (frames > 1) requestAnimationFrame(() => alignAnchor(el, anchor, frames - 1))
}

const restorePosition = ({ top, anchor }) => {
  const el = scroller()
  if (!el) return
  el.scrollTop = top
  if (anchor) alignAnchor(el, anchor)
}

let pageOnScreen = null // the route record of the page the wrapper shows, set when a page enters

export function installScrollRestoration(router) {
  // Back/Forward: the history fires popstate before the router resolves the navigation.
  let historyNavigation = false
  router.options.history.listen(() => (historyNavigation = true))

  // The page being left is still on screen.
  router.beforeEach((to, from) => {
    const el = scroller()
    if (el && from.matched.length) positions.set(from.fullPath, { top: el.scrollTop, anchor: el.scrollTop > 0 ? findAnchor(el) : null })
  })

  // Before the new page renders: a page whose previous page leaves at once (the video page's slot) mounts in the
  // same tick, and claims its position on mount.
  router.afterEach((to, from, failure) => {
    const isHistoryNavigation = historyNavigation
    historyNavigation = false
    if (failure) return
    if (!from.matched.length) pageOnScreen = to.matched.at(-1) // the first page of the window enters without a transition
    pending = isHistoryNavigation && positions.has(to.fullPath) ? { path: to.fullPath, position: positions.get(to.fullPath) } : null
    // The page on screen moves to another route of its own (video to video): no page enters, so the reset is done
    // here. A video route changed behind the mini-player (Downloads in view) is not on screen.
    if (!pending && to.path !== from.path && to.matched.at(-1) === pageOnScreen && from.matched.at(-1) === pageOnScreen) scrollWrapperTo(0)
  })
}

// The page transition's before-enter, with the route of the entering page: it starts at the top; a restore follows
// once it is ready.
export function scrollToTop(route) {
  pageOnScreen = route.matched.at(-1)
  scrollWrapperTo(0)
}

// Restores the position of a page reached by Back/Forward once `isReady()` is true (its data is rendered). Works for
// pages kept alive too.
export function useScrollRestoration(isReady) {
  const router = useRouter()
  let position = null

  const apply = async () => {
    if (position === null || !isReady()) return
    const value = position
    position = null
    await nextTick()
    restorePosition(value)
  }

  // A kept-alive page gets both hooks on its first visit; the second one finds nothing pending.
  const claim = () => {
    if (pending && pending.path === router.currentRoute.value.fullPath) {
      position = pending.position
      pending = null
    }
    apply()
  }

  onMounted(claim)
  onActivated(claim)
  watch(isReady, apply)
}
