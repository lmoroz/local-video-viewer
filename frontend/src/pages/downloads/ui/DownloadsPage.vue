<script setup>
  import { onMounted } from 'vue'
  import { startDownloads } from '@/entities/downloads/model/useDownloads'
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
