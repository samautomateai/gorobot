# Milestone acceptance

Closure requires evidence tied to the exact reviewed commit. A green workflow alone is not sufficient. Do not reduce agreed quality thresholds to close a milestone.

## M0 Engineering foundation

- [x] SHA-256 checkout and three-platform build, vet and race tests (CI 35).
- [x] Generated report consistency (CI 35).
- [x] Current tracked repository accepted as the M0 source baseline by project decision; required-file and source-root inventory enforced in repository-security CI. This is not an external source-import audit.
- [x] Formatting, static analysis, vulnerability, secret and licence checks enforced (Task validation 49, repository-security passed).
- [x] Go overall coverage >=90%, core >=95%, with measured evidence (commit 3ace1048, CI 49360189974 reference job: overall 90.43%, core syntax 97.24%; Linux Task 49360189951 independently confirmed both).
- [ ] Independent toolchain and CI action provenance review parked by project decision; unresolved embedded-runtime metadata remains an M8/release blocker.
- [x] CI workflow validation and documented reproducible local commands (Task validation 49 repository-security passed, including actionlint and strict OpenSpec).
- [x] M0 routine Linux/Windows acceptance reviewed against green 8/8 checkpoint at commit 1687594; independent provenance and macOS explicitly deferred by project decision. This is not three-platform release approval.

## M1 Compatibility harness

- [x] Pinned RF reference installation and execution fixtures (CI 35).
- [x] Differential declaration and call comparison (CI 35).
- [x] Control block comparison and negative fixtures pass CI (reference job CI 92 passed).
- [x] Candidate execution adapter, timeout and result evidence contract verified using test doubles (reference job CI 92 passed); native execution parity belongs to later milestones.
- [x] Comparator tests cover mismatch, malformed output and missing evidence (reference job CI 92 passed).
- [x] Explicit supported scope, fixture inventory and HTML evidence report (reference job CI 92 passed; artefact 16791006624).
- [x] M1 scoped compatibility-harness acceptance reviewed against green reference CI at commit 1687594; candidate adapter uses test doubles and native execution remains uncertified.

## M2 Native parser

- [ ] Complete declared grammar, resource files, localisation and Markdown support.
- [ ] Differential positive and negative grammar coverage.
- [ ] Core coverage >=95%, fuzz and benchmark evidence.
- [ ] Final acceptance review and green CI.

Runtime distribution provenance and packaging are also required for M8 and release acceptance. Do not claim runtime approval based on metadata resolution alone.

## Acceptance evidence at commit aa483d43 (iteration 50)

