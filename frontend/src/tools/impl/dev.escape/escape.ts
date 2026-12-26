export const formats = ["json", "unicode", "html"] as const;
export type Format = (typeof formats)[number];
const entities: Record<string, string> = { "&": "amp", "<": "lt", ">": "gt", '"': "quot", "'": "apos", "\u00a0": "nbsp" };
const reverse = new Map(Object.entries(entities).map(([key, name]) => [name, key]));

export function convert(text: string, format: Format, decode: boolean): string {
  if (text.length > 500_000) throw Error("size");
  switch (format) {
    case "json": {
      if (!decode) return JSON.stringify(text);
      const value = JSON.parse(text.trim());
      if (typeof value !== "string") throw Error("invalid");
      return value;
    }
    case "unicode":
      // Use UTF-16 escapes so arbitrary pairs, backslashes and line endings round-trip.
      if (!decode) return text.replace(/[^\x20-\x7e]|\\/g, (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"));
      if (/\\u(?![a-f\d]{4})/i.test(text)) throw Error("invalid");
      return text.replace(/\\u([a-f\d]{4})/gi, (_, value: string) => String.fromCharCode(parseInt(value, 16)));
    case "html":
      if (!decode) return text.replace(/[&<>"'\u00a0]/g, (c) => "&" + entities[c] + ";");
      // Decode once without constructing a document or loading embedded resources.
      return text.replace(/&(amp|lt|gt|quot|apos|nbsp|#(?:[xX][a-fA-F\d]+|\d+));/g, (_, value: string) => {
        if (reverse.has(value)) return reverse.get(value)!;
        const hex = value[1].toLowerCase() === "x";
        const n = parseInt(value.slice(hex ? 2 : 1), hex ? 16 : 10);
        if (n > 0x10ffff || (n >= 0xd800 && n <= 0xdfff)) throw Error("invalid");
        return String.fromCodePoint(n);
      });
  }
}
