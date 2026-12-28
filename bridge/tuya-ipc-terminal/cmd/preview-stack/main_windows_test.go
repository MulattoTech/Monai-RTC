package main

import (
	"context"
	"errors"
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

func TestPreviewLANRequiresAnExplicitPrivateSubnet(t *testing.T) {
	off, err := parseLANBinding("", "")
	if err != nil || off.address.IsValid() {
		t.Fatal("LAN viewing must be opt-in")
	}
	lan, err := parseLANBinding("192.168.4.10", "192.168.4.0/24")
	if err != nil || lan.address.String() != "192.168.4.10" || lan.network.String() != "192.168.4.0/24" {
		t.Fatalf("private bind was rejected: %v", err)
	}
	for _, invalid := range [][2]string{
		{"192.168.4.10", ""},
		{"", "192.168.4.0/24"},
		{"192.168.4.10", "192.168.3.0/24"},
		{"192.168.4.10", "192.168.4.1/24"},
		{"192.168.4.10", "0.0.0.0/0"},
		{"192.168.4.10", "192.168.0.0/15"},
		{"127.0.0.1", "127.0.0.0/8"},
		{"fd00::1", "fd00::/64"},
	} {
		if _, err := parseLANBinding(invalid[0], invalid[1]); err == nil {
			t.Errorf("accepted LAN bind %v", invalid)
		}
	}
}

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

func TestPreviewRestartsOneServiceWithoutStoppingTheOthers(t *testing.T) {
	for _, service := range []string{"Camera bridge", "Viewer", "LAN viewer"} {
		t.Run(service, func(t *testing.T) {
			testPreviewServiceRestart(t, service)
		})
	}
}

func testPreviewServiceRestart(t *testing.T, failing string) {
	t.Helper()
	root := t.TempDir()
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	startFixture := func(job windows.Handle) (windows.Handle, error) {
		return startInJob(job, root, powershell, "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 30")
	}
	stackJob, err := createJob()
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(stackJob)
	media, err := startFixture(stackJob)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(media)

	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ready.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	startBridge := func() (*previewProcess, error) { return openPreviewProcess(startFixture) }
	startViewer := func() (*previewProcess, error) { return openViewer(ctx, ready.Client(), ready.URL, startFixture) }
	bridge, err := startBridge()
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := startViewer()
	if err != nil {
		bridge.close()
		t.Fatal(err)
	}
	lan, err := startViewer()
	if err != nil {
		viewer.close()
		bridge.close()
		t.Fatal(err)
	}
	services := []previewService{
		{name: "Camera bridge", process: bridge, open: startBridge, started: time.Now()},
		{name: "Viewer", process: viewer, open: startViewer, started: time.Now()},
		{name: "LAN viewer", process: lan, open: startViewer, started: time.Now()},
	}
	failedIndex := 0
	healthy := []windows.Handle{media}
	for i, service := range services {
		if service.name == failing {
			failedIndex = i
		} else {
			healthy = append(healthy, service.process.process)
		}
	}
	if err := windows.TerminateProcess(services[failedIndex].process.process, 1); err != nil {
		for _, service := range services {
			service.process.close()
		}
		t.Fatal(err)
	}

	restarted := make(chan int, 1)
	finished := make(chan error, 1)
	open := services[failedIndex].open
	attempts := 0
	services[failedIndex].open = func() (*previewProcess, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("fixture launch failure")
		}
		replacement, err := open()
		if err == nil {
			restarted <- attempts
		}
		return replacement, err
	}
	go func() {
		finished <- supervisePreview(ctx, media, services, func() {})
	}()
	select {
	case attempts := <-restarted:
		if attempts != 2 {
			t.Fatalf("%s restarted after %d attempts, want 2", failing, attempts)
		}
	case err := <-finished:
		t.Fatalf("preview stopped during %s recovery: %v", failing, err)
	case <-ctx.Done():
		t.Fatalf("%s was not restarted", failing)
	}
	for _, process := range healthy {
		if done, err := processExited(process); err != nil || done {
			t.Fatalf("a healthy service stopped during %s recovery: %v", failing, err)
		}
	}
	cancel()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("preview did not shut down after cancellation")
	}
}

func TestPreviewServiceRetriesAtOneTwoAndFourSecondsThenReportsFailure(t *testing.T) {
	cause := errors.New("fixture launch failure")
	attempts := 0
	start := time.Unix(100, 0)
	service := previewService{name: "Camera bridge", open: func() (*previewProcess, error) {
		attempts++
		return nil, cause
	}}
	if err := service.check(start); err != nil {
		t.Fatal(err)
	}
	for index, offset := range []time.Duration{time.Second, 3 * time.Second, 7 * time.Second} {
		at := start.Add(offset)
		if err := service.check(at.Add(-time.Millisecond)); err != nil || attempts != index {
			t.Fatalf("bridge retried too early: count %d, error %v", attempts, err)
		}
		if err := service.check(at); err != nil || attempts != index+1 {
			t.Fatalf("bridge did not retry at %v: count %d, error %v", offset, attempts, err)
		}
		if index < 2 {
			if err := service.check(at); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := service.check(start.Add(8 * time.Second)); !errors.Is(err, cause) || attempts != 3 {
		t.Fatalf("retry budget did not stop: count %d, error %v", attempts, err)
	}
}
