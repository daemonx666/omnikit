export const EXPORT_CSS = `
:root { color-scheme: light dark; }
body { max-width: 780px; margin: 40px auto; padding: 0 20px; font: 16px/1.75 -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif; color: #24292f; background: #fff; word-wrap: break-word; }
h1, h2, h3, h4, h5, h6 { line-height: 1.3; margin: 1.6em 0 0.6em; font-weight: 600; }
h1 { font-size: 2em; padding-bottom: .3em; border-bottom: 1px solid #d0d7de; }
h2 { font-size: 1.5em; padding-bottom: .3em; border-bottom: 1px solid #d0d7de; }
h3 { font-size: 1.25em; }
p, ul, ol, blockquote, table, pre { margin: 0 0 1em; }
a { color: #0969da; }
img { max-width: 100%; }
blockquote { margin-left: 0; padding: 0 1em; color: #57606a; border-left: 4px solid #d0d7de; }
code { font: 0.9em ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; background: #eff1f3; padding: .15em .4em; border-radius: 4px; }
pre { background: #f6f8fa; padding: 14px 16px; border-radius: 8px; overflow: auto; line-height: 1.5; }
pre code { background: none; padding: 0; }
table { border-collapse: collapse; display: block; overflow: auto; }
th, td { border: 1px solid #d0d7de; padding: 6px 13px; }
th { background: #f6f8fa; }
hr { border: 0; border-top: 1px solid #d0d7de; margin: 1.5em 0; }
ul.task-list { list-style: none; padding-left: 1.2em; }
@media (prefers-color-scheme: dark) {
  body { color: #e6edf3; background: #0d1117; }
  h1, h2, hr, th, td { border-color: #30363d; }
  a { color: #58a6ff; }
  blockquote { color: #8b949e; border-color: #30363d; }
  code { background: #262c36; }
  pre, th { background: #161b22; }
}
`;

export function escapeHtml(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** First level-1 heading of the Markdown, or the fallback. */
export function titleFromMarkdown(src: string, fallback: string): string {
  const m = /^[ ]{0,3}#[ \t]+(.+?)[ \t]*#*[ \t]*$/m.exec(src.replace(/^(```|~~~)[\s\S]*?^\1/gm, ""));
  return m ? m[1].replace(/[*_`[\]]/g, "").trim() || fallback : fallback;
}

export function standaloneHtml(opts: { title: string; body: string; lang: string }): string {
  return `<!DOCTYPE html>
<html lang="${escapeHtml(opts.lang)}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHtml(opts.title)}</title>
<style>${EXPORT_CSS}</style>
</head>
<body>
${opts.body}
</body>
</html>
`;
}

export function baseName(fileName: string, fallback: string): string {
  const n = fileName.replace(/\.[^.\\/]+$/, "").replace(/[\\/:*?"<>|]/g, "_").trim();
  return n || fallback;
}
