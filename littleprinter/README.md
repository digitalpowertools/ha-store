# Little Printer add-on

> [!WARNING]
> **No authentication.** Anyone who can reach the add-on's port can print to
> your printer. It listens on `0.0.0.0` (via host networking) precisely so
> the Tailscale add-on can reach it — which means **it is also reachable
> from your LAN**.
>
> **Do not expose it to the public internet** (no port forwarding, no public
> reverse proxy). Keep access limited to your tailnet/LAN.

A Home Assistant add-on packaging of the [littleprinter](https://github.com/digitalpowertools/ha-store)
Go server — a single-device replacement for the Sirius / BERG Cloud
backend. The source in this folder **is** the add-on: HA builds the Docker
image straight from it.

## Install

This add-on lives in the [`digitalpowertools/ha-store`](https://github.com/digitalpowertools/ha-store)
add-on repository — no file copying needed:

1. On the Pi: **Settings → Add-ons → ⋮ → Repositories** → add
   `https://github.com/digitalpowertools/ha-store`
2. **Little Printer** appears in the store → **Install** (compiles the Go
   binary on first build — be patient on a Pi)
3. Open **Configuration** and set:
   - `claim_code` — the code the printer prints on reset
   - `device_address` — optional; empty accepts the first device that pairs
   - `port` — defaults to `8080` (bound on the host via host networking)
4. Start the add-on. Check its logs for
   `littleprinter: listening on 0.0.0.0:8080`.

**Updates:** edit the source, bump `version` in `config.yaml`, commit and
push — GitHub Actions builds and publishes the images, then check
**Settings → Add-ons → Updates** in the HA UI (wait for the action to
finish; updates are a quick image pull now, no compiling).
See `CHANGELOG.md` for version history.

The **bridge** itself, being on the same LAN, talks to the HA device
directly — point it at the HA host (IP or a hostname your local DNS
provides). If the flashed bridge insists on `wss://` with a valid cert,
see the revival guide's DNS-override + TLS notes (in the private
planning repo).

## Expose it to the tailnet (Tailscale add-on Serve)

With the official Tailscale add-on installed (and MagicDNS + HTTPS certs
enabled in the Tailscale admin console), add a service in the Tailscale
add-on's **Serve** page:

| Field | Value |
|---|---|
| Service name | `svc:sirius` |
| Target | `http://127.0.0.1:8080` |
| Protocol | `https` |
| Port | `443` |

The add-on runs on the host network, so `127.0.0.1:8080` from the Tailscale
add-on reaches this service. You get `https://<host>.tailxxxx.ts.net` with
an auto-provisioned cert — reachable from any tailnet device.

## Quick test

```bash
# from a tailnet device:
curl https://<host>.tailxxxx.ts.net/healthz
# or on the LAN:
curl http://<ha-host>:8080/healthz

# print something:
curl -X POST -H "Content-Type: text/plain" \
     --data "hello from Home Assistant" \
     http://<ha-host>:8080/print

# print HTML (see "HTML printing" below):
curl -X POST -H "Content-Type: text/html" \
     --data '<h1>Good Morning</h1><p>11°C 🌧</p>' \
     http://<ha-host>:8080/print
```

The API and the web UI at `/` are unauthenticated by design — they're only
reachable inside the tailnet (or the LAN). Don't port-forward them.

## HTML printing

`POST /print` with `Content-Type: text/html` renders a pragmatic subset of
HTML **directly to the pixel buffer** — no browser, no PNG intermediate. The
layout model is a vertical stack of blocks; there is no flex, grid, floats
or positioning, and colors are meaningless on 1-bit paper (unsupported CSS
is ignored, unknown elements are transparent containers).

Supported:

- **Structure:** `h1`–`h4`, `p`, `br`, `hr`, `ul`/`ol`/`li`,
  `blockquote`, `pre`, and simple `table`s (no colspan/rowspan; header
  rows via `<th>` get a rule underneath; columns auto-shrink their font
  when content doesn't fit the paper)
- **Inline:** `b`/`strong`, `i`/`em`, `code`/`tt`, entities, and
  **emoji** (embedded monochrome Noto Emoji; ZWJ sequences render as
  their components)
- **Images:** `<img src="data:image/png;base64,...">` — embedded data
  only, external URLs are never fetched; images are scaled to the paper
  width and Atkinson-dithered
- **CSS** (via `style` attributes): `text-align`, `font-size: Npx`,
  `margin(-top/bottom/left)`, `padding-left`,
  `border-bottom: 1px dashed|solid` — the classic BERG rule look

## Daily sudoku

`POST /print/sudoku` generates and prints a sudoku directly — no image
round-trip, crisp grid lines and digits drawn straight onto the pixel
buffer. The puzzle is derived from the date, so it's the same puzzle
all day and requires no storage:

```bash
curl -X POST 'http://<ha-host>:8080/print/sudoku?difficulty=hard'
curl 'http://<ha-host>:8080/sudoku.png' -o today.png   # preview, no print
curl -X POST 'http://<ha-host>:8080/print/sudoku?solution=1&date=2026-11-19'  # reprint yesterday's solution
```

Query params: `difficulty=easy|medium|hard` (default medium),
`date=YYYY-MM-DD`, `solution=1`.

## Daily nonogram

`POST /print/nonogram` works the same way: a daily nonogram (picross)
puzzle, deterministic per date and difficulty, with a guaranteed
unique solution (verified by line-solving before it's accepted).
Sizes: easy 5×5, medium 6×6, hard 7×7 — 7×7 fills the 384px paper
about as tightly as a sudoku.

```bash
curl -X POST 'http://<ha-host>:8080/print/nonogram?difficulty=easy'
curl 'http://<ha-host>:8080/nonogram.png' -o today.png   # preview, no print
curl -X POST 'http://<ha-host>:8080/print/nonogram?solution=1&date=2026-11-19'
```

Query params: `difficulty=easy|medium|hard` (default medium),
`date=YYYY-MM-DD`, `solution=1`.

Example HA automation (see `examples/` for a full morning report):

```yaml
rest_command:
  little_printer_html:
    url: http://localhost:8080/print
    method: POST
    content_type: text/html
    payload: >-
      <h1 style="border-bottom:1px dashed #333">Good Morning</h1>
      <p>{{ states('weather.home') | capitalize }},
      {{ state_attr('weather.home', 'temperature') }}°C</p>
```

## A "start of the day" report (weather + sun)

This is a complete walkthrough for a small daily report: today's date, the
current weather, and when the sun rises and sets. Everything is composed in
Home Assistant — the printer server stays a dumb renderer. Later sections
(calendar, bins, transit…) can be added the same way: one HTML block per
topic.

### 1. Add the rest command

In `configuration.yaml` (or a package file):

```yaml
rest_command:
  little_printer_html:
    url: http://localhost:8080/print
    method: POST
    content_type: text/html
    verify_ssl: false
```

If the add-on is reached through the Tailscale Serve proxy, use that
`https://…ts.net` URL instead — any host that can reach `/print` works.

### 2. Add the automation

The trigger prints at 07:00 daily. The payload is a Jinja template; keep it
valid HTML and lean on `<h3>` + `border-bottom` for section rules.

```yaml
automation:
  - id: little_printer_start_of_day
    alias: "Little Printer: start of the day"
    trigger:
      - platform: time
        at: "07:00:00"
    action:
      - service: rest_command.little_printer_html
        data:
          payload: >-
            <h1 style="border-bottom:1px dashed #333">Start of the Day</h1>

            <p><b>{{ now().strftime('%A, %d %B %Y') }}</b></p>

            <h3 style="border-bottom:1px solid #000">Weather</h3>
            <p>Now: {{ state_attr('weather.home', 'temperature') }}°C,
            {{ states('weather.home') | capitalize }}</p>
            {% set hi = state_attr('weather.home', 'forecast') %}
            {% if hi %}
            <p>Today: high
            {{ (hi | selectattr('datetime', 'contains', now().strftime('%Y-%m-%d')) | list | first | default({})) .temperature | default('?') }}°C</p>
            {% endif %}

            <h3 style="border-bottom:1px solid #000">Sun</h3>
            <p>🌅 {{ state_attr('sun.sun', 'next_rising') | as_datetime | as_local | strftime('%H:%M') }}
            · 🌇 {{ state_attr('sun.sun', 'next_setting') | as_datetime | as_local | strftime('%H:%M') }}</p>
            {% set rise = state_attr('sun.sun', 'next_rising') | as_datetime %}
            {% set set = state_attr('sun.sun', 'next_setting') | as_datetime %}
            <p>Daylight: {{ ((set - rise).total_seconds() / 3600) | round(1) }} h</p>

            <p style="text-align:right">{{ ['Have a great day', 'Make it count', 'Coffee first'] [now().weekday() % 3] }} ☀️</p>
    mode: single
```

A note on the sun math: `sun.sun`'s `next_rising`/`next_setting` are the
*next* events after *now*, so early-morning prints show today's sunrise but
tonight's sunset — that's the useful pairing for a morning report. The
"Daylight" line is computed from the same pair so the numbers always agree.

### 3. Test it without waiting for 07:00

In **Developer Tools → Actions**, run `rest_command.little_printer_html`
with the payload from the automation (paste it as `payload:` under the
service data). Tweak the template until the paper looks right, then
reload automations.

If the printer is offline the print is **queued automatically** and prints
when the bridge reconnects — a 07:00 report isn't lost if the bridge was
asleep.

### 4. Growing the report

Each topic is just another block; sections wrap to a new page of paper
automatically (the buffer is up to 10000px tall):

- **Calendar:** loop over `state_attr('calendar.home', 'events')` — see
  `examples/morning_report.yaml` for a working `<ul>` loop with times.
- **Bins / waste:** a `{% if %}` on your waste-collection sensor.
- **Charts:** any PNG can be inlined as a base64 data URI — generate one
  with the **apexcharts-card → camera snapshot** trick or a small script
  that renders `history_stats` data.

## MCP (agent access)

The add-on exposes a [Model Context Protocol](https://modelcontextprotocol.io)
server at `/mcp` (streamable HTTP), sharing the same bridge hub as the HTTP
API — queued prints and personality faces behave identically. This lets AI
agents print via tool calls instead of hand-rolled curl commands.

Exposed tools:

| Tool | Description |
|---|---|
| `print_text` | Plain text; optional `bubble` (speech balloon) and `face` |
| `print_html` | The HTML subset described above |
| `print_sudoku` | `difficulty`, `date` (YYYY-MM-DD), `solution`, `face` |
| `print_nonogram` | `difficulty`, `date`, `solution`, `face` |
| `set_quip` | Set the button-press quip (`text`) |
| `get_quip` | Read the current button-press quip |
| `rotate_quip` | Push a random quip from the pool |
| `printer_status` | Bridge/device connection state, queued prints |

Smoke test with raw JSON-RPC:

```bash
curl -s -X POST http://<ha-host>:8080/mcp \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
curl -s -X POST http://<ha-host>:8080/mcp \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call",
       "params":{"name":"print_text","arguments":{"text":"hello from mcp","face":false}}}'
```

To use it from [OpenCode](https://opencode.ai), add a remote server to the
config:

```jsonc
{
  "mcp": {
    "servers": {
      "littleprinter": {
        "type": "remote",
        "url": "http://<ha-host>.tailxxxx.ts.net:8080/mcp"
      }
    }
  }
}
```

The endpoint is unauthenticated like the rest of the API — keep it on the
tailnet/LAN only.

## Notes

- The service listens on `0.0.0.0:<port>` inside the add-on because the
  config file is rendered from the HA options.
- `/share/littleprinter` is mapped into the container if you ever need
  persistent scratch space; state is otherwise in memory.
