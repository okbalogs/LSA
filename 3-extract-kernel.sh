#!/usr/bin/env bash
# Script to extract kernel + initrd from VM image for direct boot
set -e

LSA_DIR="$HOME/.lsa"
cd "$LSA_DIR"

if [ ! -f bliss.img ]; then
    echo "Error: bliss.img not found in $LSA_DIR."
    exit 1
fi
 
echo "Mounting disk image..."
LOOP=$(sudo losetup -fP --show bliss.img)
sudo mkdir -p /mnt/blissimg
sudo mount ${LOOP}p1 /mnt/blissimg
 
# Bliss installs into a folder like /blissos-15.9.x — find it
SRC_DIR=$(sudo ls -d /mnt/blissimg/blissos* /mnt/blissimg/android* 2>/dev/null | head -n1)

if [ -z "$SRC_DIR" ]; then
    echo "Error: Could not locate android/blissos directory in the partition mount."
    sudo umount /mnt/blissimg
    sudo losetup -d $LOOP
    exit 1
fi

echo "Found install dir: $SRC_DIR"
 
echo "Extracting kernel files for direct boot..."
sudo cp "$SRC_DIR/kernel"      "$LSA_DIR/kernel"
sudo cp "$SRC_DIR/initrd.img"  "$LSA_DIR/initrd.img"
sudo chown $USER:$USER "$LSA_DIR/kernel" "$LSA_DIR/initrd.img"
 
echo "Extracting kernel arguments from grub.cfg..."
# Get the first 'linux' line, strip the 'linux /path/to/kernel' prefix, and remove 'quiet'
CMDLINE=$(sudo grep -m1 -E "^[[:space:]]*linux[[:space:]]+" /mnt/blissimg/boot/grub/grub.cfg | sed -E 's/^[[:space:]]*linux[[:space:]]+[^[:space:]]+[[:space:]]+//' | sed 's/quiet//g' | sed 's/  */ /g')

echo "Base CMDLINE: $CMDLINE"
# Append the necessary 3D acceleration flags
FULL_CMDLINE="$CMDLINE HWC=drm_minigbm GRALLOC=minigbm_arcvm"
echo "$FULL_CMDLINE" > "$LSA_DIR/cmdline.txt"
echo "Saved to cmdline.txt: $FULL_CMDLINE"
 
sudo umount /mnt/blissimg
sudo losetup -d $LOOP

echo ""
echo "Kernel extraction and configuration complete!"
echo "You can now run 'make install' and start your VM with 'lsa start'."
