# MaxPodsPerNode smoke test

A small program that calls the live DOKS API through godo and prints each
request and response body. Use it to check `MaxPodsPerNode` against a real
environment before releasing godo.

## Run

```sh
export DIGITALOCEAN_TOKEN=$(doctl auth token)

# Safe (default): list clusters and send create requests the API should reject. Creates nothing.
go run ./examples/kubernetes/maxpods-smoke

# Get specific clusters instead of listing
go run ./examples/kubernetes/maxpods-smoke -ids <id1>,<id2>

# Also create clusters with the field omitted and set to 220, then delete them
go run ./examples/kubernetes/maxpods-smoke -mode=create
```

Flags: `-region` (default `sgp1`), `-version` (default `1.36.5-do.3`).

## Cases

| # | Request | Expected |
|---|---------|----------|
| 1 | `GET`/list clusters | `max_pods_per_node` parses into `MaxPodsPerNode` (110, 220, or 450) |
| 2 | Create with `max_pods_per_node: 200` | 422, value not allowed. Nothing created |
| 3 | Create with `max_pods_per_node: 220` on `1.34.12-do.2` | 422, version not supported. Nothing created |
| 4 | Create with the field omitted (`-mode=create`) | No `max_pods_per_node` in the request body (`omitempty`). Response shows 110 |
| 5 | Create with `max_pods_per_node: 110` (`-mode=create`) | Request and response both show 110 |
| 6 | Create with `max_pods_per_node: 220` (`-mode=create`) | Request and response both show 220 |
| 7 | Create with `max_pods_per_node: 450` (`-mode=create`) | Request and response both show 450 |

`-mode=create` creates real clusters and deletes them at the end. It costs
money while they exist, so use `-region` and a version you're happy to test on.

## Notes

- The token is read from `DIGITALOCEAN_TOKEN` and never printed.
- Cases 2 and 3 are expected to fail. The printed `RESULT err:` line is the check.
