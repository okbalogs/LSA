#!/usr/bin/env bash
# Installer script for Bliss OS VM
set -e

# Find ISO in current directory (repository root) before we cd
ISO_FILE=$(ls Bliss-*.iso 2>/dev/null | head -n 1)

if [ -z "$ISO_FILE" ]; then
    echo "ERROR: Could not find any Bliss-*.iso in the current directory."
    echo "Please download the Bliss OS ISO and place it in the LSA folder before running this script."
    exit 1
fi
# Get absolute path
ISO_ABS_PATH=$(readlink -f "$ISO_FILE")

LSA_DIR="$HOME/.lsa"
cd "$LSA_DIR"
 
# raw sparse disk — friendliest format for an HDD (no qcow2 fragmentation)
if [ ! -f bliss.img ]; then
    echo "Creating 16GB raw sparse VM disk..."
    qemu-img create -f raw bliss.img 16G
fi
echo "Found ISO: $ISO_FILE"
echo "Starting QEMU Installer..."
echo ""
echo "=== IMPORTANT INSTALLATION INSTRUCTIONS ==="
echo "1. Select 'Installation - Install Android-x86 to harddisk'"
echo "2. Select 'Create/Modify partitions' -> No to GPT"
echo "3. Create a New -> Primary -> Bootable partition, then Write and Quit"
echo "4. Select the new partition (vda1), format as ext4"
echo "5. Choose YES to install GRUB"
echo "6. Choose YES to make /system read-write"
echo "7. When finished, select 'Reboot' and then CLOSE the QEMU window."
echo "==========================================="
sleep 3

qemu-system-x86_64 \
  -enable-kvm -cpu host -smp 4 -m 4096 \
  -device virtio-vga-gl -display gtk,gl=on \
  -drive file=bliss.img,if=virtio,format=raw,cache=writeback,aio=threads \
  -cdrom "$ISO_ABS_PATH" -boot d \
  -device virtio-net-pci,netdev=n0 -netdev user,id=n0 \
  -device intel-hda -device hda-duplex,audiodev=snd0 -audiodev pa,id=snd0 \
  -usb -device usb-tablet
