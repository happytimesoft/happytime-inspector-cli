package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/happytimesoft/happytime-inspector-cli/internal/api"
)

type Manager struct {
	EnginePath string
	Port       int
	NoLaunch   bool
}

type Info struct {
	Running bool   `json:"running"`
	Path    string `json:"path"`
	PID     int    `json:"pid"`
	URL     string `json:"url"`
	Version string `json:"version"`
}

type pidFile struct {
	PID  int    `json:"pid"`
	Port int    `json:"port"`
	Path string `json:"path"`
}

func (m *Manager) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", m.Port)
}

func (m *Manager) Ensure(ctx context.Context) (*api.Client, api.Status, error) {
	client := api.NewForPort(m.Port)

	if status, err := client.Status(ctx); err == nil {
		if status.APIVersion > api.APIVersion {
			return nil, status, fmt.Errorf(
				"engine API version %d is newer than this CLI supports (%d); update hti",
				status.APIVersion, api.APIVersion)
		}
		return client, status, nil
	}

	if m.NoLaunch {
		return nil, api.Status{}, fmt.Errorf(
			"Happytime Inspector engine is not running on %s. Start it with "+
				"`htinspector serve`, or install it from https://www.happytimesoft.com/products/inspector/",
			m.URL())
	}

	path, err := m.Find()
	if err != nil {
		return nil, api.Status{}, err
	}
	if err := m.Start(path); err != nil {
		return nil, api.Status{}, err
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if status, err := client.Status(ctx); err == nil {
			return client, status, nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return nil, api.Status{}, fmt.Errorf(
		"engine did not become ready on %s; see %s", m.URL(), logPath())
}

func (m *Manager) Find() (string, error) {
	if m.EnginePath != "" {
		if fileExists(m.EnginePath) {
			return m.EnginePath, nil
		}
		return "", fmt.Errorf("engine not found at --engine path: %s", m.EnginePath)
	}

	if env := os.Getenv("HTINSPECTOR_PATH"); env != "" {
		if fileExists(env) {
			return env, nil
		}
		return "", fmt.Errorf("HTINSPECTOR_PATH points to a missing file: %s", env)
	}

	if path, err := exec.LookPath("htinspector"); err == nil {
		return path, nil
	}

	for _, candidate := range defaultPaths() {
		if fileExists(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf(
		"Happytime Inspector engine not found. Install it from " +
			"https://www.happytimesoft.com/products/inspector/ or pass --engine <path>")
}

func (m *Manager) Start(path string) error {
	cmd := exec.Command(path, "serve", "--port", strconv.Itoa(m.Port))
	configureCommand(cmd)

	logFile, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("cannot open engine log: %w", err)
	}
	defer logFile.Close()

	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start engine: %w", err)
	}

	info := pidFile{PID: cmd.Process.Pid, Port: m.Port, Path: path}
	_ = writePID(info)
	_ = cmd.Process.Release()
	return nil
}

func (m *Manager) Stop() error {
	info, err := readPID()
	if err != nil {
		return err
	}
	if info.PID <= 0 {
		return fmt.Errorf("no engine PID recorded")
	}

	process, err := os.FindProcess(info.PID)
	if err != nil {
		return fmt.Errorf("cannot find engine process: %w", err)
	}
	if err := process.Kill(); err != nil {
		return fmt.Errorf("cannot stop engine: %w", err)
	}
	_ = os.Remove(pidPath())
	return nil
}

func (m *Manager) Status(ctx context.Context) (Info, error) {
	info := Info{URL: m.URL()}
	if path, err := m.Find(); err == nil {
		info.Path = path
	}
	if pid, err := readPID(); err == nil {
		info.PID = pid.PID
	}

	client := api.NewForPort(m.Port)
	if status, err := client.Status(ctx); err == nil {
		info.Running = true
		info.Version = status.Version
	}
	return info, nil
}

func defaultPaths() []string {
	var paths []string
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("ProgramFiles"); dir != "" {
			paths = append(paths, filepath.Join(dir, "Happytime Inspector", "htinspector.exe"))
		}
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			paths = append(paths, filepath.Join(dir, "Programs", "Happytime Inspector", "htinspector.exe"))
		}
	case "darwin":
		paths = append(paths,
			"/Applications/Happytime Inspector.app/Contents/MacOS/htinspector",
			"/usr/local/bin/htinspector")
	default:
		paths = append(paths, "/usr/local/bin/htinspector", "/usr/bin/htinspector")
		if home, err := os.UserHomeDir(); err == nil {
			paths = append(paths, filepath.Join(home, ".local", "bin", "htinspector"))
		}
	}
	return paths
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dataDir() string {
	if dir, err := os.UserCacheDir(); err == nil {
		path := filepath.Join(dir, "happytime-inspector")
		_ = os.MkdirAll(path, 0o700)
		return path
	}
	return os.TempDir()
}

func pidPath() string {
	return filepath.Join(dataDir(), "engine.json")
}

func logPath() string {
	return filepath.Join(dataDir(), "engine.log")
}

func writePID(info pidFile) error {
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pidPath(), data, 0o600)
}

func readPID() (pidFile, error) {
	var info pidFile
	data, err := os.ReadFile(pidPath())
	if err != nil {
		return info, fmt.Errorf("engine PID file not found; start the engine first")
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("engine PID file is invalid: %w", err)
	}
	return info, nil
}
