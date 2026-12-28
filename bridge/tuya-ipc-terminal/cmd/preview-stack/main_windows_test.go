package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestPreviewReportsViewerAndCameraReadinessSeparately(t *testing.T) {
	for _, tc := range []struct {
		body string
		code int
		want string
	}{
		{`{"ready":false}`, 200, "Waiting for the camera feed."},
		{`{"ready":true}`, 200, "Camera feed ready."},
		{`{"ready":null}`, 200, "Camera feed status unavailable."},
		{`{"ready":"true"}`, 200, "Camera feed status unavailable."},
		{`{"ready":true}`, 503, "Camera feed status unavailable."},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.code)
			w.Write([]byte(tc.body))
		}))
		got := ingestStatus(context.Background(), server.Client(), server.URL)
		server.Close()
		if got != tc.want {
			t.Fatalf("status %d, response %s: got %q, want %q", tc.code, tc.body, got, tc.want)
		}
	}
}

func TestPreviewPortProbeRejectsWildcardAndLoopbackListeners(t *testing.T) {
	config := exclusiveListenConfig()
	for _, address := range []string{":0", "127.0.0.1:0"} {
		t.Run(address, func(t *testing.T) {
			owner, err := net.Listen("tcp", address)
			if err != nil {
				t.Fatal(err)
			}
			port := owner.Addr().(*net.TCPAddr).Port
			probe, err := config.Listen(context.Background(), "tcp", ":"+strconv.Itoa(port))
			owner.Close()
			if err == nil {
				probe.Close()
				t.Fatal("exclusive probe accepted an occupied port")
			}
		})
	}
}

func TestPreviewJobClosesLauncherAndItsDescendant(t *testing.T) {
	job, err := createJob()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if job != 0 {
			windows.CloseHandle(job)
		}
	})
	root := t.TempDir()
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	const script = `$child = Start-Process -FilePath powershell.exe -WindowStyle Hidden -PassThru -ArgumentList '-NoProfile','-Command','Start-Sleep -Seconds 30'; [IO.File]::WriteAllText('child.pid', [string]$child.Id); $child.WaitForExit()`
	parent, err := startInJob(job, root, powershell, "-NoProfile", "-NonInteractive", "-Command", script)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(parent)
	var raw []byte
	for deadline := time.Now().Add(7 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		raw, err = os.ReadFile(filepath.Join(root, "child.pid"))
		if err == nil && len(raw) > 0 {
			break
		}
	}
	pid, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 32)
	if err != nil {
		t.Fatal("test launcher did not create its child")
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(child)
	if err := windows.CloseHandle(job); err != nil {
		t.Fatal(err)
	}
	job = 0
	for _, process := range []windows.Handle{parent, child} {
		if state, err := windows.WaitForSingleObject(process, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Fatal("a fixture process was still running after closing the launcher job")
		}
	}
}
