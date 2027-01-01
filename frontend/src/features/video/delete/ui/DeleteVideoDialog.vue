<script setup>
  import { computed, ref, shallowRef, useTemplateRef } from 'vue'
  import { LibraryService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
  import { favoriteKey, favoriteOf, startFavorites } from '@/entities/favorites/model/useFavorites'
  import { videoKey } from '@/entities/video/model/progress'
  import { formatBytes } from '@/shared/lib/utils.js'

  // One per page: open(video) asks about a video of the page's playlist. The page learns about the deletion from
  // onVideoDeleted, like every other window.
  const props = defineProps({
    dir: {
      type: String,
      required: true
    },
    playlistId: {
      type: String,
      required: true
    }
  })

  startFavorites()

  const dialog = useTemplateRef('dialog')
  const video = shallowRef(null)
  const preview = shallowRef(null)
  // Windows cannot recycle the file: the same dialog asks about deleting it permanently.
  const permanent = ref(false)
  const busy = ref(false)
  const error = ref('')

  const fail = err => {
    error.value = err?.message || String(err)
  }

  const open = async target => {
    video.value = target
    preview.value = null
    permanent.value = false
    error.value = ''
    dialog.value.showModal()
    try {
      const result = await LibraryService.PreviewDeletion(target.path)
      if (video.value === target) preview.value = result
    } catch (err) {
      if (video.value === target) fail(err)
    }
  }
  const close = () => dialog.value?.close()
  defineExpose({ open, close })

  const remove = async () => {
    busy.value = true
    error.value = ''
    try {
      const { notRecyclable } = await LibraryService.DeleteVideo(video.value.path, permanent.value)
      if (notRecyclable) permanent.value = true
      else close()
    } catch (err) {
      fail(err)
    } finally {
      busy.value = false
    }
  }

  const sidecars = computed(() => {
    const count = preview.value?.sidecars ?? 0
    return count ? ` with ${count} metadata file${count === 1 ? '' : 's'}` : ''
  })

  const favorite = computed(() => (video.value ? favoriteOf(favoriteKey(props.dir, props.playlistId, videoKey(video.value))) : null))
  const bookmarks = computed(() => {
    const count = favorite.value?.bookmarks?.length ?? 0
    return count ? ` with ${count} bookmark${count === 1 ? '' : 's'}` : ''
  })
</script>

<template>
  <dialog
    ref="dialog"
    class="delete-dialog m-auto w-[min(32rem,calc(100vw-3rem))] rounded-xl border border-gray-700 bg-gray-900 p-6 text-gray-300 shadow-2xl"
    :closedby="busy ? 'none' : 'any'"
    aria-labelledby="delete-video-title">
    <h1
      id="delete-video-title"
      class="text-lg font-semibold text-white">
      {{ permanent ? 'Delete this video permanently?' : 'Delete this video?' }}
    </h1>
    <p class="mt-2 font-medium text-gray-100 break-words">{{ video?.title }}</p>

    <ul class="mt-4 flex flex-col gap-2 text-sm">
      <li
        v-if="permanent"
        class="flex gap-2.5 text-amber-300">
        <i class="bi bi-exclamation-triangle" />
        Windows cannot move this file to the Recycle Bin: its path is too long, or its drive has no bin. It cannot be restored afterwards.
      </li>
      <template v-if="preview">
        <li class="flex gap-2.5">
          <i class="bi bi-trash" />
          <span>
            The file{{ sidecars }} ({{ formatBytes(preview.size) }})
            {{ permanent ? 'will be deleted from disk.' : 'will go to the Recycle Bin.' }}
          </span>
        </li>
        <li class="flex gap-2.5">
          <i class="bi bi-cloud-slash" />
          <span
            v-if="preview.archive"
            class="min-w-0 break-words">
            yt-dlp will not download it again: it is recorded in {{ preview.archive }}
          </span>
          <span v-else>Downloads are not affected: the video has no yt-dlp ID.</span>
        </li>
      </template>
      <li
        v-if="favorite"
        class="flex gap-2.5">
        <i class="bi bi-star" />
        It stays in Favorites{{ bookmarks }}, shown as unavailable.
      </li>
    </ul>

    <p
      v-if="error"
      class="mt-4 text-sm text-red-400 break-words"
      role="alert">
      {{ error }}
    </p>

    <!-- The second question swaps the buttons: a double-click on Delete lands on Cancel, not on the permanent deletion -->
    <form
      method="dialog"
      class="mt-6 flex gap-3"
      :class="permanent ? 'flex-row-reverse justify-start' : 'justify-end'">
      <button
        autofocus
        :disabled="busy"
        class="min-w-24 rounded-lg border border-gray-600 px-4 py-2 text-sm text-gray-200 hover:bg-gray-800 disabled:opacity-50 cursor-pointer">
        Cancel
      </button>
      <button
        type="button"
        :disabled="busy || !preview"
        class="min-w-24 rounded-lg bg-red-700 px-4 py-2 text-sm text-white hover:bg-red-600 disabled:opacity-50 cursor-pointer"
        @click="remove">
        {{ busy ? 'Deleting…' : permanent ? 'Delete permanently' : 'Delete' }}
      </button>
    </form>
  </dialog>
</template>

<style scoped>
  .delete-dialog:modal {
    overscroll-behavior: contain;
  }

  .delete-dialog::backdrop {
    background: rgb(0 0 0 / 0.6);
    overflow: hidden;
    overscroll-behavior: contain;
  }
</style>
