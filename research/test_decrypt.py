import struct
import subprocess
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.backends import default_backend

keys = [
    bytes.fromhex('4670455a664a5a3037644564754b4b32'), # b'FpEZfJZ07dEduKK2'
    bytes.fromhex('5871414f6b48374d6168585679597477'), # b'XqAOkH7MahXVyYtw'
    b'FpEZfJZ07dEduKK2',
    b'XqAOkH7MahXVyYtw'
]

out = subprocess.check_output([
    'tshark', '-r', r'C:\Users\Dylan\monai_ptz_capture.pcapng',
    '-Y', 'ip.src == 192.168.1.243 && udp.dstport == 48117 && data',
    '-T', 'fields', '-e', 'frame.number', '-e', 'frame.time_relative', '-e', 'data'
], text=True)

packets = []
for line in out.strip().split('\n'):
    if not line: continue
    parts = line.split('\t')
    if len(parts) < 3: continue
    fnum, ftime, hexdata = parts[0], parts[1], parts[2]
    raw = bytes.fromhex(hexdata)
    if len(raw) >= 24:
        conv, cmd, frg, wnd, ts, sn, una, length = struct.unpack('<IBBHI III', raw[:24])
        if cmd == 0x51 and length > 0:
            payload = raw[24:24+length]
            packets.append((fnum, ftime, conv, sn, payload))

print(f'Total KCP push packets from client: {len(packets)}')

for fnum, ftime, conv, sn, payload in packets:
    print(f'\n--- Frame {fnum} (t={ftime}s, conv={conv}, sn={sn}, len={len(payload)}) ---')
    for k in keys[:2]:
        for mode_name, mode in [('ECB', modes.ECB()), ('CBC0', modes.CBC(b'\0'*16))]:
            try:
                cipher = Cipher(algorithms.AES(k), mode, backend=default_backend())
                dec = cipher.decryptor()
                pt = dec.update(payload) + dec.finalize()
                # Check printable ratio
                printable = sum(1 for b in pt if 32 <= b <= 126)
                ratio = printable / len(pt)
                if ratio > 0.3 or b'"' in pt or b'action' in pt or b'cmd' in pt:
                    print(f'Match ({k.decode()} {mode_name}) [ratio={ratio:.2f}]: {pt}')
            except Exception as e:
                pass
