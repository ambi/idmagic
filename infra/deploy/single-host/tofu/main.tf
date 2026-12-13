terraform {
  required_version = "~> 1.13.0"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "8.12.0"
    }
  }
  backend "gcs" {
    prefix = "idmagic/single-host"
  }
}

provider "google" {
  project = var.project_id
  region  = "asia-northeast1"
  zone    = "asia-northeast1-b"
}

variable "project_id" {
  type        = string
  description = "課金を有効にした専用 GCP プロジェクト"
}

variable "public_host" {
  type        = string
  default     = ""
  description = "空なら静的 IP を埋め込んだ sslip.io のホスト名を使う"
  validation {
    condition     = var.public_host == "" || can(regex("^[a-z0-9][a-z0-9.-]*[a-z0-9]$", var.public_host))
    error_message = "Use a hostname without scheme, port, or path."
  }
}

resource "google_project_service" "required" {
  for_each = toset([
    "compute.googleapis.com", "artifactregistry.googleapis.com",
    "iam.googleapis.com", "iamcredentials.googleapis.com",
    "sts.googleapis.com", "iap.googleapis.com", "oslogin.googleapis.com",
  ])
  service            = each.value
  disable_on_destroy = false
}

resource "google_compute_network" "main" {
  name                    = "idmagic-single-host"
  auto_create_subnetworks = false
  depends_on              = [google_project_service.required]
}

resource "google_compute_subnetwork" "main" {
  name          = "idmagic-single-host"
  ip_cidr_range = "10.185.0.0/24"
  network       = google_compute_network.main.id
}

resource "google_compute_address" "main" {
  name       = "idmagic-single-host"
  depends_on = [google_project_service.required]
}

resource "google_compute_firewall" "web" {
  name          = "idmagic-single-host-web"
  network       = google_compute_network.main.name
  source_ranges = ["0.0.0.0/0"]
  target_tags   = ["idmagic-single-host"]
  allow {
    protocol = "tcp"
    ports    = ["80", "443"]
  }
}

resource "google_compute_firewall" "iap" {
  name          = "idmagic-single-host-iap"
  network       = google_compute_network.main.name
  source_ranges = ["35.235.240.0/20"]
  target_tags   = ["idmagic-single-host"]
  allow {
    protocol = "tcp"
    ports    = ["22"]
  }
}

resource "google_service_account" "vm" {
  account_id = "idmagic-single-host"
  depends_on = [google_project_service.required]
}

resource "google_service_account" "ci" {
  account_id = "idmagic-image-publisher"
  depends_on = [google_project_service.required]
}

resource "google_artifact_registry_repository" "images" {
  location               = "asia-northeast1"
  repository_id          = "idmagic"
  format                 = "DOCKER"
  cleanup_policy_dry_run = true
  depends_on             = [google_project_service.required]
  cleanup_policies {
    id     = "delete-old"
    action = "DELETE"
    condition {
      tag_state  = "ANY"
      older_than = "2592000s"
    }
  }
  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions { keep_count = 20 }
  }
}

resource "google_artifact_registry_repository_iam_member" "reader" {
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:${google_service_account.vm.email}"
}

resource "google_artifact_registry_repository_iam_member" "writer" {
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = "serviceAccount:${google_service_account.ci.email}"
}

resource "google_iam_workload_identity_pool" "github" {
  workload_identity_pool_id = "idmagic-github"
  depends_on                = [google_project_service.required]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github"
  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
  }
  # main の push に限定し、PR にはクラウドの権限を渡さない。
  attribute_condition = "assertion.repository == 'ambi/idmagic' && assertion.repository_id == '1288515422' && assertion.repository_owner_id == '82609' && assertion.ref == 'refs/heads/main' && assertion.event_name == 'push'"
  oidc { issuer_uri = "https://token.actions.githubusercontent.com" }
}

resource "google_service_account_iam_member" "github" {
  service_account_id = google_service_account.ci.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository/ambi/idmagic"
}

resource "google_storage_bucket" "backup" {
  name                        = "${var.project_id}-idmagic-backup"
  location                    = "ASIA-NORTHEAST1"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false
  versioning { enabled = true }
  lifecycle_rule {
    condition { age = 30 }
    action { type = "Delete" }
  }
  lifecycle { prevent_destroy = true }
}

resource "google_storage_bucket_iam_member" "backup_writer" {
  bucket = google_storage_bucket.backup.name
  role   = "roles/storage.objectCreator"
  member = "serviceAccount:${google_service_account.vm.email}"
}

resource "google_compute_disk" "boot" {
  name       = "idmagic-single-host"
  type       = "pd-balanced"
  size       = 20
  image      = "ubuntu-os-cloud/ubuntu-2404-lts-amd64"
  depends_on = [google_project_service.required]
  lifecycle { prevent_destroy = true }
}

locals {
  public_host = var.public_host != "" ? var.public_host : "${replace(google_compute_address.main.address, ".", "-")}.sslip.io"
  cloud_init = {
    package_update = true
    packages       = ["docker.io", "docker-compose-v2", "jq", "curl"]
    write_files = concat([
      {
        path        = "/usr/local/bin/idmagic-host"
        permissions = "0700"
        content     = file("${path.module}/../host.sh")
      },
      ], [for name in ["idmagic-batch.service", "idmagic-batch.timer", "idmagic-backup.service", "idmagic-backup.timer"] : {
        path        = "/etc/systemd/system/${name}"
        permissions = "0644"
        content     = file("${path.module}/../systemd/${name}")
    }])
    runcmd = [
      "install -d -m 0700 /etc/idmagic /var/lib/idmagic/backup /opt/idmagic/releases",
      "install -d -m 0750 -o root -g 65532 /etc/idmagic/seed",
      "systemctl enable --now docker",
      "systemctl daemon-reload",
      # release と secrets を置くまでは ConditionPathExists で実行を抑える。
      "systemctl enable --now idmagic-batch.timer idmagic-backup.timer",
    ]
  }
}

resource "google_compute_instance" "main" {
  name                      = "idmagic-single-host"
  machine_type              = "e2-small"
  allow_stopping_for_update = true
  deletion_protection       = true
  tags                      = ["idmagic-single-host"]
  boot_disk {
    source      = google_compute_disk.boot.id
    auto_delete = false
  }
  network_interface {
    subnetwork = google_compute_subnetwork.main.id
    access_config { nat_ip = google_compute_address.main.address }
  }
  service_account {
    email  = google_service_account.vm.email
    scopes = ["https://www.googleapis.com/auth/cloud-platform"]
  }
  metadata = {
    enable-oslogin         = "TRUE"
    block-project-ssh-keys = "TRUE"
    user-data              = "#cloud-config\n${yamlencode(local.cloud_init)}"
  }
  shielded_instance_config {
    enable_secure_boot          = true
    enable_vtpm                 = true
    enable_integrity_monitoring = true
  }
  depends_on = [google_artifact_registry_repository_iam_member.reader, google_storage_bucket_iam_member.backup_writer]
}

output "public_host" { value = local.public_host }
output "external_ip" { value = google_compute_address.main.address }
output "backup_bucket" { value = google_storage_bucket.backup.name }
output "image_repository" { value = "asia-northeast1-docker.pkg.dev/${var.project_id}/idmagic" }
output "workload_identity_provider" { value = google_iam_workload_identity_pool_provider.github.name }
output "ci_service_account" { value = google_service_account.ci.email }
