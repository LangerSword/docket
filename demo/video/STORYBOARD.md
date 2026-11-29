# Docket demo film: 3:00 storyboard

Directed with the `launch-film-direction` skill. Captions only, no voice, in-repo synth bed. Every number is read from a
real run at build time (the 16-scenario ground-truth run and the live ship on a self-hosted Flagsmith).
Claims are limited to what was verified: **self-hosted Flagsmith 2.294.0**. Nothing about Flagsmith Cloud, the GitHub
Action running on GitHub, or the desktop app's ship dialog.

## The four answers (the film must make each one obvious)
1. **What is it?** Docket decides whether a Flagsmith experiment is allowed to ship, and refuses, with the numbers, when it is not.
2. **The problem, as a moment:** the dashboard says 100% chance to win and a lift of +75%, and refunds went from 2% to 10%. Nobody checks. Separately, a misspelled event or a keyless variation leaves the experiment silently empty.
3. **Where Flagsmith fits:** Flagsmith (free, self-hosted, open source) runs the experiment and computes the statistics from SDK events. Docket reads those results over Flagsmith's REST API, audits the wiring, gates the release, writes the winner to 100% through the experiment's own rollout, and signs the decision. The free tier has no approval step (observed: 405 on change requests); Docket is the governance layer.
4. **Proof:** real traffic through the real Flagsmith SDK; a real ship moves fresh users from a 50/50 split to 100% winner; the signed record verifies and a tampered one does not.

## Chapters (headline: `*word*` = the italic accent word; caption pill = one short line)
| # | t | bg | headline | on screen (real) | caption pill |
|---|---|---|---|---|---|
| 1 | 0:00-0:04 | dark | The dashboard says *ship it.* | live gate numbers: lift +75.4%, chance to win 100.0% | One experiment. One number. |
| 2 | 0:04-0:09 | dark | Refunds went *5x.* | the same experiment's refund metric 2.0% to 10.0% | Nobody was looking at that one. |
| 3 | 0:09-0:15 | light | Docket *refuses the release.* | `docket gate` printing GUARDRAIL, exit 2 | Release decisions for Flagsmith experiments. |
| 4 | 0:15-0:21 | light | A number is not *a decision.* | Flagsmith results JSON, one `chance_to_win` | Flagsmith computes it. Someone must decide. |
| 5 | 0:21-0:27 | light | Wiring lies *quietly.* | audit BLOCK `variant keys`, with the fix line | A variation with no key records nothing. |
| 6 | 0:27-0:33 | light | One typo. *Zero conversions.* | audit BLOCK `metric events` | purchase_complete vs purchase_completed |
| 7 | 0:33-0:39 | light | Wrong events URL. *Wrong cloud.* | audit BLOCK `events url` | Self-hosted events sent to Flagsmith Cloud go nowhere. |
| 8 | 0:39-0:45 | dark | No approval step. *No record.* | the 405 on `create-change-request`, empty ledger | The free self-hosted tier has neither. |
| 9 | 0:45-0:52 | light | Flagsmith *runs it.* | the real SDK snippet (6 lines) beside the 3 healthy containers | Open source. Self-hosted. No account. |
| 10 | 0:52-0:59 | light | Docket *reads it.* | `docket gate` first line, REST path under it | Read-only until you say ship. |
| 11 | 0:59-1:06 | light | Seven states. *One exit code.* | the state table, exit 0 only for WINNER | Nothing ships on noise. |
| 12 | 1:06-1:13 | light | Audit. Gate. Ship. *Sign.* | the four commands in one real terminal | One small binary. One GitHub Action. |
| 13 | 1:13-1:20 | dark | Same data. *Different answer.* | A/A replicate: inconclusive, lift +10.6% with interval crossing zero | A coin flip is not a win. |
| 14 | 1:20-1:27 | dark | A lift that *hurts.* | GUARDRAIL again with the refund interval | Refused. Nothing was written. |
| 15 | 1:27-1:34 | light | Lost traffic. *Lost trust.* | SRM case: 30% of treatment exposures dropped, BROKEN | The split broke, so the result is void. |
| 16 | 1:34-1:41 | light | A real *loss.* | losing case, -38.9% | Do not ship. |
| 17 | 1:41-1:48 | light | One bad case *blocks the release.* | `release check`: A/A + lift + guardrail, BLOCKED | `release ship` then refuses to touch Flagsmith. |
| 18 | 1:48-1:55 | light | Sixteen scenarios. *Sixteen right.* | the real verdict table from REPORT.md | Planted effects, real SDK traffic. |
| 19 | 1:55-2:02 | light | Every experiment, *one axis.* | TUI release tab: forest plot and tiles | The terminal release room. |
| 20 | 2:02-2:09 | light | The audit, *as a matrix.* | TUI audit matrix, worst check first | Click anything. Type nothing. |
| 21 | 2:09-2:16 | dark | Press *s.* | TUI ship dialog, cursor on the confirm | Ship needs a cleared release and a typed SHIP. |
| 22 | 2:16-2:23 | dark | Before: *half of them.* | 100 fresh users via the SDK: about 50/50 | Real users, fresh identities. |
| 23 | 2:23-2:31 | dark | After: *all of them.* | same sample after the ship: 100 of 100 | The experiment's own rollout moved. |
| 24 | 2:31-2:38 | light | REST said done. *Users said no.* | the bug the real run found, then the fix | Found on a real Flagsmith. Fixed and tested. |
| 25 | 2:38-2:44 | light | A signed record. *Edit one digit.* | `docket verify` exit 0, then tampered exit 2 | HMAC-SHA256 over the whole decision. |
| 26 | 2:44-2:51 | light | Install it *your way.* | `curl ... | sh`, pipx, deb, rpm, Docker, Windows portable zip | Checksummed. Reproducible. |
| 27 | 2:51-2:57 | dark | Docket. | logo, "Release decisions for Flagsmith experiments." | Built on open-source Flagsmith. |
| 28 | 2:57-3:00 | dark | github.com/LangerSword/docket | link | langersword.github.io/docket |

## Captures needed (all real)
- Beats 1-3, 13-18: replay of the ground-truth run's own command output (REPORT.md has every command and its bytes).
- Beats 4-8: real `docket audit` on the keyless/typo/cloud-URL experiments; the 405 from the live stack.
- Beats 9-12: real terminal (VHS) of the four commands against `:8100`.
- Beats 19-25: real TUI at 150x44 (the pty harness that already drives it), with a fresh unshipped winner; user sample before/after via the SDK.
- Beat 26: the real installer run into a temp prefix.
- One fresh winner is consumed by the filmed ship. #62 is left for the user.

## Not claimed
Flagsmith Cloud; the desktop app's ship dialog; the GitHub Action running on GitHub; Homebrew, Scoop, winget availability
(manifests are rendered only); `install.ps1` (not run on Windows).
