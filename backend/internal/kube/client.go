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
	"strconv"
	"strings"
	"time"
)

// Reader is what the rollout watcher needs. Tests use a fake.
type Reader interface {
	// GetDeployment returns nil, nil when the Deployment does not exist (yet).
	GetDeployment(ctx context.Context, namespace, name string) (*Deployment, error)
	ListPods(ctx context.Context, namespace, labelSelector string) ([]Pod, error)
	// PodLogs returns the last tailLines lines a container wrote (with timestamps).
	// previous=true reads the container instance before the last restart.
	PodLogs(ctx context.Context, namespace, pod, container string, tailLines int, previous bool) (string, error)
}

// LogLimitBytes caps how much log text one request returns.
const LogLimitBytes = 256 << 10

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
		Name              string    `json:"name"`
		CreationTimestamp time.Time `json:"creationTimestamp"`
	} `json:"metadata"`
	Spec struct {
		NodeName   string      `json:"nodeName"`
		Containers []Container `json:"containers"`
	} `json:"spec"`
	Status struct {
		Phase             string            `json:"phase"`
		StartTime         *time.Time        `json:"startTime"`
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
		Running *struct {
			StartedAt time.Time `json:"startedAt"`
		} `json:"running"`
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

func (c *Client) PodLogs(ctx context.Context, namespace, pod, container string, tailLines int, previous bool) (string, error) {
	q := url.Values{"container": {container}, "tailLines": {strconv.Itoa(tailLines)}, "timestamps": {"true"},
		"limitBytes": {strconv.Itoa(LogLimitBytes)}}
	if previous {
		q.Set("previous", "true")
	}
	body, err := c.raw(ctx, "/api/v1/namespaces/"+url.PathEscape(namespace)+"/pods/"+url.PathEscape(pod)+"/log?"+q.Encode())
	return string(body), err
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	body, err := c.raw(ctx, path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

// GetRaw sends one GET request to the Kubernetes API (path from the server root, with its
// query string) and returns the body of a 200 answer, or an *APIError. Used to reach
// Prometheus through the API server's service proxy.
func (c *Client) GetRaw(ctx context.Context, path string) ([]byte, error) { return c.raw(ctx, path) }

// raw sends one GET request and returns the body of a 200 answer.
func (c *Client) raw(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		var status struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &status)
		return nil, &APIError{Status: res.StatusCode, Message: status.Message}
	}
	return body, nil
}
