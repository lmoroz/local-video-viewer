<script setup>
  import { ref, computed, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import { useElementSize } from '@vueuse/core'
  import api from '@/shared/api'
  import { settings } from '@/entities/settings/model/useSettings'
  import { markWatched, videoKey } from '@/entities/video/model/progress'
  import { sortVideos } from '@/shared/lib/utils.js'
  import { usePlaylistSort } from '@/features/playlist/sort/model/usePlaylistSort'
  import { useMiniPlayer } from '@/features/mini-player/model/useMiniPlayer'

  const props = defineProps({
    videoId: String,
    dir: String,
    playlistId: String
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
    return displayVideos.value.findIndex(v => v.id === props.videoId || v.filename === props.videoId)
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

  const handleVideoEnd = () => {
    // The route's videoId is the progress key the player saves under.
    markWatched(props.videoId, Math.max(duration.value || 0, videoData.value?.duration || 0))
    if (autoPlay.value) {
      const nextIndex = currentVideoIndex.value + 1
      if (nextIndex < displayVideos.value.length) {
        const nextVideo = displayVideos.value[nextIndex]
        const next = {
          name: 'Video',
          params: { videoId: videoKey(nextVideo), playlistId: props.playlistId },
          query: { dir: props.dir }
        }
        // Navigating would take the user off the overlay page. Replacing the entry keeps Back on the page
        // the first video was opened from.
        if (isMini.value) playNextInMiniPlayer(next)
        else router.replace(next)
      }
    }
  }

  const loadVideoData = async () => {
    if (!props.playlistId || !props.dir) return

    try {
      const response = await api.getPlaylistDetails(props.playlistId, props.dir)
      const mappedVideos = response.data.videos.map((v, i) => {
        return {
          ...v,
          originalIndex: i
        }
      })

      playlistVideos.value = mappedVideos
      playlistTitle.value = response.data.title || props.playlistId

      const found = playlistVideos.value.find(v => v.id === props.videoId || v.filename === props.videoId)
      if (found) videoData.value = found
    } catch (err) {
      console.error('Failed to load video data', err)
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
  watch([() => videoData.value?.title, isMini], ([title, mini]) => {
    if (title && !mini) document.title = title
  }, { immediate: true })
</script>

<template>
  <div
    class="text-white"
    :class="{ 'mini-host': isMini }">
    <StickyHeader
      ref="headerRef"
      :to="{
        name: 'Playlist',
        params: { id: props.playlistId },
        query: { dir: props.dir }
      }"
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
      <div :class="theatreMode ? 'contents' : 'flex-1 bg-black custom-scrollbar'">
        <!-- Player Section -->
        <VideoPlayer
          v-if="videoData"
          ref="videoPlayerRef"
          :video-data="videoData"
          :chapters="chapters"
          :current-chapter-name="currentChapterName"
          :theatre="theatreMode"
          :mini="isMini"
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
          @close="closeMiniPlayer" />

        <!-- Info Section (Below player) -->
        <VideoInfo
          v-if="videoData"
          :video-data="videoData"
          :class="{ 'bg-black ms-7 max-lg:me-7': theatreMode }" />
      </div>

      <div
        class="flex flex-col gap-6"
        :class="theatreMode ? 'me-7 max-lg:ms-7' : 'lg:w-96'">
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
