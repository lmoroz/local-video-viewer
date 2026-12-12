// One text form for a Windows folder path, however it was typed, pasted or picked in a dialog.
// Works on the text only: the folder does not have to exist.
export const normalizePath = raw => {
  // Explorer's "Copy as path" wraps the path in quotes.
  let path = (raw ?? '').trim().replace(/^"+|"+$/g, '').trim()
  if (!path) return ''

  path = path.replace(/\//g, '\\')
  const isUnc = path.startsWith('\\\\')
  path = path.replace(/\\{2,}/g, '\\')
  if (isUnc) path = '\\' + path

  path = path.replace(/^[a-z]:/, drive => drive.toUpperCase())
  // A drive root keeps its separator: "E:" alone is the current folder of that drive.
  if (/^[A-Z]:\\?$/.test(path)) return path.slice(0, 2) + '\\'

  return path.length > 1 ? path.replace(/\\$/, '') : path
}

// Normalizes a list of paths and keeps the first spelling of every folder.
// Windows compares paths without regard to letter case.
export const uniquePaths = paths => {
  const seen = new Set()
  const result = []
  for (const item of paths) {
    const path = normalizePath(item)
    const key = path.toLowerCase()
    if (!path || seen.has(key)) continue
    seen.add(key)
    result.push(path)
  }
  return result
}
