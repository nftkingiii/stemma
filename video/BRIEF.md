# Stemma demo film: brief

## Goal
- Kind: judge demo, about 80 s.
- Audience: Gno.land team judges (technical quality 40, user appeal 20, creativity 20, docs and demo 20). The one thing: a realm that looks like any other can be a fork that moved the admin and fees to someone else, and Stemma shows that from public source, recorded on chain.
- Where: DoraHacks Gnome Tavern submission (required demo video), also usable on X. 1920x1080, 30 fps. A 1080x1920 cut is optional later.
- Hard limits from the rules: a demo video "showing the project working" is required; no max length stated on the detail page (read 2026-11-29). No language or host stated; YouTube unlisted or similar, uploaded by the user.

## Truth sheet (the film may only show what is here)
| Claim / number / screen | Evidence | Status |
|---|---|---|
| gnoweb shows "Community realm... Read the code before you interact or send coins." on third-party realms | Captured on onyx.testnets.gno.land realm pages; gnolang/gno PR #6191 | live (Onyx) |
| gnoweb playground opens a deployed realm as an editable copy (`$play`) | gnolang/gno PR #5421, gno v1.8.0 notes | live feature; shown only as text, not used on a real realm in the film |
| sinopia/core by g1pq6px.. derives from sinopia/core by g19dzk5..; 97.0% of the parent kept, +281 -52 | `stemma diff` output on live Onyx source, 2026-11-30 | testnet (Onyx) |
| In the fork, `admin` and the fee treasury are set to g1pq6px..h069 instead of g19dzk5..rn4w | Same diff, admin.gno lines 26 and 28 | testnet |
| Recorded on chain: 4 edges, 4 observations, 8 packages fingerprinted | lineage/v2 home page, read 2026-11-30; first Observe at block 1522696 | testnet, observed by the deployer's own key (1 reader) |
| Fingerprint 34a0ddd6b75f (child), 3203ebf70c0c (parent) | lineage/v2 sinopia/core page | testnet |
| Scan: 2,122 packages, 516 likely parent links, 274 between different deploying addresses | notes/onyx-scan-2026-11-30/scan.json, scanned_at 2026-11-30T06:17:37Z | local scan of testnet data; inferred, not declared |
| Declare is realm-only (VM gives the caller's path) | gno/r/lineage/lineage.gno Declare; test TestDeclareRejectsAccountsAndScripts | code + tests; no realm has declared yet |
| 14 Gno tests + Go tests pass | `gno test ./...`, `go test ./...` on testbench | local |
- Must be labeled: "Onyx testnet" on every on-chain shot; "1 reader (ours)" on the record; scan numbers as "likely" / inferred; "different deploying address" (not "different person").
- Never shown: anyone's motive. Words are "derived from", "changed", never "stole" or "scam".

## Inputs
- URLs: https://onyx.testnets.gno.land/r/g1245z2040e30jx70d3t0e8ufycvxjmuz3mj9lle/stemma/lineage/v2 (home and `:gno.land/r/g1pq6px.../sinopia/core`), the parent and child sinopia/core realm pages on Onyx. No accounts or passwords needed (read-only pages).
- CLI: real `stemma diff` output captured as text from testbench, shown in a terminal panel.
- Logo: brand/mark.svg, brand/card.png. Palette: ground #0B1411, ink #CFEADB, rubric #FF4B2B, dim #6F8F80. Type: Sora 600 (display), JetBrains Mono (code and captions).
- Reference: none named. Grammar: real page captures, camera push into the line that matters, one read at a time.
- Music: synthesized cues only (sfx.mjs), no bed. Voice: offline Kokoro TTS (kokoro-v1.0.onnx, voice af_heart, no key, no cost), script in narration.json, built by voiceover.py; captions still carry the story muted; subtitles in out/vo.srt.

## Gates
1. Brief + truth sheet agreed
2. Shot list agreed (docs/shotlist.md)
3. Stills and contact sheet reviewed (docs/review_log.md)
4. Hardest moments checked with a strip; `--verify` deterministic
5. Full render, SFX mix, check.mjs (contact, phone, loudness), watched
6. Deliverables: out/final.mp4, poster.png, contact.jpg, credits line
