# LSA (Linux Subsystem for Android)

LSA is a lightweight, high-performance Android subsystem for Linux desktop environments (designed and tested on Pop!_OS / Ubuntu / Debian). 

Instead of relying on heavy pre-packaged emulator frameworks (like Waydroid or Android Studio), LSA uses a custom Go CLI to orchestrate **Bliss OS (Android-x86)** inside a KVM micro-VM. It uses direct-kernel boot (bypassing GRUB entirely) and communicates directly with QEMU via QMP for instant snapshots, clipboard synchronization, and ADB plumbing.

## 🚀 Features

- **Hardware Acceleration:** Native VirGL 3D graphics acceleration via `virtio-vga-gl` and GTK.
- **Direct Kernel Boot:** Bypasses GRUB for blazing fast startup times.
- **Automatic Folder Sharing:** Automatically mounts `~/lsa-share` via `9p` so you can easily transfer files between your Linux host and the Android VM.
- **Clipboard Sync:** Bi-directional clipboard synchronization between your host and the Android environment.
- **Double-Click APK Install:** Registers a Linux `.desktop` handler so you can simply double-click any `.apk` file in your Linux file manager to install it directly into LSA.
- **Android Intents:** Use `lsa open <url>` from your Linux terminal to instantly open links or apps inside Android.
- **Hardware Spoofing:** Automatically spoofs Google Pixel 6 properties and hides the hypervisor from the guest to bypass basic app detection (Note: Play Integrity / Strong Integrity checks cannot be bypassed on x86).
- **Phone Aspect Ratio:** Boot customized into a `1080x1920` portrait orientation with native touchscreen passthrough.

## 📋 Prerequisites

LSA is designed for Debian-based systems. It requires **Hardware Virtualization (KVM)** to be enabled in your BIOS/UEFI.

> [!WARNING]  
> **Bliss OS Version Requirement:** The extraction and spoofing logic in these scripts is currently heavily optimized for **Bliss OS v16.9.4 x86_64 FOSS 20240211**. Using generic Android-x86 images or older Bliss OS builds may result in boot failures.

Download the required ISO here: [Bliss-v16.9.4-x86_64-OFFICIAL-foss-20240211.iso](https://blissos.org) and place it in the root of this repository before starting.

## 🛠️ Installation

The installation is broken down into three simple automated steps.

### 1. Install Host Dependencies
Run the host setup script to install QEMU, Go, and configure KVM permissions.
```bash
./1-setup-host.sh
```
*(You may need to log out and log back in, or reboot, for the `kvm` user group to apply).*

### 2. Install Bliss OS to Virtual Disk
Ensure the downloaded `Bliss-v16.9.4...iso` is in this directory, then run:
```bash
./2-install-bliss.sh
```
This will launch the QEMU installer GUI. Follow these precise steps inside the GUI:
1. Select **Installation - Install Android-x86 to harddisk**.
2. Select **Create/Modify partitions** -> **No** to GPT.
3. Create a **New** -> **Primary** -> **Bootable** partition. **Write** and **Quit**.
4. Select the new partition (`vda1`) and format it as **ext4**.
5. Choose **YES** to install GRUB.
6. Choose **YES** to make `/system` read-write.
7. Select **Reboot** and immediately close the QEMU window.

### 3. Extract Kernel & Install CLI
Run the extraction script to pull the kernel and initrd out of the virtual disk for fast direct-booting, and then compile the Go CLI:
```bash
./3-extract-kernel.sh
make install
```

## 🎮 Usage

LSA is controlled entirely via the `lsa` command-line tool.

| Command | Description |
|---|---|
| `lsa start` | Boots up the Android subsystem in the background. |
| `lsa stop` | Gracefully shuts down the Android subsystem. |
| `lsa suspend` | Freezes the VM and saves its state to disk instantly. |
| `lsa resume` | Instantly wakes the VM up from a suspended state. |
| `lsa status` | Checks if LSA is currently running. |
| `lsa shell [cmd]` | Run a raw ADB shell command inside Android. |
| `lsa open <uri>` | Sends an intent to Android (e.g. `lsa open https://google.com`). |

## ⚠️ Known Limitations

- **WhatsApp & Secure Apps**: WhatsApp and certain banking apps use the Google Play Integrity API to check for physical ARM TrustZone hardware. Because this is an x86 virtual machine, it will always fail the strong integrity check. **You cannot link a primary WhatsApp account inside this VM.** We recommend using WhatsApp Web natively on Linux instead.
- **Portrait Only Support**: The `drm_minigbm` driver in this specific Bliss OS build requires the QEMU window to be initialized in a specific resolution layout. LSA defaults to 1080x1920.

## 📜 Architecture

LSA is written in Go and interfaces with QEMU via a Unix Socket using the QEMU Machine Protocol (QMP). This allows LSA to send precise lifecycle events (like `stop`, `cont`, `system_powerdown`) without relying on brittle process management.
