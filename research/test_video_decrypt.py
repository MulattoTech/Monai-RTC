import subprocess
import struct
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes
from cryptography.hazmat.backends import default_backend

key = b'XqAOkH7MahXVyYtw' # from aesKey: 5871414f6b48374d6168585679597477

out = subprocess.check_output([
    'tshark', '-r', r'C:\Users\Dylan\monai_ptz_capture.pcapng',
    '-Y', 'ip.src == 192.168.1.209 && udp.srcport == 48117 && data',
    '-T', 'fields', '-e', 'frame.number', '-e', 'data'
], text=True)

lines = [l for l in out.strip().split('\n') if l]
print(f"Total packets: {len(lines)}")

found_nal = 0
for l in lines[:500]:
    parts = l.split('\t')
    if len(parts) < 2: continue
    fnum, hexdata = parts
    raw = bytes.fromhex(hexdata)
    if len(raw) >= 24:
        conv, cmd, frg, wnd, ts, sn, una, length = struct.unpack('<IBBHI III', raw[:24])
        if conv == 1 and cmd == 0x51 and length > 0: # Video channel push
            payload = raw[24:24+length]
            # Try ECB and CBC0
            for mode_name, mode in [('ECB', modes.ECB()), ('CBC0', modes.CBC(b'\0'*16))]:
                try:
                    # Truncate to multiple of 16 for AES
                    dec_len = (len(payload) // 16) * 16
                    if dec_len > 0:
                        cipher = Cipher(algorithms.AES(key), mode, backend=default_backend())
                        dec = cipher.decryptor()
                        pt = dec.update(payload[:dec_len]) + dec.finalize()
                        # Check for H.264 start code: 00 00 00 01 or 00 00 01
                        if b'\x00\x00\x00\x01' in pt or b'\x00\x00\x01' in pt:
                            found_nal += 1
                            pos = pt.find(b'\x00\x00\x00\x01')
                            if pos == -1: pos = pt.find(b'\x00\x00\x01')
                            nal_type = pt[pos+4] & 0x1f if pos+4 < len(pt) else -1
                            print(f"Frame {fnum} [{mode_name}]: Found H.264 NAL type {nal_type} at offset {pos}! Sample: {pt[pos:pos+16].hex()}")
                            break
                except Exception as e:
                    pass

print(f"Total NAL units found: {found_nal}")
