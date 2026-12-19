import api from '@/shared/api'

// /api/file serves only files inside the libraries scanned in this session (internal/api), so the thumbnail of a
// favorite from a library not opened since the start gets 404. Asking the API about one playlist of that library
// registers it: GET /api/playlist/{id}?dir= takes 10–21 ms (measured in #54), a scan of all playlists up to 0.5 s.

const registered = new Map() // lower-cased library folder -> Promise<boolean>

const register = async (dir, playlistIds) => {
  for (const id of playlistIds) {
    try {
      await api.getPlaylistDetails(id, dir)
      return true
    } catch (err) {
      // A playlist that is gone: another one of the library may still be there. Anything else (the folder is gone,
      // the drive is unplugged) holds for all of them.
      if (err.response?.data?.error !== 'Playlist not found') return false
    }
  }
  return false
}

// Resolves to true once files inside `dir` can be served. A failure is not kept: the folder may come back later.
export const ensureLibraryAccess = (dir, playlistIds) => {
  const key = dir.toLowerCase()
  if (!registered.has(key)) {
    const request = register(dir, playlistIds).then(ok => {
      if (!ok) registered.delete(key)
      return ok
    })
    registered.set(key, request)
  }
  return registered.get(key)
}
