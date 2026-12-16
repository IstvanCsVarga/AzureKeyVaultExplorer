package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/IstvanCsVarga/strongroom/internal/auth"
	"github.com/IstvanCsVarga/strongroom/internal/azure"
	"github.com/IstvanCsVarga/strongroom/internal/search"
)

// connection is everything that belongs to one session and goes away with it.
// Vault names are in lower case.
type connection struct {
	session *auth.Session
	azure   *azure.Client

	mu     sync.Mutex
	vaults []azure.Vault
	lists  map[string]*openList           // by vault and kind
	count  int                            // names the pages of lists
	texts  map[string]map[string][]string // by vault and item: what to search in
}

// openList is a list that the window is going through.
type openList struct {
	list *azure.List
	next string // stands for the page to get next; empty while getting one
}

func newConnection(s *auth.Session, client *http.Client) *connection {
	return &connection{
		session: s, azure: azure.New(s.Credential(), client),
		lists: map[string]*openList{}, texts: map[string]map[string][]string{},
	}
}

func (c *connection) listVaults(ctx context.Context) ([]azure.Vault, error) {
	vaults, err := c.azure.Vaults(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vaults = vaults
	return vaults, nil
}

func (c *connection) findVaults(query string) []string {
	c.mu.Lock()
	vaults := c.vaults
	c.mu.Unlock()
	var texts [][]string
	for _, v := range vaults {
		texts = append(texts, []string{v.Name, v.Subscription, v.ResourceGroup})
	}
	found, _ := search.Find(texts, query, search.Options{}) // only patterns can be wrong
	names := []string{}
	for _, i := range found {
		names = append(names, vaults[i].Name)
	}
	return names
}

type Page struct {
	Items []azure.Item `json:"items"`
	Next  string       `json:"next"` // empty on the last page
}

func (c *connection) items(ctx context.Context, vault string, kind azure.Kind, next string) (Page, error) {
	vault = strings.ToLower(vault)
	key := vault + " " + string(kind)
	replaced := errors.New("this list was replaced by a newer one")

	var l *openList
	if next == "" {
		list, err := c.azure.List(vault, kind)
		if err != nil {
			return Page{}, err
		}
		l = &openList{list: list}
		c.mu.Lock()
		c.lists[key] = l
		c.mu.Unlock()
	} else {
		c.mu.Lock()
		l = c.lists[key]
		if l == nil || l.next != next {
			c.mu.Unlock()
			return Page{}, replaced
		}
		l.next = ""
		c.mu.Unlock()
	}

	items, err := l.list.Next(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lists[key] != l {
		return Page{}, replaced
	}
	if err != nil || !l.list.More() {
		delete(c.lists, key)
	}
	if err != nil {
		return Page{}, err
	}
	if c.texts[vault] == nil {
		c.texts[vault] = map[string][]string{}
	}
	for _, i := range items {
		texts := []string{i.Name, i.ContentType}
		for k, v := range i.Tags {
			texts = append(texts, k, v)
		}
		c.texts[vault][string(i.Kind)+"/"+i.Name] = texts
	}
	if l.list.More() {
		c.count++
		l.next = strconv.Itoa(c.count)
	}
	return Page{items, l.next}, nil
}

func (c *connection) findItems(vault, query string, o search.Options) ([]string, error) {
	c.mu.Lock()
	known := maps.Clone(c.texts[strings.ToLower(vault)])
	c.mu.Unlock()
	names := slices.Sorted(maps.Keys(known))
	texts := make([][]string, len(names))
	for i, name := range names {
		texts[i] = known[name]
	}
	positions, err := search.Find(texts, query, o)
	if err != nil {
		return nil, err
	}
	found := []string{}
	for _, i := range positions {
		found = append(found, names[i])
	}
	return found, nil
}

func (c *connection) portalLink(vault string, kind azure.Kind, name string) (string, error) {
	base := "https://portal.azure.com/#@" + string(c.session.Tenant)
	if kind != "" {
		item, err := azure.ItemURL(vault, kind, name)
		if err != nil {
			return "", err
		}
		k := string(kind)
		return base + "/asset/Microsoft_Azure_KeyVault/" + strings.ToUpper(k[:1]) + k[1:] + "/" + item, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, v := range c.vaults {
		if strings.EqualFold(v.Name, vault) {
			return fmt.Sprintf("%s/resource/subscriptions/%s/resourceGroups/%s/providers/Microsoft.KeyVault/vaults/%s",
				base, url.PathEscape(v.SubscriptionID), url.PathEscape(v.ResourceGroup), url.PathEscape(v.Name)), nil
		}
	}
	return "", fmt.Errorf("%q is not one of the listed vaults", vault)
}
