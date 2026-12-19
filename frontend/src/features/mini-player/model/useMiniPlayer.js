import { computed, onBeforeUnmount, onMounted, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { rememberPageTitle, setBackRedirect } from '@/shared/lib/backNavigation'

// The video keeps playing in a corner mini-player while a page whose route has meta.keepsVideo (Downloads)
// is in view. The HTML spec pauses a <video> removed from the document, so keep-alive cannot do this:
// app/App.vue renders the video page in a layer of its own, which stays mounted behind such a page,
// and the page only changes its layout.

// The video route kept behind an overlay page.
const backgroundRoute = shallowRef(null)
// The history entry the overlay page was opened from. Autoplay in the mini-player moves backgroundRoute on;
// coming back to that entry then replaces it with the video that plays.
let openedFromPath = null
// The main layer shows the video page's slot, i.e. the previous page has finished its leave transition.
const videoSlotMounted = ref(false)

const isVideoRoute = route => route?.name === 'Video'

// The video route playing in the mini-player, or null (Favorites marks that video and opens it as it plays).
export const miniPlayerRoute = computed(() => backgroundRoute.value)

export const closeMiniPlayer = () => {
  backgroundRoute.value = null
  openedFromPath = null
}

const useLayerState = router => {
  const videoInView = computed(() => videoSlotMounted.value && isVideoRoute(router.currentRoute.value))
  return {
    // What the video layer renders: the current video route, or the one kept behind an overlay page.
    layerRoute: computed(() => (videoInView.value ? router.currentRoute.value : backgroundRoute.value)),
    isMini: computed(() => !videoInView.value && backgroundRoute.value !== null)
  }
}

// For the app: follows navigation and gives the video layer its route. `scroller` is the element the pages
// scroll in; the video page gets its scroll position back when it returns from the mini-player.
export const useVideoLayer = scroller => {
  const router = useRouter()
  const { layerRoute, isMini } = useLayerState(router)
  let videoScrollTop = 0

  // Back/Forward: the history fires popstate before the router resolves the navigation.
  let historyNavigation = false
  const removeHistoryListener = router.options.history.listen(() => (historyNavigation = true))

  // Before the navigation, while the scroller still shows the video page.
  const removeBeforeGuard = router.beforeEach((to, from) => {
    if (isVideoRoute(from) && to.meta.keepsVideo) videoScrollTop = scroller.value?.scrollTop ?? 0
  })

  const removeAfterHook = router.afterEach((to, from, failure) => {
    const isHistoryNavigation = historyNavigation
    historyNavigation = false
    if (failure) return
    if (to.meta.keepsVideo) {
      // From another overlay page the kept video stays as it is.
      if (isVideoRoute(from)) {
        backgroundRoute.value = from
        openedFromPath = from.fullPath
      }
      return
    }
    if (isVideoRoute(to)) {
      // The kept route stays until the video page's slot is in view (useVideoPageSlot), so the mini-player
      // keeps playing while the overlay page fades out. Only Back/Forward to the entry the overlay page was
      // opened from means "back to the video": a link to that video (Favorites) opens it.
      const playing = backgroundRoute.value
      if (isHistoryNavigation && playing && to.fullPath === openedFromPath && playing.fullPath !== openedFromPath) router.replace(playing.fullPath)
      return
    }
    closeMiniPlayer()
  })

  // The overlay page's Back label names the video Back returns to (the replace above), not the entry it replaces.
  const removeBackRedirect = setBackRedirect(back => {
    const playing = backgroundRoute.value
    return playing && back === openedFromPath && playing.fullPath !== openedFromPath ? playing.fullPath : null
  })

  onScopeDispose(() => {
    removeHistoryListener()
    removeBeforeGuard()
    removeAfterHook()
    removeBackRedirect()
  })

  watch(
    isMini,
    (mini, wasMini) => {
      if (!mini && wasMini && layerRoute.value && scroller.value) scroller.value.scrollTop = videoScrollTop
    },
    { flush: 'post' }
  )

  // Sets --mini-player-reserve (app styles): the scrolling areas keep room for the player at their end.
  watch(isMini, mini => document.body.classList.toggle('mini-player-shown', mini), { immediate: true })

  return { layerRoute, isMini }
}

// For the video page.
export const useMiniPlayer = () => {
  const router = useRouter()
  const { isMini } = useLayerState(router)

  // A click on the mini-player's picture: back to the video page, through history when the overlay page
  // was opened from it.
  const expand = () => {
    const playing = backgroundRoute.value
    if (!playing) return
    if (window.history.state?.back === openedFromPath) router.back()
    else router.push(playing.fullPath)
  }

  // Autoplay on an overlay page: the mini-player moves on to the next video without leaving the page. That video's
  // page has never been in view, so its title for the Back label comes with it.
  const playNext = (location, title) => {
    const next = router.resolve(location)
    if (title) rememberPageTitle(next.fullPath, title)
    backgroundRoute.value = next
  }

  return { isMini, expand, close: closeMiniPlayer, playNext }
}

// For the main layer's marker of the video route: it mounts once the previous page has faded out.
export const useVideoPageSlot = () => {
  onMounted(() => {
    videoSlotMounted.value = true
    closeMiniPlayer()
  })
  onBeforeUnmount(() => (videoSlotMounted.value = false))
}
