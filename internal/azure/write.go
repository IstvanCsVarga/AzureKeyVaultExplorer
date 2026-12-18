package azure

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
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
	return c.set(ctx, vault, name, value, p, tags(nil, nil, p.Tags))
}

// AddVersion adds a version, which becomes the current one. It gets what to
// says, except where that is what the user saw in the version before, which is
// from: a content type or a tag that they have not touched is taken over as it
// is now, because others may have changed it meanwhile.
func (c *Client) AddVersion(ctx context.Context, vault, name, value string, from, to Properties) (Item, error) {
	now, err := c.Versions(ctx, vault, Secret, name)
	if err != nil {
		return Item{}, err
	}
	if len(now) == 0 {
		return Item{}, gone(vault, name)
	}
	p := to
	if from.ContentType == to.ContentType {
		p.ContentType = now[0].ContentType
	}
	return c.set(ctx, vault, name, value, p, tags(now[0].Tags, from.Tags, to.Tags))
}

func gone(vault, name string) error {
	return &finding{NotFound, name + " is not in " + vault + " any more"}
}

// set adds a version, and the secret if there is none with that name.
func (c *Client) set(ctx context.Context, vault, name, value string, p Properties, tags map[string]*string) (Item, error) {
	v, err := c.open(vault)
	if err != nil {
		return Item{}, err
	}
	if err := CheckItem(name, ""); err != nil {
		return Item{}, err
	}
	made, err := v.secrets.SetSecret(once(ctx), name, azsecrets.SetSecretParameters{
		Value: &value, ContentType: &p.ContentType, Tags: tags,
		SecretAttributes: &azsecrets.SecretAttributes{Enabled: &p.Enabled, Expires: p.Expires, NotBefore: p.NotBefore},
	}, nil)
	if err != nil {
		return Item{}, unsure(err)
	}
	return changed(made.Secret)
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
		now, err := c.Versions(ctx, vault, Secret, name)
		if err != nil {
			return Item{}, err
		}
		i := slices.IndexFunc(now, func(i Item) bool { return i.Version == version })
		if i < 0 {
			return Item{}, gone(vault, name)
		}
		send.Tags = tags(now[i].Tags, from.Tags, to.Tags)
	}
	got, err := v.secrets.UpdateSecretProperties(once(ctx), name, version, send, nil)
	if err != nil {
		return Item{}, unsure(err)
	}
	i, err := changed(got.Secret)
	if err != nil {
		return Item{}, err
	}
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

// tags changes what differs between from and to in the tags that are there now.
// It is never nil, because Azure replaces all tags or none.
func tags(now, from, to map[string]string) map[string]*string {
	all := map[string]*string{}
	for name, value := range now {
		_, saw := from[name]
		if _, wanted := to[name]; wanted || !saw {
			all[name] = &value
		}
	}
	for name, value := range to {
		if was, saw := from[name]; !saw || was != value {
			all[name] = &value
		}
	}
	return all
}

// once keeps the SDK from sending a change again if Azure is busy or does not
// answer. That could save a secret twice, or undo what others have changed
// while it waited.
func once(ctx context.Context) context.Context {
	return policy.WithRetryOptions(ctx, policy.RetryOptions{MaxRetries: -1})
}

// unsure is for the error of a request that was to change something. Unless
// Azure has said no, it may have made the change. Azure's answer can hold a
// secret then, so the error does not quote it.
func unsure(err error) error {
	p := Explain(err)
	var answer *azcore.ResponseError
	if p != nil && (p.Reason == Unreachable || errors.As(err, &answer) && answer.StatusCode/100 != 4) {
		return &finding{Unsure, p.Message}
	}
	return err
}

// changed leaves out the value, which Azure sends back with a new version.
func changed(s azsecrets.Secret) (Item, error) {
	i := secretItem(&azsecrets.SecretProperties{ID: s.ID, ContentType: s.ContentType, Attributes: s.Attributes, Tags: s.Tags, Managed: s.Managed})
	return i, named(i.Name)
}

// named is for what Azure's yes to a change says that the change was about.
// Azure always says it. If it is missing, the yes is not Azure's or not all of
// it, and the change may have been made or not.
func named(what string) error {
	if what == "" {
		return &finding{Unsure, "the answer was a yes that does not say to what"}
	}
	return nil
}
