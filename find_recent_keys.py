import os
import re

vhdx = r"C:\ProgramData\BlueStacks_msi5\Engine\Pie64\Data.vhdx"
chunk_size = 64 * 1024 * 1024

keys = set()
with open(vhdx, "rb") as f:
    f.seek(0, os.SEEK_END)
    total = f.tell()
    # Read the last 800 MB
    start_off = max(0, total - 800 * 1024 * 1024)
    f.seek(start_off)
    data = f.read()
    for m in re.finditer(rb'"aesKey":"([a-f0-9]{32})"', data):
        keys.add(m.group(1).decode())
    for m in re.finditer(rb'"aes_key":"([a-f0-9]{32})"', data):
        keys.add(m.group(1).decode())

print("Recently active AES keys:", keys)
