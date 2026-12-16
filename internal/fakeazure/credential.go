package fakeazure

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// User is the name of the fake's usual user.
const User = "ada@contoso.com"

// Credential gives out tokens that only the fake accepts.
type Credential struct {
	User string // if not the usual one
}

func (c Credential) GetToken(_ context.Context, o policy.TokenRequestOptions) (azcore.AccessToken, error) {
	claims, err := json.Marshal(map[string]string{"tid": cmp.Or(o.TenantID, Tenant), "oid": cmp.Or(c.User, ObjectID), "upn": cmp.Or(c.User, User)})
	if err != nil {
		return azcore.AccessToken{}, err
	}
	encode := base64.RawURLEncoding.EncodeToString
	return azcore.AccessToken{Token: encode([]byte(`{"alg":"none"}`)) + "." + encode(claims) + ".fake", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

// tenantOf returns the tenant that a request's token is for, if it has one.
func tenantOf(r *http.Request) string {
	parts := strings.Split(r.Header.Get("Authorization"), ".")
	if len(parts) != 3 {
		return ""
	}
	var claims struct {
		Tenant string `json:"tid"`
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(b, &claims) != nil {
		return ""
	}
	return claims.Tenant
}
