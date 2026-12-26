# Releasing · 发布流程

Releases are built by [`.github/workflows/release.yml`](../../.github/workflows/release.yml) when a tag `vX.Y.Z` is pushed. The workflow ends with a **draft** GitHub release; a maintainer checks it and publishes it.

发布由推送 `vX.Y.Z` 标签触发，工作流最后创建一个**草稿** Release，维护者检查后手动发布。

## Steps · 步骤

1. Set the version everywhere it is stored (package.json, Info.plist, Windows info.json and manifest, build/config.yml):

   ```sh
   scripts/release/set-version.sh 0.2.0
   ```

2. Add a `## [0.2.0] - YYYY-MM-DD` section to [CHANGELOG.md](../../CHANGELOG.md). The release notes are that section plus download and first-run instructions (`scripts/release/release-notes.sh 0.2.0` prints them).
3. Update the version and date in the Install sections of [README.md](../../README.md) and [README.zh-CN.md](../../README.zh-CN.md) (the download links name the version).
4. Commit, then tag and push:

   ```sh
   git tag v0.2.0
   git push origin main v0.2.0
   ```

5. Wait for the **Release** workflow. Download the packages from the draft release, try them on a Mac and a Windows PC, then publish the draft. Versions `0.x` are marked as pre-releases.

To build the packages without releasing, run the workflow by hand (Actions → Release → Run workflow); the packages are kept as workflow artifacts for 14 days.

不发布、只想构建安装包时，可以在 Actions 页手动运行 Release 工作流，安装包会作为构建产物保留 14 天。

## What the workflow builds · 产物

| File | Built on | Notes |
|---|---|---|
| `OmniKit-X.Y.Z-macos-arm64.dmg` | macOS | Native Apple silicon app, FFmpeg and whisper-cli. No Intel slices. |
| `OmniKit-X.Y.Z-macos-universal.dmg` | macOS | Universal app (Apple silicon + Intel), FFmpeg and whisper-cli in `Contents/Resources/bin` |
| `OmniKit-X.Y.Z-windows-x64-setup.exe` | Linux (NSIS) | Per-user installer, no administrator rights; installs WebView2 if missing |
| `OmniKit-X.Y.Z-windows-x64.zip` | Linux | Runs without installing |
| `source-*.tar.gz` | | Source code of FFmpeg, the libraries built into it, and whisper.cpp (LGPL requires offering it next to the binaries) |
| `SHA256SUMS.txt` | | Checksums of everything above |

On Apple silicon, inspect Intel support with `lipo` and run only native binaries. Forcing Intel execution, even with `--help`, can trigger a Rosetta warning.

The Windows packages are built on Linux (the app needs no cgo on Windows) and then checked on a Windows runner: FFmpeg and whisper-cli start, the app stays running, and the silent install puts every file in place.

## Bundled programs · 内置程序

FFmpeg and whisper-cli are built by `scripts/release/build-ffmpeg.sh` and `build-whisper.sh` from the versions pinned in [`scripts/release/versions.env`](../../scripts/release/versions.env) (each download is checked against its SHA-256). CI caches the results until a file in `scripts/release` changes.

- FFmpeg is configured as LGPL only; the script stops if `config.h` enables GPL, non-free or version 3 code, and checks that the executable links only system libraries.
- To update a program, change its version, URL and hash in `versions.env`, and the table in [docs/licensing.md](../licensing.md).

You can build them locally too (macOS needs `cmake`, and `nasm` for the Intel build; the Windows build needs Linux with `mingw-w64` and `nasm`):

```sh
scripts/release/build-ffmpeg.sh darwin-arm64 dist/tools/darwin-arm64
scripts/release/build-whisper.sh darwin-arm64 dist/tools/darwin-arm64
```

## Code signing · 签名

- **Windows:** not signed (no certificate). SmartScreen warns on first run; the release notes explain "More info → Run anyway".
- **macOS:** ad-hoc signed by default, so users click "Open Anyway" in System Settings once. If the repository has these secrets, the workflow signs with a Developer ID, uses the hardened runtime and notarizes the .dmg instead:

  | Secret | Value |
  |---|---|
  | `MACOS_CERT_P12_BASE64` | Developer ID Application certificate and key, `.p12`, base64 |
  | `MACOS_CERT_PASSWORD` | Password of the `.p12` |
  | `MACOS_SIGN_IDENTITY` | e.g. `Developer ID Application: Name (TEAMID)` |
  | `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` | Apple account, team ID and an app-specific password for `notarytool` |

  Entitlements are in [`build/darwin/entitlements.plist`](../../build/darwin/entitlements.plist) (camera, microphone, JIT for the WebAssembly engines).
