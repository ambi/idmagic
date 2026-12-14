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
  region  = local.region
  zone    = local.zone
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
  name                    = local.deployment_name
  auto_create_subnetworks = false
  depends_on              = [google_project_service.required]
}

resource "google_compute_subnetwork" "main" {
  name          = local.deployment_name
  ip_cidr_range = local.vpc_subnet
  network       = google_compute_network.main.id
}

resource "google_compute_address" "main" {
  name       = local.deployment_name
  depends_on = [google_project_service.required]
}

resource "google_compute_firewall" "web" {
  name          = "${local.deployment_name}-web"
  network       = google_compute_network.main.name
  source_ranges = ["0.0.0.0/0"]
  target_tags   = [local.deployment_name]
  allow {
    protocol = "tcp"
    ports    = local.web_ports
  }
}

resource "google_compute_firewall" "iap" {
  name          = "${local.deployment_name}-iap"
  network       = google_compute_network.main.name
  source_ranges = [local.iap_source_range]
  target_tags   = [local.deployment_name]
  allow {
    protocol = "tcp"
    ports    = [local.iap_port]
  }
}

resource "google_service_account" "vm" {
  account_id = local.deployment_name
  depends_on = [google_project_service.required]
}

resource "google_service_account" "ci" {
  account_id = "idmagic-image-publisher"
  depends_on = [google_project_service.required]
}

resource "google_artifact_registry_repository" "images" {
  location               = local.region
  repository_id          = local.image_repository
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
  location                    = upper(local.region)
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
  name       = local.deployment_name
  type       = local.boot_disk_type
  size       = local.boot_disk_size
  image      = "ubuntu-os-cloud/ubuntu-2404-lts-amd64"
  depends_on = [google_project_service.required]
  lifecycle { prevent_destroy = true }
}

locals {
  public_host = var.public_host != "" ? var.public_host : "${replace(google_compute_address.main.address, ".", "-")}.sslip.io"
}

resource "google_compute_instance" "main" {
  name                      = local.deployment_name
  machine_type              = local.machine_type
  allow_stopping_for_update = true
  deletion_protection       = true
  tags                      = [local.deployment_name]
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
output "image_repository" { value = "${local.region}-docker.pkg.dev/${var.project_id}/${local.image_repository}" }
output "workload_identity_provider" { value = google_iam_workload_identity_pool_provider.github.name }
output "ci_service_account" { value = google_service_account.ci.email }
