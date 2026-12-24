import encode from '@jsquash/webp/encode.js'
import { encodeBytes, localArtwork } from './dndbeyond'

export async function compressArtwork(source: string): Promise<string> {
  const image = new Image()
  image.src = source
  await image.decode()
  const canvas = document.createElement('canvas')
  canvas.width = image.naturalWidth
  canvas.height = image.naturalHeight
  const context = canvas.getContext('2d')
  if (!context) throw new Error('Canvas unavailable')
  context.drawImage(image, 0, 0)
  const pixels = context.getImageData(0, 0, canvas.width, canvas.height)
  const bytes = await encode(pixels, { quality: 82, alpha_quality: 100 })
  const data = 'data:image/webp;base64,' + encodeBytes(new Uint8Array(bytes))
  return localArtwork(data) && data.length < source.length ? data : source
}
