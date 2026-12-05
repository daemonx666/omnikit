# Contributing to OmniKit · 参与贡献

Thanks for helping! This guide is short on purpose. 感谢参与！本指南刻意写得很短。

## Ways to help · 参与方式

- **Report a bug** with the Bug report issue template. 用 Bug report 模板提交问题。
- **Request a tool** with the Tool request template. Check the [tool catalog](docs/tool-catalog.md) first. 用 Tool request 模板提新工具，先查一下[工具清单](docs/tool-catalog.md)。
- **Translate.** Language packs live in `frontend/src/i18n/locales/`. 翻译语言包。
- **Write code.** Pick an issue labelled `good first issue` or `help wanted`. 认领标有 `good first issue` 或 `help wanted` 的 Issue。

## Ground rules · 基本原则

1. **Local-first.** A tool must work offline. If it needs public data (exchange rates, Whois), mark it `network` in its manifest and make it possible to turn off. Never upload user files. 工具必须能离线工作；需要联网的要在 manifest 中标注并允许关闭，绝不上传用户文件。
2. **AI tools stay in the AI category.** If a job can be done without a language model, build the non-AI version in its normal category. 能不用大模型完成的功能，放在对应分类里用本地方式实现。
3. **Both languages.** Every user-facing string needs `zh-CN` and `en` entries. CI fails on missing keys. 所有界面文案都要有中英文，缺 key 时 CI 会失败。
4. **License-compatible dependencies only.** Follow [docs/licensing.md](docs/licensing.md). No GPL, AGPL or non-commercial components. 依赖必须符合许可证规则，不引入 GPL、AGPL 或禁止商用的组件。
5. **No telemetry.** OmniKit does not phone home. 不收集任何使用数据。

## Development · 开发

Requirements: Go 1.26+, Node.js 20+, pnpm, Wails v3 CLI.

```sh
wails3 dev        # run the app with hot reload
go test ./...     # Go tests
pnpm -C frontend test
```

## Pull requests

- One tool or one fix per pull request. 每个 PR 只做一个工具或一个修复。
- Add tests for the tool's core logic (the part that transforms input to output). 为工具的核心转换逻辑写测试。
- Check the UI at a 1280×720 window in both light and dark themes, and in both languages. 在 1280×720 窗口下检查浅色、深色主题和中英文界面。
- Use [Conventional Commits](https://www.conventionalcommits.org/) for commit messages, for example `feat(image): add HEIC to JPG`. 提交信息使用 Conventional Commits 格式。

By contributing, you agree that your contribution is licensed under the MIT License. 提交贡献即表示你同意以 MIT 许可证授权你的贡献。
