<script setup>
  import { computed, ref } from 'vue'
  import { DialogService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
  import { DownloadService } from '@/entities/downloads/model/useDownloads'
  import { settings } from '@/entities/settings/model/useSettings'
  import { normalizePath } from '@/shared/lib/libraryPath'

  const url = ref('')
  const parentDir = ref('')
  const busy = ref(false)
  const message = ref(null) // { kind: 'ok' | 'error', text }

  const libraryPath = computed(() => normalizePath(settings.value.lastPath))
  const canAdd = computed(() => url.value.trim() && parentDir.value.trim() && !busy.value)

  // A Wails binding rejects with an Error whose message is the Go error text.
  const errorText = err => (err && err.message) || String(err)

  const browse = async () => {
    try {
      const picked = await DialogService.PickFolder(
        normalizePath(parentDir.value) || libraryPath.value,
        'Select the folder yt-dlp runs in (the playlist folder is created inside it)'
      )
      if (picked) parentDir.value = picked
    } catch (err) {
      console.error('[PickFolder]', err)
    }
  }

  const add = async () => {
    if (!canAdd.value) return
    busy.value = true
    message.value = null
    try {
      const sub = await DownloadService.AddSubscription(url.value.trim(), normalizePath(parentDir.value))
      message.value = { kind: 'ok', text: `Added ${sub.playlistId}. Checking it…` }
      url.value = ''
      DownloadService.CheckPlaylist(sub.playlistId).catch(err => console.error('[downloads] check', err))
    } catch (err) {
      message.value = { kind: 'error', text: errorText(err) }
    } finally {
      busy.value = false
    }
  }

  const importLibrary = async () => {
    if (!libraryPath.value || busy.value) return
    busy.value = true
    message.value = null
    try {
      const res = await DownloadService.ImportLibrary(libraryPath.value)
      const parts = [`${res.added?.length ?? 0} added`, `${res.existing} already subscribed`]
      if (res.conflicts?.length) parts.push(`${res.conflicts.length} found in another folder (kept as subscribed)`)
      if (res.withoutUrl) parts.push(`${res.withoutUrl} folders without a playlist URL`)
      message.value = { kind: 'ok', text: `Import of ${libraryPath.value}: ${parts.join(', ')}.` }
    } catch (err) {
      message.value = { kind: 'error', text: errorText(err) }
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <section class="rounded-xl bg-gray-900/60 border border-gray-800 p-5">
    <h2 class="text-lg font-semibold text-white flex items-center gap-2 mb-4">
      <i class="bi bi-plus-circle text-blue-500" />
      Add playlists
    </h2>

    <form
      class="flex flex-col gap-3"
      @submit.prevent="add">
      <input
        v-model="url"
        type="url"
        placeholder="Playlist or channel URL (YouTube playlist, @channel/videos, /shorts, other sites)"
        title="A YouTube playlist, a channel tab (a channel without a tab means its videos), or a playlist of another site yt-dlp supports"
        class="w-full px-3 py-2 text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 placeholder-gray-500" />
      <div class="flex gap-2">
        <input
          v-model="parentDir"
          type="text"
          placeholder="Folder that holds the playlist folder"
          class="w-full px-3 py-2 text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 placeholder-gray-500" />
        <JustButton
          label="Browse for a folder"
          @click="browse">
          <i class="bi bi-folder2-open text-lg" />
        </JustButton>
      </div>
      <div class="flex flex-wrap gap-2">
        <button
          type="submit"
          :disabled="!canAdd"
          class="px-4 py-2 rounded-lg bg-blue-600 text-white hover:bg-blue-500 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer">
          Add
        </button>
        <button
          type="button"
          :disabled="!libraryPath || busy"
          :title="libraryPath ? `Subscribe to every playlist folder in ${libraryPath} whose 000 - *.info.json has a playlist URL` : 'Open a library folder on the home page first'"
          class="px-4 py-2 rounded-lg bg-gray-700 text-gray-100 hover:bg-gray-600 disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
          @click="importLibrary">
          Import from the current library
        </button>
      </div>
    </form>

    <p
      v-if="message"
      :class="message.kind === 'error' ? 'text-red-400' : 'text-green-400'"
      class="mt-3 text-sm break-words">
      {{ message.text }}
    </p>
  </section>
</template>
