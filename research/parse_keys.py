import re

with open(r'C:\Users\Dylan\.gemini\antigravity-cli\brain\90f4bf1e-9c1d-4b64-af07-378f27f7b769\scratch\memory_hits.txt', 'r', encoding='utf-8', errors='ignore') as f:
    text = f.read()

keys = set(re.findall(r'aesKey\\":\\"([a-f0-9]{32})\\"', text) + re.findall(r'aes_key\\":\\"([a-f0-9]{32})\\"', text))
print('Found aesKeys:', keys)

passwords = set(re.findall(r'password\\":\\"([a-f0-9]{8})\\"', text))
print('Found passwords:', passwords)

# Also check for any 16-character keys or localKey
local_keys = set(re.findall(r'localKey\\":\\"([^\"]{16})\\"', text) + re.findall(r'local_key\\":\\"([^\"]{16})\\"', text))
print('Found localKeys:', local_keys)
