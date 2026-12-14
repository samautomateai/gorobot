# Runtime cache

The native cache stores verified artifacts under `sha256/<digest>` in a caller-owned trusted directory. Downloads use HTTPS, bounded response sizes and context cancellation. Temporary files are verified before rename; offline mode verifies existing bytes and rejects misses. Corrupt cache entries fail closed and require explicit removal. Tests use a local TLS server. Upstream source approval, resumable transfers, cache locking, crash durability, CLI integration and archive extraction remain outstanding. Do not use a shared untrusted cache directory.
