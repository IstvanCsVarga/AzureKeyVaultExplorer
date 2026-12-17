package azure

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/IstvanCsVarga/strongroom/internal/fakeazure"
)

type issued struct {
	cert *x509.Certificate
	key  crypto.Signer
}

// issue makes a certificate that by signed, or that signed itself.
func issue(t *testing.T, name string, key crypto.Signer, by *issued) issued {
	t.Helper()
	c := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name},
		NotBefore: t0, NotAfter: t0.AddDate(50, 0, 0), BasicConstraintsValid: true, IsCA: by == nil || name == "intermediate",
	}
	if by == nil {
		by = &issued{c, key}
	}
	made, err := x509.ParseCertificate(must(x509.CreateCertificate(rand.Reader, c, by.cert, key.Public(), by.key)))
	if err != nil {
		t.Fatal(err)
	}
	return issued{made, key}
}

func ecKey(curve elliptic.Curve) crypto.Signer { return must(ecdsa.GenerateKey(curve, rand.Reader)) }

func asPEM(key crypto.Signer, chain ...*x509.Certificate) string {
	var b bytes.Buffer
	if key != nil {
		_ = pem.Encode(&b, &pem.Block{Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(key))})
	}
	for _, c := range chain {
		_ = pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
	}
	return b.String()
}

// certified is a vault with one certificate whose secret has the given value.
func certified(cert *x509.Certificate, value string) *fakeazure.Vault {
	const id = "11111111111111111111111111111111"
	v := vault("myvault")
	v.Certificates = []*fakeazure.Object{secret("web", &fakeazure.Version{ID: id, CER: cert.Raw})}
	v.Secrets = []*fakeazure.Object{secret("web", &fakeazure.Version{ID: id, Value: value, Managed: true})}
	return v
}

// Key Vault hands out private keys in several forms, depending on how the
// certificate came into the vault.
func TestPrivateCertificate(t *testing.T) {
	root := issue(t, "root", ecKey(elliptic.P256()), nil)
	intermediate := issue(t, "intermediate", ecKey(elliptic.P384()), &root)
	leaf := issue(t, "shop.contoso.com", ecKey(elliptic.P256()), &intermediate)
	rsaLeaf := issue(t, "shop.contoso.com", must(rsa.GenerateKey(rand.Reader, 2048)), &intermediate)
	big := issue(t, "shop.contoso.com", ecKey(elliptic.P521()), nil)
	pfx := func(e *pkcs12.Encoder, key crypto.Signer, chain ...*x509.Certificate) string {
		return base64.StdEncoding.EncodeToString(must(e.Encode(key, chain[0], chain[1:], "")))
	}
	for name, tt := range map[string]struct {
		leaf   issued
		others []*x509.Certificate
		secret string
	}{
		"an old PFX":          {leaf, []*x509.Certificate{intermediate.cert, root.cert}, pfx(pkcs12.LegacyRC2, leaf.key, leaf.cert, intermediate.cert, root.cert)},
		"an old PFX with RSA": {rsaLeaf, []*x509.Certificate{intermediate.cert}, pfx(pkcs12.LegacyDES, rsaLeaf.key, rsaLeaf.cert, intermediate.cert)},
		"a modern PFX":        {leaf, nil, pfx(pkcs12.Modern2023, leaf.key, leaf.cert)},
		"a PFX in the clear":  {big, nil, pfx(pkcs12.Passwordless, big.key, big.cert)},
		"a PFX that starts with the root": {leaf, []*x509.Certificate{root.cert, intermediate.cert},
			pfx(pkcs12.LegacyDES, leaf.key, root.cert, intermediate.cert, leaf.cert)},
		"PEM": {leaf, []*x509.Certificate{intermediate.cert, root.cert}, asPEM(leaf.key, leaf.cert, intermediate.cert, root.cert)},
		"PEM that starts with the root": {leaf, []*x509.Certificate{root.cert, intermediate.cert},
			asPEM(leaf.key, root.cert, intermediate.cert, leaf.cert)},
		"PEM with RSA": {rsaLeaf, nil, "Bag Attributes: none\r\n" + strings.ReplaceAll(asPEM(rsaLeaf.key, rsaLeaf.cert), "\n", "\r\n")},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := connect(fakeazure.New(certified(tt.leaf.cert, tt.secret)))
			file, password, err := client.PrivateCertificate(t.Context(), "myvault", "web", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := pkcs12.DecodeChain(file, ""); err == nil {
				t.Error("the file opens without a password")
			}
			if len(password.Reveal()) < 26 {
				t.Errorf("the password has only %d characters", len(password.Reveal()))
			}
			key, cert, others, err := pkcs12.DecodeChain(file, password.Reveal())
			if err != nil {
				t.Fatal(err)
			}
			if !cert.Equal(tt.leaf.cert) || !key.(crypto.Signer).Public().(interface{ Equal(crypto.PublicKey) bool }).Equal(tt.leaf.key.Public()) {
				t.Errorf("got the certificate of %s", cert.Subject)
			}
			if !slices.EqualFunc(others, tt.others, (*x509.Certificate).Equal) {
				t.Errorf("got %d other certificates, want %d", len(others), len(tt.others))
			}
			_, again, _ := client.PrivateCertificate(t.Context(), "myvault", "web", "")
			if again.Reveal() == password.Reveal() {
				t.Error("two files have the same password")
			}
		})
	}
}

