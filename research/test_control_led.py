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

print("Reading current DPS 104 (Indicator LED)...")
st = dev.status()
cur_led = st['dps'].get('104')
print(f"Current Indicator LED (104): {cur_led}")

# Toggle LED
target_led = not cur_led
print(f"Setting Indicator LED (104) to {target_led}...")
payload = dev.generate_payload(tinytuya.CONTROL, {'104': target_led})
dev.send(payload)

time.sleep(1)
st2 = dev.status()
new_led = st2['dps'].get('104')
print(f"New Indicator LED (104): {new_led}")

# Restore
time.sleep(1)
print(f"Restoring Indicator LED (104) to {cur_led}...")
payload = dev.generate_payload(tinytuya.CONTROL, {'104': cur_led})
dev.send(payload)

time.sleep(1)
st3 = dev.status()
restored_led = st3['dps'].get('104')
print(f"Restored Indicator LED (104): {restored_led}")
