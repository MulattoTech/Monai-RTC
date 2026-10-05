import requests
import json
import time

s = requests.Session()
s.headers.update({
    "Content-Type": "application/json; charset=utf-8",
    "Origin": "https://protect-us.ismartlife.me",
    "Referer": "https://protect-us.ismartlife.me/login",
    "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
    "X-Requested-With": "XMLHttpRequest"
})

url = "https://protect-us.ismartlife.me/api/login/security/QCtoken"
r = s.post(url)
print("QCtoken status:", r.status_code)
print("QCtoken body:", r.text)

res = r.json()
if res.get("success"):
    token = res.get("result")
    print(f"Token: {token}")
    
    # Check poll endpoint
    poll_url = f"https://protect-us.ismartlife.me/api/login/security/QCpoll?token={token}"
    r_poll = s.post(poll_url)
    print("QCpoll test:", r_poll.status_code, r_poll.text)
