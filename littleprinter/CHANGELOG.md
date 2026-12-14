# Changelog

## 1.5.4

- **Fixed: queued prints flushed too early.** The busy flag was cleared
  on *any* device event, but heartbeats and short-lived event codes
  arrive while a print is still running — so the next queued job was
  flushed into a busy printer and rejected (return code 48). The hub
  now tracks the in-flight command id and flushes the next queued job
  only when that command's response arrives (rc=0 finished, non-zero
  rejected).

## 1.5.3

- **Fixed: back-to-back queued prints dropped.** `flushPending` sent
  every queued job in one go; the printer prints one command at a time
  and silently drops overlapping ones, so all but the first were lost.
  Now one job is flushed per idle signal, with the busy flag set until
  the printer is free again.

## 1.5.2

- **New: MCP quip tools.** The MCP server gains `set_quip`, `get_quip`,
  and `rotate_quip`, so agents can manage the button-press quip via
  tool calls. (README also gains the previously missing
  `print_nonogram` row.)

## 1.5.1

- **New: button-press quips (`SetQuip` 0x0202).** Pressing the
  printer's button now prints the stored personality face plus a quip
  stored in flash — no server contact, like the original BERG
  behavior. `POST /quip` sets it, `GET /quip` reads it, and
  `POST /quip/rotate` pushes a random pick from `quips.txt` (one quip
  per line, in the personality dir). Automatic rotation runs on
  printer activity, throttled to once per hour.
- Note: the quip payload format is unverified against hardware; if the
  button print comes out garbled, compare `EncodeQuip` against the
  firmware dump.

## 1.5.0

- **New: MCP server.** The add-on now exposes a Model Context Protocol
  endpoint at `/mcp` (streamable HTTP) so agents can print via tool
  calls: `print_text`, `print_html`, `print_sudoku`, and
  `printer_status`. It shares the bridge hub with the HTTP API, so
  queued prints and personality faces behave identically. See the
  README's "MCP (agent access)" section.
- **New: daily nonograms.** `POST /print/nonogram` prints a picross
  puzzle, deterministic per date and difficulty (easy 5×5, medium 6×6,
  hard 7×7), unique-solution verified. `GET /nonogram.png` previews
  without printing, `solution=1` prints the solved grid, and the MCP
  server gains a matching `print_nonogram` tool.

- **New: MCP server.** The add-on now exposes a Model Context Protocol
  endpoint at `/mcp` (streamable HTTP) so agents can print via tool
  calls: `print_text`, `print_html`, `print_sudoku`, and
  `printer_status`. It shares the bridge hub with the HTTP API, so
  queued prints and personality faces behave identically. See the
  README's "MCP (agent access)" section.

## 1.4.2

- **Fix: add-on crash on concurrent prints.** Event-driven queue
  flushes (added in 1.4.1) could overlap API-driven prints, and
  gorilla/websocket panics on concurrent writes to the same
  connection — taking the whole add-on down. All bridge-websocket
  writes are now serialized through a dedicated write mutex.
- **Fix: photo prints could OOM the bridge.** A dense photo at full
  paper height encodes to ~560 KB of payload, which the 29 MB-RAM
  bridge daemon may not survive. Photos are now auto-scaled until the
  payload fits a 256 KB budget (text/reports are mostly white and
  unaffected), and a hard 512 KB guard rejects anything larger.

## 1.4.1

- **Fix: back-to-back prints could be silently dropped.** The printer
  executes one command at a time and ignores a second command sent
  while paper is moving — so the daily report's sudoku never printed.
  The bridge hub now tracks in-flight prints, queues overlapping jobs,
  and flushes them on the next device event (heartbeat or did-print).
- Device event payloads are now logged with their event code, to help
  identify `DID_PRINT` on real hardware.

## 1.4.0

- **Daily sudoku**: `POST/GET /print/sudoku` generates and prints a
  sudoku directly on the pixel canvas (crisp grid, no dithering
  artifacts). Puzzles are deterministic per date and difficulty —
  `?difficulty=easy|medium|hard`, `?date=YYYY-MM-DD` for reprints,
  `?solution=1` to print the solution. All puzzles have exactly one
  solution (verified by construction). `GET /sudoku.png` previews
  without printing. No external services: the puzzle is derived from
  a hash of the date.

