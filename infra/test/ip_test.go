package test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// publicIP is the address this machine reaches the internet from.
func publicIP(t *testing.T) string {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://checkip.amazonaws.com", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "could not detect public IP")
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return strings.TrimSpace(string(body))
}

// TestMyIPIsAuthorised fails when this machine's public IP is not in
// master_authorized_cidrs in envs/dev/terraform.tfvars. With a changed IP the
// control plane ignores you, kubectl hangs, and Terraform's Helm provider plans to
// reinstall Argo CD (runbook section 9). Skipped where the file doesn't exist,
// such as CI, because the file is git-ignored.
func TestMyIPIsAuthorised(t *testing.T) {
	tfvars, err := os.ReadFile(filepath.Join("..", "envs", "dev", "terraform.tfvars"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("no infra/envs/dev/terraform.tfvars on this machine")
	}
	require.NoError(t, err)

	list := regexp.MustCompile(`(?s)master_authorized_cidrs\s*=\s*\[(.*?)\]`).FindSubmatch(tfvars)
	require.NotNil(t, list, "master_authorized_cidrs is not set in terraform.tfvars")

	ip := net.ParseIP(publicIP(t))
	require.NotNil(t, ip, "checkip did not return an IP address")

	var cidrs []string
	for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(list[1], -1) {
		_, network, err := net.ParseCIDR(string(m[1]))
		require.NoError(t, err, "bad CIDR in terraform.tfvars")
		if network.Contains(ip) {
			return
		}
		cidrs = append(cidrs, string(m[1]))
	}
	t.Fatalf("your public IP %s is not in master_authorized_cidrs %v.\n"+
		"Set master_authorized_cidrs = [\"%s/32\"] in infra/envs/dev/terraform.tfvars, then run\n"+
		"  cd infra/envs/dev && terraform apply -target=module.gke.google_container_cluster.this",
		ip, cidrs, ip)
}
