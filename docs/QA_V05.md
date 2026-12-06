# v0.5.0 QA — offline replay, not GnoVM certification

The replay uses the nine original source snapshots from the v0.4 QA archive. The slug/unidecode dependency was reconstructed from archived migrated files (unchanged apart from formatting) and module metadata. No fresh network fetch or Docker/GnoVM execution was available here. The exact upstream token fingerprints must still be confirmed by the live QA run.

| Project | v0.4 targeted errors | v0.5 targeted errors |
|---|---:|---:|
| strcase | 0 | 0 |
| xxhash | 0 | 0 |
| pretty | 0 (smoke only) | 0 (original subset) |
| slug | 9 | 0 |
| go-humanize | 7 | 7 |
| decimal | 9 | 9 |
| golang-set | 222 | 220 |
| btree | 2216 | 2121 |
| samber/lo | no report | 2759 (offline root profile, no dependency fetch) |

These are diagnostic counts, not compatibility percentages. Targeted modes explicitly exclude tests/packages and may omit unused generic APIs. See QA_V05_REPLAY.json for actual counts and exclusions. In Go-based behavioral runs, generated sources renamed to .go passed 18 strcase, 152 xxhash, 9 pretty original-subset and 39 slug tests/subtests, 218 total; slug's generated import was redirected to the local dependency for Go. GnoVM results for v0.5 are not yet known.

New checks: unidecode lookup parity on all 65536 BMP values; strict source fingerprint rejection; recursive generic specialization; synchronous iterator lowering; integer formatting; cmp including NaN; bounded streamed ZIP and checksum verification. Unsupported runtime features and arbitrary precision arithmetic are not replaced with dummy implementations.

Run `bash scripts/qa-v05.sh` on a machine with Go, network, Docker and Gno v1.8.1. It pins the same repository revisions, separates full and targeted profiles, saves original and dependency-bundled snapshots, and retains logs even on failure. Pretty smoke and original subset are separate. Lo offline and network profiles are separate. See summary.csv. Review all exclusions and realm state permissions before deployment.
