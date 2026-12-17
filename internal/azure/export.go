package azure

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azcertificates"
	"software.sslmate.com/src/go-pkcs12"
)

// PrivateCertificate gets a certificate with its private key, as a PKCS #12
// file that opens only with a password made up here. An empty version means the
// current one.
func (c *Client) PrivateCertificate(ctx context.Context, vault, name, version string) (file []byte, password Value, err error) {
	v, err := c.open(vault)
	if err != nil {
		return nil, Value{}, err
	}
	if err := CheckItem(name, version); err != nil {
		return nil, Value{}, err
	}
	got, err := v.certificate(ctx, name, version)
	if err != nil {
		return nil, Value{}, err
	}
	// Key Vault keeps the private key in a secret of the same name.
	at := newItem(Secret, (*string)(got.SID), nil)
	if !strings.EqualFold(at.Name, name) || at.Version == "" {
		return nil, Value{}, fmt.Errorf("Azure did not say where the private key of %s is", name)
	}
	secret, err := c.SecretValue(ctx, vault, name, at.Version)
	if err != nil {
		return nil, Value{}, err
	}
	key, chain, err := readPrivate(secret.Reveal())
	if err != nil {
		if !exportable(got.Policy) {
			return nil, Value{}, fmt.Errorf("%s was made so that its private key cannot leave Key Vault", name)
		}
		return nil, Value{}, fmt.Errorf("could not read the private key of %s: %w", name, err)
	}
	i := slices.IndexFunc(chain, func(x *x509.Certificate) bool { return bytes.Equal(x.Raw, got.CER) })
	if i < 0 || !belongs(key, chain[i]) {
		return nil, Value{}, fmt.Errorf("Azure sent a private key that does not belong to %s", name)
	}
	text := rand.Text()
	// What newer formats have over this one, macOS cannot read.
	file, err = pkcs12.Modern2023.Encode(key, chain[i], slices.Concat(chain[:i], chain[i+1:]), text)
	if err != nil {
		return nil, Value{}, fmt.Errorf("could not export %s: %w", name, err)
	}
	return file, newValue(text), nil
}

// certificate gets a certificate with its policy. There is one for all versions,
// and Key Vault leaves it out if asked for a certain one.
func (v *vaultClient) certificate(ctx context.Context, name, version string) (azcertificates.Certificate, error) {
	got, err := v.certificates.GetCertificate(ctx, name, version, nil)
	if err == nil && got.Policy == nil {
		var p azcertificates.GetCertificatePolicyResponse
		p, err = v.certificates.GetCertificatePolicy(ctx, name, nil)
		got.Policy = &p.CertificatePolicy
	}
	return got.Certificate, err
}

// readPrivate reads what Key Vault keeps for a certificate: PEM, or PKCS #12
// without a password in base64. The certificates can be in any order.
func readPrivate(secret string) (crypto.PrivateKey, []*x509.Certificate, error) {
	if !strings.Contains(secret, "-----BEGIN ") {
		raw, err := base64.StdEncoding.DecodeString(secret)
		if err != nil {
			return nil, nil, err
		}
		key, first, others, err := pkcs12.DecodeChain(raw, "")
		return key, append([]*x509.Certificate{first}, others...), err
	}
	var key crypto.PrivateKey
	var chain []*x509.Certificate
	err := errors.New("there is no certificate next to it")
	for block, rest := pem.Decode([]byte(secret)); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != "CERTIFICATE" {
			continue
		}
		c, err1 := x509.ParseCertificate(block.Bytes)
		if err1 != nil {
			return nil, nil, err1
		}
		chain = append(chain, c)
		if key == nil {
			var pair tls.Certificate
			pair, err = tls.X509KeyPair(pem.EncodeToMemory(block), []byte(secret))
			key = pair.PrivateKey
		}
	}
	return key, chain, err
}

func belongs(key crypto.PrivateKey, cert *x509.Certificate) bool {
	signer, ok := key.(crypto.Signer)
	if !ok {
		return false
	}
	public, ok := signer.Public().(interface{ Equal(crypto.PublicKey) bool })
	return ok && public.Equal(cert.PublicKey)
}

// exportable is false if Key Vault never gives out the certificate's private
// key.
func exportable(p *azcertificates.CertificatePolicy) bool {
	e := value(value(p).KeyProperties).Exportable
	return e == nil || *e
}
