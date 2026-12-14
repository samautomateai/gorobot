# Runtime integrity

The runtime manifest enumerates six proposed CPython platform targets. All are unresolved and are not approved for distribution. Verify a local artifact using `go run ./cmd/gorobot-runtime -file PATH -sha256 TRUSTED_DIGEST`. The digest must come from an independently trusted upstream source. This command streams the artifact and rejects missing, malformed or mismatched digests. Manifest validation, download resolution, provenance, licence checks and release gating remain outstanding.
