# Runtime extraction

Extract verifies the archive digest before unpacking ZIP or TAR.GZ into a new private staging directory. It rejects traversal, absolute paths, Windows reserved names, special entries, symlinks and hardlinks, and enforces entry and expanded-byte limits. It does not publish an installation. The archive and parent directory must be trusted against concurrent local modification. TAR.GZ integration tests, link-aware support for real CPython distributions, compressed-stream resource limits, installation locking and crash durability remain outstanding.
