package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func main() {
	address := flag.String("camera-ip", "", "use this camera IPv4 address for this launch only")
	lanAddress := flag.String("lan-address", "", "bind a read-only LAN viewer to this PC's private IPv4 address")
	lanNetwork := flag.String("lan-network", "", "allow the LAN viewer from this private subnet in CIDR notation")
	flag.Parse()
	if ip, err := netip.ParseAddr(*address); *address != "" && (err != nil || !ip.Is4()) {
		fmt.Fprintln(os.Stderr, "The camera IP override must be an IPv4 address.")
		os.Exit(2)
	}
	lan, err := parseLANBinding(*lanAddress, *lanNetwork)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := run(*address, lan); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type lanBinding struct {
	address netip.Addr
	network netip.Prefix
}

func parseLANBinding(address, network string) (lanBinding, error) {
	if address == "" && network == "" {
		return lanBinding{}, nil
	}
	ip, ipErr := netip.ParseAddr(address)
	subnet, networkErr := netip.ParsePrefix(network)
	if ipErr == nil && networkErr == nil && ip.Is4() && subnet == subnet.Masked() && subnet.Contains(ip) {
		for _, block := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
			private := netip.MustParsePrefix(block)
			if subnet.Bits() >= private.Bits() && private.Contains(subnet.Addr()) {
				return lanBinding{address: ip, network: subnet}, nil
			}
		}
	}
	return lanBinding{}, errors.New("use both -lan-address and -lan-network with the PC's private IPv4 address and its home subnet")
}

