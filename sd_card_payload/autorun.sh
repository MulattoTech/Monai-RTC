#!/bin/sh
# Monai IPC boot trampoline

for p in /mnt /tmp/sd /mnt/sdcard /mnt/mmc /mnt/mmc01 /sdcard /media/sdcard $(dirname "$0"); do
    if [ -f "$p/hack.sh" ]; then
        /bin/sh "$p/hack.sh" "$p" &
        break
    fi
done
