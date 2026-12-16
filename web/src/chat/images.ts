import type { ImageAttachment } from '../types'

// Claude sees no more detail than this (longest side); a phone photo is shrunk to it before upload.
const maxSide = 1568
// The server takes at most 5 MB per picture; staying well under it leaves room for base64.
const maxBytes = 3.5 * 1024 * 1024

export const maxImages = 4

export type PendingImage = ImageAttachment & { previewUrl: string }

function encode(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob> {
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('Could not read the picture'))), type, quality),
  )
}

function base64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '')
    reader.onerror = () => reject(new Error('Could not read the picture'))
    reader.readAsDataURL(blob)
  })
}

// prepareImage scales a picture down and re-encodes it: PNG stays PNG when small enough, the rest is JPEG.
export async function prepareImage(file: File): Promise<PendingImage> {
  const bitmap = await createImageBitmap(file)
  const scale = Math.min(1, maxSide / Math.max(bitmap.width, bitmap.height))
  const canvas = document.createElement('canvas')
  canvas.width = Math.round(bitmap.width * scale)
  canvas.height = Math.round(bitmap.height * scale)
  canvas.getContext('2d')?.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  let blob = file.type === 'image/png' ? await encode(canvas, 'image/png') : undefined
  if (!blob || blob.size > maxBytes) blob = await encode(canvas, 'image/jpeg', 0.85)
  return { mediaType: blob.type, data: await base64(blob), previewUrl: URL.createObjectURL(blob) }
}
