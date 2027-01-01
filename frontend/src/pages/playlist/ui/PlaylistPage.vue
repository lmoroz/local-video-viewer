<script setup>
  import { ref, computed, onMounted, useTemplateRef } from 'vue'
  import { useRouter } from 'vue-router'
  import api from '@/shared/api'
  import { formatDuration, formatDate, sortVideos } from '@/shared/lib/utils.js'
  import { viewOptions } from '@/entities/settings/model/useSettings'
  import { videoKey } from '@/entities/video/model/progress'
  import { onVideoDeleted, withoutVideo } from '@/entities/video/model/deletion'
  import { useDeletedVideos } from '@/features/video/delete/model/useDeletedVideos'
  import { usePlaylistSort } from '@/features/playlist/sort/model/usePlaylistSort'
  import { useScrollRestoration } from '@/shared/lib/scrollRestoration'

  const props = defineProps({
    id: String,
    dir: String
  })

  const router = useRouter()
  const videos = ref([])
  const playlistTitle = ref('')
  const loading = ref(true)
  const error = ref(null)
  const clearingCache = ref(false)
  // Shared with the playlist sidebar of the video page.
  const sortBy = usePlaylistSort(() => props.id)

  const LAYOUTS = [
    { value: 'list', label: 'List', icon: 'bi-list-ul' },
    { value: 'grid', label: 'Grid', icon: 'bi-grid-3x3-gap' }
  ]
  const layout = computed({
    get: () => (viewOptions.value.playlistLayout === 'grid' ? 'grid' : 'list'),
    set: val => (viewOptions.value.playlistLayout = val)
  })

  const videoRoute = video => ({
    name: 'Video',
    params: { videoId: videoKey(video), playlistId: props.id },
    query: { dir: props.dir }
  })

  const totalDuration = computed(() => {
    return videos.value.reduce((acc, v) => acc + (v.duration || 0), 0)
  })

  const sortedVideos = computed(() => {
    return sortVideos(videos.value, sortBy.value)
  })

  // Deleting a video: the row goes away with the event, whichever window deleted it.
  const deleteDialog = useTemplateRef('deleteDialog')
  const deletedDialog = useTemplateRef('deletedDialog')
  const { deletedVideos, allowDownload } = useDeletedVideos(props.dir, props.id)
  onVideoDeleted(({ path }) => (videos.value = withoutVideo(videos.value, path)))

  // Back from a video returns to where the list was scrolled.
  useScrollRestoration(() => !loading.value)

  onMounted(async () => {
    try {
      const response = await api.getPlaylistDetails(props.id, props.dir)

      videos.value = response.data.videos.map((v, i) => {
        return {
          ...v,
          originalIndex: i
        }
      })
      playlistTitle.value = response.data.title || props.id

      document.title = playlistTitle.value
    } catch (err) {
      console.error(err)
      error.value = 'Failed to load videos'
    } finally {
      loading.value = false
    }
  })

  const handleClearCache = async () => {
    if (clearingCache.value) return

    try {
      clearingCache.value = true
      await api.clearPlaylistCache(props.id, props.dir)

      // Перезагружаем данные плейлиста с cache-busting параметром
      loading.value = true
      const response = await api.getPlaylistDetails(props.id, props.dir, Date.now())

      videos.value = response.data.videos.map((v, i) => {
        return {
          ...v,
          originalIndex: i
        }
      })
      playlistTitle.value = response.data.title || props.id
      document.title = playlistTitle.value
    } catch (err) {
      console.error('Failed to clear cache:', err)
      error.value = 'Failed to clear cache'
    } finally {
      clearingCache.value = false
      loading.value = false
    }
  }

</script>

