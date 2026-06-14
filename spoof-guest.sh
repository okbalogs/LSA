#!/system/bin/sh
# spoof-guest.sh — Hardware identity spoofing for Bliss OS guest
# Run via: adb shell su -c 'sh /sdcard/Download/spoof-guest.sh'
# This script uses resetprop to dynamically override system properties
# at runtime without modifying build.prop on disk.

# ---------- Device Identity → Google Pixel 6 ----------
resetprop ro.product.model        "Pixel 6"
resetprop ro.product.brand        "google"
resetprop ro.product.manufacturer "Google"
resetprop ro.product.device       "oriole"
resetprop ro.product.name         "oriole"
resetprop ro.build.product        "oriole"
resetprop ro.product.board        "oriole"

# ---------- Build Fingerprint ----------
resetprop ro.build.fingerprint    "google/oriole/oriole:12/SQ3A.220705.003.A1/8672226:user/release-keys"
resetprop ro.build.display.id     "SQ3A.220705.003.A1"
resetprop ro.build.description    "oriole-user 12 SQ3A.220705.003.A1 8672226 release-keys"
resetprop ro.build.tags           "release-keys"
resetprop ro.build.type           "user"

# ---------- Hide Emulator / VM Traces ----------
resetprop ro.kernel.qemu          "0"
resetprop ro.kernel.qemu.gles     "0"
resetprop ro.hardware.chipname    "Tensor"
resetprop ro.boot.hardware        "oriole"
resetprop ro.debuggable           "0"
resetprop ro.secure               "1"
resetprop ro.build.selinux        "1"

# ---------- Hardware Characteristics ----------
resetprop ro.hardware.egl         "mali"
resetprop gsm.version.baseband    "g5123b-96417-220621-B-8671612"
resetprop ro.boot.vbmeta.device_state "locked"

echo "lsa: spoofing applied (Pixel 6 identity)"
