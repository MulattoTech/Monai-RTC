import json
import os
import datetime

data_dir = r"C:\Users\Dylan\monai-service\.tuya-data"
os.makedirs(data_dir, exist_ok=True)

user_key = "us-west_dylanmellor_at_gmail_com"
user_file = os.path.join(data_dir, f"user_{user_key}.json")

user_data = {
    "region": "us-west",
    "email": "dylanmellor@gmail.com",
    "userKey": user_key,
    "lastRefresh": datetime.datetime.now(datetime.timezone.utc).isoformat(),
    "sessionData": {
        "region": "us-west",
        "serverHost": "a1-us.iotbing.com",
        "userEmail": "dylanmellor@gmail.com",
        "lastValidated": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "cookies": [],
        "loginResult": {
            "clientId": "tnyyanc5s9a8xsgk39tr",
            "uid": "az1782773354073lVY4U",
            "sid": "az178277V3354073lRVY4U8380b507fed2f3fdfaab220c20b35c7348",
            "partnerIdentity": "p2301014",
            "nickname": "Dylan",
            "username": "dylanmellor@gmail.com",
            "email": "dylanmellor@gmail.com",
            "domain": {
                "mobileMqttsUrl": "m1-us.iotbing.com",
                "mobileApiUrl": "a1-us.iotbing.com"
            }
        }
    }
}

with open(user_file, "w") as f:
    json.dump(user_data, f, indent=2)

cameras_file = os.path.join(data_dir, "cameras.json")
cameras_data = {
    "cameras": [
        {
            "userKey": user_key,
            "deviceId": "ebf350448d6bc7a396g0e8",
            "deviceName": "MonaiBabyCamera",
            "category": "sp",
            "rtspPath": "/MonaiBabyCamera",
            "productId": "h3qx6b3ufcatrero",
            "uuid": "apk14055429bdc6d9976",
            "skill": json.dumps({
                "v": 2,
                "sdk_version": "6.2.13",
                "channel_num": 1,
                "localStorage": 81799,
                "video_num": 3,
                "security_ability": 30
            })
        }
    ],
    "lastUpdated": datetime.datetime.now(datetime.timezone.utc).isoformat()
}

with open(cameras_file, "w") as f:
    json.dump(cameras_data, f, indent=2)

print("Successfully written user and camera registry files to .tuya-data!")
