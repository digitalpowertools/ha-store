# Ideas & future work

Backlog of feature ideas for the Little Printer add-on. Nothing here is
scheduled — grab one when it sounds fun.

---

## Quip message (`0x0202 SetQuip`)

**Status:** implemented. `pixels.EncodeQuip` builds the payload,
`Hub.PushQuip`/`Hub.SetQuip` push it, and the API exposes `POST /quip`
(set text), `GET /quip` (current text) and `POST /quip/rotate` (random
pick from `quips.txt`). Stored as `quip.png` + `quip.txt` under
`PersonalityDir`, re-pushed on device connect. Automatic rotation runs
on every device event (heartbeat/finished print), throttled to at most
one push per hour. Payload format follows the personality slots (RLE
pixels) — verify against the printer on first button press and fall
back to raw UTF-8 if the print comes out wrong.

**Related:** `0x0101 SetPersonalityWithMessage` (face + single message)
is implemented in the encoder but not exposed by the API either; could
share the same plumbing.

## Other backlog

- `/status`: add `last_print` timestamp — easier delivery confirmation
  than scraping add-on logs (came up while debugging the morning report).
- Chart endpoint: `GET /chart?entity=<ha-entity>&hours=24` — pull HA
  history server-side, draw a sparkline, no client-side PNG needed.
  (Alternative: HA-side matplotlib → base64 → `<img>` in HTML.)
- Button test: press the printer button while tailing add-on logs to
  see what (if anything) the bridge sends. Outcome decides whether the
  button can ever trigger server-side content (e.g. sudoku solution).
- Content generators register as `POST /print/{name}` siblings
  (`internal/xkcd`, `internal/wordle`, …) — only if 5+ accumulate;
  see the "separate add-on?" discussion from the sudoku work.
