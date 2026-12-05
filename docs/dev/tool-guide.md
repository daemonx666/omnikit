# Writing a tool · 工具开发规范

Every tool is one folder. The app finds it automatically; there is no central list to edit.

## Folder layout

```
frontend/src/tools/impl/<tool id>/      e.g. impl/dev.base64/
  index.vue        the page (required)
  messages.ts      zh-CN and en strings (required, tested for matching keys and placeholders)
  <logic>.ts       pure functions: parsing, converting, calculating
  <logic>.test.ts  vitest tests for the logic (required for anything non-trivial)
```

- The folder name must equal the tool id in `frontend/src/tools/manifests.ts`.
- Keep UI and logic apart: the `.vue` file wires inputs to pure functions; the pure functions are tested.
- Do not edit files outside your tool folder. If you need a shared change (a new helper, a CSS class, a new dependency), describe it instead of making it.

## Page structure

`ToolView` renders your `index.vue` below the header, inside a flex column. Your root element should be one of:

- `<TextPanes>` from `../../toolkit/TextPanes.vue` for input → output text tools (archetype A). It provides input/output panes, Sample, Clear, Copy, "move output to input", an options slot and a status line.
- `<div class="calc">` with two `.pane` children for calculators (archetype D): a 280px form on the left, results on the right.
- `<div class="tool-page">` for everything else; add `scroll` if the page should scroll as a whole.

Design for a **1280×720 window** first: the tool area is about 1040×630 px. Nothing may overflow horizontally; long content scrolls inside a pane. Check light and dark themes: use only the CSS variables (`--panel`, `--line`, `--text`, `--muted`, `--soft`, `--accent`, `--accent-soft`, `--ok`, `--danger`, `--mono`) and never hard-coded colors for UI chrome.

Shared CSS classes (in `src/styles/base.css`): `pane`, `pane-head`, `spacer`, `btn`, `btn primary`, `icon-btn`, `seg` (segmented buttons, `.on` = selected), `opts-row`, `field` (label above control), `check` (checkbox + label), `stats` + `stat` (big result numbers: `<div class="stat"><small>label</small><b>value</b></div>`), `table.data` (with `th.num`/`td.num` for numbers), `mono`, `muted`, `ok`, `danger`, `hint`.

## Helpers (`frontend/src/tools/toolkit/`)

| Helper | Use |
|---|---|
| `defineMessages` / `useToolI18n` (`i18n.ts`) | `const { t, locale } = useToolI18n(messages)`; `t("key", { n: 3 })` fills `{n}` |
| `usePersisted(toolId, key, initial)` (`persisted.ts`) | Remember options between visits. Never for secrets or large text |
| `CopyButton.vue` | `<CopyButton :text="value" />` |
| `copyText` / `readText` (`clipboard.ts`) | Native clipboard |
| `saveFile(name, data)` (`file.ts`) | Native Save As dialog; `data` may be a string, `Blob` or `Uint8Array`. Returns the path or `null` if cancelled |
| `pickTextFile(accept)` (`file.ts`) | Open a local text file into the tool |
| `secureLoad` / `secureSave` (`secure.ts`) | Encrypted storage for secrets (OS keychain-backed). Store one JSON document per tool, e.g. `"totp"` |
| `networkAllowed(toolId)` (`network.ts`) | Only for tools with `network: true`; when false, work offline and say so |
| `takePendingInput(toolId)` (`src/stores/handoff.ts`) | Text handed over by clipboard detection; use it as the initial input |

## Rules

1. **Local only.** No network calls unless the manifest says `network: true` and `networkAllowed()` is true. Never send user content anywhere.
2. **Both languages.** Every visible string comes from `messages.ts`. Number and date formatting follows `locale` (`toLocaleString(locale.value)`).
3. **No `eval` or `new Function`.** Write a parser instead (for example the calculator).
4. **Untrusted HTML** (Markdown preview) must go through DOMPurify before `v-html`.
5. **Heavy libraries load lazily** with `await import("...")` inside the tool (Prettier, OpenCC, zxcvbn, lucide-static, chart.js, lunar data) so app startup stays fast.
6. **Don't add npm packages.** These are installed and license-checked: `js-yaml`, `smol-toml`, `fast-xml-parser`, `papaparse`, `sql-formatter`, `prettier`, `diff`, `opencc-js`, `markdown-it`, `dompurify`, `culori`, `lucide-static`, `@zxcvbn-ts/core` + `language-common` + `language-en`, `otpauth`, `chinese-days`, `lunar-javascript`, `hash-wasm`, `chart.js`. Need something else? Say so in your report.
7. **Errors are shown, not thrown.** Bad input produces a readable message in the UI (in both languages where it is our message; library messages may stay in English).
8. **Correctness over features.** Don't silently change user data (the JSON formatter keeps big integers exactly). Test edge cases: empty input, huge input, invalid input, Unicode (Chinese, emoji).

