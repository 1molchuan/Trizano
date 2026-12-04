# Contributing to Trizano

Thank you for contributing to Trizano. The full contributor guide—covering issue reporting, local build and test commands, Protobuf contract changes, engineering principles, and bilingual documentation conventions—lives on the Wiki:

- **[Contributing Guide (English)](https://github.com/1molchuan/Trizano/wiki/Contributing)** (source: [`docs/wiki/Contributing.md`](docs/wiki/Contributing.md))
- **[参与贡献（简体中文）](https://github.com/1molchuan/Trizano/wiki/Contributing-zh)** (source: [`docs/wiki/Contributing-zh.md`](docs/wiki/Contributing-zh.md))

## Quick Summary

- **Build & test locally**: Run `pnpm install`, `make test`, and `make dev` + `make dev-web` (see [Development Guide](https://github.com/1molchuan/Trizano/wiki/Development) for full toolchain requirements and Web/Desktop/Android test commands).
- **API contracts**: Edit `.proto` files under `proto/` only, run `make gen`, and commit the regenerated files in `server/gen/` and `packages/proto-ts/src/gen/`.
- **Commits & docs**: Use English [Conventional Commits](https://www.conventionalcommits.org/), write code comments in English, and keep bilingual docs (`README.md` / `README.zh-CN.md` and `docs/wiki/`) in sync.
- **License**: Contributions are licensed under **AGPL-3.0** (inbound = outbound; no CLA required). See [`LICENSE`](LICENSE).
- **Security**: Do not report security vulnerabilities in public issues—see [`SECURITY.md`](SECURITY.md).
