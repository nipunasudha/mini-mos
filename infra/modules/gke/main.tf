# Dedicated identity for the nodes. We do not use the Compute default service
# account: new projects often no longer grant it Editor, so nodes would fail to
# write logs or pull images.
resource "google_service_account" "nodes" {
  project      = var.project_id
  account_id   = "${var.name}-nodes"
  display_name = "GKE nodes for ${var.name}"
}

# Logs, metrics and the other things a node needs to join the cluster.
resource "google_project_iam_member" "nodes_default" {
  project = var.project_id
  role    = "roles/container.defaultNodeServiceAccount"
  member  = "serviceAccount:${google_service_account.nodes.email}"
}

# Pull our own images from Artifact Registry. Granted on the project (not the
# repo) because this module does not know the repo; the registry module does.
resource "google_project_iam_member" "nodes_registry_reader" {
  project = var.project_id
  role    = "roles/artifactregistry.reader"
  member  = "serviceAccount:${google_service_account.nodes.email}"
}

resource "google_container_cluster" "this" {
  project  = var.project_id
  name     = var.name
  location = var.location # a zone => zonal Standard cluster

  network    = var.network_id
  subnetwork = var.subnet_id

  # No default node pool: on GKE 1.36.4+ leaving out initial_node_count and
  # remove_default_node_pool creates the cluster without one. (Older versions
  # needed a throwaway pool created and then deleted, which cost minutes.)
  # The only pool is the spot pool below.

  # The demo cluster is destroyed every day.
  deletion_protection = false

  release_channel {
    channel = "REGULAR"
  }

  # Dataplane V2 (Cilium). This is what enforces Kubernetes NetworkPolicy.
  datapath_provider = "ADVANCED_DATAPATH"

  # Workload Identity: pods can act as Google service accounts without keys.
  workload_identity_config {
    workload_pool = "${var.project_id}.svc.id.goog"
  }

  ip_allocation_policy {
    cluster_secondary_range_name  = var.pods_range_name
    services_secondary_range_name = var.services_range_name
  }

  # Nodes get only private IPs, and there is no public IP endpoint at all. People
  # and Terraform reach the control plane through the DNS endpoint instead: Google
  # checks their IAM identity, not their IP, so a changing home IP or a GitHub
  # runner cannot lock anyone out. Nodes keep using the internal IP endpoint.
  private_cluster_config {
    enable_private_nodes    = true
    enable_private_endpoint = true
    master_ipv4_cidr_block  = var.master_ipv4_cidr_block
  }

  control_plane_endpoints_config {
    dns_endpoint_config {
      allow_external_traffic = true
    }
  }

  # Empty on purpose: no IP allow-list. Only the internal endpoint takes IP traffic,
  # from inside the VPC. Leaving the block out would keep whatever list GCP already has.
  master_authorized_networks_config {}
}

resource "google_container_node_pool" "spot" {
  # Paused: no nodes, so nothing is billed except what the GKE free tier covers
  # (one zonal control plane) and the Postgres disk. Unpausing recreates the pool;
  # everything in the cluster (Argo CD, the apps, the Postgres volume) is still there.
  count = var.paused ? 0 : 1

  project  = var.project_id
  name     = "spot"
  location = var.location
  cluster  = google_container_cluster.this.name

  # Not node_count: it conflicts with autoscaling, which then owns the size.
  initial_node_count = var.node_count

  autoscaling {
    min_node_count = 2
    max_node_count = 4
  }

  node_config {
    machine_type = var.machine_type
    spot         = true # cheap, and can be reclaimed at any time (fine for a demo)

    # GKE's default boot disk is 100 GB pd-balanced, which counts against the regional
    # SSD quota (250 GB on a fresh project: 3 nodes don't fit). pd-standard uses the much
    # larger HDD quota. 50 GB, not less: GKE keeps most of a small disk for itself (20 GB
    # left pods ~4 GB), and Kafka's data and Prometheus's database live on the node disk too
    # (both are emptyDir). At 20 GB, pulling every image at once after a pause evicted pods.
    disk_size_gb    = 50
    disk_type       = "pd-standard"
    service_account = google_service_account.nodes.email

    # Access is controlled by IAM roles on the service account, not by scopes.
    oauth_scopes = ["https://www.googleapis.com/auth/cloud-platform"]

    shielded_instance_config {
      enable_secure_boot          = true
      enable_integrity_monitoring = true
    }

    # Serve pods the Workload Identity metadata server, not the node's own SA.
    workload_metadata_config {
      mode = "GKE_METADATA"
    }
  }

  # The node SA needs its roles before nodes boot, or they cannot pull images.
  depends_on = [
    google_project_iam_member.nodes_default,
    google_project_iam_member.nodes_registry_reader,
  ]
}