<template>
  <div class="min-h-screen">
    <StickyHeader
      :page-title="playlistTitle"
      :dir="props.dir"
      :page-descr="dir || '/'" />

    <!-- pb-24: the end of the list scrolls clear of the fixed Clear-cache button (the row stars sit on the right) -->
    <div class="max-w-7xl mx-auto p-8 pt-6 pb-24">
      <div
        v-if="loading"
        class="text-center py-12">
        <div class="animate-spin rounded-full h-12 w-12 border-b-2 border-blue-600 mx-auto" />
      </div>

      <div
        v-else-if="error"
        class="text-center py-12 text-red-600">
        {{ error }}
      </div>

      <div
        v-else
        class="flex flex-col lg:flex-row gap-8">
        <!-- Sidebar: the column stretches to the list height, so the card (sort, layout) stays in view while scrolling -->
        <div class="lg:w-1/4">
          <div class="bg-linear-to-b from-gray-800/95 to-transparent rounded-xl p-4 sticky top-24 min-h-80">
            <div class="aspect-video bg-gray-700 rounded-lg overflow-hidden mb-4">
              <img
                v-if="videos.length > 0 && videos[0].thumbnail"
                :src="api.getFileUrl(videos[0].thumbnail)"
                class="w-full h-full object-cover" />
              <div
                v-else
                class="w-full h-full flex items-center justify-center text-gray-400">
                <i class="bi bi-collection-play text-5xl" />
              </div>
            </div>
            <h2 class="font-bold text-lg mb-2 text-white">{{ playlistTitle }}</h2>
            <p class="text-gray-400">{{ videos.length }} videos</p>
            <p class="text-gray-400 text-sm">{{ formatDuration(totalDuration) }}</p>
            <button
              v-if="deletedVideos.length"
              type="button"
              class="mt-1 text-sm text-gray-400 hover:text-white cursor-pointer"
              title="Videos deleted in the app: yt-dlp skips them"
              @click="deletedDialog.open()">
              <i class="bi bi-cloud-slash me-1" />
              {{ deletedVideos.length }} deleted
            </button>

            <PlaylistSortSelect
              :playlist-id="props.id"
              class="mt-6 justify-center" />

            <div
              class="mt-4 flex items-center justify-center gap-1"
              role="group"
              aria-label="Layout">
              <button
                v-for="option in LAYOUTS"
                :key="option.value"
                type="button"
                :title="option.label"
                :aria-pressed="layout === option.value"
                class="w-10 h-9 rounded-md transition-colors"
                :class="layout === option.value ? 'bg-blue-600 text-white' : 'bg-gray-900/95 text-gray-400 hover:text-white'"
                @click="layout = option.value">
                <i
                  class="bi"
                  :class="option.icon" />
              </button>
            </div>
          </div>
        </div>

        <!-- Video Grid: the card look of the Home video grid; columns follow the width of this column -->
        <div
          v-if="layout === 'grid'"
          class="lg:w-3/4 @container">
          <div class="grid grid-cols-1 @lg:grid-cols-2 @2xl:grid-cols-3 gap-6">
            <ListCard
              v-for="video in sortedVideos"
              :key="video.path"
              :data="video"
              :position="video.originalIndex + 1"
              :playlist-title="playlistTitle"
              :to="videoRoute(video)">
              <template #actions>
                <DeleteVideoButton
                  variant="overlay"
                  @click="deleteDialog.open(video)" />
              </template>
            </ListCard>
          </div>
        </div>

        <!-- Video List -->
        <div
          v-else
          class="lg:w-3/4">
          <div class="space-y-4">
            <div
              v-for="video in sortedVideos"
              :key="video.path"
              class="star-host relative">
              <router-link
                :to="videoRoute(video)"
                class="shadow-sm hover:shadow-md transition-all duration-200 overflow-hidden flex cursor-pointer pe-24">
                <!-- Numbering -->
                <div class="w-12 flex-shrink-0 flex items-center justify-center text-gray-500 font-mono text-lg font-bold">
                  {{ video.originalIndex + 1 }}
                </div>

                <!-- Thumbnail -->
                <div class="w-48 flex-shrink-0 bg-gray-700 relative overflow-hidden">
                  <img
                    v-if="video.thumbnail"
                    :src="api.getFileUrl(video.thumbnail)"
                    class="w-full h-full object-cover group-hover:scale-105 transition-transform duration-500" />
                  <div
                    v-else
                    class="w-full h-full flex items-center justify-center text-gray-400">
                    <i class="bi bi-play-circle text-3xl" />
                  </div>
                  <VideoProgress :video="video" />
                  <div class="absolute bottom-2 right-1 bg-black/80 text-white text-xs px-1.5 py-0.5 rounded font-mono">
                    {{ formatDuration(video.duration) }}
                  </div>
                </div>

                <!-- Info -->
                <div class="p-4 flex-grow flex flex-col justify-center">
                  <h3 class="font-semibold text-white text-lg mb-1 group-hover:text-blue-400 transition-colors line-clamp-2">
                    {{ video.title }}
                  </h3>
                  <div class="flex items-center gap-3 text-sm text-gray-400">
                    <span
                      v-if="video.uploader"
                      class="flex items-center gap-1">
                      <i class="bi bi-person" />
                      {{ video.uploader }}
                    </span>
                    <span
                      v-if="video.upload_date"
                      class="flex items-center gap-1">
                      <i class="bi bi-calendar" />
                      {{ formatDate(video.upload_date) }}
                    </span>
                  </div>
                </div>
              </router-link>
              <!-- Over the right end of the row (pe-24), siblings of the link: no button inside a link -->
              <div class="absolute right-3 top-1/2 -translate-y-1/2 flex gap-1">
                <DeleteVideoButton @click="deleteDialog.open(video)" />
                <StarToggle
                  :video="video"
                  :dir="props.dir"
                  :playlist-id="props.id"
                  :playlist-title="playlistTitle"
                  reveal />
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Clear Cache Button (Fixed Bottom Right) -->
      <button
        v-if="!loading && !error"
        @click="handleClearCache"
        :disabled="clearingCache"
        :title="clearingCache ? 'Clearing cache...' : 'Clear playlist cache'"
        class="fixed bottom-8 right-8 w-14 h-14 bg-blue-600 hover:bg-blue-700 disabled:bg-gray-600 text-white rounded-full shadow-lg hover:shadow-xl transition-all duration-200 flex items-center justify-center z-50">
        <i
          v-if="!clearingCache"
          class="bi bi-arrow-clockwise text-xl" />
        <div
          v-else
          class="animate-spin rounded-full h-6 w-6 border-b-2 border-white" />
      </button>
    </div>

    <DeleteVideoDialog
      ref="deleteDialog"
      :dir="props.dir"
      :playlist-id="props.id" />
    <DeletedVideosDialog
      ref="deletedDialog"
      :videos="deletedVideos"
      :allow="allowDownload" />
  </div>
</template>
