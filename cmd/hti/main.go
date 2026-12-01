package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/happytimesoft/happytime-inspector-cli/internal/api"
	"github.com/happytimesoft/happytime-inspector-cli/internal/engine"
	"github.com/happytimesoft/happytime-inspector-cli/internal/mcp"
)

const version = "0.1.0"

type globalOptions struct {
	EnginePath string
	Port       int
	JSON       bool
	NoLaunch   bool
}

func main() {
	opts, args, err := parseGlobal(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	if len(args) == 0 {
		usage()
		return
	}

	switch args[0] {
	case "help", "--help", "-h":
		usage()
	case "version", "--version", "-v":
		fmt.Println("hti", version)
	case "scan":
		runScan(opts, args[1:])
	case "report":
		runReport(opts, args[1:])
	case "doctor":
		runDoctor(opts)
	case "engine":
		runEngine(opts, args[1:])
	case "mcp":
		manager := newManager(opts)
		if err := mcp.Serve(context.Background(), manager); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`hti — Happytime Inspector CLI

Usage:
  hti [global options] <command> [options]

Commands:
  scan       Discover devices and measure streams
  report     Generate an HTML/PDF acceptance report
  doctor     Check the engine, version, and links
  engine     start | stop | status
  mcp        Run the stdio MCP server
  version    Print version

Global options:
  --engine <path>       Path to htinspector.exe
  --engine-port <port>  Local engine port (default 8787)
  --json                JSON output where supported
  --no-launch           Do not auto-start the engine

The free engine is required:
  https://www.happytimesoft.com/products/inspector/
`)
}

func parseGlobal(args []string) (globalOptions, []string, error) {
	opts := globalOptions{Port: api.DefaultPort}
	var rest []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--engine":
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("--engine requires a value")
			}
			i++
			opts.EnginePath = args[i]
		case "--engine-port":
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("--engine-port requires a value")
			}
			i++
			if _, err := fmt.Sscanf(args[i], "%d", &opts.Port); err != nil {
				return opts, nil, fmt.Errorf("invalid --engine-port: %s", args[i])
			}
		case "--json":
			opts.JSON = true
		case "--no-launch":
			opts.NoLaunch = true
		default:
			rest = append(rest, args[i])
		}
	}
	return opts, rest, nil
}

func newManager(opts globalOptions) *engine.Manager {
	return &engine.Manager{
		EnginePath: opts.EnginePath,
		Port:       opts.Port,
		NoLaunch:   opts.NoLaunch,
	}
}

