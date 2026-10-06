#!/bin/sh
# ==============================================================================
# Monai Baby Monitor - Non-Destructive Boot Hook & Communication Bridge
# Target: Tuya IPC SoC (Linux)
# Author: MulattoTech / Dylan Mellor & Antigravity
# ==============================================================================

# Automatically detect current SD card mount path
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
SD_PATH="${SCRIPT_DIR}"
if [ ! -d "$SD_PATH" ] || [ "$SD_PATH" = "/" ]; then
    SD_PATH=$(df 2>/dev/null | grep -E 'sd|mmc' | awk '{print $NF}' | head -n1)
fi
if [ -z "$SD_PATH" ]; then
    SD_PATH="/mnt/sdcard"
fi

LOG_FILE="${SD_PATH}/boot_hook.log"
DUMP_FILE="${SD_PATH}/hardware_dump.txt"

echo "[$(date)] Monai Boot Hook Initializing on ${SD_PATH}..." > "$LOG_FILE"

# 1. Hardware Profiling Dump (Non-Destructive)
echo "=== SYSTEM & HARDWARE PROFILER ===" > "$DUMP_FILE"
echo "Date: $(date)" >> "$DUMP_FILE"
echo "Kernel: $(uname -a)" >> "$DUMP_FILE"
echo "SD Mount Path: ${SD_PATH}" >> "$DUMP_FILE"
echo "" >> "$DUMP_FILE"

echo "--- /proc/cpuinfo ---" >> "$DUMP_FILE"
cat /proc/cpuinfo >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- /proc/version ---" >> "$DUMP_FILE"
cat /proc/version >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- /proc/meminfo ---" >> "$DUMP_FILE"
cat /proc/meminfo | head -n 12 >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- /proc/partitions ---" >> "$DUMP_FILE"
cat /proc/partitions >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- Mount Table ---" >> "$DUMP_FILE"
mount >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- Network Interfaces ---" >> "$DUMP_FILE"
ifconfig >> "$DUMP_FILE" 2>/dev/null
echo "" >> "$DUMP_FILE"

echo "--- Running Processes ---" >> "$DUMP_FILE"
ps >> "$DUMP_FILE" 2>/dev/null

echo "[$(date)] Hardware dump written successfully." >> "$LOG_FILE"

# 2. Start Diagnostic Telnet Server (Port 23)
if command -v telnetd >/dev/null 2>&1; then
    telnetd &
    echo "[$(date)] telnetd spawned on port 23" >> "$LOG_FILE"
fi

# 3. Background Communication Bridge (Dynamic IP Reverse Beacon)
# Continuously broadcasts current camera IP to PC (192.168.1.243:50555) and subnet broadcast
(
    while true; do
        CAM_IP=$(ifconfig wlan0 2>/dev/null | grep 'inet ' | awk '{print $2}' | sed 's/addr://')
        if [ -z "$CAM_IP" ]; then
            CAM_IP=$(ifconfig eth0 2>/dev/null | grep 'inet ' | awk '{print $2}' | sed 's/addr://')
        fi
        
        if [ -n "$CAM_IP" ]; then
            BEACON="{\"device\":\"MonaiBaby\",\"devId\":\"ebf350448d6bc7a396g0e8\",\"ip\":\"${CAM_IP}\",\"port\":554,\"ts\":$(date +%s)}"
            # Send direct to host PC
            echo "$BEACON" | nc -u -w1 192.168.1.243 50555 2>/dev/null
            # Send broadcast to LAN
            echo "$BEACON" | nc -u -w1 255.255.255.255 50555 2>/dev/null
        fi
        sleep 10
    done
) &

echo "[$(date)] Reverse UDP Heartbeat daemon active in background." >> "$LOG_FILE"
# Normal Tuya / Monai app boot proceeds untouched.
