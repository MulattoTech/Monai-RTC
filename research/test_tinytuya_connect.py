import tinytuya

dev = tinytuya.Device(
    dev_id="ebbf5f6d98fba329a5ia3j",
    address="192.168.1.209",
    local_key="0000000000000000", # placeholder to see handshake behavior
    version=3.5
)
dev.set_socketTimeout(3)
print("Device initialized:", dev)

# In Tuya 3.5, connecting triggers the session negotiation (Command 0x03 / SESS_KEY_NEG)
try:
    print("Testing status / handshake...")
    status = dev.status()
    print("Status response:", status)
except Exception as e:
    print("Error:", e)
