#!/bin/sh
# ==============================================================================
# Monai Baby Monitor - Autonomous Hardware Bridge & Telemetry Beacon
# Supports: Anyka AK3918 / Ingenic T10/T20/T30/T31 / Sigmastar / Goke / Xiongmai
# Author: MulattoTech / Dylan Mellor & Antigravity
# ==============================================================================

# Prevent duplicate concurrent executions
LOCK_FILE="/tmp/monai_hack.lock"
if [ -f "$LOCK_FILE" ]; then
    PID=$(cat "$LOCK_FILE" 2>/dev/null)
    if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
        exit 0
    fi
fi
echo $$ > "$LOCK_FILE"

# Locate SD card mount directory
SD_PATH=""
for p in /mnt /tmp/sd /mnt/sdcard /mnt/mmc /mnt/mmc01 /sdcard /media/sdcard /mnt/media; do
    if [ -f "$p/hack.sh" ] || [ -f "$p/_ak39_factory.ini" ]; then
        SD_PATH="$p"
        break
    fi
done

if [ -z "$SD_PATH" ]; then
    SELF_DIR=$(cd "$(dirname "$0")" 2>/dev/null && pwd)
    if [ -n "$SELF_DIR" ] && [ "$SELF_DIR" != "/" ] && [ "$SELF_DIR" != "/tmp" ]; then
        SD_PATH="$SELF_DIR"
    fi
fi

if [ -z "$SD_PATH" ]; then
    mkdir -p /tmp/sd
    mount -t vfat /dev/mmcblk0p1 /tmp/sd 2>/dev/null || mount /dev/mmcblk0p1 /tmp/sd 2>/dev/null || mount /dev/mmcblk0 /tmp/sd 2>/dev/null
    if [ -f "/tmp/sd/hack.sh" ]; then
        SD_PATH="/tmp/sd"
    fi
fi

[ -z "$SD_PATH" ] && SD_PATH="/mnt"

LOGS_DIR="${SD_PATH}/logs"
mkdir -p "$LOGS_DIR" 2>/dev/null
BOOT_LOG="${LOGS_DIR}/bootstrap.log"
SYS_LOG="${LOGS_DIR}/system_telemetry.txt"

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || date)] $*" >> "$BOOT_LOG"
}

log "=== MONAI BOOT HOOK ACTIVATED ==="
log "Mounted path: ${SD_PATH}"

# Write detailed system telemetry
{
    echo "========================================="
    echo "MONAI BABY MONITOR HARDWARE TELEMETRY"
    echo "Timestamp: $(date)"
    echo "========================================="
    echo "--- UNAME ---"
    uname -a 2>/dev/null
    echo "--- CPU INFO ---"
    cat /proc/cpuinfo 2>/dev/null
    echo "--- VERSION ---"
    cat /proc/version 2>/dev/null
    echo "--- CMDLINE ---"
    cat /proc/cmdline 2>/dev/null
    echo "--- MOUNTS ---"
    cat /proc/mounts 2>/dev/null
    echo "--- NETWORK INTERFACES ---"
    ifconfig -a 2>/dev/null || ip addr 2>/dev/null
    echo "--- LISTENING PORTS ---"
    netstat -tulpn 2>/dev/null || netstat -an 2>/dev/null
    echo "--- RUNNING PROCESSES ---"
    ps aux 2>/dev/null || ps 2>/dev/null
    echo "--- ROOT DIRECTORY ---"
    ls -la / 2>/dev/null
    echo "--- USR BIN / USR SBIN ---"
    ls -la /usr/bin 2>/dev/null
    ls -la /usr/sbin 2>/dev/null
    echo "--- TMP DIRECTORY ---"
    ls -la /tmp 2>/dev/null
    echo "========================================="
} > "$SYS_LOG" 2>&1

log "System telemetry written to ${SYS_LOG}"

