// Runs a segmentation model with onnxruntime-web (WASM) in the WebView. Loaded lazily; the Go job
// queue is not involved, so the page drives it (see OnnxQueue.vue).
import * as Vision from "../../../../bindings/github.com/daemonx666/omnikit/internal/tools/visiontools/service";
import { localUrl } from "../../toolkit/media";
import { MODEL_SPECS, alphaBounds, applyAlpha, bytesToBase64, fillFor, flattenOnColor, maskFromOutput, preprocess, refineAlpha } from "./logic";

type Ort = typeof import("onnxruntime-web");
type Session = import("onnxruntime-web").InferenceSession;

export interface BgOptions {
  background: string; // "transparent" or "#rrggbb"
  format: "png" | "jpg";
  crop: boolean;
}

let ortPromise: Promise<Ort> | null = null;
const sessions = new Map<string, Promise<Session>>();

async function loadOrt(): Promise<Ort> {
  ortPromise ??= (async () => {
    const ort = await import("onnxruntime-web/wasm"); // WASM-only build (no WebGPU/JSEP): keeps the bundle ~30 MB smaller
    // The .wasm file ships inside the app bundle (Vite emits it as a hashed asset); the JS glue is part of the default build.
    const wasm = (await import("onnxruntime-web/ort-wasm-simd-threaded.wasm?url")).default;
    ort.env.wasm.wasmPaths = { wasm };
    ort.env.logLevel = "error";
    return ort;
  })();
  return ortPromise;
}

/** Create (or reuse) the inference session for an installed model. */
export function getSession(modelId: string): Promise<Session> {
  let p = sessions.get(modelId);
  if (!p) {
    p = (async () => {
      const ort = await loadOrt();
      const path = await Vision.RemoveBgModelPath(modelId);
      const res = await fetch(await localUrl(path));
      if (!res.ok) throw new Error(`model: HTTP ${res.status}`);
      const bytes = new Uint8Array(await res.arrayBuffer());
      return ort.InferenceSession.create(bytes, { executionProviders: ["wasm"], graphOptimizationLevel: "all" });
    })();
    sessions.set(modelId, p);
    p.catch(() => sessions.delete(modelId));
  }
  return p;
}

export function dropSession(modelId: string) {
  const p = sessions.get(modelId);
  sessions.delete(modelId);
  void p?.then((s) => s.release()).catch(() => {});
}

function canvas(w: number, h: number): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const c = document.createElement("canvas");
  c.width = w;
  c.height = h;
  const ctx = c.getContext("2d", { willReadFrequently: true });
  if (!ctx) throw new Error("canvas is not available");
  return [c, ctx];
}

function toBytes(c: HTMLCanvasElement, type: string, quality?: number): Promise<Uint8Array> {
  return new Promise((resolve, reject) =>
    c.toBlob(
      (b) => (b ? b.arrayBuffer().then((x) => resolve(new Uint8Array(x)), reject) : reject(new Error("could not encode the image"))),
      type,
      quality,
    ),
  );
}

/** Cut the subject out of the image file. Returns encoded bytes (PNG or JPEG) and their size. */
export async function removeBackground(
  modelId: string,
  path: string,
  o: BgOptions,
  onStage?: (p: number) => void,
): Promise<{ bytes: Uint8Array; width: number; height: number }> {
  const spec = MODEL_SPECS[modelId];
  if (!spec) throw new Error(`unknown model ${modelId}`);
  const [ort, session] = await Promise.all([loadOrt(), getSession(modelId)]);
  onStage?.(0.1);

  const img = new Image();
  img.src = "data:image/png;base64," + (await Vision.ReadImagePNG(path, 3072));
  await img.decode();
  const W = img.naturalWidth;
  const H = img.naturalHeight;
  const [full, fctx] = canvas(W, H);
  fctx.drawImage(img, 0, 0);
  onStage?.(0.2);

  const S = spec.size;
  const [small, sctx] = canvas(S, S);
  sctx.imageSmoothingQuality = "high";
  sctx.drawImage(img, 0, 0, S, S);
  const input = preprocess(sctx.getImageData(0, 0, S, S).data, S, spec.mean, spec.std);
  const feeds = { [session.inputNames[0]]: new ort.Tensor("float32", input, [1, 3, S, S]) };
  const out = await session.run(feeds);
  onStage?.(0.8);
  const raw = out[session.outputNames[0]].data as Float32Array;
  const alphaSmall = maskFromOutput(raw, S * S);

  // Upscale the mask with the canvas's smooth resampling, then read its alpha back.
  const maskImg = sctx.createImageData(S, S);
  for (let i = 0; i < S * S; i++) maskImg.data[i * 4 + 3] = alphaSmall[i];
  sctx.putImageData(maskImg, 0, 0);
  const [, bctx] = canvas(W, H);
  bctx.imageSmoothingQuality = "high";
  bctx.drawImage(small, 0, 0, W, H);
  const bigData = bctx.getImageData(0, 0, W, H).data;
  const mask = new Uint8Array(W * H);
  for (let i = 0; i < mask.length; i++) mask[i] = bigData[i * 4 + 3];
  refineAlpha(mask);

  const pixels = fctx.getImageData(0, 0, W, H);
  applyAlpha(pixels.data, mask);
  const rect = o.crop ? alphaBounds(pixels.data, W, H) : null; // before flattening, while alpha still marks the subject
  const fill = fillFor(o.background, o.format);
  if (fill) flattenOnColor(pixels.data, fill);
  fctx.putImageData(pixels, 0, 0);
  let result = full;
  let rw = W;
  let rh = H;
  if (rect) {
    const [c2, x2] = canvas(rect.w, rect.h);
    x2.drawImage(full, rect.x, rect.y, rect.w, rect.h, 0, 0, rect.w, rect.h);
    result = c2;
    rw = rect.w;
    rh = rect.h;
  }
  const bytes = o.format === "jpg" ? await toBytes(result, "image/jpeg", 0.92) : await toBytes(result, "image/png");
  onStage?.(0.95);
  return { bytes, width: rw, height: rh };
}

/** Write the encoded result next to the input (or into the Settings folder) and return its path. */
export async function saveResult(input: string, bytes: Uint8Array, format: "png" | "jpg", folder: string): Promise<string> {
  return Vision.WriteOutput(input, "-nobg", format === "jpg" ? ".jpg" : ".png", bytesToBase64(bytes), folder);
}
