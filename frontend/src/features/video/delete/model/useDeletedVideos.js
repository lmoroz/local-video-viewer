import { shallowRef } from 'vue'
import { LibraryService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
import { onVideoDeleted } from '@/entities/video/model/deletion'

/** @typedef {import('@bindings/github.com/lmoroz/local-video-viewer/internal/downloads').DeletedVideo} DeletedVideo */

// The videos deleted in the app from a playlist: yt-dlp skips them (archive.txt) until they are allowed again.
export const useDeletedVideos = (dir, playlistId) => {
  /** @type {import('vue').ShallowRef<DeletedVideo[]>} */
  const deletedVideos = shallowRef([])

  const reload = async () => {
    try {
      deletedVideos.value = (await LibraryService.DeletedVideos(dir, playlistId)) ?? []
    } catch (err) {
      console.error('[deleted videos]', err)
    }
  }

  /** @param {DeletedVideo} video */
  const allowDownload = async video => {
    await LibraryService.AllowDownload(video)
    await reload()
  }

  onVideoDeleted(reload)
  reload()

  return { deletedVideos, allowDownload }
}
