#!/usr/bin/env bash
# Host setup script for LSA
set -e
 
echo "=== Installing LSA Host Dependencies (~46MB download) ==="
sudo apt update
sudo apt install -y qemu-system-x86 qemu-utils ovmf adb golang-go \
    libvirglrenderer1 wl-clipboard cpu-checker
 
echo "=== Configuring KVM Permissions ==="
# allow KVM without sudo
sudo usermod -aG kvm $USER
 
echo "=== Creating LSA Directories ==="
mkdir -p ~/.lsa ~/lsa-share ~/.local/bin
 
echo "=== Verifying KVM Status ==="
kvm-ok

echo "=========================================================="
echo "Host setup complete!"
echo "Please log out and log back in (or reboot) to apply KVM groups."
echo "=========================================================="