## 1.3.0

- **HTML printing**: `POST /print` with `Content-Type: text/html` renders
  a pragmatic HTML subset directly to the pixel buffer — no browser, no
  PNG intermediate. Supported: headings, paragraphs, lists, rules,
  blockquotes, `pre` blocks, simple tables (with automatic font shrink),
  inline bold/italic/mono, `text-align`/`font-size`/margins/`border-bottom`
  (dashed rules!), and `<img>` with base64 data URIs (dithered). Emoji
  render via an embedded monochrome Noto Emoji font (~2 MB added to the
  binary). See the README's "HTML printing" section for the exact subset,
  plus a start-of-the-day report walkthrough for Home Assistant.

## 1.2.3

- **Custom personalities**: new Personality tab in the web UI (and
  `POST /personality` API) to upload the four images the printer stores
  in its flash — face, "nothing to print", "cannot see bridge",
  "cannot see internet". Ported from sirius's `SetPersonality` (0x0102)
  encoder branch (sirius had the protocol support but no upload UI).
- Stored under `/data/personality` and **re-pushed automatically every
  time the printer reconnects** (survives printer resets and add-on
  restarts). `POST /personality/push` re-pushes manually.
- Note: like the original BERG app, pushing replaces the BERG-era
  faces — upload the originals if you want to keep them.

## 1.2.2

- **Face toggle**: `POST /print?face=no` (and checkboxes in the web UI)
  send `SetDeliveryAndPrintNoFace` (0x11) — skip the printer's stored
  personality face for a single print. Default remains face-on.
- **Speech balloon**: `POST /print?bubble=1` (text only, plus a checkbox
  in the web UI) renders the message inside a bordered speech balloon
  with a tail, BERG-app style. Pure rasterization — nothing in the
  protocol requires it.

## 1.2.1

- Packaging: the supervisor now **pulls prebuilt images** from
  `ghcr.io/digitalpowertools/littleprinter-{arch}` instead of compiling on
  the device — updates no longer hammer the Pi's CPU/RAM/SD card (which
  could make Home Assistant unresponsive for many minutes).
- Images are built and pushed automatically by GitHub Actions on every
  push to `main` (`.github/workflows/docker.yml`); `build-images.sh` is
  the manual fallback.
- First-time setup: after the first push, make the ghcr packages public
  (GitHub → your profile → Packages → littleprinter-* → Package settings)
  so the supervisor can pull them anonymously.

## 1.2.0

- Text printed through the web UI and `/print` (text body) is now rendered
  at **30px** like the original sirius server
  (`sirius/coding/default_template.html` used font-size 30px Helvetica);
  the previous 7×13 bitmap font was ~2mm tall on paper.
- Uses the embedded Go Regular typeface (no new dependencies); word-wrap
  is based on measured text width.
- New option `text_size` (optional, default 30) to adjust text size
  without rebuilding.

## 1.1.2

- Fix: the bridge's WebSocket upgrade was rejected with **403 Forbidden**.
  The bridge's ws4py client sends an `Origin` header that includes the
  port while its `Host` header omits it, so gorilla's default same-origin
  check always failed. All origins are now accepted — the endpoint is
  LAN-only and carries no credentials.

## 1.1.1

- Fix: the bridge-facing WebSocket endpoint was never registered, so the
  bridge (which hard-codes `/api/v1/connection`; configured URL paths are
  ignored by its firmware) got a 404 and could never connect.
  Both `/api/v1/connection` and `/bridge` are now served.

## 1.1.0

- New **web UI** (server root): print text and images from a browser,
  no curl needed.
- Removed token auth on `/print` and `/status` — the service is meant to
  be reached over the LAN/tailnet only.

## 1.0.0

- Initial add-on packaging of the littleprinter Go server.
- Config rendered from HA add-on options into `/data/config.json` at start.
- Host networking with configurable port (default 8080), designed to pair
  with the Tailscale add-on Serve feature.

## 1.2.4

- Fix speech-balloon rendering: the text canvas's white margins were
  painted over the bubble's right/bottom border, and a bad inset
  parameter (4 instead of 0.12) mirrored the white inner tail triangle
  through the centroid, erasing the tail and notching the border.
  Text is now cropped to its ink bounding box and the bubble is sized
  from it.
