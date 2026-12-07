# Contributing to citeproc-go

Thanks for contributing to citeproc-go. Keep pull requests focused and keep implementation, tests, generated locale data, and documentation aligned.

## Development setup

citeproc-go requires the Go version declared in `go.mod` (`go 1.26.0`) and builds with `CGO_ENABLED=0` and zero external runtime dependencies (`golang.org/x/text` is used only in tests and examples for optional CLDR collation).

### Go version policy

Following the `golang.org/x` support policy, the `go` directive in `go.mod` targets the **oldest Go release still supported upstream** (currently Go 1.26, written `go 1.26.0` in `go.mod`, covering the two supported Go releases 1.26 and 1.27). CI tests against both supported minor series (`1.26.x` and `1.27.x`) as well as `stable`. The minimum `go` directive is bumped by one minor release only when a new Go major release ships and the previous oldest release reaches end of life.

```bash
git clone https://github.com/signalridge/citeproc-go.git
cd citeproc-go
make check
```

## Before opening a pull request

Run formatting, locale archive verification, static checks, and tests:

```bash
make check       # fmt-check, locales-check, CGO_ENABLED=0 vet, CGO_ENABLED=0 test
make staticcheck # staticcheck ./...
make test-race   # go test -race ./...
make test-csl    # official CSL test-suite regression check
```

## Commits and pull requests

Use [Conventional Commits](https://www.conventionalcommits.org/) for commits and pull request titles. CI runs an advisory check on PR titles; Release Please uses commits and PR titles on `main` to generate `CHANGELOG.md` entries and propose version bumps:

- `feat`
- `fix`
- `perf`
- `refactor`
- `deps`
- `security`
- `revert`
- `docs`
- `style`
- `chore`
- `test`
- `ci`
- `build`

Accepted forms are `<type>: <description>` and `<type>(<scope>): <description>`, for example `feat(api): add option` or `fix(csl): handle empty year`. Mark breaking changes with `!` (for example `feat!: redesign Processor options`) and include a `BREAKING CHANGE:` footer in the commit or PR body when details are needed.

## Release automation and Go module versioning

Release Please owns `CHANGELOG.md`, `.release-please-manifest.json`, the release pull request (`chore: release <version>`), and `v*` release tags. Do not hand-edit release versions or manually create/push release tags during ordinary work.

Because Go module consumers, `go.sum`, and module proxies treat published version tags as immutable:

- **Never move or delete a published tag.** Once a `v*` tag is pushed, leave it untouched.
- **Use `retract` in `go.mod` for bad versions.** If a published version has a critical flaw or was released by mistake, publish a subsequent patch release that adds a `retract` directive in `go.mod` (for example `retract v1.2.3 // broken release`) instead of moving or deleting the tag.
- **Major versions `v2+` require a `/v2` module path.** Per Go module major-version semantics, breaking public API changes after `v1.0.0` require incrementing the module path suffix in `go.mod` (`module github.com/signalridge/citeproc-go/v2`, `/v3`, etc.) and updating internal package imports accordingly.

Pull request CI runs `golang.org/x/exp/cmd/gorelease` against the latest release tag: incompatible API changes produce a warning while the module is on `v0.x` and fail CI once the major version is `>= 1`. Tag-triggered Release CI verifies `go vet ./...`, `go test ./...`, and clean-module `go list -m` / `go mod download` resolution at the published tag.

## License

Contributions are dual-licensed under `MIT OR Apache-2.0`. See [LICENSE-MIT](LICENSE-MIT), [LICENSE-APACHE](LICENSE-APACHE), and [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
