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

// Resolves to true once files inside `dir` can be served. A failure is kept for the session as well: a library folder
// that is gone (a drive unplugged) would otherwise cost failed requests, logged as 404s, on every visit to Favorites.
export const ensureLibraryAccess = (dir, playlistIds) => {
  const key = dir.toLowerCase()
  if (!registered.has(key)) registered.set(key, register(dir, playlistIds))
  return registered.get(key)
}
