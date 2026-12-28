"""
Monai Camera Guardian Daemon
Autonomous self-healing supervisor for Monai Baby Monitor streaming services.
Maintains MediaMTX RTSP/WebRTC gateway and Tuya 3.5 native LAN bridge.
"""
import sys
import os
import time
import socket
import json
import subprocess
import threading
import atexit
import signal
import re
import logging
from logging.handlers import RotatingFileHandler

REPO_DIR = os.path.dirname(os.path.abspath(__file__))
LOGS_DIR = os.path.join(REPO_DIR, "logs")
os.makedirs(LOGS_DIR, exist_ok=True)

GUARDIAN_LOG = os.path.join(LOGS_DIR, "guardian.log")
BRIDGE_LOG = os.path.join(LOGS_DIR, "bridge.log")
BRIDGE_LOG_LIMIT = 5 * 1024 * 1024
BRIDGE_LOG_BACKUPS = 2
MEDIAMTX_LOG = os.path.join(LOGS_DIR, "mediamtx.log")

MEDIAMTX_EXE = r"C:\Users\Dylan\AppData\Local\Microsoft\WinGet\Packages\bluenviron.mediamtx_Microsoft.Winget.Source_8wekyb3d8bbwe\mediamtx.exe"
MEDIAMTX_CONFIG = os.path.join(REPO_DIR, "mediamtx.yml")
BRIDGE_EXE = os.path.join(REPO_DIR, "bridge", "tuya-ipc-terminal", "tuya-ipc-terminal.exe")

CAMERA_MAC = "a0-ff-22-5a-f0-1e"
DEFAULT_CAMERA_IP = "192.168.1.209"
DEVICE_ID = "ebbf5f6d98fba329a5ia3j"
P2P_SKILL = "1603"
CLARITY = os.environ.get("MONAI_CAMERA_CLARITY", "4")
MUTEX_PORT = 50556
DISCOVERY_PORT = 50555

def log(msg):
    ts = time.strftime("%Y-%m-%d %H:%M:%S")
    entry = f"[{ts}] [Guardian] {msg}\n"
    try:
        # Rotate if log exceeds 2MB
        if os.path.exists(GUARDIAN_LOG) and os.path.getsize(GUARDIAN_LOG) > 2 * 1024 * 1024:
            bak = GUARDIAN_LOG + ".bak"
            if os.path.exists(bak):
                os.remove(bak)
            os.rename(GUARDIAN_LOG, bak)
        with open(GUARDIAN_LOG, "a", encoding="utf-8") as f:
            f.write(entry)
    except Exception:
        pass

def bridge_log_handler(path, limit=BRIDGE_LOG_LIMIT):
    # Keep any oversized log from the pre-rotation guardian outside the backup
    # chain. Its contents can still be used for post-outage troubleshooting.
    if os.path.isfile(path) and os.path.getsize(path) > limit:
        os.rename(path, f"{path}.archive-{time.time_ns()}")
    return RotatingFileHandler(
        path, maxBytes=limit, backupCount=BRIDGE_LOG_BACKUPS, encoding="utf-8", delay=True
    )

def drain_bridge_log(pipe, handler):
    with pipe:
        for chunk in iter(lambda: pipe.readline(16 * 1024), b""):
            line = chunk.decode("utf-8", errors="replace").rstrip("\r\n")
            handler.handle(logging.LogRecord("monai.bridge", logging.INFO, "", 0, line, (), None))

def ensure_credentials():
    """Ensure required environment variables and Windows Credential Manager entries are populated."""
    for var in ("MONAI_CAMERA_LOCAL_KEY", "MONAI_ACCOUNT_UID", "MONAI_CAMERA_P2P_SKILL", "MONAI_MOTO_ID"):
        if not os.environ.get(var):
            user_val = None
            try:
                import winreg
                with winreg.OpenKey(winreg.HKEY_CURRENT_USER, r"Environment") as key:
                    user_val, _ = winreg.QueryValueEx(key, var)
            except Exception:
                pass
            if user_val:
                os.environ[var] = str(user_val)

    # Fallback to recovery file if key still missing
    if not os.environ.get("MONAI_CAMERA_LOCAL_KEY"):
        cred_file = os.path.join(REPO_DIR, "private", "camera-credentials.json")
        if os.path.exists(cred_file):
            try:
                with open(cred_file, "r", encoding="utf-8") as f:
                    data = json.load(f)
                    if data.get("localKey"):
                        os.environ["MONAI_CAMERA_LOCAL_KEY"] = data["localKey"]
                        log("Loaded MONAI_CAMERA_LOCAL_KEY from recovery credential file.")
                    if data.get("accountUid"):
                        os.environ["MONAI_ACCOUNT_UID"] = data["accountUid"]
                    if data.get("p2pSkill"):
                        os.environ["MONAI_CAMERA_P2P_SKILL"] = str(data["p2pSkill"])
            except Exception as e:
                log(f"Error loading recovery file: {e}")

