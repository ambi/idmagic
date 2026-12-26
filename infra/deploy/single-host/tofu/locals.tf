locals {
  deployment_name  = "idmagic-single-host"
  region           = "asia-northeast1"
  zone             = "asia-northeast1-b"
  vpc_subnet       = "10.185.0.0/24"
  web_ports        = ["80", "443"]
  iap_source_range = "35.235.240.0/20"
  iap_port         = "22"
  image_repository = "idmagic"
  machine_type     = "e2-small"
  boot_disk_type   = "pd-balanced"
  boot_disk_size   = 20
}
