package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type DockerRuntime struct {
	Image           string
	HostLibraryPath string // absolute host path for sibling mounts; empty = use Abs(spec.LibraryPath)
	HostDataDir     string // absolute host data dir; empty = use Abs(spec.StateDir)
	DialHost        string // host to dial published ports; empty = 127.0.0.1
}

func (r *DockerRuntime) mountSources(spec WorkerSpec, libAbs, stateAbs string) (string, string, string) {
	lib := libAbs
	if r.HostLibraryPath != "" {
		lib = r.HostLibraryPath
	}
	state := stateAbs
	if r.HostDataDir != "" {
		state = filepath.Join(r.HostDataDir, spec.ClientID)
	}
	return lib, state, filepath.Join(state, "mpd-password.conf")
}

func (r *DockerRuntime) dialAddr(tcpPort int) string {
	host := r.DialHost
	if host == "" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("%s:%d", host, tcpPort)
}

func (r *DockerRuntime) Start(spec WorkerSpec) (Endpoint, error) {
	name := "mpd-" + spec.ClientID
	libAbs, err := filepath.Abs(spec.LibraryPath)
	if err != nil {
		return Endpoint{}, err
	}
	stateAbs, err := filepath.Abs(spec.StateDir)
	if err != nil {
		return Endpoint{}, err
	}
	if err := os.MkdirAll(filepath.Join(stateAbs, "playlists"), 0o755); err != nil {
		return Endpoint{}, err
	}
	confPath := filepath.Join(stateAbs, "mpd-password.conf")
	if err := os.WriteFile(confPath, []byte(passwordFragment(spec)), 0o600); err != nil {
		return Endpoint{}, err
	}
	libSource, stateSource, confSource := r.mountSources(spec, libAbs, stateAbs)
	args := []string{
		"run", "-d", "--name", name,
		"--label", "mpd-service=true",
		"--label", "client=" + spec.ClientID,
		"-p", fmt.Sprintf("%d:6600", spec.TCPPort),
		"-p", fmt.Sprintf("%d:8000", spec.StreamPort),
		"-v", libSource + ":/music:ro",
		"-v", stateSource + ":/state",
		"-v", confSource + ":/etc/mpd-password.conf:ro",
		r.Image,
	}
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return Endpoint{}, fmt.Errorf("docker run %s: %w: %s", name, err, out)
	}
	if err := waitMPD(r.dialAddr(spec.TCPPort)); err != nil {
		_ = r.Stop(name)
		return Endpoint{}, fmt.Errorf("mpd %s not ready: %w", name, err)
	}
	if err := sendUpdate(r.dialAddr(spec.TCPPort), spec.Password); err != nil {
		_ = r.Stop(name)
		return Endpoint{}, fmt.Errorf("mpd %s update failed: %w", name, err)
	}
	return Endpoint{ID: name, TCPPort: spec.TCPPort, StreamPort: spec.StreamPort}, nil
}

func (r *DockerRuntime) Stop(id string) error {
	// Graceful stop first: SIGTERM lets MPD save state (queue, position)
	// to /state before exiting. Plain rm afterwards.
	out, err := exec.Command("docker", "stop", "-t", "5", id).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker stop %s: %w: %s", id, err, out)
	}
	out, err = exec.Command("docker", "rm", id).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker rm %s: %w: %s", id, err, out)
	}
	return nil
}

func waitMPD(addr string) error {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if err == nil {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			line, err := bufio.NewReader(conn).ReadString('\n')
			_ = conn.Close()
			if err == nil && strings.Contains(line, "OK") {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for %s", addr)
}

func sendUpdate(addr string, password string) error {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	reader := bufio.NewReader(conn)
	if _, err := reader.ReadString('\n'); err != nil { // consume "OK MPD ..." greeting
		return err
	}
	if password != "" {
		if _, err := fmt.Fprintf(conn, "password %q\n", password); err != nil {
			return err
		}
		if err := readUntilOK(reader); err != nil {
			return err
		}
	}
	if _, err := conn.Write([]byte("update\n")); err != nil {
		return err
	}
	return readUntilOK(reader) // skips "updating_db: N" line
}

func readUntilOK(r *bufio.Reader) error {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if strings.HasPrefix(line, "ACK") {
			return fmt.Errorf("mpd: %s", strings.TrimSpace(line))
		}
		if strings.Contains(line, "OK") {
			return nil
		}
	}
}

func passwordFragment(spec WorkerSpec) string {
	return fmt.Sprintf("password %q\n", spec.Password+"@read,add,control,admin")
}

func (r *DockerRuntime) CleanupOrphans() error {
	out, err := exec.Command("docker", "ps", "-aq", "--filter", "label=mpd-service=true").CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker ps: %w: %s", err, out)
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return nil
	}
	out, err = exec.Command("docker", append([]string{"stop", "-t", "5"}, ids...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker stop orphans: %w: %s", err, out)
	}
	out, err = exec.Command("docker", append([]string{"rm"}, ids...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker rm orphans: %w: %s", err, out)
	}
	return nil
}
