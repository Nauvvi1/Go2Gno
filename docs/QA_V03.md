# QA v0.3.0 — GnoVM feedback and generics

## Reference run (reported by the project tester)

Gno v1.8.1 executed the manually adjusted v0.2.0 strcase migration in a realm at `gno.land/r/demo/strcase`. Twelve top-level tests and six subtests passed (`ok . 1.78s`). The concurrency test was intentionally excluded. The initial validation failures were package-name mismatch, missing `testing.TB`, read-only LICENSE and global package mutation after initialization.

## Automated v0.3.0 regression

The earlier user-exported strcase ZIP contained seven source-shaped Gno files with zero transformations at v0.1. Those files were restored as `.go` input for this controlled replay; the later corpus supplied the module and license metadata. This is not a fresh pinned upstream download. The converter automatically generated the realm path `gno.land/r/demo/iancoleman_strcase_7981031b/strcase`, adapted `sync.Map` and 12 `testing.TB` references, and preserved the excluded concurrency test. Result: 13 transformations, 8 warnings, 0 conversion errors. The generated Gno-shaped code, copied to `.go` files solely for a Go behavioral check, passed 18 tests/subtests. No manual edit to the generated functions or tests was made. This is not a new GnoVM pass.

The `examples/structured` fixture migrated three type combinations of `Pair[K,V]`, three constructors, value and pointer receiver methods, and an Errorf-only test helper. The converter regression checks the generated Go-shaped behavior. Exported generic APIs become finite concrete APIs; this is reported, not silently presented as full Go compatibility.

## Outstanding validation

This environment has Go and Node.js but no Docker or Gno toolchain. The Docker execution path has been updated and a fake local toolchain regression verifies writable scratch and verbose log parsing; it does not prove actual container behavior. Run the exact commands in README on the Mac/VPS for fresh official Gno validation. No new on-chain deployment, fresh network import, complete 15-repository benchmark, browser interaction or production load test is claimed. Remote dependencies remain offline-only (supplied nested modules); arbitrary generics and full realm/access-control migration are not implemented.
