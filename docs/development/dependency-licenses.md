# Dependency licence policy

The initial conservative allowlist accepts individual permissive SPDX identifiers only. Missing declarations, compound expressions and unapproved licences fail closed. No blanket exemptions are permitted. Review actual package metadata before extending the policy. This is source SBOM declaration enforcement, not a legal determination or complete binary/runtime licence inventory. The initial CI may fail on NOASSERTION; resolve evidence rather than bypassing the gate.

Task 43 rejected NOASSERTION for the three GitHub Actions, Robot Framework, GoRobot and the directory inventory. Record upstream licence evidence separately and emit full package identity metadata in CI before implementing exact-version reconciliation. The gate remains unchanged and fail-closed.

Reconciliation uses exact GitHub package URLs and commit IDs against reviewed evidence. Robot Framework metadata is read from the hash-verified installed 7.5.1 distribution. The first-party module uses Syft's concluded licence; the synthetic directory root is not a dependency. Explicit disallowed declarations are never overridden. CI verification pending.
