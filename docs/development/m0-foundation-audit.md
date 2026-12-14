# M0 foundation audit — iteration 70

This is an evidence inventory, not milestone sign-off. Source state inspected at SHA-256 commit `eb8e77e2d10f3ad001f9288b0f563d3d599e24eea55a308cd1afa38fc7b22752`. Statements below distinguish configuration observed in the repository from CI execution and external provenance.

| Area | Observed repository evidence | Status |
| --- | --- | --- |
| Licence | `LICENSE` contains Apache License Version 2.0. | Present; redistribution notices still require release review. |
| Go | `go.mod` declares Go 1.27.5. | Version declaration present; independently verified compiler provenance not established here. |
| Reference dependency | `compatibility/requirements.txt` pins Robot Framework 7.5.1 and one SHA-256 package hash; reference job uses `pip install --require-hashes`. | Enforced in CI; do not assume this single hash covers every distribution/platform. |
| Docker | `Dockerfile` pins `golang:1.27.5` by SHA-256 manifest digest, uses scratch final image and non-root UID/GID 65532. | Build and runtime command checked by Linux Docker CI; independent image provenance still needs review. |
| Dependency updates | `renovate.json` extends recommended configuration, disables automerge and requests digest pins for Actions and Dockerfile. | Policy present; Renovate installation and operation not verified. |
| Task commands | `Taskfile.yml` defines vet, race tests, build, report checks, formatting, coverage gates, security, SBOM, licence, OpenSpec and Docker tasks. | Linux/Windows Task CI validates commands. |
| OpenSpec | `openspec/config.yaml` declares native Go execution, reference compatibility evidence and 90%/95% coverage thresholds. | Strict OpenSpec gate runs in repository-security CI. |
| SHA-256 Git | CI uses `git init --object-format=sha256`, fetches exact `GITHUB_SHA` and verifies checkout. | Exact-commit checkout is implemented; third-party action pin provenance requires independent confirmation. |
| Runtime lock | `toolchains/runtimes.lock.json` lists six unresolved CPython 3.15 platform/architecture distributions. | Must remain explicitly unresolved; M8/release distribution blocker, not M1 reference harness approval. |
| Agent guidance | `AGENTS.md` and `CLAUDE.md` forbid false compatibility claims and quality-gate bypass. | Present. |

## CI checkpoint

- [CI 49373402378](https://github.com/samautomateai/gorobot/actions/runs/49373402378): reference, generated, Linux Go and Windows Go passed at the inspected commit.
- [Task 49373402386](https://github.com/samautomateai/gorobot/actions/runs/49373402386): Docker and Linux Task passed; Windows Task and repository-security were still in progress when inspected.
- macOS is intentionally parked; this is not three-platform sign-off.

## Unresolved acceptance work

1. **Source-import completeness:** no authoritative upstream file manifest or expected-file checklist was supplied for comparison. A repository containing compilable source is not evidence that every intended source file was imported. Establish a signed-off manifest and compare paths/content against it before checking this item.
2. **Third-party provenance:** independently confirm the GitHub Actions commit pins, Docker digest and compiler/tool distribution against upstream releases and record dates and digests. Do not infer verification from syntax or green CI.
3. **Runtime distribution:** resolve and validate each supported platform artefact when M8 packaging work begins; retain fail-closed unresolved state until then.
4. **Platform acceptance:** complete macOS validation on an exact reviewed commit before final cross-platform M0/M1 closure.

Do not lower coverage, security, compatibility or platform thresholds to close the milestone.

## Iteration 81 project decisions

- **Source baseline accepted:** the current tracked repository is the intended project baseline. The absence of an external source-import archive is no longer an M0 acceptance blocker. This is a scope decision, not proof of historical completeness.
- **Independent provenance review parked:** retain the existing digest, version and security gates; do not claim independent attestation. Revisit before release if required by release governance.
- **Unchanged:** macOS validation at a review checkpoint, explicit unresolved embedded-runtime metadata and no native execution certification from the M1 harness.
