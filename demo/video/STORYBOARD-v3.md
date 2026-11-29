# Docket launch film v3: 3:00 narrated cut

Directed with `launch-film-direction`. Reference studied: Maaz's Unfold film (50 s, 14 chapters). This cut keeps
the grammar: a cold product problem, one idea per chapter, one italic accent word, real product motion, light/dark
beats, a platform beat, proof, and a promise. The skin is Docket's own: editorial black and cream, orange accent,
real console UI, real terminal bytes, real TUI.

## The four answers

1. **What is it?** Docket decides whether a Flagsmith experiment is allowed to ship, refuses with the numbers when it
   is not, and signs the decision.
2. **The problem:** a dashboard says 100% chance to win while refunds move from 2% to 10%. A typo, a keyless variant
   or the wrong events URL can also make the experiment silently empty.
3. **Where Flagsmith fits:** open-source Flagsmith runs the experiment, records the events and computes the
   statistics. Docket reads the results over the REST API, audits the wiring, gates the release and signs the record.
4. **Proof:** a real 200-user sample moves from a 50/50 split to every user on the winner; `docket verify` accepts the
   signed record and rejects a tampered one.

## Structure

40 chapters, 4.5 s each, 180.0 s. Six console chapters, three TUI chapters, thirteen terminal chapters, and the
rest are typographic beats, data proof and the close. Narration is one line per chapter.

| # | t | Beat | Visual | Narration |
|---|----|------|--------|-----------|
| 01 | 0:00 | The dashboard says ship it | +75.4% lift, 100% chance | The dashboard calls this release safe. |
| 02 | 0:04 | Refunds went 4x | 2.1% to 8.9% | Refunds go from two percent to ten. Five times. |
| 03 | 0:09 | Docket refuses | real `gate_guardrail` terminal | Docket refuses. The guardrail moved. |
| 04 | 0:13 | A number is not a decision | Flagsmith results JSON | Flagsmith gives a probability. Not a decision. |
| 05 | 0:18 | The whole release. One screen. | console 01-home | The console puts the whole release on one screen. |
| 06 | 0:22 | One blocked case. One reason. | console 02-blocked | One blocked case. The reason is attached. |
| 07 | 0:27 | The metric that stops it | console 03-guardrail | The guardrail metric sits on the same screen. |
| 08 | 0:31 | Cleared. With evidence. | console 04-cleared | Fix the rollout. The case clears. |
| 09 | 0:36 | Type SHIP. Nothing else moves. | console 05-ship-confirm | Ship needs a cleared release and a typed word. |
| 10 | 0:40 | Signed. Not implied. | console 06-record | The record is signed. You can verify it later. |
| 11 | 0:45 | Wiring lies quietly | real `audit_keyless` | Bad wiring lies quietly. |
| 12 | 0:49 | One typo. Zero conversions. | real `audit_typo` | One typo erases every conversion. |
| 13 | 0:54 | Wrong events URL. Wrong cloud. | real `audit_cloud` | The wrong events URL sends data nowhere. |
| 14 | 0:58 | No approval step. No record. | typographic | Free Flagsmith has no approval step. |
| 15 | 1:03 | Flagsmith runs it | real SDK code and containers | Flagsmith runs the experiment. |
| 16 | 1:07 | Docket reads it | real `gate_lift` | Docket reads the result. |
| 17 | 1:12 | Seven states. One exit code. | real state table | Seven states. One exit code. |
| 18 | 1:16 | Audit. Gate. Ship. Sign. | real four commands | Audit. Gate. Ship. Sign. |
| 19 | 1:21 | A coin flip is not a win | real `gate_aa` | A coin flip is not a win. |
| 20 | 1:25 | A real loss | real `gate_losing` | A real loss is not a launch. |
| 21 | 1:30 | Lost traffic. Lost trust. | real `gate_srm` | Lost traffic voids the result. |
| 22 | 1:34 | One bad case blocks the release | real `release_check` | One bad case blocks the release. |
| 23 | 1:39 | And ship refuses | real `release_ship_refused` | Ship refuses. Nothing is written. |
| 24 | 1:43 | Sixteen scenarios. Sixteen right. | real verdict table | Sixteen scenarios. Sixteen right. |
| 25 | 1:48 | The terminal release room | real TUI release room | The terminal release room. |
| 26 | 1:52 | The audit, as a matrix | real TUI audit matrix | The audit, as a matrix. |
| 27 | 1:57 | Press s. | real console ship dialog | Press s. Type SHIP. |
| 28 | 2:01 | Before: half of them | 98 of 200 dots | Before, half the users get the winner. |
| 29 | 2:06 | After: all of them | 200 of 200 dots | After, all of them do. |
| 30 | 2:10 | REST said done. Users said no. | two real cards | REST said done. Users said no. |
| 31 | 2:15 | A signed record. Edit one digit. | `verify_ok` and `verify_tampered` | Edit one digit. The signature fails. |
| 32 | 2:19 | Install it your way | real installer output | Install it your way. |
| 33 | 2:24 | Download. Verify. | console record | Download the record. Verify it. |
| 34 | 2:28 | One release. Every experiment. | console release list | One release. Every experiment. |
| 35 | 2:33 | No approval. No record. | typographic | No approval. No record. |
| 36 | 2:37 | Docket is the record. | Signed. | Docket is the record. |
| 37 | 2:42 | One binary. Every surface. | CLI, TUI, desktop, API, Action, Docker | CLI, TUI, desktop, API. |
| 38 | 2:46 | Docket. | title card | Docket. |
| 39 | 2:51 | Ship with proof. | promise | Release decisions for Flagsmith experiments. |
| 40 | 2:55 | Link | URL card | github dot com slash LangerSword slash docket. |

## Files

- `film-v3.html`, `film-v3.C.js`: the chapter table and one master `render(t)`.
- `record-v3.cjs`: records the HTML in real time at 1920x1080.
- `narrate_v3.py`, `narration.json`, `narration/`: 40 timed voice lines.
- `mix_v3.py`: mixes voice, bed and the recorded film.
- `qa_v3.py`: duration, streams, loudness, silence and narration-count check.
- Output: `~/Videos/docket/docket-demo-v3.mp4`.

## Honest notes

- Narration uses the `en-IN-PrabhatNeural` voice. Replace the 40 files in `narration/` with a human recording if the
  voice should be the submitter's own.
- The TUI panels are stills with a slow push, not a live PTY capture. The console panels are real screenshots of
  the recorded demo state.
- The numbers come from the existing ground-truth run and real ship sample. Nothing is typed from memory.