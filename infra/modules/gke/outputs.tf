output "cluster_name" {
  value = google_container_cluster.this.name
}

output "dns_endpoint" {
  description = "Hostname of the control plane's DNS endpoint. Access is checked by IAM, not by caller IP."
  value       = google_container_cluster.this.control_plane_endpoints_config[0].dns_endpoint_config[0].endpoint
}

output "location" {
  value = google_container_cluster.this.location
}

output "node_service_account_email" {
  value = google_service_account.nodes.email
}
