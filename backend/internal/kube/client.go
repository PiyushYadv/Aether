// Package kube is Aether's read-only view of the Kubernetes cluster. It calls the
// Kubernetes REST API directly (GET requests only) with a service-account token whose
// RBAC role allows reading Deployments, Pods and their logs, and nothing else. Argo CD,
// not Aether, changes the cluster.
package kube

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Reader is what the rollout watcher needs. Tests use a fake.
type Reader interface {
	// GetDeployment returns nil, nil when the Deployment does not exist (yet).
	GetDeployment(ctx context.Context, namespace, name string) (*Deployment, error)
	ListPods(ctx context.Context, namespace, labelSelector string) ([]Pod, error)
}

// Deployment is the part of an apps/v1 Deployment Aether reads.
type Deployment struct {
	Metadata struct {
		Generation int64 `json:"generation"`
	} `json:"metadata"`
	Spec struct {
		Replicas *int32 `json:"replicas"`
		Template struct {
			Spec struct {
				Containers []Container `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
	Status struct {
		ObservedGeneration  int64       `json:"observedGeneration"`
		Replicas            int32       `json:"replicas"`
		UpdatedReplicas     int32       `json:"updatedReplicas"`
		ReadyReplicas       int32       `json:"readyReplicas"`
		AvailableReplicas   int32       `json:"availableReplicas"`
		UnavailableReplicas int32       `json:"unavailableReplicas"`
		Conditions          []Condition `json:"conditions"`
	} `json:"status"`
}

type Container struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type Condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// Pod is the part of a v1 Pod Aether reads.
type Pod struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Containers []Container `json:"containers"`
	} `json:"spec"`
	Status struct {
		Phase             string            `json:"phase"`
		ContainerStatuses []ContainerStatus `json:"containerStatuses"`
	} `json:"status"`
}

type ContainerStatus struct {
	Name         string `json:"name"`
	Ready        bool   `json:"ready"`
	RestartCount int32  `json:"restartCount"`
	State        struct {
		Waiting *struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"waiting"`
	} `json:"state"`
	LastState struct {
		Terminated *struct {
			Reason   string `json:"reason"`
			ExitCode int32  `json:"exitCode"`
		} `json:"terminated"`
	} `json:"lastState"`
}

// Client implements Reader over HTTPS.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient reads the service-account token and the cluster's CA certificate from files
// (written by scripts/cluster-up.sh) and returns a client that trusts only that CA.
func NewClient(apiURL, tokenFile, caFile string) (*Client, error) {
	token, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil, fmt.Errorf("reading Kubernetes token: %w", err)
	}
	ca, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("reading Kubernetes CA certificate: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("Kubernetes CA file has no PEM certificate")
	}
	if strings.TrimSpace(string(token)) == "" {
		return nil, errors.New("Kubernetes token file is empty")
	}
	return &Client{
		baseURL: strings.TrimRight(apiURL, "/"),
		token:   strings.TrimSpace(string(token)),
		http: &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
		},
	}, nil
}

// APIError is a non-2xx answer from the Kubernetes API.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("kubernetes: %d %s", e.Status, e.Message) }

func (c *Client) GetDeployment(ctx context.Context, namespace, name string) (*Deployment, error) {
	var d Deployment
	err := c.get(ctx, "/apis/apps/v1/namespaces/"+url.PathEscape(namespace)+"/deployments/"+url.PathEscape(name), &d)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Client) ListPods(ctx context.Context, namespace, labelSelector string) ([]Pod, error) {
	var out struct {
		Items []Pod `json:"items"`
	}
	err := c.get(ctx, "/api/v1/namespaces/"+url.PathEscape(namespace)+"/pods?labelSelector="+url.QueryEscape(labelSelector), &out)
	return out.Items, err
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var status struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &status)
		return &APIError{Status: res.StatusCode, Message: status.Message}
	}
	return json.Unmarshal(body, into)
}
