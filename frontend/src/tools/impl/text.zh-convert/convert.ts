export type Kind = "s2t" | "t2s" | "jp";

export interface Variant {
  id: string;
  from: string;
  to: string;
  /** Message key for the label (see messages.ts). */
  label: string;
}

/** Converter presets, in terms of opencc-js locales ("t" = standard Traditional, "jp" = Japanese shinjitai). */
export const VARIANTS: Record<Kind, Variant[]> = {
  s2t: [
    { id: "t", from: "cn", to: "t", label: "v_s2t_t" },
    { id: "tw", from: "cn", to: "tw", label: "v_s2t_tw" },
    { id: "twp", from: "cn", to: "twp", label: "v_s2t_twp" },
    { id: "hk", from: "cn", to: "hk", label: "v_s2t_hk" },
  ],
  t2s: [
    { id: "t", from: "t", to: "cn", label: "v_t2s_t" },
    { id: "tw", from: "tw", to: "cn", label: "v_t2s_tw" },
    { id: "twp", from: "twp", to: "cn", label: "v_t2s_twp" },
    { id: "hk", from: "hk", to: "cn", label: "v_t2s_hk" },
  ],
  jp: [
    { id: "cn2jp", from: "cn", to: "jp", label: "v_jp_cn2jp" },
    { id: "t2jp", from: "t", to: "jp", label: "v_jp_t2jp" },
    { id: "jp2t", from: "jp", to: "t", label: "v_jp_jp2t" },
    { id: "jp2cn", from: "jp", to: "cn", label: "v_jp_jp2cn" },
  ],
};

export function findVariant(kind: Kind, id: string): Variant {
  const list = VARIANTS[kind];
  return list.find((v) => v.id === id) ?? list[0];
}

export type ConvertFn = (text: string) => string;

const converters = new Map<string, ConvertFn>();

/** Lazily load OpenCC (about 1 MB of dictionaries) the first time it is needed. */
export async function getConverter(v: Pick<Variant, "from" | "to">): Promise<ConvertFn> {
  const key = `${v.from}>${v.to}`;
  let fn = converters.get(key);
  if (!fn) {
    const { Converter } = await import("opencc-js");
    fn = Converter({ from: v.from, to: v.to });
    converters.set(key, fn);
  }
  return fn;
}

const BREAKS = /[\n。！？!?；;，,.\s]/;

/**
 * Split text into pieces of about `size` characters. Cuts prefer a newline or punctuation
 * (so phrase matching is not disturbed) and never split a surrogate pair. Joining the pieces gives the text back.
 */
export function splitChunks(text: string, size = 20000): string[] {
  const out: string[] = [];
  let pos = 0;
  while (pos < text.length) {
    let end = Math.min(text.length, pos + size);
    if (end < text.length) {
      // look back for a natural boundary within the last 5% of the window
      const lo = Math.max(pos + 1, end - Math.ceil(size / 20));
      let cut = -1;
      for (let i = end - 1; i >= lo; i--) {
        if (BREAKS.test(text[i])) {
          cut = i + 1;
          break;
        }
      }
      if (cut > 0) end = cut;
      else if (/[\udc00-\udfff]/.test(text[end]) && /[\ud800-\udbff]/.test(text[end - 1])) end--;
    }
    out.push(text.slice(pos, end));
    pos = end;
  }
  return out;
}

const yieldToUi = () => new Promise<void>((r) => setTimeout(r, 0));

/**
 * Convert in chunks, yielding to the event loop between chunks so the UI stays responsive.
 * Resolves to null if `cancelled()` became true.
 */
export async function convertChunked(
  text: string,
  convert: ConvertFn,
  opts: { size?: number; cancelled?: () => boolean; onProgress?: (done: number) => void; yieldFn?: () => Promise<void> } = {},
): Promise<string | null> {
  const chunks = splitChunks(text, opts.size);
  if (chunks.length <= 1) return convert(text);
  const parts: string[] = [];
  let done = 0;
  for (const c of chunks) {
    if (opts.cancelled?.()) return null;
    parts.push(convert(c));
    done += c.length;
    opts.onProgress?.(done / text.length);
    await (opts.yieldFn ?? yieldToUi)();
  }
  return opts.cancelled?.() ? null : parts.join("");
}
