import tinytuya
import os
import time

key = os.environ.get("MONAI_CAMERA_LOCAL_KEY", "")
if len(key.encode("utf-8")) != 16:
    raise SystemExit("Set MONAI_CAMERA_LOCAL_KEY to the 16-byte camera key before running this hardware test.")
dev_id = "ebbf5f6d98fba329a5ia3j"
ip = "192.168.1.209"

dev = tinytuya.Device(
    dev_id=dev_id,
    address=ip,
    local_key=key,
    version=3.5
)
dev.set_socketTimeout(5)

# In Tuya IPC, PTZ is usually DPS 119 or 115
# Values: '0' (Up), '2' (Right), '4' (Down), '6' (Left)
# Or '1' (Up), '2' (Down), '3' (Left), '4' (Right)
# Or 'UP', 'DOWN', 'LEFT', 'RIGHT'
# And DPS 116 / 119 is ptz_stop ('1' or '0')

for dp_id in ['119', '115']:
    print(f"Testing PTZ on DP {dp_id}...")
    for val in ['0', '2', 'UP', 'RIGHT']:
        try:
            payload = dev.generate_payload(tinytuya.CONTROL, {dp_id: val})
            res = dev.send(payload)
            print(f"Sent {dp_id}={val} -> result: {res}")
            time.sleep(0.5)
        except Exception as e:
            print(f"Error {dp_id}={val}: {e}")
