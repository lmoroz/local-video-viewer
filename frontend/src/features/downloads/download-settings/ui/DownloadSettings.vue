<script setup>
  import { ref, watch } from 'vue'
  import { DownloadService, downloadSettings } from '@/entities/downloads/model/useDownloads'

  // Local copy edited by the form. The state arrives every 250 ms while downloading,
  // so the form follows the backend only when the settings themselves change.
  const form = ref(null)
  const error = ref('')
  const saving = ref(false)

  watch(
    () => JSON.stringify(downloadSettings.value),
    () => {
      if (downloadSettings.value) form.value = { ...downloadSettings.value }
    },
    { immediate: true }
  )

  const save = async () => {
    if (!form.value || saving.value) return
    saving.value = true
    error.value = ''
    try {
      await DownloadService.SetSettings({
        ...form.value,
        ytDlpPath: form.value.ytDlpPath.trim(),
        concurrency: Number(form.value.concurrency),
        checkIntervalHours: Number(form.value.checkIntervalHours)
      })
    } catch (err) {
      error.value = (err && err.message) || String(err)
      if (downloadSettings.value) form.value = { ...downloadSettings.value }
    } finally {
      saving.value = false
    }
  }
</script>

<template>
  <section class="rounded-xl bg-gray-900/60 border border-gray-800 p-5">
    <h2 class="text-lg font-semibold text-white flex items-center gap-2 mb-4">
      <i class="bi bi-gear text-blue-500" />
      Settings
    </h2>

    <div
      v-if="form"
      class="flex flex-col gap-4 text-sm text-gray-300">
      <label class="flex flex-col gap-1">
        <span>yt-dlp executable</span>
        <input
          v-model="form.ytDlpPath"
          type="text"
          placeholder="yt-dlp from PATH"
          class="px-3 py-2 text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 placeholder-gray-500"
          @change="save"
          @keydown.enter="save" />
        <span class="text-xs text-gray-500">Its yt-dlp.conf decides the folder and file names, the archive and the cookies.</span>
      </label>

      <label class="flex items-center justify-between gap-3">
        <span>Playlists downloading at once</span>
        <select
          v-model="form.concurrency"
          class="bg-gray-800 text-white px-3 py-2 border border-gray-700 rounded-lg focus:ring-2 focus:ring-blue-500 outline-none"
          @change="save">
          <option
            v-for="n in 5"
            :key="n"
            :value="n">
            {{ n }}
          </option>
        </select>
      </label>

      <label class="flex items-center gap-3 cursor-pointer">
        <input
          v-model="form.checkOnStart"
          type="checkbox"
          class="size-4 accent-blue-600"
          @change="save" />
        <span>Check the playlists when the app starts</span>
      </label>

      <label class="flex items-center justify-between gap-3">
        <span :class="{ 'text-gray-500': !form.checkOnStart }">Skip playlists checked less than … hours ago</span>
        <input
          v-model="form.checkIntervalHours"
          type="number"
          min="0"
          max="720"
          :disabled="!form.checkOnStart"
          class="w-24 px-3 py-2 text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:opacity-40"
          @change="save" />
      </label>

      <p
        v-if="error"
        class="text-red-400 break-words">
        {{ error }}
      </p>
    </div>
  </section>
</template>
