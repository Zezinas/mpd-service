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

type DockerRuntime struct{ Image string }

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
	args := []string{
		"run", "-d", "--name", name,
		"--label", "mpd-service=true",
		"--label", "client=" + spec.ClientID,
		"-p", fmt.Sprintf("%d:6600", spec.TCPPort),
		"-p", fmt.Sprintf("%d:8000", spec.StreamPort),
		"-v", libAbs + ":/music:ro",
		"-v", stateAbs + ":/state",
		"-v", confPath + ":/etc/mpd-password.conf:ro",
		r.Image,
	}
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return Endpoint{}, fmt.Errorf("docker run %s: %w: %s", name, err, out)
	}
	if err := waitMPD(spec.TCPPort); err != nil {
		_ = r.Stop(name)
		return Endpoint{}, fmt.Errorf("mpd %s not ready: %w", name, err)
	}
	if err := sendUpdate(spec.TCPPort, spec.Password); err != nil {
		_ = r.Stop(name)
		return Endpoint{}, fmt.Errorf("mpd %s update failed: %w", name, err)
	}
	return Endpoint{ID: name, TCPPort: spec.TCPPort, StreamPort: spec.StreamPort}, nil
}

func (r *DockerRuntime) Stop(id string) error {
	out, err := exec.Command("docker", "rm", "-f", id).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker rm %s: %w: %s", id, err, out)
	}
	return nil
}

func waitMPD(tcpPort int) error {
	addr := fmt.Sprintf("127.0.0.1:%d", tcpPort)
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

func sendUpdate(tcpPort int, password string) error {
	addr := fmt.Sprintf("127.0.0.1:%d", tcpPort)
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
	out, err = exec.Command("docker", append([]string{"rm", "-f"}, ids...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker rm orphans: %w: %s", err, out)
	}
	return nil
}
