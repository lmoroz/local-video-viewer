<script setup>
  import { onMounted } from 'vue'
  import { startDownloads, ytDlpError } from '@/entities/downloads/model/useDownloads'
  import { settings } from '@/entities/settings/model/useSettings'

  onMounted(startDownloads)
</script>

<template>
  <div class="downloads-page min-h-screen">
    <StickyHeader
      :to="{ name: 'Home' }"
      page-title="Downloads"
      page-descr="yt-dlp playlists kept up to date"
      :dir="settings.lastPath" />

    <div
      v-if="ytDlpError"
      class="px-6 mb-6">
      <div class="rounded-xl border border-amber-500/40 bg-amber-950/60 px-5 py-3 text-amber-200 text-sm flex items-start gap-3">
        <i class="bi bi-exclamation-triangle text-lg leading-5" />
        <div>
          <div class="font-medium">yt-dlp cannot run: {{ ytDlpError }}</div>
          <div class="text-amber-300/80">Checks and downloads wait until its path is set in the settings.</div>
        </div>
      </div>
    </div>

    <!-- The table takes the whole width left of the sidebar; the sidebar stays in view and scrolls on its own. -->
    <div class="px-6 pb-6 flex items-start gap-6">
      <main class="flex-1 min-w-0">
        <SubscriptionList />
      </main>
      <aside class="sidebar w-[340px] shrink-0 sticky flex flex-col gap-6 overflow-y-auto">
        <DownloadQueue />
        <AddSubscription />
        <DownloadSettings />
      </aside>
    </div>
  </div>
</template>

<style scoped>
  /* The sticky page header (StickyHeader): HomeButton (h-15) + py-1 + border-b. The subscriptions toolbar and
     table header pin right below it. */
  .downloads-page {
    --page-header-height: calc(3.75rem + 0.5rem + 1px);
  }

  /* Below the sticky page header (its height + its mb-6 gap) and above the window bottom by the page's pb-6,
     so the end of the page does not push it up. */
  .sidebar {
    --sidebar-top: calc(var(--page-header-height) + 1.5rem);
    top: var(--sidebar-top);
    max-height: calc(100dvh - var(--title-bar-height) - var(--sidebar-top) - 1.5rem);
    scrollbar-width: thin;
    /* Room to scroll the last settings above the corner mini-player while it shows. */
    padding-bottom: var(--mini-player-reserve);
  }
</style>
