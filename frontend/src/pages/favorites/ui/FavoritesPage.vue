<script setup>
  import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
  import api from '@/shared/api'
  import { formatDuration, formatTime } from '@/shared/lib/utils.js'
  import { normalizePath } from '@/shared/lib/libraryPath'
  import { useScrollRestoration } from '@/shared/lib/scrollRestoration'
  import { settings } from '@/entities/settings/model/useSettings'
  import { bookmarksCount, favoriteKey, missingFavorites, removeBookmark, sortedFavorites, startFavorites } from '@/entities/favorites/model/useFavorites'
  import { ensureLibraryAccess } from '@/entities/favorites/model/libraryAccess'
  import { miniPlayerRoute } from '@/features/mini-player/model/useMiniPlayer'
  import { useStableFavorites } from '../model/useStableFavorites'

  // Favorite videos and their bookmarks from every library, newest first. Opened from a video page, the video keeps
  // playing in the mini-player (route meta keepsVideo).
  startFavorites()

  // The rows keep their places during the visit; a removed entry or bookmark stays, dimmed, with Undo.
  const { rows, removeEntry, restoreEntry, restoreBookmark } = useStableFavorites()

  const dirKey = dir => normalizePath(dir).toLowerCase()
  const currentLibrary = computed(() => dirKey(settings.value.lastPath))

  // Favorites whose video file is gone, checked on every visit: shown greyed out, not openable, still removable.
  const missing = ref(new Set())
  onMounted(() =>
    missingFavorites()
      .then(keys => (missing.value = keys))
      .catch(() => {})
  )
  const isMissing = entry => missing.value.has(entry.key)

  // Thumbnails show once their library may be served (libraryAccess): one request per library folder.
  const readyLibraries = reactive(new Set())
  const failedThumbnails = reactive(new Set())
  watch(
    sortedFavorites,
    entries => {
      const libraries = new Map() // dir key -> { dir, playlistIds }
      for (const { video } of entries) {
        const key = dirKey(video.dir)
        if (readyLibraries.has(key)) continue
        const library = libraries.get(key) ?? { dir: video.dir, playlistIds: [] }
        if (!library.playlistIds.includes(video.playlistId)) library.playlistIds.push(video.playlistId)
        libraries.set(key, library)
      }
      for (const [key, { dir, playlistIds }] of libraries) {
        ensureLibraryAccess(dir, playlistIds).then(ok => ok && readyLibraries.add(key))
      }
    },
    { immediate: true }
  )
  const thumbnailUrl = entry =>
    entry.video.thumbnail && readyLibraries.has(dirKey(entry.video.dir)) && !failedThumbnails.has(entry.key) ? api.getFileUrl(entry.video.thumbnail) : ''

  // The video in the mini-player opens as it plays: through its own route, so the page is not reloaded.
  const playingKey = computed(() => {
    const route = miniPlayerRoute.value
    return route ? favoriteKey(route.query.dir, route.params.playlistId, route.params.videoId) : ''
  })

  // A link pushes a history entry: Back on the video page returns here. A bookmark adds ?t= (the start time).
  const videoLocation = (entry, seconds) => {
    const playing = entry.key === playingKey.value ? miniPlayerRoute.value : null
    const location = playing
      ? { name: 'Video', params: { ...playing.params }, query: { ...playing.query } }
      : { name: 'Video', params: { playlistId: entry.video.playlistId, videoId: entry.video.videoId }, query: { dir: entry.video.dir } }
    delete location.query.t
    if (seconds !== undefined) location.query.t = String(seconds)
    return location
  }

  // Removing an entry with bookmarks asks for a second click.
  const confirmingRemoval = ref('')
  let confirmTimer = null
  const remove = row => {
    clearTimeout(confirmTimer)
    if (row.entry.bookmarks?.length && confirmingRemoval.value !== row.key) {
      confirmingRemoval.value = row.key
      confirmTimer = setTimeout(() => (confirmingRemoval.value = ''), 4000)
      return
    }
    confirmingRemoval.value = ''
    removeEntry(row)
  }
  onBeforeUnmount(() => clearTimeout(confirmTimer))

  // Removed entries are not opened: the row only waits for Undo.
  const openable = row => !row.removed && !isMissing(row.entry)
  const undoTitle = row => {
    const count = row.entry.bookmarks?.length ?? 0
    return count ? `Restore the entry with its ${count} bookmark${count === 1 ? '' : 's'}` : 'Star the video again'
  }

  const summary = computed(() => {
    const videos = sortedFavorites.value.length
    if (!videos) return 'Starred videos and bookmarks'
    const bookmarks = bookmarksCount.value
    return `${videos} video${videos === 1 ? '' : 's'} · ${bookmarks} bookmark${bookmarks === 1 ? '' : 's'}`
  })

  // Back from a video returns to where the list was scrolled.
  useScrollRestoration(() => true)
</script>

