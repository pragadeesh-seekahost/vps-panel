# Testing the panel on a real VPS

Every change is installed and exercised automatically on Ubuntu 22.04 and
24.04 virtual machines in CI (`test/integration/run.sh`, the `integration`
job). Run the same checks on our own infrastructure before a release reaches
customers, and whenever the OS template changes.

> [!CAUTION]
> Use disposable test VPSes only. Never run these steps on a customer server.

## 1. Automated check on a fresh test VPS

Order a fresh VPS (2 vCPU / 4 GB, Ubuntu 22.04 or 24.04) from the normal
Virtualizor plan, so it matches what customers get. Then:

```sh
ssh root@TEST_VPS 'apt-get update && apt-get install -y golang-go git python3 curl'
ssh root@TEST_VPS 'git clone https://github.com/pragadeesh-seekahost/vps-panel && cd vps-panel && test/integration/run.sh'
```

The distro's Go is older than the Go version `go.mod` requires, so it
downloads the pinned toolchain the first time it runs. That needs outbound
HTTPS to `proxy.golang.org`.

The script ends with `all integration checks passed`. If it fails, it prints
the service status, recent journal lines and update status.

## 2. Manual check of a release candidate

```sh
make dist VERSION=1.0.0-rc.1 UPDATE_ROOT=/secure/update-repo/metadata/1.root.json
scripts/install-on-vps.sh root@TEST_VPS dist/skpanel_1.0.0-rc.1_linux_amd64.tar.gz
```

Then work through this list in a browser:

| # | Check | Expected |
|---|---|---|
| 1 | SSH in as root | Login message shows the panel URL, the claim code and the certificate fingerprint |
| 2 | Open `https://IP:8443` | Browser warns about the self-signed certificate; its fingerprint matches the login message |
| 3 | Claim with the code, then on a second VPS with the root password | Both work; a wrong code or password is refused |
| 4 | Two-step login with a phone app (Google Authenticator, 1Password) | Codes are accepted; reusing a code is refused |
| 5 | Sign out, sign in with a recovery code | Works once; the same code is refused the second time |
| 6 | Overview | CPU, memory, disk and uptime match `top` and `df -h /`; services list matches `systemctl` |
| 7 | Restart `cron` from the overview | Succeeds and appears in the activity log |
| 8 | Activity log | Shows "Log intact" |
| 9 | Updates page | Shows the running version; "Check now" reaches the update server |
| 10 | `sudo skpanel admin reset-password` | Old sessions end; the new password works |
| 11 | `sudo skpanel doctor` | All checks pass (clock sync may warn on some hypervisors) |
| 12 | Reboot the VPS | Panel comes back by itself; sessions survive or ask to sign in again |

## 3. OS template

After building an image (`image/README.md`):

1. Provision two VPSes from the template.
2. Check that their claim codes, certificate fingerprints and `/etc/machine-id` all differ.
3. Check `ls /etc/ssh/ssh_host_*` shows host keys, and that they differ between the two VPSes.
4. Run section 2 on one of them.

## 4. Update path

On a test VPS running the current stable release:

1. Publish the candidate to the `beta` channel (`skpanel-release publish --channel beta`).
2. Switch the test VPS to Beta on the Updates page, then press "Install now".
3. Confirm the new version is running and your session and data are intact.
4. Promote the release to `stable` only after it has been on beta for a full update cycle with no rollbacks reported.
