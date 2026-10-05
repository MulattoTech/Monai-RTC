import subprocess
import time
import sys
import os

FFMPEG = r"C:\Users\Dylan\AppData\Local\Microsoft\WinGet\Packages\Gyan.FFmpeg_Microsoft.Winget.Source_8wekyb3d8bbwe\ffmpeg-9.0.2-full_build\bin\ffmpeg.exe"
RTSP_URL = "rtsp://127.0.0.1:8554/MonaiBabyCamera"

def log(msg):
    print(f"[{time.strftime('%Y-%m-%d %H:%M:%S')}] [MonaiStreamer] {msg}", flush=True)

def get_device_serial():
    try:
        res = subprocess.run(["adb", "devices"], capture_output=True, text=True, timeout=5)
        devices = [line.split()[0] for line in res.stdout.splitlines() if "\tdevice" in line]
        if devices:
            return devices[0]
        # try connect to 127.0.0.1:5555
        subprocess.run(["adb", "connect", "127.0.0.1:5555"], capture_output=True, timeout=5)
        time.sleep(2)
        res = subprocess.run(["adb", "devices"], capture_output=True, text=True, timeout=5)
        devices = [line.split()[0] for line in res.stdout.splitlines() if "\tdevice" in line]
        if devices:
            return devices[0]
    except Exception as e:
        log(f"Error checking device: {e}")
    return None

def ensure_monai_app(serial):
    try:
        # Check current foreground window
        out = subprocess.check_output(["adb", "-s", serial, "shell", "dumpsys window | grep -E 'mCurrentFocus|mFocusedApp'"], text=True, timeout=5)
        if "com.monaibaby.app" not in out:
            log("Bringing Monai app to foreground...")
            subprocess.run(["adb", "-s", serial, "shell", "monkey -p com.monaibaby.app 1"], capture_output=True, timeout=5)
            time.sleep(3)
            # Tap Monai live stream tab (bottom left)
            subprocess.run(["adb", "-s", serial, "shell", "input tap 112 1550"], capture_output=True, timeout=5)
            time.sleep(1)
        # Dismiss any zoom hint with a tap on the video
        subprocess.run(["adb", "-s", serial, "shell", "input tap 450 300"], capture_output=True, timeout=5)
    except Exception as e:
        log(f"Ensure app error: {e}")

def run_stream():
    serial = get_device_serial()
    if not serial:
        log("No Android emulator device detected on ADB. Waiting...")
        time.sleep(3)
        return

    ensure_monai_app(serial)
    
    log(f"Starting hardware H.264 pipeline from device [{serial}] into {RTSP_URL}...")
    
    # Run screenrecord for 180s chunks (Android max per command)
    adb_cmd = [
        "adb",
        "-s", serial,
        "exec-out",
        "screenrecord",
        "--output-format=h264",
        "--time-limit=180",
        "--bit-rate=4000000",
        "-"
    ]
    
    ffmpeg_cmd = [
        FFMPEG,
        "-y",
        "-f", "h264",
        "-i", "-",
        "-vf", "crop=900:505:0:110",
        "-c:v", "libx264",
        "-preset", "ultrafast",
        "-tune", "zerolatency",
        "-g", "25",
        "-f", "rtsp",
        "-rtsp_transport", "tcp",
        RTSP_URL
    ]
    
    p_adb = subprocess.Popen(adb_cmd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    p_ffmpeg = subprocess.Popen(ffmpeg_cmd, stdin=p_adb.stdout, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
    p_adb.stdout.close()
    
    log("Pipeline connected and transmitting.")
    
    while True:
        if p_adb.poll() is not None:
            log("screenrecord chunk finished, rolling over seamlessly...")
            break
        if p_ffmpeg.poll() is not None:
            log("ffmpeg exited, restarting pipeline...")
            break
        time.sleep(1)
        
    try:
        p_adb.terminate()
        p_ffmpeg.terminate()
    except Exception:
        pass

def main():
    log("Monai Stream Bridge Daemon Active.")
    subprocess.run(["adb", "wait-for-device"])
    while True:
        try:
            run_stream()
        except Exception as e:
            log(f"Pipeline loop exception: {e}")
        time.sleep(1)

if __name__ == "__main__":
    main()