## File tools (Go)

Tools that read or write local files run their work in Go. The WebView never reads big files itself.

### Go side

```
internal/tools/<area>/            imagetools, pdftools, filetools, officetools, devtools
  <area>.go      Deps, Service (methods the front end calls), Register(reg, deps)
  <tool>.go      one file per tool: a jobs.Tool and its pure logic
  <tool>_test.go tests with generated fixtures (t.TempDir()); never commit large binaries
```

- **Batch tools** (archetype B) register a `jobs.Tool` in `Register`: `Mode: jobs.Each` (one task per file) or `jobs.Combine` (all files → one result, e.g. merge). Set `Heavy: true` for jobs that use a lot of memory or CPU (one at a time).
- A processor gets `*jobs.Task`: `Input` / `Inputs`, `Decode(&opts)` for the options JSON, `Out` for output paths, `Progress(0..1)`.
- **Output paths:** always `t.Out.For(input, "-suffix", ".ext")` or `t.Out.Named(input, "name.ext")`, then `outpath.Write(path, data)` or `f, _ := outpath.Create(path)` … `f.Commit()` / `f.Abort()`. This never overwrites (adds " (2)") and never leaves half-written files. Never write next to the input any other way, and never modify or delete the input unless the tool's whole point is that (rename, trash), and then only after a preview the user confirmed.
- Return `jobs.Result{Outputs: [...], Note: "1920×1080", Data: anyJSON}`. `Note` must be language-neutral (numbers, units, formats). Errors are returned, not panicked; a panic is caught and reported as "internal error".
- Check `ctx.Err()` in loops so Cancel works.
- **Editor tools** (archetype E) and anything interactive add exported methods on the area's `Service` (bound by Wails). Keep them small and stateless where possible; for state (an open PDF, a running server) keep it in the Service with a mutex and an explicit Close method.
- Images: decode with `imageio.Decode(path)` so every format (HEIC, AVIF…) works everywhere.
- OS helpers: `platform.Reveal`, `platform.Open`, `platform.Trash` (never delete permanently).
- After changing exported Go methods or types, regenerate bindings **without** `-clean` (other people may be generating at the same time): `wails3 generate bindings -ts -i` from the repo root.
- Don't run `go mod tidy` and don't add modules: the allowed ones are already in `go.mod` (see `internal/tools/deps.go`). Need another? Say so in your report.

### Front-end side

- `<FileBatch>` (`toolkit/FileBatch.vue`) is the whole archetype-B page: drop zone, file list, options panel (slot `#options`), output folder, Start / Cancel / Retry, Reveal in Finder. Props: `tool-id`, `exts`, `mode` (`each` / `combine`), `options` (sent to Go), `thumbs`, `show-saving`, `reorder`, `min-files`, `max-files`, `folders`, `can-start`, `start-label`, `drop-hint`, `no-output`. Slot `#row="{ item }"` shows extra detail under a row (wrap it in `<div class="fb-detail">`). Events: `files`, `update`, `finished`. The reference is `impl/file.checksum/`.
- `toolkit/files.ts`: `pickFiles`, `pickFolder`, `pickSavePath`, `expandPaths`, `thumbnail`, `reveal`, `openPath`, `readFileBytes`, `trashFiles`, `onFilesDropped`, `formatBytes`, `baseName`.
- `toolkit/jobs.ts`: `startJob` / `cancelJob` / `retryJob` for custom layouts.
- File processing only works in the desktop app. In a plain browser (`pnpm dev`) `isInApp()` is false: pages must still render (FileBatch shows picked file names and a notice) and must not throw.

## Media, models and system APIs

