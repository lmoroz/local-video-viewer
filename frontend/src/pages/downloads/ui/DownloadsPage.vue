<script setup>
  import { onMounted } from 'vue'
  import { startDownloads, ytDlpError } from '@/entities/downloads/model/useDownloads'
  import { settings } from '@/entities/settings/model/useSettings'

  onMounted(startDownloads)
</script>

<template>
  <div class="min-h-screen">
    <StickyHeader
      :to="{ name: 'Home' }"
      page-title="Downloads"
      page-descr="yt-dlp playlists kept up to date"
      :dir="settings.lastPath" />

    <div
      v-if="ytDlpError"
      class="max-w-7xl mx-auto px-8 mb-6">
      <div class="rounded-xl border border-amber-500/40 bg-amber-950/60 px-5 py-3 text-amber-200 text-sm flex items-start gap-3">
        <i class="bi bi-exclamation-triangle text-lg leading-5" />
        <div>
          <div class="font-medium">yt-dlp cannot run: {{ ytDlpError }}</div>
          <div class="text-amber-300/80">Checks and downloads wait until its path is set in the settings below.</div>
        </div>
      </div>
    </div>

    <div class="max-w-7xl mx-auto px-8 pb-8 grid grid-cols-1 xl:grid-cols-3 gap-6">
      <div class="xl:col-span-2 flex flex-col gap-6 min-w-0">
        <DownloadQueue />
        <SubscriptionList />
      </div>
      <div class="flex flex-col gap-6">
        <AddSubscription />
        <DownloadSettings />
      </div>
    </div>
  </div>
</template>
