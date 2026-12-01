---
name: onvif-rtsp-diagnostics
description: Diagnose ONVIF and RTSP camera problems on a local network with the hti CLI. Use when a camera is not discovered, authentication fails, RTSP returns 401/404/timeout, video never shows a first frame, packet loss is high, or an acceptance report is needed.
---

# ONVIF / RTSP Diagnostics with hti

`hti` is the open CLI for the free Happytime Inspector engine. The engine runs
locally and performs the ONVIF and RTSP work; `hti` starts it on demand.

## Preconditions

1. Run `hti doctor`.
2. If the engine is missing, install it from
   https://www.happytimesoft.com/products/inspector/
3. Confirm the host is on the same L2 network as the cameras, or has a route
   to them.

## Workflow

### 1. Discover and measure

```bash
hti scan --out scan.json --user admin --pass secret --duration 10
```

Manual host when multicast is blocked:

```bash
hti scan --out scan.json --host 192.168.1.64 --user admin --pass secret
```

The scan probes every media profile and returns first frame, packet loss, and
jitter per stream. Use `--no-streams` for inventory only.

### 2. Explain

Read `devices[].findings[]` and `devices[].streams[]`. Report one root cause
with evidence: ONVIF fault, RTSP status, SDP line, or measured values.

Verdict rules:

- any `critical` finding: fail
- any `warn` finding: warn
- otherwise: pass

### 3. Report

```bash
hti report --input scan.json --project "Plant 2" --site "Building A" \
  --engineer "Li Wei" --lang zh-CN --out report.html --pdf report.pdf
```

## Guardrails

- Read-only by default. `hti` does not move PTZ or change camera settings.
- Never print or store camera passwords in notes or reports.
- Do not scan networks the user has not confirmed.
- State uncertainty explicitly; a warning is not a pass.

## MCP tools

When running `hti mcp`, the available tools are:

- `get_status`
- `scan_network`
- `generate_report`