class CameraGuardian:
    MEDIA_STARTUP_GRACE = 20

    def __init__(self):
        self.camera_ip = DEFAULT_CAMERA_IP
        self.p_mediamtx = None
        self.mediamtx_started_at = None
        self.p_bridge = None
        self.running = True
        self.restart_bridge_flag = False
        self.zc = None
        self._lock = threading.Lock()
        self._bridge_log_handler = None

    def start_mdns_responder(self):
        """Broadcast mulattotechbox.local via mDNS/Zeroconf for iOS and Android phones."""
        def responder():
            try:
                from zeroconf import Zeroconf, ServiceInfo, IPVersion
                host_ip = "192.168.1.243"
                try:
                    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
                    s.connect(("8.8.8.8", 80))
                    host_ip = s.getsockname()[0]
                    s.close()
                except Exception:
                    pass

                info = ServiceInfo(
                    "_http._tcp.local.",
                    "MulattoTechBox Web Gateway._http._tcp.local.",
                    addresses=[socket.inet_aton(host_ip)],
                    port=80,
                    server="mulattotechbox.local.",
                    properties={"path": "/camera.html"}
                )
                self.zc = Zeroconf(ip_version=IPVersion.V4Only)
                self.zc.register_service(info)
                log(f"mDNS Zeroconf responder active: mulattotechbox.local -> {host_ip}")
                while self.running:
                    time.sleep(2)
                try:
                    self.zc.close()
                except Exception:
                    pass
            except Exception as e:
                log(f"mDNS responder error: {e}")

        t = threading.Thread(target=responder, daemon=True)
        t.start()

    def discover_ip_from_arp(self):
        """Find camera IP by MAC address in ARP table if connection fails."""
        try:
            output = subprocess.check_output("arp -a", shell=True, text=True, stderr=subprocess.DEVNULL)
            for line in output.splitlines():
                if CAMERA_MAC.lower() in line.lower():
                    parts = line.split()
                    if parts:
                        candidate_ip = parts[0]
                        if candidate_ip.count(".") == 3 and candidate_ip != self.camera_ip:
                            log(f"ARP discovery found new camera IP: {candidate_ip}")
                            return candidate_ip
        except Exception as e:
            log(f"ARP discovery error: {e}")
        return None

    def start_heartbeat_listener(self):
        """Listen on UDP 50555 for reverse camera IP broadcast."""
        def listener():
            sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            try:
                sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
                sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
                sock.bind(("", DISCOVERY_PORT))
                sock.settimeout(2.0)
            except Exception as e:
                log(f"Could not bind discovery socket: {e}")
                return

            while self.running:
                try:
                    data, addr = sock.recvfrom(2048)
                    if not data:
                        continue
                    try:
                        payload = json.loads(data.decode("utf-8", errors="ignore"))
                        cam_ip = payload.get("ip") or addr[0]
                        if cam_ip and cam_ip != self.camera_ip:
                            log(f"Beacon received: camera announced IP {cam_ip} (was {self.camera_ip})")
                            with self._lock:
                                self.camera_ip = cam_ip
                                self.restart_bridge_flag = True
                    except Exception:
                        pass
                except socket.timeout:
                    continue
                except Exception:
                    time.sleep(1)
            try:
                sock.close()
            except Exception:
                pass

        t = threading.Thread(target=listener, daemon=True)
        t.start()

    def is_port_open(self, host, port, timeout=1.0):
        try:
            s = socket.create_connection((host, port), timeout=timeout)
            s.close()
            return True
        except Exception:
            return False

    def start_mediamtx(self):
        if self.p_mediamtx is not None and self.p_mediamtx.poll() is None:
            return
        log("Starting MediaMTX streaming server...")
        try:
            log_f = open(MEDIAMTX_LOG, "a", encoding="utf-8")
            self.p_mediamtx = subprocess.Popen(
                [MEDIAMTX_EXE, MEDIAMTX_CONFIG],
                cwd=REPO_DIR,
                stdout=log_f,
                stderr=subprocess.STDOUT,
                creationflags=subprocess.CREATE_NO_WINDOW
            )
            self.mediamtx_started_at = time.monotonic()
            log(f"MediaMTX started (PID {self.p_mediamtx.pid}).")
        except Exception as e:
            log(f"Failed to start MediaMTX: {e}")

    def stop_mediamtx(self):
        if self.p_mediamtx:
            log("Stopping MediaMTX...")
            try:
                self.p_mediamtx.terminate()
                self.p_mediamtx.wait(timeout=3)
            except Exception:
                try:
                    self.p_mediamtx.kill()
                except Exception:
                    pass
            self.p_mediamtx = None
            self.mediamtx_started_at = None

    def start_bridge(self):
        if self.p_bridge is not None and self.p_bridge.poll() is None:
            return
        log(f"Starting Monai LAN Bridge targeting {self.camera_ip}...")
        try:
            if self._bridge_log_handler is None:
                try:
                    self._bridge_log_handler = bridge_log_handler(BRIDGE_LOG)
                except OSError as e:
                    log(f"Bridge diagnostics unavailable: {e}")
            cmd = [
                BRIDGE_EXE,
                "rtsp", "lan-start",
                "--signaling", "lan",
                "--clarity", CLARITY,
                "--camera-ip", self.camera_ip,
                "--device-id", DEVICE_ID,
                "--p2p-skill", P2P_SKILL
            ]
            self.p_bridge = subprocess.Popen(
                cmd,
                cwd=REPO_DIR,
                stdout=subprocess.PIPE if self._bridge_log_handler else subprocess.DEVNULL,
                stderr=subprocess.STDOUT,
                creationflags=subprocess.CREATE_NO_WINDOW
            )
            if self.p_bridge.stdout is not None:
                threading.Thread(
                    target=drain_bridge_log,
                    args=(self.p_bridge.stdout, self._bridge_log_handler),
                    daemon=True,
                ).start()
            log(f"Monai Bridge started (PID {self.p_bridge.pid}).")
        except Exception as e:
            log(f"Failed to start Monai Bridge: {e}")

    def stop_bridge(self):
        if self.p_bridge:
            log("Stopping Monai Bridge...")
            try:
                self.p_bridge.terminate()
                self.p_bridge.wait(timeout=3)
            except Exception:
                try:
                    self.p_bridge.kill()
                except Exception:
                    pass
            self.p_bridge = None

    def check_stream_health(self):
        """Query MediaMTX API to check if MonaiBabyCamera is actively receiving RTP frames."""
        try:
            import urllib.request
            req = urllib.request.Request("http://127.0.0.1:9997/v3/paths/list", method="GET")
            with urllib.request.urlopen(req, timeout=2.0) as resp:
                if resp.status == 200:
                    data = json.loads(resp.read().decode("utf-8"))
                    for item in data.get("items", []):
                        if item.get("name") == "MonaiBabyCamera":
                            # An online RTP listener can be idle. Older MediaMTX
                            # versions only report online, without a ready flag.
                            ready = item.get("ready", item.get("online"))
                            count = item.get("bytesReceived", 0)
                            if type(ready) is bool and type(count) is int and count >= 0:
                                return ready, count
                            return None
                    return False, 0
        except Exception:
            pass
        # An unavailable management API does not prove the feed has stopped.
        return None

    def cleanup(self):
        self.running = False
        log("Guardian shutting down, terminating child processes...")
        if self.zc:
            try:
                self.zc.close()
            except Exception:
                pass
        self.stop_bridge()
        self.stop_mediamtx()

    def run(self):
        log("==================================================")
        log("Monai Camera Guardian Active — Self-Healing Engine")
        log(f"Repository Root: {REPO_DIR}")
        log(f"Target Camera IP: {self.camera_ip} (Device: {DEVICE_ID})")
        log("==================================================")

        self.start_mdns_responder()
        self.start_heartbeat_listener()
        self.start_mediamtx()
        time.sleep(1)
        if (self.p_mediamtx is not None and self.p_mediamtx.poll() is None
                and self.is_port_open("127.0.0.1", 8554)):
            self.start_bridge()

        last_bytes = 0
        stalled_cycles = advancing_cycles = 0
        restart_after = 6

        while self.running:
            try:
                time.sleep(5)

                if self.p_mediamtx is None or self.p_mediamtx.poll() is not None:
                    log("MediaMTX process not running! Resurrecting...")
                    self.start_mediamtx()
                    last_bytes = stalled_cycles = advancing_cycles = 0
                    continue
                if not self.is_port_open("127.0.0.1", 8554):
                    if (self.mediamtx_started_at is not None
                            and time.monotonic() - self.mediamtx_started_at < self.MEDIA_STARTUP_GRACE):
                        continue
                    log("MediaMTX port 8554 unresponsive. Restarting MediaMTX...")
                    self.stop_mediamtx()
                    time.sleep(1)
                    self.start_mediamtx()
                    last_bytes = stalled_cycles = advancing_cycles = 0
                    continue

                # Check if camera IP changed via beacon
                with self._lock:
                    if self.restart_bridge_flag:
                        self.restart_bridge_flag = False
                        log(f"Applying new camera IP: {self.camera_ip}. Restarting bridge...")
                        self.stop_bridge()
                        time.sleep(1)
                        self.start_bridge()
                        last_bytes = stalled_cycles = advancing_cycles = 0
                        restart_after = 6
                        continue

                # Bridge Process Health Check
                if self.p_bridge is None or self.p_bridge.poll() is not None:
                    exit_code = self.p_bridge.poll() if self.p_bridge else "None"
                    log(f"Monai Bridge process exited (code {exit_code}). Checking camera connectivity...")

                    # Verify if camera is reachable at current IP
                    if not self.is_port_open(self.camera_ip, 6668, timeout=2.0):
                        new_ip = self.discover_ip_from_arp()
                        if new_ip:
                            self.camera_ip = new_ip
                    self.start_bridge()
                    last_bytes = stalled_cycles = advancing_cycles = 0
                    continue

                # Stream Telemetry Check
                sample = self.check_stream_health()
                if sample is None:
                    stalled_cycles = advancing_cycles = 0
                    continue
                ready, current_bytes = sample
                # MediaMTX resets its byte counter when a path is recreated.
                # Compare adjacent observations, never a previous session's peak.
                if ready and current_bytes > 0 and current_bytes != last_bytes:
                    stalled_cycles = 0
                    if advancing_cycles < 3:
                        advancing_cycles += 1
                    if advancing_cycles == 3:
                        restart_after = 6
                else:
                    advancing_cycles = 0
                    stalled_cycles += 1
                last_bytes = current_bytes if ready else 0
                if stalled_cycles >= restart_after:
                    log(f"No camera stream progress for {restart_after * 5}s. Restarting bridge...")
                    # Let the native bridge's retry delays survive longer during a sustained outage.
                    # Three advancing observations restore the usual 30-second watchdog.
                    restart_after = min(24, restart_after * 2)
                    self.stop_bridge()
                    time.sleep(2)
                    self.start_bridge()
                    last_bytes = stalled_cycles = advancing_cycles = 0

            except Exception as e:
                log(f"Exception in guardian main loop: {e}")
                time.sleep(3)

def main():
    # Enforce single instance via mutex socket
    mutex_sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        mutex_sock.bind(("127.0.0.1", MUTEX_PORT))
    except Exception:
        # Already running
        sys.exit(0)

    ensure_credentials()
    guardian = CameraGuardian()

    def sig_handler(sig, frame):
        guardian.cleanup()
        sys.exit(0)

    signal.signal(signal.SIGINT, sig_handler)
    signal.signal(signal.SIGTERM, sig_handler)
    atexit.register(guardian.cleanup)

    guardian.run()

if __name__ == "__main__":
    main()
