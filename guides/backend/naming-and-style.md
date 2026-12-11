# Naming and style

- `gofmt` clean (checked by `make fmt-check`); `go vet` clean.
- Packages: short, lower-case, no underscores, named after the directory; no `util`, `common`, `helpers`.
- Exported names carry a doc comment starting with the name; comments explain why.
- Interfaces are small and declared by the consumer (`domain` declares what `store` implements); accept interfaces, return structs.
- Receivers: one or two letters, consistent per type. Errors: `ErrX` for sentinels, `XError` for types.
- Files: lower-case with underscores for tests only (`patient_test.go`). SQL files are named after the module.
- Logging: structured, through `internal/platform/log`; no `fmt.Print*` outside `cmd/`.

Related: [architecture](architecture.md). Community depth: skills `golang-code-style`, `golang-naming`, `golang-lint`.
