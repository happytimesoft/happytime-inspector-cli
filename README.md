# Happytime Inspector CLI (`hti`)

Open-source CLI and MCP server for **Happytime Inspector**, the free
ONVIF/RTSP commissioning and acceptance report tool.

The engine is free but closed source. This repository contains only the
integration layer: it talks to the engine's local HTTP API, so it can be
built, tested, and extended without the proprietary SDK.

## Install the engine

Download and install the free engine:

https://www.happytimesoft.com/products/inspector/

The installer provides `htinspector.exe` and a local web UI. No license key or
activation is required.

## Install hti

```bash
go install github.com/happytimesoft/happytime-inspector-cli/cmd/hti@latest
```

Or download a release binary for Windows, macOS, or Linux.

## Usage

```bash
hti doctor
hti scan --user admin --pass secret --duration 10 --out scan.json
hti scan --host 192.168.1.64 --user admin --pass secret --out scan.json
hti report --input scan.json --project "Plant 2" --pdf report.pdf
hti engine status
hti engine stop
```

On Windows PowerShell, prefer `--out scan.json` over `> scan.json`; PowerShell
5.1 re-encodes redirected output as UTF-16.

`hti` finds the engine in this order:

1. `--engine <path>`
2. `HTINSPECTOR_PATH`
3. `htinspector` in `PATH`
4. the default install location

If the engine is not running, `hti` starts it hidden on
`http://127.0.0.1:8787` and reuses it for later commands.

## MCP

```json
{
  "mcpServers": {
    "htinspector": {
      "command": "hti",
      "args": ["mcp"]
    }
  }
}
```

Tools: `get_status`, `scan_network`, `generate_report`.

## Build

```bash
go build ./cmd/hti
go test ./...
```

## License

MIT for this integration layer. The Happytime Inspector engine is freeware,
not open source; see its EULA. Commercial SDK and source licenses are separate.

- Product: https://www.happytimesoft.com/products/inspector/
- SDKs: https://www.happytimesoft.com/product.html
- Sales: sales@happytimesoft.com
