<script setup>
  import { ref, computed, shallowRef, useTemplateRef, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import { useElementSize } from '@vueuse/core'
  import api from '@/shared/api'
  import { settings } from '@/entities/settings/model/useSettings'
  import { isVideoFor, markWatched, videoKey } from '@/entities/video/model/progress'
  import { isSamePath, onVideoDeleted, withoutVideo } from '@/entities/video/model/deletion'
  import {
    addBookmark,
    bookmarksOf,
    favoriteKey,
    removeBookmark,
    snapshotOf,
    startFavorites,
    updateBookmark
  } from '@/entities/favorites/model/useFavorites'
  import { goBack } from '@/shared/lib/backNavigation'
  import { formatTime, sortVideos } from '@/shared/lib/utils.js'
  import { usePlaylistSort } from '@/features/playlist/sort/model/usePlaylistSort'
  import { useMiniPlayer } from '@/features/mini-player/model/useMiniPlayer'

  const props = defineProps({
    videoId: String,
    dir: String,
    playlistId: String,
    // The `t` query, in seconds: where to start (a bookmark opened from Favorites).
    startAt: String
  })

  const router = useRouter()
  // Behind an overlay page (Downloads) the page stays mounted and only its player shows, in the corner.
  const { isMini, expand: expandMiniPlayer, close: closeMiniPlayer, playNext: playNextInMiniPlayer } = useMiniPlayer()
  const videoPlayerRef = ref(null)
  const videoData = ref(null)
  const playlistTitle = ref('')
  const chaptersVisible = ref(true)

  // Theatre mode: the player spans the window width; its height is capped so
  // the picture fits under the title bar and the sticky header.
  const theatreMode = computed({
    get: () => Boolean(settings.value.theatreMode),
    set: val => (settings.value.theatreMode = val)
  })
  const headerRef = ref(null)
  const { height: headerHeight } = useElementSize(headerRef, undefined, { box: 'border-box' })
  const theatreMaxHeight = computed(() => `calc(100dvh - var(--title-bar-height) - ${headerHeight.value}px)`)

  // Player State tracked in parent for coordination
  const currentTime = ref(0)
  const duration = ref(0)
  const isPlaying = ref(false)

  const chapters = computed(() => videoData.value?.chapters || [])

  const currentChapterName = computed(() => {
    if (!chapters.value.length) return ''
    const current = [...chapters.value].reverse().find(c => c.start_time <= currentTime.value)
    return current ? current.title : ''
  })

  // Playlist Logic
  const playlistVideos = ref([]) // in the order of the playlist folder
  // The same per-playlist value as the playlist page: a change there or in the sidebar re-sorts the list live.
  const sortBy = usePlaylistSort(() => props.playlistId)
  const sortedVideos = computed(() => sortVideos(playlistVideos.value, sortBy.value))
  // Initialize autoPlay from settings
  const autoPlay = computed({
    get: () => settings.value.autoPlay,
    set: val => (settings.value.autoPlay = val)
  })
  const isShuffled = ref(false)
  const shuffledVideos = ref([])

  // What the sidebar shows is what autoplay follows.
  const displayVideos = computed(() => {
    return isShuffled.value ? shuffledVideos.value : sortedVideos.value
  })

  const currentVideoIndex = computed(() => {
    return displayVideos.value.findIndex(v => isVideoFor(v, props.videoId))
  })

  const handleShuffle = shuffledState => {
    isShuffled.value = shuffledState
    if (isShuffled.value) {
      shuffledVideos.value = [...sortedVideos.value].sort(() => Math.random() - 0.5)
    }
  }

  // Choosing a sort order (or opening another playlist) ends shuffle, so the chosen order is what plays next.
  watch([sortBy, () => props.playlistId], () => {
    isShuffled.value = false
  })

  // Moves on to another video of the playlist. On an overlay page navigating would take the user off it. Replacing
  // the entry keeps Back on the page the first video was opened from.
  const playVideo = video => {
    const location = {
      name: 'Video',
      params: { videoId: videoKey(video), playlistId: props.playlistId },
      query: { dir: props.dir }
    }
    if (isMini.value) playNextInMiniPlayer(location, video.title)
    else router.replace(location)
  }

  const handleVideoEnd = () => {
    // The route's videoId is the progress key the player saves under.
    markWatched(props.videoId, Math.max(duration.value || 0, videoData.value?.duration || 0))
    if (autoPlay.value) {
      const nextIndex = currentVideoIndex.value + 1
      if (nextIndex < displayVideos.value.length) playVideo(displayVideos.value[nextIndex])
    }
  }

  // A deleted video leaves the list, whichever window deleted it. When it is the one in view, the page goes on to the
  // next video with Auto-play on, and back to where the video was opened from with it off or after the last one.
  const deleteDialog = useTemplateRef('deleteDialog')
  onVideoDeleted(({ path }) => {
    const list = displayVideos.value
    const inView = isSamePath(videoData.value?.path, path)
    // A playlist can hold one video twice: the next one is another video, or the route would not change.
    const next = list.slice(list.findIndex(v => isSamePath(v.path, path)) + 1).find(v => !isVideoFor(v, props.videoId))
    playlistVideos.value = withoutVideo(playlistVideos.value, path)
    shuffledVideos.value = shuffledVideos.value.filter(v => !isSamePath(v.path, path))
    if (!inView) return
    if (autoPlay.value && next) playVideo(next)
    else if (isMini.value) closeMiniPlayer()
    else goBack(router)
  })
  // In the mini-player the page is hidden, and a modal dialog in it would block the page in view unseen.
  watch(isMini, mini => mini && deleteDialog.value?.close())

  // Why the route's video cannot be shown: '' while it loads or plays, 'video' when the playlist has no such video
  // (renamed, deleted, an old link), 'playlist' when the playlist or its library folder cannot be read.
  const unavailable = ref('')
  let loadId = 0
  const loadVideoData = async () => {
    if (!props.playlistId || !props.dir) return

    // Routes change faster than the playlist loads (autoplay, the sidebar): only the latest load counts.
    const id = ++loadId
    try {
      const response = await api.getPlaylistDetails(props.playlistId, props.dir)
      if (id !== loadId) return
      const mappedVideos = response.data.videos.map((v, i) => {
        return {
          ...v,
          originalIndex: i
        }
      })

      playlistVideos.value = mappedVideos
      playlistTitle.value = response.data.title || props.playlistId

      // The page is reused for the next route (the mini-player's page among them): a video that is not found must
      // not leave the previous one on screen under the new route.
      const found = playlistVideos.value.find(v => isVideoFor(v, props.videoId))
      videoData.value = found ?? null
      unavailable.value = found ? '' : 'video'
    } catch (err) {
      if (id !== loadId) return
      console.error('Failed to load video data', err)
      playlistVideos.value = []
      videoData.value = null
      unavailable.value = 'playlist'
    }
  }

  const onSeek = time => {
    if (videoPlayerRef.value) {
      videoPlayerRef.value.seekTo(time)
    }
  }

  watch(() => [props.playlistId, props.dir, props.videoId], loadVideoData, { deep: true, immediate: true })

  // The window title names the page in view: the router resets it on every navigation, and in the
  // mini-player the overlay page is the one in view.
  const UNAVAILABLE_TITLES = { video: 'Video not found', playlist: 'Playlist not found' }
  const applyTitle = () => {
    const title = videoData.value?.title || UNAVAILABLE_TITLES[unavailable.value]
    if (title && !isMini.value) document.title = title
  }
  watch([() => videoData.value?.title, isMini, unavailable], applyTitle, { immediate: true })

  // ?t= (a bookmark opened from Favorites): the player starts there instead of the saved position, or seeks when it
  // already plays that video (the one in the mini-player). The query then leaves the history entry, so coming back
  // to the entry later resumes from the saved position like any other video.
  const startRequest = shallowRef(null)
  watch(
    () => [props.videoId, props.startAt],
    ([videoId, t]) => {
      if (t === undefined) return
      const seconds = Number(t)
      if (t !== '' && Number.isFinite(seconds) && seconds >= 0) startRequest.value = { videoId, seconds }
      const route = router.currentRoute.value
      if (route.name !== 'Video' || route.params.videoId !== videoId || route.query.t !== t) return
      const query = { ...route.query }
      delete query.t
      // The router resets the title after every navigation, this one included.
      router.replace({ path: route.path, query, hash: route.hash }).then(applyTitle)
    },
    { immediate: true }
  )

  // Favorites: the star (VideoInfo) and the timecode bookmarks of the video.
  startFavorites()
  const favorite = computed(() => favoriteKey(props.dir, props.playlistId, props.videoId))
  const bookmarks = computed(() => bookmarksOf(favorite.value))
  const editingBookmarkId = ref('')
  // Another video: an unfinished note edit of the previous one is dropped.
  watch(favorite, () => (editingBookmarkId.value = ''))

  // The favorite is the video of this route (the route's ID, even when it names the file of a video with an ID).
  const snapshot = () => ({
    ...snapshotOf(videoData.value, { dir: props.dir, playlistId: props.playlistId, playlistTitle: playlistTitle.value }),
    videoId: props.videoId
  })
  const starSnapshot = computed(() => (videoData.value ? snapshot() : null))

  const chapterAt = seconds => [...chapters.value].reverse().find(c => c.start_time <= seconds)?.title ?? ''

  // A new bookmark's note is the chapter title. Added with a button, the note opens for editing; from the keyboard,
  // in fullscreen or with the panel out of sight (BookmarksSidebar) the player confirms it instead.
  const confirmBookmark = seconds => videoPlayerRef.value?.showNotice(`Bookmark added at ${formatTime(seconds)}`)
  let addedBookmark = null
  const onAddBookmark = async ({ seconds = currentTime.value, fromKeyboard = false, fullscreen = false } = {}) => {
    if (!videoData.value) return
    try {
      const bookmark = await addBookmark(snapshot(), seconds, chapterAt(seconds))
      addedBookmark = bookmark
      if (fromKeyboard || fullscreen) confirmBookmark(bookmark.seconds)
      else editingBookmarkId.value = bookmark.id
    } catch {
      // logged by the store
    }
  }
  const onBookmarkOutOfView = id => {
    if (addedBookmark?.id === id) confirmBookmark(addedBookmark.seconds)
  }
  const onUpdateBookmark = (id, note) => updateBookmark(favorite.value, id, note).catch(() => {})
  const onRemoveBookmark = id => removeBookmark(favorite.value, id).catch(() => {})
</script>

<template>
  <div
    class="text-white"
    :class="{ 'mini-host': isMini }">
    <StickyHeader
      ref="headerRef"
      :to-title="playlistTitle"
      :dir="props.dir"
      :page-title="videoData?.title || videoId" />

    <!-- Theatre mode is a grid: the player spans both columns, info and sidebars go below.
         -mt-6 cancels the header's bottom margin, so the player sits right under the header.
         The right track is 24rem plus the 1.75rem side margin. The elements stay the same,
         so toggling it does not remount the player. -->
    <div
      class="overflow-hidden"
      :class="theatreMode ? 'grid gap-y-6 -mt-6 lg:grid-cols-[minmax(0,1fr)_25.75rem] lg:gap-x-9' : 'flex flex-col lg:flex-row gap-9 px-7'">
      <!-- Left Column: Video + Info (Scrollable) -->
      <div :class="theatreMode ? 'contents' : ['flex-1 custom-scrollbar', videoData ? 'bg-black' : 'self-start']">
        <!-- Player Section -->
        <VideoPlayer
          v-if="videoData"
          ref="videoPlayerRef"
          :video-data="videoData"
          :chapters="chapters"
          :current-chapter-name="currentChapterName"
          :theatre="theatreMode"
          :mini="isMini"
          :bookmarks="bookmarks"
          :start-at="startRequest"
          :class="isMini ? 'mini-player' : theatreMode ? 'col-span-full' : 'max-height'"
          :style="theatreMode && !isMini ? { maxHeight: theatreMaxHeight } : null"
          @timeupdate="t => (currentTime = t)"
          @durationchange="d => (duration = d)"
          @play="isPlaying = true"
          @pause="isPlaying = false"
          @ended="handleVideoEnd"
          @toggleChapters="chaptersVisible = !chaptersVisible"
          @toggleTheatre="theatreMode = !theatreMode"
          @expand="expandMiniPlayer"
          @close="closeMiniPlayer"
          @add-bookmark="onAddBookmark" />

        <!-- Info Section (Below player) -->
        <VideoInfo
          v-if="videoData"
          :video-data="videoData"
          :class="{ 'bg-black ms-7 max-lg:me-7': theatreMode }">
          <template #actions>
            <StarToggle
              :snapshot="starSnapshot"
              variant="pill" />
            <button
              type="button"
              class="inline-flex items-center gap-2 px-3.5 py-1.5 rounded-full bg-gray-800/80 border border-gray-600/60 text-sm text-gray-300 hover:text-white hover:bg-gray-700/90 transition-colors cursor-pointer whitespace-nowrap"
              title="Add a bookmark at the current time (b)"
              @click="onAddBookmark()">
              <i class="bi bi-bookmark-plus" />
              Bookmark
            </button>
            <DeleteVideoButton
              variant="pill"
              @click="deleteDialog.open(videoData)" />
          </template>
        </VideoInfo>

        <div
          v-if="!videoData && unavailable"
          class="video-unavailable flex flex-col items-center justify-center gap-3 rounded-xl border border-gray-800 bg-gray-900/60 px-6 py-16 text-center"
          :class="{ 'col-span-full mx-7': theatreMode }"
          role="alert">
          <i class="bi bi-exclamation-triangle text-4xl text-amber-400" />
          <p class="text-lg font-semibold">{{ unavailable === 'video' ? 'Video not found' : 'The playlist cannot be opened' }}</p>
          <p class="max-w-xl text-sm text-gray-400">
            <template v-if="unavailable === 'video'">This playlist has no such video: its file may have been renamed or deleted.</template>
            <template v-else>The playlist or its library folder is not found.</template>
          </p>
          <p class="max-w-xl font-mono text-xs break-all text-gray-500">{{ videoId }}</p>
        </div>
      </div>

      <div
        class="flex flex-col gap-6"
        :class="theatreMode ? 'me-7 max-lg:ms-7' : 'lg:w-96'">
        <!-- Bookmarks of this video (shown once it has one), above the chapters, which can be long: a new
             bookmark's note opens for editing in view -->
        <BookmarksSidebar
          v-model:edit-id="editingBookmarkId"
          :bookmarks="bookmarks"
          @seek="onSeek"
          @add="onAddBookmark()"
          @update="onUpdateBookmark"
          @remove="onRemoveBookmark"
          @out-of-view="onBookmarkOutOfView" />

        <!-- Chapters Sidebar (Fixed Right) -->
        <ChaptersSidebar
          :chapters="chapters"
          :current-chapter-name="currentChapterName"
          :visible="chaptersVisible"
          class="max-height"
          @close="chaptersVisible = false"
          @seek="onSeek" />

        <!-- Playlist Sidebar (Fixed Right) -->
        <PlaylistSidebar
          :videos="displayVideos"
          :current-video-id="videoId"
          :playlist-id="playlistId"
          :dir="dir"
          v-model:auto-play="autoPlay"
          :shuffled="isShuffled"
          @shuffle="handleShuffle"
          class="max-height" />
      </div>
    </div>

    <DeleteVideoDialog
      ref="deleteDialog"
      :dir="props.dir"
      :playlist-id="props.playlistId" />
  </div>
</template>

<style scoped>
  .max-height {
    max-height: calc(100vh - 200px);
  }

  /* Mini-player: the page stays in the document (its <video> keeps playing) but takes no room and is not
     seen; only the player shows, fixed in the corner. visibility, because display: none on an ancestor
     would hide the fixed player too; overflow does not clip a fixed descendant. No ancestor of the player
     may get a transform, filter or backdrop-filter: fixed would then be relative to that ancestor. */
  .mini-host {
    visibility: hidden;
    height: 0;
    overflow: hidden;
  }

  /* Below the title bar (z-index 9999), above the pages' sticky headers (z-50). The size is shared with
     --mini-player-reserve (app styles). */
  .mini-player {
    position: fixed;
    right: var(--mini-player-inset);
    bottom: var(--mini-player-inset);
    z-index: 60;
    width: var(--mini-player-width);
    visibility: visible;
    box-shadow:
      0 10px 30px rgb(0 0 0 / 0.6),
      0 0 0 1px rgb(255 255 255 / 0.08);
  }
</style>