# Set executable bits on bundled binaries
chmod +x "${SD_PATH}/bin/"* 2>/dev/null
chmod +x "${SD_PATH}/custom/bin/"* 2>/dev/null
chmod +x "${SD_PATH}/custom/scripts/"* 2>/dev/null

# Select working busybox binary
BB_BIN=""
if [ -x "${SD_PATH}/bin/busybox-armv5l" ] && "${SD_PATH}/bin/busybox-armv5l" true 2>/dev/null; then
    BB_BIN="${SD_PATH}/bin/busybox-armv5l"
    log "ARMv5L static Busybox verified"
elif [ -x "${SD_PATH}/bin/busybox-mipsel" ] && "${SD_PATH}/bin/busybox-mipsel" true 2>/dev/null; then
    BB_BIN="${SD_PATH}/bin/busybox-mipsel"
    log "MIPS static Busybox verified"
elif which busybox >/dev/null 2>&1; then
    BB_BIN="busybox"
    log "System Busybox detected"
fi

# 1. Start Telnet Server (Multi-port, no password)
start_telnet() {
    log "Starting Telnet daemon..."
    telnetd -p 23 -l /bin/sh 2>/dev/null || /usr/sbin/telnetd -p 23 -l /bin/sh 2>/dev/null || \
    ( [ -n "$BB_BIN" ] && $BB_BIN telnetd -p 23 -l /bin/sh 2>/dev/null ) &
    
    telnetd -p 24 -l /bin/sh 2>/dev/null || ( [ -n "$BB_BIN" ] && $BB_BIN telnetd -p 24 -l /bin/sh 2>/dev/null ) &
    telnetd -p 2323 -l /bin/sh 2>/dev/null || ( [ -n "$BB_BIN" ] && $BB_BIN telnetd -p 2323 -l /bin/sh 2>/dev/null ) &
    log "Telnet services spawned on ports 23, 24, 2323"
}
start_telnet

# 2. Check for native RTSP services
check_rtsp() {
    log "Probing local network ports..."
    for port in 554 8554 80 8090 6668; do
        if netstat -an 2>/dev/null | grep -q ":$port "; then
            log "Port $port is LISTENING"
        fi
    done
}
check_rtsp

# 3. Continuous UDP Heartbeat Beacon Loop
beacon_loop() {
    log "Entering background UDP Heartbeat broadcast loop..."
    while true; do
        LOCAL_IP=$(ifconfig wlan0 2>/dev/null | grep 'inet ' | awk '{print $2}' | sed 's/addr://')
        [ -z "$LOCAL_IP" ] && LOCAL_IP=$(ifconfig 2>/dev/null | grep 'inet ' | grep -v '127.0.0.1' | awk '{print $2}' | sed 's/addr://' | head -n1)
        [ -z "$LOCAL_IP" ] && LOCAL_IP="192.168.1.209"

        MAC=$(cat /sys/class/net/wlan0/address 2>/dev/null || ifconfig 2>/dev/null | grep -i 'hwaddr' | awk '{print $NF}' | head -n1)
        TS=$(date +%s 2>/dev/null || echo "0")
        UPTIME=$(cat /proc/uptime 2>/dev/null | awk '{print $1}')
        
        MSG="MONAI_BEACON: IP=${LOCAL_IP}, MAC=${MAC}, DEV=ebf350448d6bc7a396g0e8, UP=${UPTIME}, TS=${TS}"

        if [ -n "$BB_BIN" ]; then
            echo "$MSG" | $BB_BIN nc -u -w1 -b 255.255.255.255 50555 2>/dev/null
            echo "$MSG" | $BB_BIN nc -u -w1 192.168.1.255 50555 2>/dev/null
        elif which nc >/dev/null 2>&1; then
            echo "$MSG" | nc -u -w1 -b 255.255.255.255 50555 2>/dev/null
            echo "$MSG" | nc -u -w1 192.168.1.255 50555 2>/dev/null
        fi

        sleep 5
    done
}

beacon_loop &

log "Master boot hook initialization complete. Stock Tuya processes continuing."
sync
