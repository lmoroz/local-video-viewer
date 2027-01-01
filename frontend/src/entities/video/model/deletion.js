import { onScopeDispose } from 'vue'
import { Events } from '@wailsio/runtime'
import { LibraryVideoDeleted } from '@bindings/events'

// The backend tells every window that a video file is gone (`library:video-deleted`), this one included: each page
// drops it from its lists then, whichever window deleted it.

// Windows compares paths without regard to letter case, and two windows may spell the library folder differently.
export const isSamePath = (a, b) => (a ?? '').toLowerCase() === (b ?? '').toLowerCase()

/**
 * Runs the handler after every deletion while the component lives (a kept-alive page also while it is out of view).
 * @param {(deleted: { path: string, folder: string }) => void} handler the video file and its playlist folder
 */
export const onVideoDeleted = handler => {
  onScopeDispose(Events.On(LibraryVideoDeleted, event => handler(event.data)))
}

// The playlist without the deleted file, its videos numbered anew, as a reload would do.
export const withoutVideo = (videos, path) => videos.filter(v => !isSamePath(v.path, path)).map((v, i) => ({ ...v, originalIndex: i }))
