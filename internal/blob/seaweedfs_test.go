package blob

import (
	"strings"
	"testing"

	"github.com/hellopoisonx/echo/internal/config"
)

func TestSeaweedFSStore_ObjectPathIsTenantScoped(t *testing.T) {
	t.Parallel()

	store := &SeaweedFSStore{cfg: config.SeaweedFSConfig{Root: "/echo"}}
	got := store.objectPath(42, strings.Repeat("a", 64), "../合同 草稿.pdf")
	want := "/echo/tenants/42/attachments/aa/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/合同_草稿.pdf"
	if got != want {
		t.Fatalf("objectPath() = %q, want %q", got, want)
	}
}

func TestSeaweedFSStore_Collection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		cfg      config.SeaweedFSConfig
		tenantID int64
		want     string
	}{
		{
			name:     "per tenant collection",
			cfg:      config.SeaweedFSConfig{Collection: "echo", PerTenantCollection: true},
			tenantID: 7,
			want:     "echo_t7",
		},
		{
			name:     "shared collection",
			cfg:      config.SeaweedFSConfig{Collection: "echo", PerTenantCollection: false},
			tenantID: 7,
			want:     "echo",
		},
		{
			name:     "sanitize collection",
			cfg:      config.SeaweedFSConfig{Collection: "echo/prod", PerTenantCollection: true},
			tenantID: 7,
			want:     "echo_prod_t7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &SeaweedFSStore{cfg: tt.cfg}
			if got := store.collection(tt.tenantID); got != tt.want {
				t.Fatalf("collection() = %q, want %q", got, tt.want)
			}
		})
	}
}
