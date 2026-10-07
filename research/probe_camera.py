#!/usr/bin/env python3
import socket
import time
import tinytuya

target_ip = "192.168.1.209"
print(f"--- 1. PROBING KNOWN IP {target_ip} ---")

ports = [23, 24, 2323, 80, 554, 6668, 8090, 8554]
open_ports = []
for p in ports:
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.settimeout(0.5)
    res = s.connect_ex((target_ip, p))
    s.close()
    if res == 0:
        open_ports.append(p)
        print(f"Port {p}/TCP: [OPEN] on {target_ip}")
    else:
        print(f"Port {p}/TCP: closed")

print(f"Open ports on {target_ip}: {open_ports}")

print("\n--- 2. TINYTUYA LAN DISCOVERY ---")
try:
    devices = tinytuya.deviceScan(verbose=False, maxretry=1)
    print(f"Discovered Tuya Devices on Subnet: {len(devices)}")
    for ip, dev in devices.items():
        print(f"  IP: {ip} | ID: {dev.get('gwId', dev.get('id'))} | Product: {dev.get('productKey')} | Ver: {dev.get('version')}")
except Exception as e:
    print(f"TinyTuya scan error: {e}")

print("\n--- 3. LISTENING FOR UDP BEACONS ON 50555 (5s timeout) ---")
sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
except Exception:
    pass
sock.settimeout(5.0)
try:
    sock.bind(("0.0.0.0", 50555))
    data, addr = sock.recvfrom(2048)
    print(f"!!! BEACON RECEIVED from {addr} !!!")
    print(f"Payload: {data.decode(errors='ignore')}")
except socket.timeout:
    print("No UDP beacon received within 5 seconds.")
except Exception as e:
    print(f"UDP listen error: {e}")
finally:
    sock.close()
