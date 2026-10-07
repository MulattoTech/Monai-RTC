import json
import requests

with open('.tuya-data/user_us-west_dylanmellor_at_gmail_com.json', 'r') as f:
    user_data = json.load(f)

session_data = user_data.get('sessionData', {})
cookies_list = session_data.get('cookies', [])
server_host = session_data.get('serverHost', 'protect-us.ismartlife.me')

s = requests.Session()
cookie_dict = {c['name']: c['value'] for c in cookies_list}
s.cookies.update(cookie_dict)
s.headers.update({
    "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
    "Origin": f"https://{server_host}",
    "Referer": f"https://{server_host}/",
    "Content-Type": "application/json;charset=UTF-8"
})

r_home = s.post(f"https://{server_host}/api/new/common/homeList")
home_data = r_home.json()
print("Home data parsed:")
print(json.dumps(home_data, indent=2))

# Also query rooms/devices for home
gid = home_data['result'][0]['gid']
r_room = s.post(f"https://{server_host}/api/new/room/device/list", json={"gid": gid})
print("\nRoom/Device list status:", r_room.status_code)
try:
    print(json.dumps(r_room.json(), indent=2, ensure_ascii=True))
except Exception as e:
    print("Room list raw:", r_room.text.encode('ascii', 'ignore').decode())

r2 = s.post(f"https://{server_host}/api/jarvis/config", json={"devId": "ebbf5f6d98fba329a5ia3j", "clientTraceId": "12345678"})
print("\nJarvis for ebbf5f6d98fba329a5ia3j:")
try:
    print(json.dumps(r2.json(), indent=2, ensure_ascii=True))
except Exception as e:
    print(r2.text.encode('ascii', 'ignore').decode())

r3 = s.post(f"https://{server_host}/api/jarvis/config", json={"devId": "ebf350448d6bc7a396g0e8", "clientTraceId": "12345678"})
print("\nJarvis for ebf350448d6bc7a396g0e8:")
try:
    print(json.dumps(r3.json(), indent=2, ensure_ascii=True))
except Exception as e:
    print(r3.text.encode('ascii', 'ignore').decode())
