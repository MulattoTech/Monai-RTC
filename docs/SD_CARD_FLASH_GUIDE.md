# 💾 Monai Baby Monitor: Non-Destructive MicroSD Overlay & Auto-Discovery Guide

> **Target Device:** Monai Smart Baby Monitor (`ebf350448d6bc7a396g0e8`, Tuya `h3qx6b3ufcatrero`)  
> **Method:** Non-Destructive SD Card Overlay & Communication Bridge  
> **Status:** Production-Ready  
> **Author:** Dylan Mellor & Antigravity (Google DeepMind Advanced Agentic Coding)

---

## 1. Overview: The Non-Destructive Overlay Approach

Unlike firmware flashing tools (like Thingino or OpenIPC) which permanently overwrite the internal SPI flash memory of the camera, the **SD Card Overlay Hack** is completely non-destructive:

```
+-------------------------------------------------------------------------+
|                              CAMERA POWER ON                            |
+-------------------------------------------------------------------------+
                                     |
                                     v
                       [U-Boot Bootloader Initializes]
                                     |
                                     v
                 [Detects FAT32 MicroSD card in slot]
                                     |
                                     +-----> Runs: /mnt/sdcard/initrun.sh
                                     |       • Dumps SoC & partition profile
                                     |       • Opens diagnostic Telnet (port 23)
                                     |       • Spawns Reverse UDP Heartbeat daemon
                                     |
                                     v
                 [Stock Monai Linux OS Boots Normally]
                                     |
                                     v
                 [Original Monai App Continues 100% Intact]
                 • Cloud video continues streaming to phone
                 • Baby crying alerts & sleep tracking remain active
```

### Key Advantages
1. **Simultaneous Operation:** You do not lose the Monai mobile app. The camera communicates with the Monai cloud and serves your local PC at the exact same time.
2. **Zero Risk:** Removing the SD card and restarting returns the camera 100% to its original out-of-the-box factory state.

---

## 2. Solving the Dynamic IP Problem: Reverse UDP Heartbeat

Without a static IP or DHCP reservation, home routers frequently change camera IP addresses on reboot. To solve this, the SD card script launches a reverse beacon daemon:

### The Communication Bridge
Every 10 seconds, the camera queries its active Wi-Fi interface and broadcasts a UDP beacon:
```json
{
  "device": "MonaiBaby",
  "devId": "ebf350448d6bc7a396g0e8",
  "ip": "192.168.1.xxx",
  "port": 554,
  "ts": 1791165432
}
```
* **Destination 1:** Subnet-directed broadcast (e.g. `192.168.1.255:50555`) — hits `MulattoTechBox` even if the PC's IP address changes!
* **Destination 2:** Direct hostname resolution (`MulattoTechBox:50555` and `MulattoTechBox.local:50555`)
* **Destination 3:** Global LAN broadcast fallback (`255.255.255.255:50555`)

### In `MonaiConsole.exe`:
The native desktop console includes an integrated background UDP listener on port `50555` with `SO_BROADCAST` enabled. 
* When the camera boots up, `MonaiConsole.exe` intercepts the beacon and automatically rebinds the RTSP video stream to the new camera IP.
* **Neither the camera nor the PC needs a static IP or DHCP reservation.** Hostname resolution and subnet-directed broadcasting guarantee instant discovery.

---

## 3. Formatting & Preparing the MicroSD Card

### ⚠️ Critical Requirement: FAT32 File System
Embedded camera bootloaders (U-Boot) **cannot read exFAT or NTFS**. They strictly require **FAT32**.

#### Formatting with `fat32format`:
For SD cards 64GB, 128GB, or larger, Windows GUI format defaults to exFAT. Use the included `fat32format` utility:
```powershell
& "C:\Users\Dylan\AppData\Local\Microsoft\WinGet\Packages\Ridgecrop.fat32format_Microsoft.Winget.Source_8wekyb3d8bbwe\fat32format.exe" F:
```

### ⚠️ Troubleshooting Hardware Write-Lock (Controller Error 483)
If formatting fails with:
`GetLastError()=483: The request failed due to a fatal device hardware error` or writes appear to succeed in Python but disappear upon refreshing:

1. **Check the Physical Lock Switch:**
   * If you are using a MicroSD-to-SD sleeve or an adapter, look at the left edge.
   * Ensure the tiny sliding tab is pushed all the way **UP** (towards the contacts), NOT down in the "LOCK" position.
2. **NAND Controller Read-Only Protection:**
   * When flash cards experience high write cycles (e.g. from continuous video recording in dashcams or Wyze cams) or file system corruption, the internal controller locks the NAND into permanent read-only mode to prevent data loss.
   * If the card cannot be formatted after toggling the switch and replugging the USB adapter, test with a different MicroSD card (an inexpensive 16GB or 32GB FAT32 card is ideal).

---

## 4. Boot Payload Files

Copy the contents of `sd_card_payload/` to the root of your FAT32-formatted MicroSD card:
```
F:\
├── initrun.sh          # Master bootloader hook
├── run.sh              # Fallback boot hook
└── debug.sh            # Fallback diagnostic hook
```

---

## 5. Deployment Instructions

1. Power off the Monai Baby Monitor (unplug the USB power cable).
2. Insert the prepared FAT32 MicroSD card into the slot under the lens.
3. Plug the power cable back in.
4. The camera will chime and boot up normally.
5. Check your PC:
   * Launch `MonaiConsole.exe`. Within 15 seconds, the status indicator will turn green: `● CAMERA CONNECTED: 192.168.1.xxx`.
   * You can inspect `F:\hardware_dump.txt` on the card to view the camera's exact SoC, kernel, and partition layout.
