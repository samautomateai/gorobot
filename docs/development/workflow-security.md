# Workflow security audit

Run `task ci:audit` with zizmor 1.16.3. The Linux repository-security job installs the exact provisional version and audits all workflow files offline, blocking medium or higher severity and confidence findings. No findings are suppressed. Offline mode does not verify remote action provenance or mutable tags against upstream metadata; immutable action references and Docker digest pinning remain separate mandatory acceptance requirements. Python package hashes and current stable version verification remain outstanding. The first run is expected to identify remediation work, not establish compliance automatically.

Task 33 installed zizmor successfully and audited four workflows: no findings above the configured thresholds, 12 filtered findings. These are not equivalent to a clean unfiltered audit. Actionlint failed SC2155 on the PATH export; separate assignment from export. Collect an unfiltered audit as evidence without weakening the mandatory threshold.