- **FFmpeg** (`internal/media`): `deps.FF.Run(ctx, args, media.RunOptions{Duration, OnProgress})` runs ffmpeg with progress and kills it on cancel; errors carry ffmpeg's stderr. `deps.FF.Probe(ctx, path)` reads streams and duration (no ffprobe needed). `deps.FF.Info(ctx)` lists encoders / devices; pick encoders with `info.PickEncoder(media.H264Encoders...)` (hardware first; never assume `libx264`, the shipped build is LGPL and has no x264/x265). Missing FFmpeg returns `media.ErrNoFFmpeg` ("FFMPEG_NOT_FOUND"). Other programs: `deps.FF.Loc.Find("whisper-cli")`.
- Write ffmpeg output to a temp path from `outpath.Create(...)`'s folder or to `t.Out.For(...)` + `.part` name, then rename; on error or cancel remove it. Simplest: let ffmpeg write to `f.Name()` of `outpath.Create(path)` with `-f <format>` (the temp name has no extension), then `f.Commit()`.
- **Models** (`internal/models`): declare files with `models.Register(models.Model{...})` in your `Register` (URL, SHA-256, size, license, tools). Use `deps.Models.Path(id)`; the front end uses `<ModelPicker group tool-id v-model>` to download (shows size + license, needs network permission for the tool).
- **Local files in the WebView**: `localUrl(path)` (front end) or `deps.Local.URL(path)` gives a `/_local/<token>/name` URL for `<video>`, `<audio>`, `<img>` or `fetch` (Range supported).
- **Front end**: `toolkit/media.ts` (`ffmpegInfo`, `probeMedia`, `localUrl`, `listModels`, `formatDuration`…), `<NeedProgram name="ffmpeg">` shows install help when a program is missing.
- **System APIs** (macOS Objective-C via cgo, Windows via syscall/PowerShell) go in `*_darwin.go` / `*_windows.go` files with a `*_other.go` stub returning a clear "not supported" error.

## Desktop integration (global shortcuts, tray, floating windows)

`internal/desktop` connects OmniKit to the operating system. Tool packages get a `*desktop.Desktop` in their `Deps`:

- `Handle(desktop.Action{ID, Label, Run})` registers something a global shortcut or the menu bar / tray menu can trigger. The IDs that can have a shortcut are `settings.ShortcutActions` (`palette`, `screenshot`, `color-picker`, `clipboard-history`); the user sets them in Settings → Shortcuts & background, and `Desktop` re-registers them after every settings save and reports failures (`shortcuts:status`).
- `Float(name, FloatOptions)` shows a frameless, always-on-top window that loads `/#/float/<name>`, i.e. `frontend/src/float/<name>.vue` (found automatically). It is created once and hidden, not closed. Pages use `onFloatShow`, `floatData` and `hideFloat` from `toolkit/desktop.ts`. Float pages must not change settings.
- `ShowMain(route, handoff)` brings the main window forward and opens a route, optionally handing text to a tool (`showMain` in the front end).
- `Subscribe(fn)` is called with the settings after every save, e.g. to start or stop background work.
- Closing the main window hides it while `KeepRunning` is on (the default); the tray menu has Quit. Every window keeps a copy of the settings and receives `settings:changed` after any save.

## AI tools

The AI gateway is `internal/ai`. Providers live in settings (`aiProviders`, protocol `openai` / `anthropic` / `gemini`); API keys are kept in the secure store as `ai-key-<provider id>` and never reach the front end or the settings file.

- Go: `Gateway.Stream(ctx, req, onDelta)`, `Complete`, `Embed`, `ListModels`. Set `Request.ToolID` so the tool's model override applies. Errors carry codes (`AI_NO_PROVIDER`, `AI_NO_KEY`, `AI_AUTH`, `AI_RATE_LIMIT`, `AI_NETWORK`, …); use `ai.CodeOf(err)`.
- Front end (`toolkit/ai.ts`): `useAiRun()` (stream into a ref, stop, regenerate), `streamAI` / `completeAI`, `userMessage(text, images)`, `aiConfigured`, `aiErrorText`. Components: `AiModelPicker` (per-tool model), `AiOutput` (sanitized markdown, remote images blocked, stop / regenerate / copy), `AiSetup` (shown when no provider is set up).
- Text from documents: `internal/textextract.File(ctx, path)`.
- Send nothing until the user acts, and show what will be sent.

## Checks

```sh
cd frontend
pnpm exec vitest run src/tools/impl/<tool id>   # your tests
pnpm exec vitest run src/tools/impl.test.ts     # messages match in both languages
pnpm typecheck                                  # vue-tsc for the whole project
cd .. && go test ./internal/tools/<area>/ && go vet ./internal/...
```

The reference implementation is `impl/dev.json-format/`.
