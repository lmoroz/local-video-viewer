<script setup>
  import { ref } from 'vue'
  import {
    DownloadService,
    finishedJobs,
    queuedJobs,
    queuedVideos,
    runningJobs
  } from '@/entities/downloads/model/useDownloads'

  const showFinished = ref(false)

  const percent = current => (current && current.total > 0 ? Math.min(100, (current.downloaded / current.total) * 100) : 0)

  const formatBytes = bytes => {
    if (!bytes) return ''
    const units = ['B', 'KB', 'MB', 'GB']
    let value = bytes
    let unit = 0
    while (value >= 1024 && unit < units.length - 1) {
      value /= 1024
      unit++
    }
    return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
  }

  const formatTime = iso => (iso ? new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '')

  const cancel = async id => {
    try {
      await DownloadService.Cancel(id)
    } catch (err) {
      console.error('[downloads] cancel', err)
    }
  }
</script>

<template>
  <section class="rounded-xl bg-gray-900/60 border border-gray-800 p-5">
    <div class="flex items-center justify-between mb-4">
      <h2 class="text-lg font-semibold text-white flex items-center gap-2">
        <i class="bi bi-cloud-arrow-down text-blue-500" />
        Queue
      </h2>
      <span class="text-sm text-gray-400">
        {{ queuedVideos }} video{{ queuedVideos === 1 ? '' : 's' }} to download
      </span>
    </div>

    <p
      v-if="runningJobs.length === 0 && queuedJobs.length === 0"
      class="text-gray-500 text-sm">
      Nothing is downloading.
    </p>

    <!-- Running -->
    <ul class="space-y-3">
      <li
        v-for="job in runningJobs"
        :key="job.playlistId"
        class="rounded-lg bg-gray-800/70 p-3">
        <div class="flex items-start gap-3">
          <div class="min-w-0 flex-1">
            <div class="text-white font-medium truncate">{{ job.title || job.playlistId }}</div>
            <div class="text-xs text-gray-400 truncate">
              {{ job.done }} of {{ job.total }} downloaded
              <template v-if="job.current">
                · {{ job.current.title || job.current.id }}
                <template v-if="job.current.total">
                  · {{ formatBytes(job.current.downloaded) }} / {{ formatBytes(job.current.total) }}
                </template>
              </template>
              <template v-else> · waiting for yt-dlp</template>
            </div>
          </div>
          <button
            type="button"
            class="text-gray-400 hover:text-red-400 px-2 cursor-pointer"
            title="Stop this download"
            @click="cancel(job.playlistId)">
            <i class="bi bi-x-circle" />
          </button>
        </div>
        <div class="mt-2 h-1.5 rounded bg-gray-700 overflow-hidden">
          <div
            class="h-full bg-blue-500 transition-[width] duration-300"
            :style="{ width: percent(job.current) + '%' }" />
        </div>
        <ul
          v-if="job.errors.length"
          class="mt-2 text-xs text-amber-400 space-y-0.5">
          <li
            v-for="(err, i) in job.errors"
            :key="i"
            class="truncate"
            :title="err">
            {{ err }}
          </li>
        </ul>
      </li>
    </ul>

    <!-- Queued -->
    <div
      v-if="queuedJobs.length"
      class="mt-4">
      <h3 class="text-sm text-gray-400 mb-2">Waiting</h3>
      <ul class="divide-y divide-gray-800">
        <li
          v-for="job in queuedJobs"
          :key="job.playlistId"
          class="flex items-center gap-3 py-2">
          <span class="min-w-0 flex-1 truncate text-gray-200">{{ job.title || job.playlistId }}</span>
          <span class="text-xs text-gray-400">{{ job.remaining }} missing</span>
          <button
            type="button"
            class="text-gray-400 hover:text-red-400 px-2 cursor-pointer"
            title="Remove from the queue"
            @click="cancel(job.playlistId)">
            <i class="bi bi-x-circle" />
          </button>
        </li>
      </ul>
    </div>

    <!-- Finished -->
    <div
      v-if="finishedJobs.length"
      class="mt-4">
      <button
        type="button"
        class="text-sm text-gray-400 hover:text-gray-200 cursor-pointer flex items-center gap-1"
        @click="showFinished = !showFinished">
        <i :class="showFinished ? 'bi bi-chevron-down' : 'bi bi-chevron-right'" />
        Finished ({{ finishedJobs.length }})
      </button>
      <ul
        v-if="showFinished"
        class="mt-2 divide-y divide-gray-800">
        <li
          v-for="job in finishedJobs"
          :key="job.playlistId + job.finishedAt"
          class="py-2 text-sm">
          <div class="flex items-center gap-3">
            <i
              :class="
                job.cancelled
                  ? 'bi bi-slash-circle text-gray-500'
                  : job.error || job.remaining
                    ? 'bi bi-exclamation-triangle text-amber-400'
                    : 'bi bi-check-circle text-green-500'
              " />
            <span class="min-w-0 flex-1 truncate text-gray-200">{{ job.title || job.playlistId }}</span>
            <span class="text-xs text-gray-400">
              {{ job.cancelled ? 'stopped' : `${job.downloaded} downloaded` }}{{ job.remaining ? `, ${job.remaining} left` : '' }}
              · {{ formatTime(job.finishedAt) }}
            </span>
          </div>
          <div
            v-if="job.error"
            class="text-xs text-amber-400 truncate pl-7"
            :title="job.error">
            {{ job.error }}
          </div>
        </li>
      </ul>
    </div>
  </section>
</template>
