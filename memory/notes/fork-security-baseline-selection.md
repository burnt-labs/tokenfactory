---
title: Fork security baselines follow ancestry rather than version numbers
type: convention
scope: "SECURITY.md"
confidence: 0.98
sources: [23]
updated: 2026-12-16
---
XION fork tags do not identify the corresponding upstream release; select the upstream baseline by `git merge-base <fork-tag> upstream/main`, not by matching version numbers.
`SECURITY.md:39-47` explicitly defines this ancestry-based comparison and limits bounty scope to the fork delta; an issue reproducing upstream belongs upstream, not to this bounty.
When reviewing fork-scope updates, distinguish a changed consumer tag from a changed upstream base: one does not imply the other.
Resolve the deployed release through the reference configuration linked at `SECURITY.md:49-55` rather than treating a stored tag as permanently current.
This is bounty attribution, not a reason to dismiss inherited defects in ordinary code review. Related consumer dependency context: [[xion-aligned-vulnerability-toolchain]].
