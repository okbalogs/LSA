# Input Device Configuration for virtio-tablet-pci
# Tells Android to treat the virtio tablet as a touchscreen
# rather than an external mouse/pointer device.
#
# Install path inside guest:
#   /system/usr/idc/Vendor_0627_Product_0001.idc
#
# The vendor:product 0627:0001 is the standard virtio-tablet
# PCI device ID as exposed by QEMU.

device.internal = 1
touch.deviceType = touchScreen
touch.orientationAware = 1
