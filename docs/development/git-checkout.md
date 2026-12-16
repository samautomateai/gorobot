# SHA-256 repository checkout

The repository uses SHA-256 object IDs. CI initialises the local repository explicitly with `git init --object-format=sha256`, fetches the exact event commit and verifies the object format and HEAD. Public repository reads need no credentials. Do not substitute the current branch tip for the event commit. Build 7 failed before compilation with remote ref not found; this workaround is experimental until CI passes. If Git transport cannot negotiate SHA-256, inspect the remote capabilities before changing repository format.
