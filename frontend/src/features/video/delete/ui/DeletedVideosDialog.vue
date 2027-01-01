<script setup>
  import { ref, useTemplateRef, watch } from 'vue'

  // The videos deleted from a playlist, with the way back: allowing a download again.
  const props = defineProps({
    /** @type {import('vue').PropType<import('../model/useDeletedVideos').DeletedVideo[]>} */
    videos: {
      type: Array,
      required: true
    },
    allow: {
      type: Function,
      required: true
    }
  })

  const dialog = useTemplateRef('dialog')
  const busy = ref('')
  const error = ref('')

  const open = () => {
    error.value = ''
    dialog.value.showModal()
  }
  defineExpose({ open })

  // Nothing left to show.
  watch(
    () => props.videos.length,
    count => count || dialog.value?.close()
  )

  const allowVideo = async video => {
    busy.value = video.videoId
    error.value = ''
    try {
      await props.allow(video)
    } catch (err) {
      error.value = err?.message || String(err)
    } finally {
      busy.value = ''
    }
  }

  const date = iso => new Date(iso).toLocaleDateString()
</script>

<template>
  <dialog
    ref="dialog"
    class="deleted-dialog m-auto w-[min(40rem,calc(100vw-3rem))] max-h-[80vh] rounded-xl border border-gray-700 bg-gray-900 p-6 text-gray-300 shadow-2xl"
    closedby="any"
    aria-labelledby="deleted-videos-title">
    <h1
      id="deleted-videos-title"
      class="text-lg font-semibold text-white">
      Deleted videos
    </h1>
    <p class="mt-2 text-sm text-gray-400">
      yt-dlp skips these videos. Allow a download again, and the next check of the playlist finds them as missing.
    </p>

    <ul class="mt-4 flex flex-col divide-y divide-gray-800 overflow-y-auto">
      <li
        v-for="video in videos"
        :key="`${video.extractor} ${video.videoId}`"
        class="flex items-center gap-4 py-2.5">
        <div class="min-w-0 flex-1">
          <p
            class="truncate text-sm text-gray-100"
            :title="video.title">
            {{ video.title || video.videoId }}
          </p>
          <p class="text-xs text-gray-500">Deleted {{ date(video.deletedAt) }} · {{ video.videoId }}</p>
        </div>
        <button
          type="button"
          :disabled="busy !== ''"
          class="shrink-0 rounded-lg border border-gray-600 px-3 py-1.5 text-sm text-gray-200 hover:bg-gray-800 disabled:opacity-50 cursor-pointer"
          @click="allowVideo(video)">
          Allow download
        </button>
      </li>
    </ul>

    <p
      v-if="error"
      class="mt-4 text-sm text-red-400 break-words"
      role="alert">
      {{ error }}
    </p>

    <form
      method="dialog"
      class="mt-5 flex justify-end">
      <button
        autofocus
        class="min-w-24 rounded-lg border border-gray-600 px-4 py-2 text-sm text-gray-200 hover:bg-gray-800 cursor-pointer">
        Close
      </button>
    </form>
  </dialog>
</template>

<style scoped>
  .deleted-dialog[open] {
    display: flex;
    flex-direction: column;
  }

  .deleted-dialog:modal {
    overscroll-behavior: contain;
  }

  .deleted-dialog::backdrop {
    background: rgb(0 0 0 / 0.6);
    overflow: hidden;
    overscroll-behavior: contain;
  }
</style>
