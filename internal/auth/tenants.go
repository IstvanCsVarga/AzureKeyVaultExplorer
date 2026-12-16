package auth

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armsubscriptions"
)

type Tenant struct {
	ID     TenantID `json:"id"`
	Name   string   `json:"name"`
	Domain string   `json:"domain"`
}

// Tenants lists every tenant the user can switch to, by name.
func Tenants(ctx context.Context, cred azcore.TokenCredential, opts *arm.ClientOptions) ([]Tenant, error) {
	client, err := armsubscriptions.NewTenantsClient(cred, opts)
	if err != nil {
		return nil, err
	}
	var tenants []Tenant
	for pager := client.NewListPager(nil); pager.More(); {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Value {
			if d == nil || d.TenantID == nil {
				continue
			}
			id, err := ParseTenantID(*d.TenantID)
			if err != nil {
				continue
			}
			t := Tenant{ID: id, Name: deref(d.DisplayName), Domain: deref(d.DefaultDomain)}
			t.Name = cmp.Or(t.Name, t.Domain, string(id))
			tenants = append(tenants, t)
		}
	}
	slices.SortFunc(tenants, func(a, b Tenant) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return tenants, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
