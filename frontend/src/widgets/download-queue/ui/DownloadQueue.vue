<script setup>
  import { onBeforeUnmount, onMounted, ref } from 'vue'
  import {
    DownloadService,
    finishedJobs,
    queuedJobs,
    queuedVideos,
    runningJobs
  } from '@/entities/downloads/model/useDownloads'

  const showFinished = ref(false)

  // Ticks once a second for the pause countdown.
  const now = ref(Date.now())
  let clock = null
  onMounted(() => (clock = setInterval(() => (now.value = Date.now()), 1000)))
  onBeforeUnmount(() => clearInterval(clock))

  const percent = current => (current && current.total > 0 ? Math.min(100, (current.downloaded / current.total) * 100) : 0)

  // A determinate bar only while bytes are moving; pauses, preparing and post-processing run without a known end.
  const indeterminate = current => !current || current.phase !== 'downloading' || !current.total

  // yt-dlp's post-processors (the names its progress hook reports).
  const STEPS = {
    Merger: 'Merging video and audio',
    Metadata: 'Adding metadata',
    FFmpegMetadata: 'Adding metadata',
    EmbedThumbnail: 'Embedding the thumbnail',
    MoveFiles: 'Moving into place',
    MetadataParser: 'Reading metadata',
    FixupM3u8: 'Fixing the container',
    FixupM4a: 'Fixing the container',
    FixupDuplicateMoov: 'Fixing the container',
    FixupTimestamp: 'Fixing timestamps',
    SponsorBlock: 'Fetching SponsorBlock segments',
    ModifyChapters: 'Cutting chapters'
  }

  const fileLabel = c => {
    const kind = c.fileKind === 'video' ? 'Video' : c.fileKind === 'audio' ? 'Audio' : 'File'
    return c.files > 1 ? `${kind} · file ${c.file} of ${c.files}` : kind
  }

  // What yt-dlp is doing with the current video, in words.
  const phase = c => {
    if (!c) return { icon: 'bi-hourglass', text: 'Starting yt-dlp…' }
    switch (c.phase) {
      case 'sleeping': {
        const left = c.sleepUntil ? Math.max(0, Math.ceil((Date.parse(c.sleepUntil) - now.value) / 1000)) : 0
        const next = c.files > 1 ? ` file ${Math.min(c.file + 1, c.files)} of ${c.files}` : ' the download'
        return {
          icon: 'bi-pause-circle',
          text: `Pause before${next}: ${left} s`,
          title: 'yt-dlp waits between files (--sleep-interval in yt-dlp.conf)'
        }
      }
      case 'downloading': {
        const bytes = c.total ? ` · ${formatBytes(c.downloaded)} / ${formatBytes(c.total)} · ${Math.floor(percent(c))}%` : ''
        return { icon: 'bi-download', text: fileLabel(c) + bytes }
      }
      case 'processing':
        return { icon: 'bi-gear', text: STEPS[c.step] || c.step || 'Processing' }
      default:
        return { icon: 'bi-search', text: c.items > 1 ? `Preparing item ${c.item} of ${c.items}…` : 'Preparing…' }
    }
  }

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

  // Why a video was skipped (the Go side's Skip* reasons): the short group for the count, the long form for the tooltip.
  const SKIP_GROUPS = {
    unavailable: 'private/deleted',
    private: 'private/deleted',
    removed: 'private/deleted',
    upcoming: 'not started',
    'members-only': 'members-only'
  }
  const SKIP_REASONS = {
    unavailable: 'Private or deleted',
    private: 'Private',
    removed: 'Deleted or removed',
    upcoming: 'Not started yet',
    'members-only': 'Members only'
  }

  const skippedLabel = job => {
    const groups = [...new Set((job.skippedVideos || []).map(v => SKIP_GROUPS[v.reason] || v.reason))]
    return `${job.skipped} skipped${groups.length ? ` (${groups.join(', ')})` : ''}`
  }

  const skippedTooltip = job => {
    const videos = job.skippedVideos || []
    const lines = videos.map(v => {
      const name = v.title && v.id ? `${v.title} [${v.id}]` : v.title || v.id
      return `${SKIP_REASONS[v.reason] || v.reason}: ${name}`
    })
    if (job.skipped > videos.length) lines.push(`…and ${job.skipped - videos.length} more`)
    return ['yt-dlp passed over videos nobody can download now:', ...lines].join('\n')
  }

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
            <div
              class="text-xs text-gray-400 truncate"
              :title="job.current?.title || ''">
              {{ job.done }} of {{ job.total }} downloaded
              <template v-if="job.current?.title || job.current?.id">· {{ job.current.title || job.current.id }}</template>
            </div>
            <div
              class="text-xs text-sky-300/90 truncate flex items-center gap-1.5 mt-0.5"
              :title="phase(job.current).title || phase(job.current).text">
              <i
                class="bi"
                :class="[phase(job.current).icon, { 'animate-spin': phase(job.current).icon === 'bi-gear' }]" />
              <span class="truncate">{{ phase(job.current).text }}</span>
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
            v-if="indeterminate(job.current)"
            class="bar-indeterminate h-full w-1/3 rounded bg-blue-500/70" />
          <div
            v-else
            class="h-full bg-blue-500 transition-[width] duration-300"
            :style="{ width: percent(job.current) + '%' }" />
        </div>
        <div
          v-if="job.skipped"
          class="mt-2 text-xs text-gray-500 flex items-center gap-1.5 w-fit max-w-full cursor-default"
          :title="skippedTooltip(job)">
          <i class="bi bi-skip-forward" />
          <span class="truncate">{{ skippedLabel(job) }}</span>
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
            v-if="job.skipped"
            class="text-xs text-gray-500 pl-7 flex items-center gap-1.5 w-fit max-w-full cursor-default"
            :title="skippedTooltip(job)">
            <i class="bi bi-skip-forward" />
            <span class="truncate">{{ skippedLabel(job) }}</span>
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

<style scoped>
  /* A block sliding across: something is going on, without a known end. */
  .bar-indeterminate {
    animation: slide 1.6s ease-in-out infinite;
  }

  @keyframes slide {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(300%);
    }
  }
</style>
