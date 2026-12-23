const SIDE = 256

/** The middle square of a picture, made small here so that a big photo, and
 * where it was taken, never leaves the computer. */
export async function squarePicture(file: File): Promise<Blob> {
  const img = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => {
    throw new PictureError()
  })
  const side = Math.min(img.width, img.height)
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = SIDE
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new PictureError()
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, (img.width - side) / 2, (img.height - side) / 2, side, side, 0, 0, SIDE, SIDE)
  img.close()
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new PictureError())), 'image/png'),
  )
}

export class PictureError extends Error {
  constructor() {
    super('This file can’t be read as a picture. Try a JPEG or PNG.')
  }
}
