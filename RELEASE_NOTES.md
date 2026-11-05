# 0.2.6

- Windows management application with saved SSH servers and DPAPI-protected passwords.
- Direct saved-server MCP execution: target_id plus optional cwd/container/shell; no pre-created workspace required.
- Configurable active Shell/task limit: global default 4 (range 1–64), per-server override; 0 inherits. Current usage displayed.
- Live quota updates preserve existing tasks; persistence failure rolls back changes.
- Host-key verification, pinned container identity, cursor logs and fail-closed execution retained. SSH server MaxSessions remains independent.

Local Go tests/vet, browser settings operations and isolated packaged Windows startup passed. Real-server high-concurrency was not tested in this release. Download the Windows portable executable or the command-line archive for your platform.
