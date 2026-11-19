#!/bin/sh
SD_DIR="/tmp/sd"
for p in /mnt /tmp/sd /mnt/sdcard /mnt/mmc; do
    [ -d "$p" ] && SD_DIR="$p" && break
done
telnetd -p 24 -l /bin/sh 2>/dev/null &
