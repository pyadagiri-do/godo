// Smoke the MaxPodsPerNode client fields against a live API and print the raw
// request and response bodies.
//
//	DIGITALOCEAN_TOKEN=... go run ./examples/kubernetes/maxpods-smoke
//
// Flags:
//
//	-mode=safe     (default) list or get clusters, then send create requests that
//	               the API should reject (422). Creates nothing.
//	-mode=create   also creates clusters with MaxPodsPerNode omitted and set to 220,
//	               then deletes them.
//	-ids           comma-separated cluster IDs to get instead of listing
//	-region        region for create requests (default sgp1)
//	-version       supported version for create requests (default 1.36.5-do.3)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/digitalocean/godo"
)

type loggingTransport struct {
	token string
	base  http.RoundTripper
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)

	fmt.Printf("\n>>> %s %s\n", req.Method, req.URL.String())
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if len(body) > 0 {
			fmt.Printf("REQ BODY:\n%s\n", prettyJSON(body))
		}
	}

	resp, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(respBody))
	fmt.Printf("<<< %s\nRESP BODY:\n%s\n", resp.Status, prettyJSON(respBody))
	return resp, nil
}

func prettyJSON(b []byte) string {
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return string(b)
	}
	return out.String()
}

func main() {
	mode := flag.String("mode", "safe", "safe (422 checks only) or create (also creates and deletes clusters)")
	clusterIDs := flag.String("ids", "", "comma-separated cluster IDs to get (default: list)")
	region := flag.String("region", "sgp1", "region for create requests")
	version := flag.String("version", "1.36.5-do.3", "supported version for create requests")
	flag.Parse()

	token := strings.TrimSpace(os.Getenv("DIGITALOCEAN_TOKEN"))
	if token == "" {
		fmt.Fprintln(os.Stderr, "set DIGITALOCEAN_TOKEN, for example: export DIGITALOCEAN_TOKEN=$(doctl auth token)")
		os.Exit(1)
	}

	client, err := godo.New(&http.Client{Transport: &loggingTransport{token: token, base: http.DefaultTransport}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	ctx := context.Background()

	fmt.Println("=== 1. Get or list clusters (MaxPodsPerNode unmarshaling) ===")
	if *clusterIDs != "" {
		for _, id := range strings.Split(*clusterIDs, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			c, _, err := client.Kubernetes.Get(ctx, id)
			if err != nil {
				fmt.Printf("Get(%s) err: %v\n", id, err)
				continue
			}
			fmt.Printf("PARSED: id=%s name=%s version=%s MaxPodsPerNode=%d\n", c.ID, c.Name, c.VersionSlug, c.MaxPodsPerNode)
		}
	} else {
		clusters, _, err := client.Kubernetes.List(ctx, &godo.ListOptions{PerPage: 20})
		if err != nil {
			fmt.Printf("List err: %v\n", err)
		}
		for _, c := range clusters {
			fmt.Printf("PARSED: id=%s name=%s version=%s MaxPodsPerNode=%d\n", c.ID, c.Name, c.VersionSlug, c.MaxPodsPerNode)
		}
	}

	pool := []*godo.KubernetesNodePoolCreateRequest{{Name: "pool-a", Size: "s-1vcpu-2gb", Count: 1}}

	fmt.Println("\n=== 2. Create with MaxPodsPerNode=200 (expect 422: value not allowed) ===")
	_, _, err = client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-bad-value", RegionSlug: *region, VersionSlug: *version,
		MaxPodsPerNode: 200, NodePools: pool,
	})
	fmt.Printf("RESULT err: %v\n", err)

	fmt.Println("\n=== 3. Create with MaxPodsPerNode=220 on 1.34.12-do.2 (expect 422: version not supported) ===")
	_, _, err = client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-old-version", RegionSlug: *region, VersionSlug: "1.34.12-do.2",
		MaxPodsPerNode: 220, NodePools: pool,
	})
	fmt.Printf("RESULT err: %v\n", err)

	if *mode != "create" {
		fmt.Println("\nDone (safe mode). Use -mode=create to also create clusters with MaxPodsPerNode omitted and set to 220.")
		return
	}

	fmt.Println("\n=== 4. Create with MaxPodsPerNode omitted (expect no max_pods_per_node in request, 110 in response) ===")
	c0, _, err := client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-omitted", RegionSlug: *region, VersionSlug: *version, NodePools: pool,
	})
	if err != nil {
		fmt.Printf("RESULT err: %v\n", err)
	} else {
		fmt.Printf("PARSED: id=%s MaxPodsPerNode=%d\n", c0.ID, c0.MaxPodsPerNode)
		if _, err := client.Kubernetes.Delete(ctx, c0.ID); err != nil {
			fmt.Printf("cleanup delete %s err: %v\n", c0.ID, err)
		}
	}

	fmt.Println("\n=== 5. Create with MaxPodsPerNode=110 (explicit, expect 110 in request and response) ===")
	c110, _, err := client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-110", RegionSlug: *region, VersionSlug: *version,
		MaxPodsPerNode: 110, NodePools: pool,
	})
	if err != nil {
		fmt.Printf("RESULT err: %v\n", err)
	} else {
		fmt.Printf("PARSED: id=%s MaxPodsPerNode=%d\n", c110.ID, c110.MaxPodsPerNode)
		if _, err := client.Kubernetes.Delete(ctx, c110.ID); err != nil {
			fmt.Printf("cleanup delete %s err: %v\n", c110.ID, err)
		}
	}

	fmt.Println("\n=== 6. Create with MaxPodsPerNode=220 (expect 220 in request and response) ===")
	c220, _, err := client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-220", RegionSlug: *region, VersionSlug: *version,
		MaxPodsPerNode: 220, NodePools: pool,
	})
	if err != nil {
		fmt.Printf("RESULT err: %v\n", err)
	} else {
		fmt.Printf("PARSED: id=%s MaxPodsPerNode=%d\n", c220.ID, c220.MaxPodsPerNode)
		if _, err := client.Kubernetes.Delete(ctx, c220.ID); err != nil {
			fmt.Printf("cleanup delete %s err: %v\n", c220.ID, err)
		}
	}

	fmt.Println("\n=== 7. Create with MaxPodsPerNode=450 (expect 450 in request and response) ===")
	c450, _, err := client.Kubernetes.Create(ctx, &godo.KubernetesClusterCreateRequest{
		Name: "godo-smoke-450", RegionSlug: *region, VersionSlug: *version,
		MaxPodsPerNode: 450, NodePools: pool,
	})
	if err != nil {
		fmt.Printf("RESULT err: %v\n", err)
	} else {
		fmt.Printf("PARSED: id=%s MaxPodsPerNode=%d\n", c450.ID, c450.MaxPodsPerNode)
		if _, err := client.Kubernetes.Delete(ctx, c450.ID); err != nil {
			fmt.Printf("cleanup delete %s err: %v\n", c450.ID, err)
		}
	}
}