// The version on the screen is the one that gets exported.
func TestPrivateCertificateOfAVersion(t *testing.T) {
	first, second := issue(t, "first", ecKey(elliptic.P256()), nil), issue(t, "second", ecKey(elliptic.P256()), nil)
	v := certified(first.cert, asPEM(first.key, first.cert))
	const next = "22222222222222222222222222222222"
	v.Certificates[0].Versions = append(v.Certificates[0].Versions, &fakeazure.Version{ID: next, CER: second.cert.Raw})
	v.Secrets[0].Versions = append(v.Secrets[0].Versions, &fakeazure.Version{ID: next, Value: asPEM(second.key, second.cert)})
	client, _ := connect(fakeazure.New(v))
	for version, want := range map[string]issued{"": second, next: second, "11111111111111111111111111111111": first} {
		file, password, err := client.PrivateCertificate(t.Context(), "myvault", "web", version)
		if err != nil {
			t.Fatal(err)
		}
		if _, got, _, err := pkcs12.DecodeChain(file, password.Reveal()); err != nil || !got.Equal(want.cert) {
			t.Errorf("version %q: got %v, %v", version, got.Subject, err)
		}
	}
}

func TestPrivateCertificateThatStaysInside(t *testing.T) {
	c := issue(t, "web", ecKey(elliptic.P256()), nil)
	for name, secret := range map[string]string{
		"PEM": asPEM(nil, c.cert),
		"PFX": base64.StdEncoding.EncodeToString(must(pkcs12.LegacyDES.EncodeTrustStore([]*x509.Certificate{c.cert}, ""))),
	} {
		v := certified(c.cert, secret)
		v.Certificates[0].Versions[0].Locked = true
		client, _ := connect(fakeazure.New(v))
		for _, version := range []string{"", v.Certificates[0].Versions[0].ID} {
			if _, _, err := client.PrivateCertificate(t.Context(), "myvault", "web", version); err == nil || !strings.Contains(err.Error(), "cannot leave") {
				t.Errorf("%s, version %q: got %v", name, version, err)
			}
			if info, err := client.CertificateDetails(t.Context(), "myvault", "web", version); err != nil || info.Exportable || info.ContentType != "application/x-pkcs12" {
				t.Errorf("%s, version %q: got %+v, %v", name, version, info, err)
			}
		}
	}
	client, _ := connect(fakeazure.New(certified(c.cert, "")))
	if info, err := client.CertificateDetails(t.Context(), "myvault", "web", ""); err != nil || !info.Exportable {
		t.Errorf("got %+v, %v", info, err)
	}
}

