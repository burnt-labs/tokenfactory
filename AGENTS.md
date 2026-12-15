# AGENTS.md

## Learned rules

<!-- tribunal:learned-rules:start -->
- Keep the Go directive aligned with XION's supported toolchain; do not raise it solely to clear standard-library advisories while XION's barretenberg archive blocks that toolchain (see `.github/govulncheck-allowlist.txt`).
- After dependency or toolchain changes, run `make vulncheck-report`, remove allowlist entries no longer reported, and run `make vulncheck`; document the reason for each retained or added exception in `.github/govulncheck-allowlist.txt`.

- Tribunal's data for this repository (review guidance, memory notes and feedback records) is kept at https://github.com/burnt-labs/tokenfactory/tree/tribunal/data; what is kept and who can read it: https://github.com/burnt-labs/tribunal/blob/main/docs/data-policy.md. It is private: ask a Tribunal maintainer for read access.
<!-- tribunal:learned-rules:end -->
