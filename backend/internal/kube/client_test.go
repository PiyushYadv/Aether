package kube

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClient(t *testing.T) {
	var gotAuth, gotQuery string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.Method != http.MethodGet {
			t.Errorf("Aether must only read from Kubernetes, got %s", r.Method)
		}
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/aether-a/deployments/app":
			_, _ = w.Write([]byte(`{"metadata":{"generation":4},"spec":{"replicas":2,"template":{"spec":{"containers":[{"name":"app","image":"i:1"}]}}},
				"status":{"observedGeneration":4,"availableReplicas":2,"conditions":[{"type":"Progressing","status":"True","reason":"NewReplicaSetAvailable"}]}}`))
		case "/api/v1/namespaces/aether-a/pods":
			gotQuery = r.URL.Query().Get("labelSelector")
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"app-1"},"status":{"phase":"Running","containerStatuses":[{"name":"app","ready":true,"restartCount":1}]}}]}`))
		default:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"kind":"Status","message":"not found"}`))
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	_ = os.WriteFile(filepath.Join(dir, "ca.crt"), ca, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "token"), []byte("sa-token\n"), 0o600)
	c, err := NewClient(srv.URL, filepath.Join(dir, "token"), filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	d, err := c.GetDeployment(ctx, "aether-a", "app")
	if err != nil || d == nil || *d.Spec.Replicas != 2 || d.Status.AvailableReplicas != 2 || d.Spec.Template.Spec.Containers[0].Image != "i:1" ||
		d.Status.Conditions[0].Reason != "NewReplicaSetAvailable" {
		t.Fatalf("GetDeployment: %+v, %v", d, err)
	}
	if gotAuth != "Bearer sa-token" {
		t.Fatalf("token not sent: %q", gotAuth)
	}
	if d, err := c.GetDeployment(ctx, "aether-b", "app"); d != nil || err != nil {
		t.Fatalf("missing Deployment should be nil, nil: %v %v", d, err)
	}
	pods, err := c.ListPods(ctx, "aether-a", "app.kubernetes.io/instance=aether-a")
	if err != nil || len(pods) != 1 || pods[0].Status.ContainerStatuses[0].RestartCount != 1 || gotQuery != "app.kubernetes.io/instance=aether-a" {
		t.Fatalf("ListPods: %+v %v %q", pods, err, gotQuery)
	}
	if _, err := c.ListPods(ctx, "missing", "x=y"); err == nil {
		t.Fatal("expected an error for a 404 list")
	}

	// Trusting a different CA, the same server is refused: only the cluster's CA counts.
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "other-ca"}, IsCA: true,
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	_ = os.WriteFile(filepath.Join(dir, "other.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	c2, _ := NewClient(srv.URL, filepath.Join(dir, "token"), filepath.Join(dir, "other.crt"))
	if _, err := c2.GetDeployment(ctx, "aether-a", "app"); err == nil {
		t.Fatal("expected a TLS error for an untrusted server")
	}
	if _, err := NewClient(srv.URL, filepath.Join(dir, "nope"), filepath.Join(dir, "ca.crt")); err == nil {
		t.Fatal("expected an error for a missing token file")
	}
}
