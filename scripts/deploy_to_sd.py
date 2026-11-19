#!/usr/bin/env python3
"""
Monai Baby Monitor - MicroSD Flash Synchronizer & Verifier
Copies the complete Tuya trigger suite from sd_card_payload to F:\
Preserves DCIM, audiocache, smartsnap, and tmpRecord intact.
Verifies all files with SHA256 checksums after copy.
"""

import os
import shutil
import hashlib

SOURCE_DIR = r"C:\Tools\Dev\monai-service\sd_card_payload"
TARGET_DRIVE = "F:\\"

def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        while chunk := f.read(65536):
            h.update(chunk)
    return h.hexdigest()

def main():
    if not os.path.exists(TARGET_DRIVE):
        print(f"ERROR: Target drive {TARGET_DRIVE} not found!")
        return 1

    print(f"Deploying payload from {SOURCE_DIR} to {TARGET_DRIVE}...")
    copied_count = 0
    verified_count = 0

    for root, dirs, files in os.walk(SOURCE_DIR):
        rel_path = os.path.relpath(root, SOURCE_DIR)
        target_root = os.path.join(TARGET_DRIVE, rel_path) if rel_path != "." else TARGET_DRIVE
        os.makedirs(target_root, exist_ok=True)

        for fname in files:
            src_file = os.path.join(root, fname)
            dst_file = os.path.join(target_root, fname)
            
            # Copy file
            shutil.copy2(src_file, dst_file)
            copied_count += 1

            # Verify checksum
            src_hash = sha256_file(src_file)
            dst_hash = sha256_file(dst_file)
            if src_hash != dst_hash:
                print(f"ERROR: Hash mismatch on {dst_file}!")
                return 1
            verified_count += 1
            print(f"[OK] {os.path.relpath(dst_file, TARGET_DRIVE)} ({os.path.getsize(dst_file)} bytes)")

    print(f"\nSuccessfully deployed and verified {verified_count}/{copied_count} files to {TARGET_DRIVE}!")
    return 0

if __name__ == "__main__":
    import sys
    sys.exit(main())