func run(address string, lan lanBinding) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Dir(executable)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	instance, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Local\Monai-RTC-Preview`))
	if instance != 0 {
		defer windows.CloseHandle(instance)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return errors.New("a Monai-RTC preview launcher is already running in this Windows session")
	}
	if err != nil {
		return err
	}
	if err := checkPorts(ctx, lan.address.IsValid()); err != nil {
		return err
	}
	job, err := createJob()
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)

	start := func(processJob windows.Handle, script string, args ...string) (windows.Handle, error) {
		powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		return startInJob(processJob, root, powershell, append([]string{"-NoProfile", "-NonInteractive", "-File", filepath.Join(root, script)}, args...)...)
	}
	var cameraArgs []string
	if address != "" {
		cameraArgs = []string{"-ProfileCameraIP", address}
	}
	preflight, err := start(job, "start_camera.ps1", append([]string{"-CheckOnly"}, cameraArgs...)...)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(preflight)
	if err := waitForPreflight(ctx, preflight); err != nil {
		return err
	}
	media, err := start(job, "start_runtime.ps1", "-Service", "Media")
	if err != nil {
		return err
	}
	defer windows.CloseHandle(media)
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	if err := waitForHTTP(ctx, client, media, "MediaMTX", "http://127.0.0.1:9997/v3/config/global/get"); err != nil {
		return err
	}
	startBridge := func() (*previewProcess, error) {
		return openPreviewProcess(func(bridgeJob windows.Handle) (windows.Handle, error) {
			return start(bridgeJob, "start_camera.ps1", cameraArgs...)
		})
	}
	bridge, err := startBridge()
	if err != nil {
		return err
	}
	const streamState = "http://127.0.0.1:8765/api/stream-state"
	startViewer := func() (*previewProcess, error) {
		return openViewer(ctx, client, streamState, func(viewerJob windows.Handle) (windows.Handle, error) {
			return start(viewerJob, "start_runtime.ps1", "-Service", "Viewer", "-EnableLocalControls")
		})
	}
	viewer, err := startViewer()
	if err != nil {
		bridge.close()
		return err
	}
	fmt.Println("Preview listening at http://127.0.0.1:8765/camera.html. Press Ctrl+C to stop.")
	lastStatus := ""
	reportIngest := func() {
		status := ingestStatus(ctx, client, streamState)
		if status != lastStatus && ctx.Err() == nil {
			fmt.Println(status)
			lastStatus = status
		}
	}
	services := []previewService{
		{name: "Camera bridge", process: bridge, open: startBridge, started: time.Now()},
		{name: "Viewer", process: viewer, open: startViewer, started: time.Now()},
	}
	if lan.address.IsValid() {
		lanURL := "http://" + net.JoinHostPort(lan.address.String(), "8767")
		startLAN := func() (*previewProcess, error) {
			return openViewer(ctx, client, lanURL+"/api/stream-state", func(viewerJob windows.Handle) (windows.Handle, error) {
				return start(viewerJob, "start_runtime.ps1", "-Service", "LanViewer",
					"-LanAddress", lan.address.String(), "-LanNetwork", lan.network.String())
			})
		}
		process, err := startLAN()
		if err != nil {
			viewer.close()
			bridge.close()
			return fmt.Errorf("starting the LAN viewer: %w", err)
		}
		services = append(services, previewService{name: "LAN viewer", process: process, open: startLAN, started: time.Now()})
		fmt.Println("Read-only LAN preview listening at " + lanURL + "/camera.html.")
	}
	return supervisePreview(ctx, media, services, reportIngest)
}

func supervisePreview(ctx context.Context, media windows.Handle, services []previewService, reportIngest func()) error {
	defer func() {
		for i := range services {
			services[i].process.close()
		}
	}()
	reportIngest()
	statusTicker := time.NewTicker(2 * time.Second)
	defer statusTicker.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-statusTicker.C:
			reportIngest()
		case now := <-ticker.C:
			if done, err := processExited(media); err != nil || done {
				return errors.New("MediaMTX stopped; the preview is shutting down")
			}
			for i := range services {
				if err := services[i].check(now); err != nil {
					return err
				}
				if ctx.Err() != nil {
					return nil
				}
			}
		}
	}
}

type previewService struct {
	name      string
	process   *previewProcess
	open      func() (*previewProcess, error)
	started   time.Time
	nextStart time.Time
	attempts  int
	failure   error
}

func (s *previewService) check(now time.Time) error {
	if s.process != nil {
		done, err := processExited(s.process.process)
		if err != nil {
			return fmt.Errorf("checking %s: %w", s.name, err)
		}
		if !done {
			return nil
		}
		if now.Sub(s.started) >= time.Minute {
			s.attempts = 0
		}
		s.process.close()
		s.process = nil
	}
	if s.nextStart.IsZero() {
		if s.attempts == 3 {
			if s.failure != nil {
				return fmt.Errorf("%s did not stay running after three restart attempts: %w", s.name, s.failure)
			}
			return fmt.Errorf("%s did not stay running after three restart attempts", s.name)
		}
		delay := time.Second << s.attempts
		s.nextStart = now.Add(delay)
		s.attempts++
		fmt.Printf("%s stopped. Restarting it in %s.\n", s.name, delay)
		return nil
	}
	if now.Before(s.nextStart) {
		return nil
	}
	s.nextStart = time.Time{}
	s.process, s.failure = s.open()
	if s.process != nil {
		s.started = time.Now()
		fmt.Printf("%s running again.\n", s.name)
	}
	return nil
}

type previewProcess struct {
	job     windows.Handle
	process windows.Handle
}

func openPreviewProcess(launch func(windows.Handle) (windows.Handle, error)) (*previewProcess, error) {
	job, err := createJob()
	if err != nil {
		return nil, err
	}
	process, err := launch(job)
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	return &previewProcess{job: job, process: process}, nil
}

func openViewer(ctx context.Context, client *http.Client, url string, launch func(windows.Handle) (windows.Handle, error)) (*previewProcess, error) {
	viewer, err := openPreviewProcess(launch)
	if err != nil {
		return nil, err
	}
	if err := waitForHTTP(ctx, client, viewer.process, "viewer", url); err != nil {
		viewer.close()
		return nil, err
	}
	return viewer, nil
}

func (p *previewProcess) close() {
	if p != nil {
		windows.CloseHandle(p.job)
		windows.CloseHandle(p.process)
	}
}

func ingestStatus(ctx context.Context, client *http.Client, url string) string {
	const unknown = "Camera feed status unavailable."
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return unknown
	}
	response, err := client.Do(request)
	if err != nil {
		return unknown
	}
	defer response.Body.Close()
	var state struct {
		Ready *bool `json:"ready"`
	}
	if response.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(response.Body, 256)).Decode(&state) != nil ||
		state.Ready == nil {
		return unknown
	}
	if *state.Ready {
		return "Camera feed ready."
	}
	return "Waiting for the camera feed."
}

func checkPorts(ctx context.Context, lanEnabled bool) error {
	config := exclusiveListenConfig()
	tcpPorts := []int{8554, 8765, 9889, 9997, 10001}
	if lanEnabled {
		tcpPorts = append(tcpPorts, 8767)
	}
	for _, port := range tcpPorts {
		listener, err := config.Listen(ctx, "tcp", ":"+strconv.Itoa(port))
		if err != nil {
			return fmt.Errorf("preview TCP port %d is unavailable; close the service using it before starting this preview: %w", port, err)
		}
		listener.Close()
	}
	for _, port := range []int{8189, 10000} {
		listener, err := config.ListenPacket(ctx, "udp", ":"+strconv.Itoa(port))
		if err != nil {
			return fmt.Errorf("preview UDP port %d is unavailable; close the service using it before starting this preview: %w", port, err)
		}
		listener.Close()
	}
	return nil
}

func exclusiveListenConfig() net.ListenConfig {
	// A default loopback bind can overlap an existing Windows wildcard socket.
	// Probe both address families exclusively, then release the test sockets.
	const exclusiveAddrUse = ^windows.SO_REUSEADDR // Winsock SO_EXCLUSIVEADDRUSE.
	return net.ListenConfig{Control: func(_, _ string, socket syscall.RawConn) error {
		var optionErr error
		if err := socket.Control(func(fd uintptr) {
			optionErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, exclusiveAddrUse, 1)
		}); err != nil {
			return err
		}
		return optionErr
	}}
}

func createJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func startInJob(job windows.Handle, root, executable string, args ...string) (windows.Handle, error) {
	app, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		return 0, err
	}
	quoted := []string{windows.EscapeArg(executable)}
	for _, arg := range args {
		quoted = append(quoted, windows.EscapeArg(arg))
	}
	command, err := windows.UTF16PtrFromString(strings.Join(quoted, " "))
	if err != nil {
		return 0, err
	}
	dir, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var info windows.ProcessInformation
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	if err := windows.CreateProcess(app, command, nil, nil, false, windows.CREATE_SUSPENDED, nil, dir, &startup, &info); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(info.Thread)
	if err := windows.AssignProcessToJobObject(job, info.Process); err != nil {
		windows.TerminateProcess(info.Process, 1)
		windows.CloseHandle(info.Process)
		return 0, err
	}
	if _, err := windows.ResumeThread(info.Thread); err != nil {
		windows.TerminateProcess(info.Process, 1)
		windows.CloseHandle(info.Process)
		return 0, err
	}
	return info.Process, nil
}

func processExited(process windows.Handle) (bool, error) {
	status, err := windows.WaitForSingleObject(process, 0)
	return status == windows.WAIT_OBJECT_0, err
}

func waitForPreflight(ctx context.Context, process windows.Handle) error {
	return waitFor(ctx, "camera profile check", func() (bool, error) {
		done, err := processExited(process)
		if err != nil || !done {
			return false, err
		}
		var code uint32
		if err := windows.GetExitCodeProcess(process, &code); err != nil {
			return false, err
		}
		if code != 0 {
			return false, errors.New("camera profile check failed; run camera setup and check the Windows credential store")
		}
		return true, nil
	})
}

func waitForHTTP(ctx context.Context, client *http.Client, process windows.Handle, name, url string) error {
	return waitFor(ctx, name, func() (bool, error) {
		done, err := processExited(process)
		if err != nil || done {
			return false, fmt.Errorf("%s stopped before becoming ready", name)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return false, err
		}
		response, err := client.Do(request)
		if err != nil {
			return false, nil
		}
		response.Body.Close()
		return response.StatusCode == http.StatusOK, nil
	})
}

func waitFor(ctx context.Context, name string, ready func() (bool, error)) error {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ok, err := ready(); ok || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s did not start: %w", name, ctx.Err())
		case <-ticker.C:
		}
	}
}
