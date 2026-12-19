<script setup>
  import { computed, ref } from 'vue'
  import { videoKey } from '@/entities/video/model/progress'
  import { favoriteKey, isStarred, setStarred, snapshotOf, startFavorites } from '@/entities/favorites/model/useFavorites'

  // Stars or unstars a video. On a card or a list row it lies over the link (a sibling: no button inside a link), in an
  // element with the class star-host. A middle click does nothing: it opens no window (shared/lib/useMuddleClickHandler)
  // and, outside a link, would otherwise start the browser's autoscroll, which swallows the next middle click.
  const props = defineProps({
    // A video of the API, with the page it opens (dir, playlistId) ...
    video: {
      type: Object,
      default: null
    },
    dir: {
      type: String,
      default: ''
    },
    playlistId: {
      type: String,
      default: ''
    },
    playlistTitle: {
      type: String,
      default: ''
    },
    // ... or the snapshot of a favorite (the Favorites page).
    snapshot: {
      type: Object,
      default: null
    },
    // overlay: a round button on a thumbnail; icon: a bare icon; pill: an icon with a label.
    variant: {
      type: String,
      default: 'icon'
    },
    // Hidden until its .star-host is hovered, unless the video is starred.
    reveal: {
      type: Boolean,
      default: false
    }
  })

  startFavorites()

  const key = computed(() =>
    props.snapshot
      ? favoriteKey(props.snapshot.dir, props.snapshot.playlistId, props.snapshot.videoId)
      : favoriteKey(props.dir, props.playlistId, videoKey(props.video))
  )
  const starred = computed(() => isStarred(key.value))
  // Distinct from the Favorites page's trash button ("Remove from favorites"), which also deletes the bookmarks.
  const label = computed(() => (starred.value ? 'Unstar' : 'Add to favorites'))
  const busy = ref(false)

  const toggle = async () => {
    if (busy.value) return
    busy.value = true
    try {
      const snapshot = props.snapshot ?? snapshotOf(props.video, { dir: props.dir, playlistId: props.playlistId, playlistTitle: props.playlistTitle })
      await setStarred(snapshot, !starred.value)
    } catch {
      // logged by the store
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <button
    type="button"
    class="star-toggle"
    :class="[`star-toggle--${variant}`, { 'is-starred': starred, 'star-toggle--reveal': reveal }]"
    :title="label"
    :aria-label="label"
    :aria-pressed="starred"
    @click.prevent.stop="toggle"
    @mousedown.middle.prevent
    @auxclick.prevent.stop>
    <i
      class="bi"
      :class="starred ? 'bi-star-fill' : 'bi-star'" />
    <span v-if="variant === 'pill'">{{ starred ? 'Favorite' : 'Add to favorites' }}</span>
  </button>
</template>

<style>
  .star-toggle {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    flex-shrink: 0;
    color: rgb(209 213 219);
    cursor: pointer;
    transition:
      opacity 0.15s,
      color 0.15s,
      background-color 0.15s;
  }

  .star-toggle:hover {
    color: white;
  }

  .star-toggle.is-starred {
    color: #fbbf24;
  }

  .star-toggle.is-starred:hover {
    color: #fcd34d;
  }

  .star-toggle--overlay {
    width: 2rem;
    height: 2rem;
    border-radius: 9999px;
    background: rgb(0 0 0 / 0.6);
    backdrop-filter: blur(12px);
    border: 1px solid rgb(255 255 255 / 0.1);
    font-size: 0.95rem;
  }

  .star-toggle--overlay:hover {
    background: rgb(0 0 0 / 0.85);
  }

  .star-toggle--icon {
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 0.5rem;
    font-size: 1.15rem;
  }

  .star-toggle--icon:hover {
    background: rgb(55 65 81 / 0.7);
  }

  .star-toggle--pill {
    padding: 0.375rem 0.875rem;
    border-radius: 9999px;
    background: rgb(31 41 55 / 0.8);
    border: 1px solid rgb(75 85 99 / 0.6);
    font-size: 0.875rem;
    white-space: nowrap;
  }

  .star-toggle--pill:hover {
    background: rgb(55 65 81 / 0.9);
  }

  /* Shown while its card or list row (.star-host) is hovered, or while it has keyboard focus. */
  .star-toggle--reveal:not(.is-starred) {
    opacity: 0;
  }

  .star-host:hover .star-toggle--reveal,
  .star-toggle--reveal:focus-visible {
    opacity: 1;
  }
</style>