// A file with the wrong key would only show once it is in use.
func TestPrivateCertificateChecksWhatItGets(t *testing.T) {
	c, other := issue(t, "web", ecKey(elliptic.P256()), nil), issue(t, "other", ecKey(elliptic.P256()), nil)
	for name, secret := range map[string]string{
		"another certificate":     asPEM(other.key, other.cert),
		"another key":             asPEM(other.key, c.cert),
		"another key in a PFX":    base64.StdEncoding.EncodeToString(must(pkcs12.LegacyDES.Encode(other.key, c.cert, nil, ""))),
		"something else":          "hunter2",
		"something else in PEM":   "-----BEGIN PRIVATE KEY-----\nhunter2hunter2==\n-----END PRIVATE KEY-----\n" + asPEM(nil, c.cert),
		"something else as a PFX": base64.StdEncoding.EncodeToString([]byte("hunter2")),
		"nothing":                 "",
	} {
		client, _ := connect(fakeazure.New(certified(c.cert, secret)))
		file, password, err := client.PrivateCertificate(t.Context(), "myvault", "web", "")
		if err == nil || file != nil || password.Reveal() != "" {
			t.Errorf("%s: got %d bytes, %v", name, len(file), err)
		} else if strings.Contains(err.Error(), "hunter2") || secret != "" && strings.Contains(err.Error(), secret) {
			t.Errorf("%s: the error quotes the secret: %v", name, err)
		}
	}
}

// The vault says where a certificate's secret is. It can only be in the same
// vault, under the same name.
func TestPrivateCertificateLooksNowhereElse(t *testing.T) {
	c := issue(t, "web", ecKey(elliptic.P256()), nil)
	for _, sid := range []string{
		`""`, `null`, `"https://myvault.vault.azure.net/secrets/web"`, `"https://myvault.vault.azure.net/secrets/db-password/11111111111111111111111111111111"`,
		`"https://myvault.vault.azure.net/secrets/web/..%2f..%2fkeys"`, `"nonsense"`,
	} {
		v := certified(c.cert, asPEM(c.key, c.cert))
		v.Secrets = append(v.Secrets, secret("db-password", &fakeazure.Version{ID: "11111111111111111111111111111111", Value: "hunter2"}))
		az := fakeazure.New(v)
		az.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Header.Get("Authorization") == "" || !strings.HasPrefix(r.URL.Path, "/certificates/") {
				return false
			}
			_, _ = w.Write([]byte(`{"id":"https://myvault.vault.azure.net/certificates/web/x","sid":` + sid + `,"cer":"` + base64.StdEncoding.EncodeToString(c.cert.Raw) + `"}`))
			return true
		}
		client, _ := connect(az)
		if _, _, err := client.PrivateCertificate(t.Context(), "myvault", "web", ""); err == nil {
			t.Errorf("%s: no error", sid)
		}
		if r := az.Requests(); slices.ContainsFunc(r, func(r string) bool { return strings.Contains(r, "/secrets/") }) {
			t.Errorf("%s: sent %v", sid, r)
		}
	}
}

// The file is for other programs, and they are pickier than the library that
// wrote it.
func TestPrivateCertificateOpensElsewhere(t *testing.T) {
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("there is no openssl")
	}
	root := issue(t, "root", ecKey(elliptic.P256()), nil)
	for name, key := range map[string]crypto.Signer{"EC": ecKey(elliptic.P256()), "RSA": must(rsa.GenerateKey(rand.Reader, 2048))} {
		leaf := issue(t, "shop.contoso.com", key, &root)
		client, _ := connect(fakeazure.New(certified(leaf.cert, asPEM(leaf.key, leaf.cert, root.cert))))
		file, password, err := client.PrivateCertificate(t.Context(), "myvault", "web", "")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "web.pfx")
		if err := os.WriteFile(path, file, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(openssl, "pkcs12", "-in", path, "-nodes", "-passin", "env:PASSWORD")
		cmd.Env = append(os.Environ(), "PASSWORD="+password.Reveal())
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Count(string(out), "BEGIN CERTIFICATE") != 2 || strings.Count(string(out), "PRIVATE KEY-----") != 2 {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}
