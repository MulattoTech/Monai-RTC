import ctypes
import ctypes.wintypes as wintypes
import subprocess
import re

PROCESS_QUERY_INFORMATION = 0x0400
PROCESS_VM_READ = 0x0010
MEM_COMMIT = 0x1000

class MEMORY_BASIC_INFORMATION(ctypes.Structure):
    _fields_ = [
        ("BaseAddress", ctypes.c_void_p),
        ("AllocationBase", ctypes.c_void_p),
        ("AllocationProtect", wintypes.DWORD),
        ("PartitionId", wintypes.WORD),
        ("RegionSize", ctypes.c_size_t),
        ("State", wintypes.DWORD),
        ("Protect", wintypes.DWORD),
        ("Type", wintypes.DWORD),
    ]

kernel32 = ctypes.windll.kernel32
pid_out = subprocess.check_output(["powershell", "-Command", "(Get-Process -Name HD-Player).Id"])
pid = int(pid_out.strip())
print(f"Scanning HD-Player PID {pid}...")

hProcess = kernel32.OpenProcess(PROCESS_QUERY_INFORMATION | PROCESS_VM_READ, False, pid)
if not hProcess:
    raise SystemExit(f"Cannot open process: {kernel32.GetLastError()}")

address = 0
mbi = MEMORY_BASIC_INFORMATION()
mbi_size = ctypes.sizeof(mbi)

hits = []
configs = []

while address < 0x7FFFFFFFFFFF:
    if kernel32.VirtualQueryEx(hProcess, ctypes.c_void_p(address), ctypes.byref(mbi), mbi_size) == 0:
        break
    base = mbi.BaseAddress or 0
    size = mbi.RegionSize
    state = mbi.State
    protect = mbi.Protect
    if state == MEM_COMMIT and (protect & 0x100) == 0 and (protect & 0x01) == 0 and (protect & 0x04 or protect & 0x02 or protect & 0x20):
        buf = (ctypes.c_char * size)()
        bytesRead = ctypes.c_size_t(0)
        if kernel32.ReadProcessMemory(hProcess, ctypes.c_void_p(base), buf, size, ctypes.byref(bytesRead)):
            raw = bytes(buf[:bytesRead.value])
            if b'"aesKey"' in raw or b'"aes_key"' in raw:
                for m in re.finditer(rb'"aesKey":"([a-f0-9]{32})"', raw):
                    k = m.group(1).decode()
                    if k not in hits:
                        hits.append(k)
                        print("FOUND AES KEY IN RAM:", k)
                for m in re.finditer(rb'\{[^{}]*"aesKey"[^{}]*\}', raw):
                    c = m.group(0).decode(errors="ignore")
                    if c not in configs:
                        configs.append(c)
                        print("FOUND CONFIG BLOCK:", c)
    address = base + size

print(f"Done. Total AES keys found in RAM: {len(hits)}")
