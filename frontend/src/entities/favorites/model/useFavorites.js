import { computed, shallowRef } from 'vue'
import { Events } from '@wailsio/runtime'
import { FavoritesService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
import { FavoritesChanged } from '@bindings/events'
import { normalizePath } from '@/shared/lib/libraryPath'
import { videoKey } from '@/entities/video/model/progress'

/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/favorites').Entry} FavoriteEntry */
/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/favorites').Video} FavoriteVideo */
/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/favorites').Bookmark} Bookmark */

// Favorite videos and timecode bookmarks. The store is on the Go side (favorites.v1.json in the app data folder,
// internal/favorites); every window keeps a copy: the list once, then the whole list from every `favorites:changed`
// event, which every window gets after every change, in commit order.

/** @type {import('vue').ShallowRef<FavoriteEntry[]>} */
export const favorites = shallowRef([])

const byKey = computed(() => new Map(favorites.value.map(entry => [entry.key, entry])))

const time = value => (value ? Date.parse(value) || 0 : 0)

// When the entry was last starred or given a bookmark.
const lastAdded = entry =>
  Math.max(time(entry.addedAt), entry.starred ? time(entry.starredAt) : 0, ...(entry.bookmarks ?? []).map(b => time(b.addedAt)))

// Newest first: the video starred or bookmarked last is on top.
export const sortedFavorites = computed(() =>
  favorites.value
    .map(entry => ({ entry, at: lastAdded(entry) }))
    .sort((a, b) => b.at - a.at)
    .map(({ entry }) => entry)
)

export const bookmarksCount = computed(() => favorites.value.reduce((sum, entry) => sum + (entry.bookmarks?.length ?? 0), 0))

// The key of a video's favorite, the same as favorites.Key on the Go side. Windows compares paths without regard to
// letter case; the IDs are compared exactly.
export const favoriteKey = (dir, playlistId, videoId) => `${normalizePath(dir).toLowerCase()}|${playlistId}|${videoId}`

/** @returns {FavoriteEntry | null} */
export const favoriteOf = key => byKey.value.get(key) ?? null
export const isStarred = key => Boolean(byKey.value.get(key)?.starred)
/** @returns {Bookmark[]} */
export const bookmarksOf = key => byKey.value.get(key)?.bookmarks ?? []

/**
 * The snapshot the Favorites page shows without scanning the library, from a video of the API.
 * @returns {FavoriteVideo}
 */
export const snapshotOf = (video, { dir, playlistId, playlistTitle = '' }) => ({
  dir: normalizePath(dir),
  playlistId,
  videoId: videoKey(video),
  // Cards of the Videos and Search tabs know the playlist title as playlistName; the Go side keeps a stored title
  // when a newer snapshot has none.
  playlistTitle: playlistTitle || video.playlistName || '',
  title: video.title || '',
  uploader: video.uploader || '',
  duration: Number(video.duration) || 0,
  thumbnail: video.thumbnail || '',
  path: video.path
})

let started = false

// Starts listening once per window; every component that shows favorites calls it.
export const startFavorites = () => {
  if (started) return
  started = true
  let changed = false
  Events.On(FavoritesChanged, event => {
    changed = true
    favorites.value = event.data ?? []
  })
  FavoritesService.List()
    .then(list => {
      // An event that came first carries a newer list.
      if (!changed) favorites.value = list ?? []
    })
    .catch(err => console.error('[favorites] list', err))
}

const logged = (what, promise) =>
  promise.catch(err => {
    console.error(`[favorites] ${what}`, err)
    throw err
  })

// The changes come back as `favorites:changed`; the calls only report failures.

/** @param {FavoriteVideo} snapshot */
export const setStarred = (snapshot, starred) => logged('star', FavoritesService.SetStarred(snapshot, starred))

/**
 * @param {FavoriteVideo} snapshot
 * @returns {Promise<Bookmark>}
 */
export const addBookmark = (snapshot, seconds, note) => logged('add bookmark', FavoritesService.AddBookmark(snapshot, seconds, note))

export const updateBookmark = (key, bookmarkId, note) => logged('update bookmark', FavoritesService.UpdateBookmark(key, bookmarkId, note))

export const removeBookmark = (key, bookmarkId) => logged('remove bookmark', FavoritesService.RemoveBookmark(key, bookmarkId))

// Unstars the video and deletes its bookmarks: the entry goes away with the last of them.
/** @param {FavoriteEntry} entry */
export const removeFavorite = async entry => {
  if (entry.starred) await setStarred(entry.video, false)
  for (const bookmark of entry.bookmarks ?? []) await removeBookmark(entry.key, bookmark.id)
}

// The keys of the favorites whose video file is gone (the whole library folder, or the file).
/** @returns {Promise<Set<string>>} */
export const missingFavorites = () => logged('missing', FavoritesService.Missing()).then(keys => new Set(keys ?? []))
