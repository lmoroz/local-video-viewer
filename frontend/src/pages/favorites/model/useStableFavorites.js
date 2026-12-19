import { computed, shallowReactive, shallowRef, watch } from 'vue'
import { addBookmark, favoriteOf, favorites, removeFavorite, setStarred, sortedFavorites } from '@/entities/favorites/model/useFavorites'

// The rows of the Favorites page stay where they are while the page is open. Otherwise the row below slides under the
// cursor when an entry goes away (unstarred without bookmarks, removed, its last bookmark deleted, or changed in
// another window) or moves (starred again, its newest bookmark deleted), and a second quick click hits that row.
//
// - The order is the store's (newest first) when the page opens; an entry new to the visit goes on top.
// - An entry that is gone stays as a dimmed row: "Removed", Undo brings back its star and bookmarks.
// - A deleted bookmark of an entry stays as a dimmed line with Undo.
// Everything settles on the next visit (the page is not kept alive).

/** @typedef {import('@/entities/favorites/model/useFavorites').FavoriteEntry} FavoriteEntry */
/** @typedef {import('@/entities/favorites/model/useFavorites').Bookmark} Bookmark */

/**
 * @typedef {object} Row
 * @property {string} key
 * @property {FavoriteEntry} entry the entry in the store, or as it was last seen when it is gone
 * @property {boolean} removed the entry is gone from the store
 * @property {boolean} busy a removal or an Undo of the row is running: the row is frozen
 * @property {{ bookmark: Bookmark, removed: boolean }[]} bookmarks by position, the deleted ones included
 */

const time = value => Date.parse(value) || 0
const byPosition = (a, b) => a.bookmark.seconds - b.bookmark.seconds || time(a.bookmark.addedAt) - time(b.bookmark.addedAt)

// A call resolves when the store has committed; its `favorites:changed` event may come a moment later (another
// channel). Resolves once done() holds for the list the page has, or after `timeout` ms.
const until = (done, timeout = 1000) =>
  new Promise(resolve => {
    if (done()) return resolve()
    let stop = null
    const finish = () => {
      clearTimeout(timer)
      stop?.()
      resolve()
    }
    const timer = setTimeout(finish, timeout)
    stop = watch(favorites, () => done() && finish())
  })

export const useStableFavorites = () => {
  const order = shallowRef([]) // entry keys, in the order shown
  // key -> the entry as last seen in the store; not while its row is held, so a removed entry is remembered as it was
  // before the removal (the trash button deletes the bookmarks one by one), which is what Undo brings back.
  const lastSeen = shallowReactive(new Map())
  // key -> Map(bookmark id -> bookmark): every bookmark of the entry seen during the visit. The inner maps are
  // replaced, never changed, so the rows follow them.
  const seenBookmarks = shallowReactive(new Map())
  const held = shallowReactive(new Map()) // key -> the row shown while a removal or an Undo runs

  watch(
    sortedFavorites,
    entries => {
      const known = new Set(order.value)
      const fresh = []
      for (const entry of entries) {
        if (!known.has(entry.key)) fresh.push(entry.key)
        if (!held.has(entry.key)) lastSeen.set(entry.key, entry)
        const seen = seenBookmarks.get(entry.key)
        if (!seen || entry.bookmarks?.some(b => !seen.has(b.id))) {
          seenBookmarks.set(entry.key, new Map([...(seen ?? []), ...(entry.bookmarks ?? []).map(b => [b.id, b])]))
        }
      }
      if (fresh.length) order.value = [...fresh, ...order.value]
    },
    { immediate: true }
  )

  /** @type {import('vue').ComputedRef<Row[]>} */
  const rows = computed(() =>
    order.value.map(key => {
      if (held.has(key)) return held.get(key)
      const live = favoriteOf(key)
      const liveBookmarks = live?.bookmarks ?? []
      const liveIds = new Set(liveBookmarks.map(b => b.id))
      const deleted = [...(seenBookmarks.get(key)?.values() ?? [])].filter(b => !liveIds.has(b.id))
      return {
        key,
        entry: live ?? lastSeen.get(key),
        removed: !live,
        busy: false,
        bookmarks: [...liveBookmarks.map(bookmark => ({ bookmark, removed: false })), ...deleted.map(bookmark => ({ bookmark, removed: true }))].sort(
          byPosition
        )
      }
    })
  )

  // Runs a change of the row's entry with the row frozen as it is, so the steps in between (one store change per
  // bookmark) do not flash by. The change lists in `restored` the IDs of the deleted bookmarks it brought back (under
  // new IDs): they are no longer shown as deleted. It returns when the page's list shows its result.
  const runHeld = async (row, change) => {
    if (held.has(row.key)) return
    held.set(row.key, { ...row, busy: true })
    const restored = []
    try {
      await until(await change(restored))
    } catch {
      // logged by the store
    } finally {
      if (restored.length) {
        const seen = new Map(seenBookmarks.get(row.key))
        for (const id of restored) seen.delete(id)
        seenBookmarks.set(row.key, seen)
      }
      const live = favoriteOf(row.key)
      if (live) lastSeen.set(row.key, live)
      held.delete(row.key)
    }
  }

  // The trash button: unstars the entry and deletes its bookmarks; Undo brings all of it back.
  const removeEntry = row =>
    runHeld(row, async () => {
      await removeFavorite(row.entry)
      return () => !favoriteOf(row.key)
    })

  // Undo of a removed entry: its star and its bookmarks as they were (the bookmarks get new IDs).
  const restoreEntry = row =>
    runHeld(row, async restored => {
      const entry = lastSeen.get(row.key)
      if (entry.starred) await setStarred(entry.video, true)
      for (const bookmark of entry.bookmarks ?? []) {
        await addBookmark(entry.video, bookmark.seconds, bookmark.note)
        restored.push(bookmark.id)
      }
      return () => {
        const live = favoriteOf(row.key)
        return Boolean(live) && live.starred === entry.starred && (live.bookmarks?.length ?? 0) >= (entry.bookmarks?.length ?? 0)
      }
    })

  // Undo of a deleted bookmark of an entry that is still there.
  const restoreBookmark = (row, bookmark) =>
    runHeld(row, async restored => {
      const count = row.entry.bookmarks?.length ?? 0
      await addBookmark(row.entry.video, bookmark.seconds, bookmark.note)
      restored.push(bookmark.id)
      return () => (favoriteOf(row.key)?.bookmarks?.length ?? 0) > count
    })

  return { rows, removeEntry, restoreEntry, restoreBookmark }
}
