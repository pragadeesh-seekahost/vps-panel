# Builds a qcow2 Ubuntu image with the panel pre-installed, ready to import
# as a Virtualizor OS template. See image/README.md.
#
#   packer init image/
#   packer build -var ubuntu=24.04 -var panel_tarball=dist/skpanel_1.0.0_linux_amd64.tar.gz image/

packer {
  required_plugins {
    qemu = {
      source  = "github.com/hashicorp/qemu"
      version = "~> 1.1"
    }
  }
}

variable "ubuntu" {
  type        = string
  default     = "24.04"
  description = "Ubuntu release: 22.04, 24.04 or 26.04"
}

variable "panel_tarball" {
  type        = string
  description = "Release tarball from `make dist UPDATE_ROOT=...` (must bundle update/root.json)"
}

variable "disk_size" {
  type    = string
  default = "10G" # grows to the plan's disk size on provisioning
}

locals {
  codename = { "22.04" = "jammy", "24.04" = "noble", "26.04" = "resolute" }[var.ubuntu]
  base_url = "https://cloud-images.ubuntu.com/releases/${var.ubuntu}/release"
}

source "qemu" "ubuntu" {
  iso_url          = "${local.base_url}/ubuntu-${var.ubuntu}-server-cloudimg-amd64.img"
  iso_checksum     = "file:${local.base_url}/SHA256SUMS"
  disk_image       = true
  disk_size        = var.disk_size
  format           = "qcow2"
  accelerator      = "kvm"
  headless         = true
  memory           = 2048
  cpus             = 2
  net_device       = "virtio-net"
  disk_interface   = "virtio"
  output_directory = "output/skpanel-ubuntu-${var.ubuntu}"
  vm_name          = "skpanel-ubuntu-${var.ubuntu}.qcow2"

  # Cloud-init seed: a throwaway build user, removed before capture.
  cd_files = ["image/http/meta-data", "image/http/user-data"]
  cd_label = "cidata"

  ssh_username     = "packer"
  ssh_password     = "packer-build-only"
  ssh_timeout      = "15m"
  shutdown_command = "sudo shutdown -P now"
}

build {
  sources = ["source.qemu.ubuntu"]

  provisioner "shell" {
    inline = [
      "cloud-init status --wait",
      "sudo DEBIAN_FRONTEND=noninteractive apt-get update",
      "sudo DEBIAN_FRONTEND=noninteractive apt-get -y upgrade",
      "sudo DEBIAN_FRONTEND=noninteractive apt-get -y install curl openssl ca-certificates",
    ]
  }

  provisioner "file" {
    source      = var.panel_tarball
    destination = "/tmp/skpanel.tar.gz"
  }

  provisioner "shell" {
    inline = [
      "mkdir -p /tmp/skpanel && tar -xzf /tmp/skpanel.tar.gz -C /tmp/skpanel --strip-components=1",
      "test -f /tmp/skpanel/update/root.json || { echo 'tarball has no update/root.json; build it with UPDATE_ROOT=' >&2; exit 1; }",
      "sudo /tmp/skpanel/install.sh",
      "sudo /opt/skpanel/current/skpanel doctor || true",
      "sudo /opt/skpanel/current/skpanel image-prep --yes",
      # Remove the build user last; the image boots with whatever access
      # Virtualizor provisions (root password / SSH key via cloud-init).
      "sudo rm -rf /tmp/skpanel /tmp/skpanel.tar.gz",
      "sudo sed -i '/^packer:/d' /etc/sudoers.d/90-cloud-init-users 2>/dev/null || true",
      "sudo userdel -rf packer || true",
    ]
  }
}
