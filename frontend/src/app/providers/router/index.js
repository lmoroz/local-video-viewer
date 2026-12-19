import { createRouter, createWebHashHistory } from 'vue-router'
import { installBackShortcuts, rememberPageTitle } from '@/shared/lib/backNavigation'
import { installScrollRestoration } from '@/shared/lib/scrollRestoration'

// meta.label names the page in the Back button; meta.parent is where Back goes when no page is behind
// (see shared/lib/backNavigation.js).
const homeLabel = route => {
  if (route.query.tab === 'Videos') return 'Videos'
  if (route.query.tab === 'Search') return route.query.q ? `Search: ${route.query.q}` : 'Search'
  return 'Home'
}

const routes = [
  {
    path: '/',
    name: 'Home',
    component: () => import('@/pages/home/ui/HomePage.vue'),
    meta: { label: homeLabel }
  },
  {
    path: '/playlist/:id',
    name: 'Playlist',
    component: () => import('@/pages/playlist/ui/PlaylistPage.vue'),
    props: route => ({ id: route.params.id, dir: route.query.dir }),
    meta: {
      label: (route, title) => title || 'Playlist',
      parent: route => ({ name: 'Home', query: { dir: route.query.dir } })
    }
  },
  {
    path: '/video/:playlistId/:videoId',
    name: 'Video',
    component: () => import('@/pages/video/ui/VideoPage.vue'),
    props: route => ({
      videoId: route.params.videoId,
      playlistId: route.params.playlistId,
      dir: route.query.dir,
      // ?t=<seconds>: start there (a bookmark opened from Favorites); the page then drops it from the URL.
      startAt: route.query.t
    }),
    meta: {
      label: (route, title) => title || 'Video',
      parent: route => ({ name: 'Playlist', params: { id: route.params.playlistId }, query: { dir: route.query.dir } })
    }
  },
  {
    path: '/downloads',
    name: 'Downloads',
    component: () => import('@/pages/downloads/ui/DownloadsPage.vue'),
    meta: {
      // Opened from a video page, the video keeps playing in the corner mini-player (features/mini-player).
      keepsVideo: true,
      label: () => 'Downloads',
      parent: () => ({ name: 'Home' })
    }
  },
  {
    path: '/favorites',
    name: 'Favorites',
    component: () => import('@/pages/favorites/ui/FavoritesPage.vue'),
    meta: {
      keepsVideo: true,
      label: () => 'Favorites',
      parent: () => ({ name: 'Home' })
    }
  }
]

const router = createRouter({
  history: createWebHashHistory(),
  // No scrollBehavior: the pages scroll inside div.wrapper (shared/lib/scrollRestoration.js).
  routes
})

installBackShortcuts(router)
installScrollRestoration(router)

// Получаем исходный title из index.html
const DEFAULT_TITLE = document.title

router.beforeEach((to, from) => {
  // The playlist and video pages set their title once loaded; Back labels name them by it.
  if (document.title !== DEFAULT_TITLE) rememberPageTitle(from.fullPath, document.title)
})

router.afterEach((to, from, failure) => {
  // A failed navigation (a click on the current video) stays on the page, and so does its title.
  if (failure) return
  // Сбрасываем title к исходному после каждого перехода
  document.title = DEFAULT_TITLE
})

export default router
