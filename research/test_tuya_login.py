import urllib.request
import json
import hashlib
import binascii
from cryptography.hazmat.primitives.asymmetric import padding
from cryptography.hazmat.primitives import serialization

email = "dylanmellor@gmail.com"
password = "3afPYfXTSpFZ7Vx$"
serverHost = "protect-us.ismartlife.me"

# 1. Get token & pbKey
url = f"https://{serverHost}/api/login/token"
req_data = json.dumps({"countryCode": "1", "username": email, "isUid": False}).encode()
req = urllib.request.Request(url, data=req_data, headers={
    "Content-Type": "application/json; charset=utf-8",
    "Origin": f"https://{serverHost}",
    "Referer": f"https://{serverHost}/login",
    "X-Requested-With": "XMLHttpRequest"
})

with urllib.request.urlopen(req) as resp:
    res = json.loads(resp.read().decode())
    print("Token response:", res)

token = res["result"]["token"]
pbKey = res["result"]["pbKey"]

# 2. Hash password with MD5
pw_md5 = hashlib.md5(password.encode()).hexdigest()

# 3. Encrypt with RSA PKCS1v15
pem_key = f"-----BEGIN PUBLIC KEY-----\n{pbKey}\n-----END PUBLIC KEY-----".encode()
pub_key = serialization.load_pem_public_key(pem_key)
encrypted = pub_key.encrypt(pw_md5.encode(), padding.PKCS1v15())
enc_passwd = binascii.hexlify(encrypted).decode()

# 4. Perform Login
login_url = f"https://{serverHost}/api/login/password"
login_data = json.dumps({
    "countryCode": "1",
    "email": email,
    "passwd": enc_passwd,
    "token": token,
    "ifencrypt": 1,
    "options": "{\"countryCode\":\"1\"}"
}).encode()

login_req = urllib.request.Request(login_url, data=login_data, headers={
    "Content-Type": "application/json; charset=utf-8",
    "Origin": f"https://{serverHost}",
    "Referer": f"https://{serverHost}/login",
    "X-Requested-With": "XMLHttpRequest"
})

try:
    with urllib.request.urlopen(login_req) as resp:
        cookies = resp.headers.get_all('Set-Cookie')
        login_res = json.loads(resp.read().decode())
        print("\nLogin Success! Result:")
        print(json.dumps(login_res, indent=2))
        print("\nCookies:", cookies)
except urllib.error.HTTPError as e:
    print("Login error:", e.code, e.read().decode())