- [Task validation 49](https://github.com/samautomateai/gorobot/actions/runs/49352219156): Docker, Linux, Windows and repository-security jobs succeeded; macOS job not yet confirmed complete when recorded. Repository-security logs confirm strict OpenSpec 1/1 passed, licence gate passed and SBOM generated.
- [CI 92](https://github.com/samautomateai/gorobot/actions/runs/49352219179): reference, generated, Linux Go and Windows Go jobs succeeded; macOS Go job not yet confirmed complete when recorded.
- [Reference artefact](https://github.com/samautomateai/gorobot/actions/runs/49352219179/artifacts/16791006624): reference-results.zip uploaded, 9 files, includes generated HTML compatibility evidence.
- Acceptance must still review actual overall/core coverage, outstanding workflow audit findings, full source import, runtime pin policy and both macOS jobs before M0/M1 closure.
- The compatibility harness uses test doubles for candidate execution; this is not evidence that the GoRobot runtime executes Robot Framework suites.

## Acceptance verification at commit e30ab98f (iteration 54)

- [CI run 49358274675](https://github.com/samautomateai/gorobot/actions/runs/49358274675): reference (20 Python tests), generated, Linux Go and Windows Go succeeded; macOS Go remained queued when inspected.
- [Task run 49358274665](https://github.com/samautomateai/gorobot/actions/runs/49358274665): Docker, repository-security and Linux Task succeeded; Windows Task in progress, macOS Task queued when inspected.
- Reference coverage output reported `internal/syntax` 97.2% statement coverage; this alone does not establish overall >=90%. The reference job now runs the existing Go quality gate directly against its collected coverage profile to provide an explicit result at the same commit.
- M0/M1 remain open until all required matrix jobs complete and the coverage and provenance evidence is reviewed.

## Acceptance verification at commit 3ace1048 (iteration 56 review)

- [CI 49360189974](https://github.com/samautomateai/gorobot/actions/runs/49360189974): reference, generated report, Linux Go and Windows Go jobs passed. Reference job enforced coverage and reported **overall 90.43%** (minimum 90%) and **core syntax 97.24%** (minimum 95%). macOS Go was still queued at review.
- [Task validation 49360189951](https://github.com/samautomateai/gorobot/actions/runs/49360189951): Docker and Linux Task passed; Linux Task independently reported the same coverage figures. Windows Task and repository-security were running, macOS Task queued at review.
- Generated HTML ledger consistency passed on Linux and Windows CI after the iteration 56 regeneration fix.
- No cross-platform closure or release approval is claimed while outstanding jobs, runtime provenance and source-import acceptance remain unresolved.

## CI scheduling verification at commit e753d7c3 (iteration 61)

- [CI run 49364645119](https://github.com/samautomateai/gorobot/actions/runs/49364645119): reference, generated, Linux Go and Windows Go passed (4/4).
- [Task validation 49364644977](https://github.com/samautomateai/gorobot/actions/runs/49364644977): repository-security, Docker, Linux Task and Windows Task passed (4/4).
- Routine push matrix correctly excludes macOS. macOS is retained on pull request review checkpoints, version tags and manual workflow dispatch.
- This is evidence of a green **routine-push** policy, not three-platform milestone acceptance. A completed macOS validation on the reviewed commit or an accepted release candidate is still required. Existing queued jobs do not constitute a pass.

## Deferred platform and runtime gates (iteration 62)

**macOS is parked by project decision**, not passed or waived. Continue M0/M1 development and Linux/Windows checks. Before declaring three-platform acceptance or publishing a release, run both macOS workflows against the exact reviewed SHA-256 commit and record the results. Existing queued jobs are not evidence of success.

**Runtime provenance scope:** `toolchains/runtimes.lock.json` currently lists six CPython 3.15 targets (Linux, Windows and Darwin; amd64 and arm64), all explicitly unresolved. These are future embedded-runtime distribution requirements for M8 and release packaging, **not prerequisites for the M1 reference harness**, which uses a pinned Python installation and Robot Framework reference dependency. Keep the runtime lock fail-closed, and do not invent sources, hashes or attestations. The M0 review must still verify that unresolved runtime metadata cannot be mistaken for an approved distributable.

**Outstanding M0 foundation review:** verify that all intended source files are imported; confirm exact Go and GitHub Actions pins, licence, dependency-update policy, OpenSpec and Docker evidence; and attach the relevant CI run IDs. Do not mark these complete based on the green reduced matrix alone.

**M1 acceptance scope:** passing parser differential fixtures and the candidate adapter's test doubles does not certify native Robot Framework execution. The machine-readable report must retain `nativeExecutionCertified: false`. Final M1 acceptance requires the exact-commit reference job, fixture inventory and evidence contract to pass, with any deferred platform validation recorded separately.

## Iteration 65: verified Linux/Windows M1 evidence

- [CI run 49370419938](https://github.com/samautomateai/gorobot/actions/runs/49370419938) on exact SHA-256 commit `6c0acc3a485ba69847057219a05fa56936eb12502bec8db4d68b990025466f39`: reference, generated, Linux Go and Windows Go jobs **all passed**. The reference job includes fixture-scope integrity, strict Boolean results and exact evidence-identity checks.
- [Task run 49370420017](https://github.com/samautomateai/gorobot/actions/runs/49370420017): Docker and Linux Task passed when reviewed; Windows Task and repository-security were still in progress. Do not infer their final status from this record.
- Repository pin inventory reviewed: `go.mod` declares Go 1.27.5; `compatibility/requirements.txt` pins Robot Framework 7.5.1 with SHA-256; `renovate.json` disables automerge and requests digest pinning for GitHub Actions and Docker. The Dockerfile pins its Go builder image by digest. These are **configuration observations**, not proof of upstream artefact provenance.
- M1 provisional Linux/Windows validation is supported by this exact-commit CI run. **Formal M0/M1 closure remains blocked** by remaining foundation/source-import and provenance review, completion of outstanding Task jobs, and the parked macOS acceptance gate.

## Iteration 66: fully green routine-matrix checkpoint

Exact commit: `81634f01fe6ed79bb660f205a3f7bb39503024cf06ff66edebd956ef4250aaf7`.

- [CI 49370887449](https://github.com/samautomateai/gorobot/actions/runs/49370887449): **4/4 success** — reference, generated, Linux Go, Windows Go.
- [Task validation 49370887288](https://github.com/samautomateai/gorobot/actions/runs/49370887288): **4/4 success** — repository-security, Docker, Linux Task, Windows Task.
- This supersedes the *in-progress* observation for the previous checkpoint; it does not retrospectively assert those earlier jobs succeeded.
- **Provisional acceptance recommendation:** M1 compatibility harness passes its declared fixture/reference scope on Linux and Windows at this exact commit. Do not mark M1 formally complete while macOS is parked or describe the adapter's test doubles as native Robot execution.
- **M0 not yet accepted:** verify source-import completeness and upstream toolchain/action provenance before sign-off. Runtime lock entries for future CPython distribution remain unresolved and must remain visibly blocked for packaging.
- A later commit requires its own CI evidence; this checkpoint is not automatically transferable to newer code.

## Iteration 80: complete routine CI checkpoint

- Exact SHA-256 commit: `1687594f268147b753bbe46f63f018eeda7870e31fc127402421f1d85b3fefd6`.
- [CI run 49381396166](https://github.com/samautomateai/gorobot/actions/runs/49381396166): reference, generated, Linux Go and Windows Go **passed (4/4)**.
- [Task validation 49381396335](https://github.com/samautomateai/gorobot/actions/runs/49381396335): repository-security, Linux Task, Windows Task and Docker **passed (4/4)**.
- The Docker job now checks the registry-resolved Go builder manifest digest against the Dockerfile pin. Repository-security includes tracked-file integrity, optional source-baseline validation, workflow structure regression tests and existing security gates.
- **Not milestone sign-off:** no authoritative original-source manifest is supplied; upstream compiler and action provenance is not independently attested; the six future embedded-runtime distributions remain unresolved; macOS is deliberately deferred until a review checkpoint. The compatibility harness does not certify native Robot suite execution.

## Iteration 81: baseline and provenance scope decision

- Project decision: treat the currently tracked GoRobot repository as the intended source baseline. No original archive or external import comparison is required for M0. Existing tracked-file, non-empty source, case-collision and CI checks remain enforced.
- Independent third-party provenance verification is parked, not passed. Record it as deferred work rather than falsely marking the verification complete.
- This decision does not change Go coverage thresholds, compatibility evidence, native-execution claims or the macOS review/release gate.
- [Verified prior commit](https://github.com/samautomateai/gorobot/commit/1687594f268147b753bbe46f63f018eeda7870e31fc127402421f1d85b3fefd6): routine CI 4/4 and Task 4/4 passed. The present documentation commit requires its own CI check.

## Iteration 82: scoped milestone transition to M2

The project owner approved progressing without further M0/M1 review cycles. **M0 foundation and M1 compatibility harness are accepted for routine Linux/Windows development scope** using the verified eight-job checkpoint at `1687594`. Independent upstream provenance is parked; the current tracked repository is accepted as the source baseline. macOS remains mandatory at the agreed PR/tag/manual review checkpoint, and neither milestone is certified for a three-platform release. The M1 adapter is not a native execution implementation.

M2 native parser development begins with focused lexer and AST regression coverage. M2 acceptance remains open pending complete grammar, differential fixtures, fuzz and performance evidence.
