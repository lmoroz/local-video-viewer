import { computed, toValue } from 'vue'
import { sortingOptions } from '@/entities/settings/model/useSettings'

export const PLAYLIST_SORT_OPTIONS = [
  // Short labels: the control also fits the narrow playlist card at 1024 px and the sidebar header.
  { value: 'default', label: 'Playlist order' },
  { value: 'date_desc', label: 'Newest first' },
  { value: 'date_asc', label: 'Oldest first' },
  { value: 'title_asc', label: 'Title A–Z' },
  { value: 'title_desc', label: 'Title Z–A' }
]

// The sort order of one playlist, stored per playlist ID in `sortingOptions`.
// Every page that shows the playlist reads and writes the same value, so a change is live everywhere.
export const usePlaylistSort = playlistId =>
  computed({
    get: () => sortingOptions.value[toValue(playlistId)] || 'default',
    set: value => {
      const id = toValue(playlistId)
      if (id) sortingOptions.value[id] = value
    }
  })
