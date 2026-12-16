export async function decodeFrame(source: HTMLVideoElement | ImageBitmap) {
  const width = source instanceof HTMLVideoElement ? source.videoWidth : source.width;
  const height = source instanceof HTMLVideoElement ? source.videoHeight : source.height;
  if (!width || !height) return null;
  const canvas = document.createElement("canvas");
  const scale = Math.min(1, 960 / Math.max(width, height));
  canvas.width = Math.max(1, Math.round(width * scale));
  canvas.height = Math.max(1, Math.round(height * scale));
  const context = canvas.getContext("2d");
  if (!context) return null;
  context.drawImage(source, 0, 0, canvas.width, canvas.height);
  const { data } = context.getImageData(0, 0, canvas.width, canvas.height);
  const { default: decode } = await import("jsqr");
  return decode(data, canvas.width, canvas.height)?.data ?? null;
}
export async function decodeImage(file: File) {
  if (!["image/png", "image/jpeg", "image/webp"].includes(file.type) || file.size > 16000000)
    return null;
  const image = await createImageBitmap(file);
  try {
    return await decodeFrame(image);
  } finally {
    image.close();
  }
}