<template>
  <div class="min-h-screen">
    <StickyHeader
      page-title="Favorites"
      :page-descr="summary"
      :dir="settings.lastPath" />

    <div class="max-w-6xl mx-auto px-8 pb-8">
      <div
        v-if="rows.length === 0"
        class="text-center py-16 text-gray-400">
        <i class="bi bi-star text-5xl text-gray-600" />
        <p class="mt-4 text-lg">No favorites yet</p>
        <p class="mt-1 text-sm text-gray-500">Star a video, or add a bookmark on the video page.</p>
      </div>

      <ul
        v-else
        class="flex flex-col gap-4">
        <li
          v-for="row in rows"
          :key="row.key"
          class="entry flex gap-5 p-3 rounded-xl border border-white/10 bg-gray-900/60 backdrop-blur-md"
          :class="{ 'is-missing': !row.removed && isMissing(row.entry), 'is-removed': row.removed }"
          :inert="row.busy"
          :aria-busy="row.busy">
          <!-- Thumbnail -->
          <component
            :is="openable(row) ? 'router-link' : 'div'"
            :to="openable(row) ? videoLocation(row.entry) : undefined"
            class="thumb relative w-56 aspect-video shrink-0 self-start overflow-hidden rounded-lg bg-gray-800">
            <img
              v-if="thumbnailUrl(row.entry)"
              :src="thumbnailUrl(row.entry)"
              alt=""
              loading="lazy"
              decoding="async"
              class="w-full h-full object-cover"
              @error="failedThumbnails.add(row.key)" />
            <div
              v-else
              class="w-full h-full flex items-center justify-center text-gray-500">
              <i class="bi bi-play-circle text-3xl" />
            </div>
            <VideoProgress :video="{ id: row.entry.video.videoId, duration: row.entry.video.duration }" />
            <div
              v-if="playingKey === row.key"
              class="absolute top-2 left-2 z-20 flex items-center gap-1 rounded bg-blue-600/90 px-1.5 py-0.5 text-xs font-medium text-white">
              <i class="bi bi-play-fill" />
              Playing
            </div>
            <div
              v-if="row.entry.video.duration"
              class="absolute bottom-2.5 right-1.5 z-20 rounded bg-black/80 px-1.5 py-0.5 font-mono text-xs text-white">
              {{ formatDuration(row.entry.video.duration) }}
            </div>
            <!-- Removed during this visit: the row stays in place until the page is left -->
            <div
              v-if="row.removed"
              class="removed-overlay absolute inset-0 z-30 flex items-center justify-center bg-black/40">
              <div class="flex items-center gap-1.5 rounded-full border border-white/15 bg-gray-950/90 py-0.5 ps-3 pe-0.5 text-sm text-gray-200 shadow-lg">
                <span>Removed</span>
                <span aria-hidden="true">·</span>
                <button
                  type="button"
                  class="rounded-full px-2.5 py-1 font-semibold text-blue-300 hover:bg-white/10 hover:text-white cursor-pointer"
                  :title="undoTitle(row)"
                  @click="restoreEntry(row)">
                  Undo
                </button>
              </div>
            </div>
          </component>

          <!-- Info -->
          <div class="flex-1 min-w-0 flex flex-col gap-1.5">
            <div class="flex items-start gap-3">
              <component
                :is="openable(row) ? 'router-link' : 'h3'"
                :to="openable(row) ? videoLocation(row.entry) : undefined"
                class="title flex-1 min-w-0 text-lg font-semibold leading-snug text-white line-clamp-2"
                :title="row.entry.video.title">
                {{ row.entry.video.title || row.entry.video.videoId }}
              </component>
              <div class="flex shrink-0 items-center gap-1">
                <!-- A removed entry keeps its star where it was: a second quick click stars it again -->
                <StarToggle :snapshot="row.entry.video" />
                <button
                  v-if="!row.removed"
                  type="button"
                  class="h-9 rounded-lg inline-flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
                  :class="
                    confirmingRemoval === row.key
                      ? 'px-3 bg-red-700 text-white text-sm hover:bg-red-600'
                      : 'w-9 text-gray-400 hover:text-red-400 hover:bg-gray-700/70'
                  "
                  :title="row.entry.bookmarks?.length ? 'Remove from favorites with its bookmarks' : 'Remove from favorites'"
                  :aria-label="row.entry.bookmarks?.length ? 'Remove from favorites with its bookmarks' : 'Remove from favorites'"
                  @click="remove(row)">
                  <i class="bi bi-trash" />
                  <span v-if="confirmingRemoval === row.key">
                    Remove with {{ row.entry.bookmarks.length }} bookmark{{ row.entry.bookmarks.length === 1 ? '' : 's' }}?
                  </span>
                </button>
                <span
                  v-else
                  class="w-9 h-9"
                  aria-hidden="true" />
              </div>
            </div>

            <div class="meta flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-gray-400">
              <span
                v-if="row.entry.video.playlistTitle"
                class="flex items-center gap-1.5 min-w-0">
                <i class="bi bi-folder-fill shrink-0" />
                <span class="truncate">{{ row.entry.video.playlistTitle }}</span>
              </span>
              <span
                v-if="row.entry.video.uploader"
                class="flex items-center gap-1.5 min-w-0">
                <i class="bi bi-person shrink-0" />
                <span class="truncate">{{ row.entry.video.uploader }}</span>
              </span>
            </div>

            <div class="meta flex flex-wrap items-center gap-2 text-xs text-gray-500">
              <span
                class="flex items-center gap-1.5 min-w-0 font-mono"
                :title="row.entry.video.dir">
                <i class="bi bi-hdd shrink-0" />
                <span class="truncate">{{ row.entry.video.dir }}</span>
              </span>
              <span
                v-if="dirKey(row.entry.video.dir) !== currentLibrary"
                class="rounded bg-gray-700/70 px-1.5 py-0.5 text-gray-300">
                Other library
              </span>
            </div>

            <div
              v-if="!row.removed && isMissing(row.entry)"
              class="flex items-center gap-2 text-sm text-amber-400">
              <i class="bi bi-exclamation-triangle" />
              Unavailable: the video file is not found
            </div>

            <!-- Bookmarks: each opens the video at its time; a deleted one stays, dimmed, with Undo -->
            <ul
              v-if="row.bookmarks.length"
              class="mt-1 flex flex-col">
              <li
                v-for="{ bookmark, removed } in row.bookmarks"
                :key="bookmark.id"
                class="bookmark group/bookmark flex items-center gap-2 rounded-md"
                :class="removed ? 'is-removed' : 'hover:bg-gray-800/80'">
                <component
                  :is="openable(row) && !removed ? 'router-link' : 'div'"
                  :to="openable(row) && !removed ? videoLocation(row.entry, bookmark.seconds) : undefined"
                  class="bookmark-body flex flex-1 min-w-0 items-center gap-3 px-2 py-1 text-sm"
                  :title="openable(row) && !removed ? `Play from ${formatTime(bookmark.seconds)}` : ''">
                  <span class="font-mono shrink-0 rounded-sm bg-black/80 px-1.5 py-0.5 text-amber-300">
                    <i class="bi bi-bookmark-fill text-[10px] me-1" />{{ formatTime(bookmark.seconds) }}
                  </span>
                  <span
                    v-if="bookmark.note"
                    class="note truncate text-gray-200">
                    {{ bookmark.note }}
                  </span>
                  <span
                    v-else
                    class="note italic text-gray-500">
                    No note
                  </span>
                </component>
                <template v-if="!row.removed">
                  <button
                    v-if="!removed"
                    type="button"
                    class="me-1 w-7 h-7 shrink-0 rounded inline-flex items-center justify-center text-gray-400 hover:text-red-400 hover:bg-gray-700 opacity-0 group-hover/bookmark:opacity-100 focus-visible:opacity-100 transition-opacity cursor-pointer"
                    title="Delete the bookmark"
                    aria-label="Delete the bookmark"
                    @click="removeBookmark(row.key, bookmark.id).catch(() => {})">
                    <i class="bi bi-x-lg text-xs" />
                  </button>
                  <template v-else>
                    <span class="shrink-0 text-xs text-gray-500">Deleted</span>
                    <button
                      type="button"
                      class="me-1 h-7 shrink-0 rounded px-2 text-xs font-semibold text-blue-300 hover:bg-gray-700 hover:text-white cursor-pointer"
                      :title="`Restore the bookmark at ${formatTime(bookmark.seconds)}`"
                      @click="restoreBookmark(row, bookmark)">
                      Undo
                    </button>
                  </template>
                </template>
              </li>
            </ul>
          </div>
        </li>
      </ul>
    </div>
  </div>
</template>

<style scoped>
  .entry {
    transition: border-color 0.15s;
  }

  .entry:not(.is-missing, .is-removed):hover {
    border-color: rgb(255 255 255 / 0.2);
  }

  a.title:hover {
    color: rgb(147 197 253);
  }

  /* Unavailable: greyed out; the star and the remove buttons keep working. */
  .entry.is-missing .thumb,
  .entry.is-missing .title,
  .entry.is-missing .bookmark {
    opacity: 0.5;
    filter: grayscale(1);
  }

  /* Removed during this visit: dimmed in place, the overlay with Undo and the star stay clear. */
  .entry.is-removed .thumb > :not(.removed-overlay),
  .entry.is-removed .title,
  .entry.is-removed .meta,
  .entry.is-removed .bookmark,
  .bookmark.is-removed .bookmark-body {
    opacity: 0.45;
    filter: grayscale(1);
  }

  .bookmark.is-removed .note {
    text-decoration: line-through;
  }
</style>