func runScan(opts globalOptions, args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	host := fs.String("host", "", "device host; omit for discovery")
	port := fs.Int("port", 80, "ONVIF port")
	https := fs.Bool("https", false, "use HTTPS for ONVIF")
	iface := fs.String("interface", "", "network interface address for discovery")
	user := fs.String("user", "", "ONVIF username")
	pass := fs.String("pass", "", "ONVIF password")
	rtspUser := fs.String("rtsp-user", "", "RTSP username (defaults to ONVIF user)")
	rtspPass := fs.String("rtsp-pass", "", "RTSP password (defaults to ONVIF password)")
	profile := fs.String("profile", "", "only probe this profile token")
	timeout := fs.Int("timeout", 5, "discovery timeout in seconds")
	duration := fs.Int("duration", 5, "stream duration per profile in seconds")
	jobs := fs.Int("jobs", 8, "parallel devices")
	udp := fs.Bool("udp", false, "RTP over UDP")
	noStreams := fs.Bool("no-streams", false, "skip RTSP measurement")
	noProbe := fs.Bool("no-probe", false, "discovery only")
	lang := fs.String("lang", "en-US", "en-US or zh-CN")
	out := fs.String("out", "", "write scan JSON to this file")
	_ = fs.Parse(args)

	probe := *user != "" && !*noProbe
	streamProbe := probe && !*noStreams
	req := api.ScanRequest{
		Host:        *host,
		Port:        *port,
		HTTPS:       *https,
		Interface:   *iface,
		User:        *user,
		Pass:        *pass,
		RTSPUser:    *rtspUser,
		RTSPPass:    *rtspPass,
		Profile:     *profile,
		Lang:        *lang,
		Timeout:     *timeout,
		Duration:    *duration,
		Jobs:        *jobs,
		UDP:         *udp,
		StreamProbe: &streamProbe,
		Probe:       &probe,
	}

	manager := newManager(opts)
	client, _, err := manager.Ensure(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	raw, err := client.Scan(context.Background(), req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	if *out != "" {
		if err := os.WriteFile(*out, append(raw, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		if !opts.JSON {
			fmt.Println("JSON:", *out)
		}
		return
	}

	if opts.JSON {
		fmt.Println(string(raw))
		return
	}
	printScan(raw)
}

func printScan(raw json.RawMessage) {
	var doc struct {
		Count   int    `json:"count"`
		Warning string `json:"warning"`
		Devices []struct {
			Endpoint string `json:"endpoint"`
			Identity struct {
				Vendor string `json:"vendor"`
				Model  string `json:"model"`
				MAC    string `json:"mac"`
			} `json:"identity"`
			Onvif struct {
				Profiles []json.RawMessage `json:"profiles"`
			} `json:"onvif"`
			Streams []struct {
				Profile       string  `json:"profile"`
				Codec         string  `json:"codec"`
				Width         int     `json:"width"`
				Height        int     `json:"height"`
				FirstFrameMs  int     `json:"firstFrameMs"`
				PacketLossPct float64 `json:"packetLossPct"`
				JitterMs      float64 `json:"jitterMs"`
				Verdict       string  `json:"verdict"`
			} `json:"streams"`
			Verdict string `json:"verdict"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Println(string(raw))
		return
	}

	fmt.Printf("Found %d device(s)\n", doc.Count)
	if doc.Warning != "" {
		fmt.Printf("warning: %s\n", doc.Warning)
	}
	for _, dev := range doc.Devices {
		fmt.Printf("\n%s  %s %s", dev.Endpoint, dev.Identity.Vendor, dev.Identity.Model)
		if dev.Identity.MAC != "" {
			fmt.Printf("  %s", dev.Identity.MAC)
		}
		fmt.Printf("  [%s]\n", dev.Verdict)
		for _, stream := range dev.Streams {
			fmt.Printf("  %-20s %-5s %dx%d  first=%dms  loss=%.2f%%  jitter=%.2fms  %s\n",
				stream.Profile, stream.Codec, stream.Width, stream.Height,
				stream.FirstFrameMs, stream.PacketLossPct, stream.JitterMs, stream.Verdict)
		}
	}
}

func runReport(opts globalOptions, args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	input := fs.String("input", "", "scan JSON file")
	project := fs.String("project", "Camera Acceptance", "project name")
	site := fs.String("site", "", "site name")
	engineer := fs.String("engineer", "", "engineer name")
	date := fs.String("date", "", "YYYY-MM-DD")
	out := fs.String("out", "report.html", "output HTML path")
	pdf := fs.String("pdf", "report.pdf", "output PDF path")
	lang := fs.String("lang", "en-US", "en-US or zh-CN")
	_ = fs.Parse(args)

	if *input == "" {
		fmt.Fprintln(os.Stderr, "error: --input <scan.json> is required")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	var scan json.RawMessage = raw
	if !json.Valid(scan) {
		fmt.Fprintln(os.Stderr, "error: input is not valid JSON")
		os.Exit(1)
	}

	payload := map[string]any{
		"scan":     scan,
		"project":  *project,
		"site":     *site,
		"engineer": *engineer,
		"lang":     *lang,
	}
	if *date != "" {
		payload["date"] = *date
	}

	manager := newManager(opts)
	client, _, err := manager.Ensure(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	resp, err := client.Report(context.Background(), payload)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if resp.Warning != "" {
		fmt.Fprintln(os.Stderr, "warning:", resp.Warning)
	}

	if resp.HTML == "" {
		fmt.Fprintln(os.Stderr, "error: engine did not return an HTML report")
		os.Exit(1)
	}
	if err := download(client, resp.HTML, *out); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Println("HTML:", *out)

	if resp.PDF != "" && *pdf != "" {
		if err := download(client, resp.PDF, *pdf); err != nil {
			fmt.Fprintln(os.Stderr, "warning: PDF download failed:", err)
		} else {
			fmt.Println("PDF :", *pdf)
		}
	}
}

func download(client *api.Client, path, target string) error {
	data, err := client.Get(context.Background(), path)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(target); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	return os.WriteFile(target, data, 0o644)
}

func runDoctor(opts globalOptions) {
	manager := newManager(opts)
	path, findErr := manager.Find()
	info, _ := manager.Status(context.Background())

	fmt.Println("hti", version)
	if findErr != nil {
		fmt.Println("engine : not found")
		fmt.Println("        install from https://www.happytimesoft.com/products/inspector/")
	} else {
		fmt.Println("engine :", path)
	}
	fmt.Println("url    :", manager.URL())
	fmt.Println("running:", info.Running)
	if info.Version != "" {
		fmt.Println("version:", info.Version)
	}
	if info.Running {
		if status, err := api.NewForPort(opts.Port).Status(context.Background()); err == nil {
			fmt.Println("edition:", status.Edition)
			if status.Links["website"] != "" {
				fmt.Println("website:", status.Links["website"])
			}
			if status.Links["sales"] != "" {
				fmt.Println("sales  :", status.Links["sales"])
			}
		}
	}
}

func runEngine(opts globalOptions, args []string) {
	manager := newManager(opts)
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	switch sub {
	case "start":
		path, err := manager.Find()
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		if err := manager.Start(path); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("engine started:", manager.URL())
	case "stop":
		if err := manager.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Println("engine stopped")
	case "status":
		info, _ := manager.Status(context.Background())
		data, _ := json.MarshalIndent(info, "", "  ")
		fmt.Println(string(data))
	default:
		fmt.Fprintln(os.Stderr, "usage: hti engine start|stop|status")
		os.Exit(2)
	}
}
