package azure

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azsecrets"
)

// Properties are what people can change about a secret without changing its
// value.
type Properties struct {
	Enabled     bool              `json:"enabled"`
	Expires     *time.Time        `json:"expires"`
	NotBefore   *time.Time        `json:"notBefore"`
	ContentType string            `json:"contentType"`
	Tags        map[string]string `json:"tags"`
}

// CreateSecret makes a new secret. If the name is taken, it changes nothing:
// Key Vault itself would add a version to the secret that is there.
func (c *Client) CreateSecret(ctx context.Context, vault, name, value string, p Properties) (Item, error) {
	versions, err := c.versions(vault, Secret, name)
	if err != nil {
		return Item{}, err
	}
	for versions.More() {
		page, err := versions.Next(ctx)
		if p := Explain(err); p != nil && p.Reason == NotFound {
			break
		}
		if err != nil {
			return Item{}, err
		}
		if len(page) > 0 {
			return Item{}, &finding{Exists, fmt.Sprintf("%s already has a secret named %s", vault, name)}
		}
	}
	return c.SetSecret(ctx, vault, name, value, p)
}

// SetSecret adds a version, which becomes the current one.
func (c *Client) SetSecret(ctx context.Context, vault, name, value string, p Properties) (Item, error) {
	v, err := c.open(vault)
	if err != nil {
		return Item{}, err
	}
	if err := CheckItem(name, ""); err != nil {
		return Item{}, err
	}
	made, err := v.secrets.SetSecret(ctx, name, azsecrets.SetSecretParameters{
		Value: &value, ContentType: &p.ContentType, Tags: tags(p.Tags),
		SecretAttributes: &azsecrets.SecretAttributes{Enabled: &p.Enabled, Expires: p.Expires, NotBefore: p.NotBefore},
	}, nil)
	if err != nil {
		return Item{}, hideAnswer(err)
	}
	return changed(made.Secret), nil
}

// UpdateSecret changes one version. Only what differs between from and to is
// sent, so it does not undo what somebody else changes at the same time.
func (c *Client) UpdateSecret(ctx context.Context, vault, name, version string, from, to Properties) (Item, error) {
	v, err := c.open(vault)
	if err != nil {
		return Item{}, err
	}
	if err := CheckItem(name, version); err != nil {
		return Item{}, err
	}
	if version == "" {
		return Item{}, errors.New("a change needs the version it is for")
	}
	var send azsecrets.UpdateSecretPropertiesParameters
	a := azsecrets.SecretAttributes{Expires: changedDate(from.Expires, to.Expires), NotBefore: changedDate(from.NotBefore, to.NotBefore)}
	if from.Enabled != to.Enabled {
		a.Enabled = &to.Enabled
	}
	if a != (azsecrets.SecretAttributes{}) {
		send.SecretAttributes = &a
	}
	if from.ContentType != to.ContentType {
		send.ContentType = &to.ContentType
	}
	if !maps.Equal(from.Tags, to.Tags) {
		send.Tags = tags(to.Tags)
	}
	got, err := v.secrets.UpdateSecretProperties(ctx, name, version, send, nil)
	if err != nil {
		return Item{}, err // neither the question nor the answer has the value
	}
	i := changed(got.Secret)
	if azcore.IsNullValue(a.Expires) && i.Expires != nil || azcore.IsNullValue(a.NotBefore) && i.NotBefore != nil {
		return Item{}, errors.New("Azure saved the change but kept a date that should go. A new version of the secret can do without it")
	}
	return i, nil
}

// changedDate returns nil if there is nothing to change, and the SDK's null if
// the date should go.
func changedDate(from, to *time.Time) *time.Time {
	switch {
	case to == nil && from != nil:
		return azcore.NullValue[*time.Time]()
	case to == nil || from != nil && from.Equal(*to):
		return nil
	}
	return to
}

// tags is never nil, because Azure replaces all tags or none.
func tags(from map[string]string) map[string]*string {
	to := map[string]*string{}
	for k, v := range from {
		to[k] = &v
	}
	return to
}

// changed leaves out the value, which Azure sends back with a new version.
func changed(s azsecrets.Secret) Item {
	return secretItem(&azsecrets.SecretProperties{ID: s.ID, ContentType: s.ContentType, Attributes: s.Attributes, Tags: s.Tags, Managed: s.Managed})
}
