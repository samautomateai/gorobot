# Compatibility evidence contract

The reference CI job publishes `compatibility/results/compatibility.html` and `compatibility/results/compatibility-evidence.json` together with the raw reference/parser evidence. The JSON contains the GitHub commit SHA, reference version, parser scope, explicit non-certification of native execution, total/passed checks and per-fixture outcomes. Missing, duplicate or unexpected fixture evidence is fatal. The HTML is a presentation of the same checks.

This is M1 parser/reference harness evidence, **not** native Robot Framework execution parity. The candidate adapter is exercised with subprocess test doubles; no native runtime claim is made.

For acceptance, use evidence from the exact reviewed commit, require every declared check to pass and confirm all CI matrix jobs and security gates. Do not infer release readiness from this report.
