<script setup>
  import { computed } from 'vue'
  import { useRouter } from 'vue-router'
  import { bookmarksCount, favorites, startFavorites } from '@/entities/favorites/model/useFavorites'

  const router = useRouter()

  startFavorites()

  const count = computed(() => favorites.value.length)

  const label = computed(() => {
    if (!count.value) return 'Favorites'
    const videos = `${count.value} video${count.value === 1 ? '' : 's'}`
    const bookmarks = bookmarksCount.value ? `, ${bookmarksCount.value} bookmark${bookmarksCount.value === 1 ? '' : 's'}` : ''
    return `Favorites: ${videos}${bookmarks}`
  })

  const open = () => router.push({ name: 'Favorites' })
</script>

<template>
  <button
    type="button"
    class="favorites-indicator"
    :class="{ filled: count > 0 }"
    :title="label"
    :aria-label="label"
    @click="open">
    <i
      class="bi"
      :class="count > 0 ? 'bi-star-fill' : 'bi-star'" />
    <span
      v-if="count > 0"
      class="badge">
      {{ count > 999 ? '999+' : count }}
    </span>
  </button>
</template>

<style scoped>
  .favorites-indicator {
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

  .favorites-indicator:hover {
    background-color: rgba(255, 255, 255, 0.1);
  }

  .favorites-indicator i {
    font-size: 14px;
  }

  .favorites-indicator.filled i {
    color: #fbbf24;
  }

  .badge {
    min-width: 18px;
    padding: 0 5px;
    border-radius: 9px;
    background: rgba(255, 255, 255, 0.16);
    color: white;
    font-size: 11px;
    line-height: 18px;
    font-family: 'Segoe UI', sans-serif;
  }
</style>
