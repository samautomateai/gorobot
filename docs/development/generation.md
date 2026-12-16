# Regeneration

Run `go run ./cmd/gorobot-generate` from the repository root. Run `go run ./cmd/gorobot-generate -check` on a clean checkout to regenerate and reject tracked or untracked differences. The manual Regenerate workflow publishes a patch for review without writing to the repository. Automated PR creation, uv/pnpm locking, runtime resolution and checksum verification remain outstanding.
