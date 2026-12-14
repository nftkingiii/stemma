# Stemma

Which realms on gno.land were copied from which, and what each copy changed.

gnoweb's playground (v1.8) opens any deployed realm as an editable copy in one click, and a copy with one changed line looks exactly like the original. On mainnet, gnoweb now labels every third-party realm *"Community realm, deployed by its author. Read the code before you interact or send coins."* Stemma does the reading that matters before you send coins: it tells you whether a realm started as someone else's, and which lines it changed. A swapped fee address, a raised house edge and a new withdraw function are the changes it puts first.

A *stemma* is the family tree philologists draw to show which manuscript was copied from which.

## Live on gno.land mainnet

- Lineage realm: https://gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage
- Fingerprint package: https://gno.land/p/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/fingerprint
- Example record, a fork whose `collectionOwner` and `royaltyRecipient` were set to the new deployer's address: https://gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage:gno.land/r/g17cjym5e9hhws46lt6329pv2gtx2ay0503hgems/gems/stable

Four records so far (three forks and one exact copy), each checked with `stemma diff -net mainnet` before it was signed. To recheck a mainnet record, add `-net mainnet` to the command its page shows; the CLI reads Onyx by default.

A scan of all 753 mainnet packages (2026-12-11) found 70 likely parent links, 6 between different deploying addresses.

## Also on the Onyx testnet

- Lineage realm: https://onyx.testnets.gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage/v2
- Fingerprint package: https://onyx.testnets.gno.land/p/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/fingerprint
- Example record, a fork whose admin and fee treasury were moved to the forker's address: https://onyx.testnets.gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage/v2:gno.land/r/g1pq6pxhgxk2uw5shg5le6glfydpxcu74k0zh069/sinopia/core

`lineage/v2` replaced `lineage` (v1) to fix the import line in its own help text; deployed packages cannot be edited. The first records were observed by the deployer's key; independent readers are what turn a record into an agreed or disputed one.

## What is on chain

| Package | What it does |
|---|---|
| `p/.../stemma/fingerprint` | A canonical fingerprint (`sf1:` + SHA-256) of a package's source. Line endings, trailing spaces, the package name and the package's own path are normalized, so a renamed copy has the same fingerprint as its original and any real change gives a different one. |
| `r/.../stemma/lineage` | The family record. A realm can **declare** its parent; any account can **observe** an edge; gnoweb pages show the tree, the fingerprints and the notable changes. |

Two kinds of record, with different trust:

- **Declared.** A realm calls `lineage.Declare(cross, parent, note)`, usually from `init`. The VM tells Stemma which realm is calling (`cur.Previous().PkgPath()`), so a realm can only ever declare for itself. Accounts and `maketx run` scripts are refused.
- **Observed.** A reader fetches both packages' public source, fingerprints and diffs them with the Stemma CLI, and signs an `Observe` call with the two fingerprints, the line counts and up to five notable changes. Package source on gno.land never changes once deployed, so every honest reader gets the same fingerprints. If readers report different ones, the edge shows as **disputed**, and anyone can rerun `stemma diff` to see who is wrong.

A realm cannot read another package's source from inside the VM (`chain/runtime` has no such call), which is why diffs are computed off chain. The realm stores only claims that anyone can recompute.

## Use it from your realm

```go
import lineage "gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage/v2"

func init() {
	lineage.Declare(cross, "gno.land/r/alice/dice", "house edge 2% to 3%")
}
```

Other realms can read the record with plain function calls: `Parents`, `Children`, `IsDeclared`, `Status`, `FingerprintOf`, `SameSource`.

## The CLI

```sh
go build -o stemma ./cmd/stemma

stemma fp gno.land/r/alice/dice                 # fingerprint and counted files
stemma diff gno.land/r/bob/dice gno.land/r/alice/dice
stemma observe -key mykey gno.land/r/bob/dice gno.land/r/alice/dice   # prints the gnokey command
stemma scan -out scan                           # every realm on the chain: copies and likely forks
```

`-net onyx` (default) or `-net mainnet`. The CLI only reads: `observe` prints a `gnokey maketx call` for you to run with your own key.

The fingerprint code is a single file, `gno/p/fingerprint/fingerprint.gno`, which is also valid Go. The CLI builds the same file (`internal/fingerprint/fingerprint.go`), and a Go test fails if the two copies differ by one byte or if the Go build gives a different golden fingerprint than the Gno test pins.

`scan` lists every package with `vm/qpaths`, reads deploy heights and creators from the tx-indexer, fingerprints every package, groups identical source, and pairs each realm with the older package it overlaps most. Lines that appear in more than 40 packages (boilerplate) are not counted as evidence. Scan results are inferences: the parent is the best guess and the diff can be checked.

## Tests

```sh
(cd gno && gno test ./...)   # 13 Gno tests: fingerprint rules, golden vector, declare/observe/dispute/copy, rendering
go test ./...          # Go: byte identity with the Gno source, golden match, diff and notable-change rules
```

## Deploy

```sh
scripts/deploy.sh <gnokey-key-name> onyx
```

Source uses placeholder paths `gno.land/p/stemma/...` and `gno.land/r/stemma/...`; the script rewrites them to the deployer's address namespace in a staging copy, runs the tests there and uploads both packages with `gnokey`.

## Limits

- Observations are open to any account. There is no stake, so a wrong observation costs nothing; it is shown next to the readers who disagree and is cheap to check.
- `scan` finds forks by line overlap. A fork rewritten line by line will not be found, and two realms built from the same tutorial can look related.
- "Different creator" in a scan means a different deploying address, not a different person: one builder moving from a username namespace to an address namespace shows up as two creators.
- Notable changes are pattern-based (addresses, numbers on otherwise unchanged lines, coin calls, exported functions). The full diff is always one command away.
