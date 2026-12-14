# Milestone acceptance

Closure requires evidence tied to the exact reviewed commit. A green workflow alone is not sufficient. Do not reduce agreed quality thresholds to close a milestone.

## M0 Engineering foundation

- [x] SHA-256 checkout and three-platform build, vet and race tests (CI 35).
- [x] Generated report consistency (CI 35).
- [ ] Complete repository foundation: licence, OpenSpec, Docker, Taskfile, dependency update policy and remaining source import verified.
- [ ] Formatting, static analysis, vulnerability, secret and licence checks enforced.
- [ ] Go overall coverage >=90%, core >=95%, with measured evidence.
- [ ] Exact toolchain and CI action pins verified; unresolved runtime metadata remains a release blocker.
- [ ] CI workflow validation and documented reproducible local commands.
- [ ] Final acceptance review and green CI.

## M1 Compatibility harness

- [x] Pinned RF reference installation and execution fixtures (CI 35).
- [x] Differential declaration and call comparison (CI 35).
- [ ] Control block comparison and negative fixtures pass CI.
- [ ] Candidate execution adapter, timeout and result evidence contract verified using test doubles; native execution parity belongs to later milestones.
- [ ] Comparator tests cover mismatch, malformed output and missing evidence.
- [ ] Explicit supported scope, fixture inventory and HTML evidence report.
- [ ] Final acceptance review and green CI.

## M2 Native parser

- [ ] Complete declared grammar, resource files, localisation and Markdown support.
- [ ] Differential positive and negative grammar coverage.
- [ ] Core coverage >=95%, fuzz and benchmark evidence.
- [ ] Final acceptance review and green CI.

Runtime distribution provenance and packaging are also required for M8 and release acceptance. Do not claim runtime approval based on metadata resolution alone.
