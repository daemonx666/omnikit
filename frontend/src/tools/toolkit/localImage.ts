import { baseName, readFileBytes } from "./files";

export type LocalImageSource = File | string;
export async function readLocalImage(source: LocalImageSource, limit: number) {
  if (typeof source !== "string") {
    if (source.size > limit) throw Error("image_size");
    return { blob: source as Blob, name: source.name };
  }
  const bytes = await readFileBytes(source, limit);
  return { blob: new Blob([bytes as BlobPart]), name: baseName(source) };
}
export async function imageBase64(image: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(image);
  });
}
