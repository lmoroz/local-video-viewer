<script setup>
  import { computed, onMounted } from 'vue'
  import { useRouter } from 'vue-router'
  import { checkingAll, checkingIds, queuedVideos, runningJobs, startDownloads, ytDlpError } from '@/entities/downloads/model/useDownloads'

  const router = useRouter()

  onMounted(startDownloads)

  const busy = computed(() => runningJobs.value.length > 0 || checkingIds.value.size > 0 || checkingAll.value)

  const label = computed(() => {
    const parts = []
    if (queuedVideos.value > 0) parts.push(`${queuedVideos.value} video${queuedVideos.value === 1 ? '' : 's'} to download`)
    if (checkingIds.value.size > 0 || checkingAll.value) parts.push('checking playlists')
    if (ytDlpError.value) parts.push(ytDlpError.value)
    return parts.length ? `Downloads: ${parts.join(', ')}` : 'Downloads'
  })

  const open = () => router.push({ name: 'Downloads' })
</script>

<template>
  <button
    type="button"
    class="downloads-indicator"
    :class="{ busy }"
    :title="label"
    :aria-label="label"
    @click="open">
    <i
      class="bi"
      :class="ytDlpError ? 'bi-cloud-slash warn' : 'bi-cloud-arrow-down'" />
    <span
      v-if="queuedVideos > 0"
      class="badge">
      {{ queuedVideos > 999 ? '999+' : queuedVideos }}
    </span>
  </button>
</template>

<style scoped>
  .downloads-indicator {
    position: relative;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 100%;
    padding: 0 12px;
    border: none;
    background: transparent;
    color: #ccc;
    cursor: pointer;
    transition: background-color 0.2s;
    --wails-draggable: no-drag;
  }

  .downloads-indicator:hover {
    background-color: rgba(255, 255, 255, 0.1);
  }

  .downloads-indicator i {
    font-size: 15px;
  }

  .downloads-indicator i.warn {
    color: #fbbf24;
  }

  .downloads-indicator.busy i {
    color: #60a5fa;
    animation: pulse 1.6s ease-in-out infinite;
  }

  .badge {
    min-width: 18px;
    padding: 0 5px;
    border-radius: 9px;
    background: #2563eb;
    color: white;
    font-size: 11px;
    line-height: 18px;
    font-family: 'Segoe UI', sans-serif;
  }

  @keyframes pulse {
    50% {
      opacity: 0.45;
    }
  }
</style>
