# OS image with the panel pre-installed

This directory builds the Ubuntu images (22.04, 24.04 and 26.04) that new VPS
orders are provisioned from. Every server built from them boots with the
panel installed but unclaimed, and with no secrets shared with any other
server.

## Build

Needs a Linux host with KVM, [Packer](https://developer.hashicorp.com/packer)
1.10+ and the release tarball:

```sh
make dist VERSION=1.0.0 UPDATE_ROOT=/secure/update-repo/metadata/1.root.json
packer init image/
packer build -var ubuntu=24.04 -var panel_tarball=dist/skpanel_1.0.0_linux_amd64.tar.gz image/
packer build -var ubuntu=22.04 -var panel_tarball=dist/skpanel_1.0.0_linux_amd64.tar.gz image/
packer build -var ubuntu=26.04 -var panel_tarball=dist/skpanel_1.0.0_linux_amd64.tar.gz image/
```

The output is `output/skpanel-ubuntu-<version>/skpanel-ubuntu-<version>.qcow2`.

## What the build does

1. Boots the official Ubuntu cloud image (checksum-verified) with a throwaway
   `packer` user.
2. Upgrades packages and runs `install.sh` from the tarball. The tarball must
   bundle `update/root.json`, so the image trusts our update server from day one.
3. Runs `skpanel doctor`, then `skpanel image-prep --yes`. That removes:
   - panel state and secrets
   - TLS keys
   - logs
   - SSH host keys
   - the machine id
   - cloud-init state

   It also enables `skpanel-firstboot.service`.
4. Deletes the build user and powers off.

## First boot of a customer server

1. `skpanel-firstboot.service` runs once:
   - creates the machine id and SSH host keys if cloud-init has not
   - adds a 2 GB swap file when the server has none and at least 10 GB free
   - writes `/var/lib/skpanel/.initialized`
2. The panel starts. It generates this server's own TLS certificate, secret key and claim code.
3. The SSH login message shows the panel URL and the claim code.

## Import into Virtualizor

Convert the image if your storage needs raw (`qemu-img convert -O raw`). Then
add it as an OS template in Virtualizor for KVM, with cloud-init enabled so
the root password and SSH keys from the order are applied. Test one VPS
from the template with the checklist in `docs/runbooks/test-on-vps.md` before
offering it.
