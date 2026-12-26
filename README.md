# Oakestra autoscaler

A horizontal autoscaler plugin for [Oakestra](https://www.oakestra.io). It adds and removes instances of the services
that applications opt in through their SLA. It consists of two components:

- **root-autoscaler** runs next to the root orchestrator. It learns each service's scaling configuration from its
  application's SLA, asks the clusters running the service for metrics, lets the service's scaling algorithm decide and
  scales the service through the System Manager.
- **cluster-autoscaler** runs next to each cluster orchestrator. It computes the metrics root asks for from the
  per-instance utilization the cluster's resource abstractor stores.

```
                 hooks (pre_create) + periodic sync        scale up / down
  root resource abstractor ───────────────► root-autoscaler ──────────────► System Manager
                                                │
                              POST /api/v1/metrics (per cluster running the service)
                                                ▼
  cluster resource abstractor ◄──── cluster-autoscaler   (one per cluster)
```

## Configuring services in the SLA

An application opts services in under the `io.oakestra.autoscaler` key of its `extra` field. Keys are microservice
names; services that aren't listed are never scaled.

```json
"extra": {
  "io.oakestra.autoscaler": {
    "web":    {"algorithm": "cpu-threshold", "min_replicas": 1, "max_replicas": 4,
               "params": {"scale_up": 70, "scale_down": 30}},
    "worker": {}
  }
}
```

| Field          | Default                | Meaning                                                          |
|----------------|------------------------|------------------------------------------------------------------|
| `algorithm`    | `cpu-threshold`        | Scaling algorithm, see below.                                    |
| `min_replicas` | `1`                    | The autoscaler never scales below this number of instances.      |
| `max_replicas` | `DEFAULT_MAX_REPLICAS` | The autoscaler never scales above this number of instances.      |
| `params`       | none                   | Parameters for the algorithm.                                    |

Entries with unknown fields, `min_replicas` below 1 or `max_replicas` below `min_replicas` are logged and ignored.
A service is only scaled once it is deployed; the autoscaler doesn't deploy services by itself.

See [`test/sla`](test/sla) for complete SLAs.

### Algorithms

**`cpu-threshold`** adds an instance when the average CPU utilization of the service's instances in any cluster is
above `scale_up`, and removes the newest instance when it is below `scale_down` in every cluster. It doesn't scale
down while a cluster running the service can't be asked for its metrics.

| Param        | Default | Meaning                                                                       |
|--------------|---------|-------------------------------------------------------------------------------|
| `scale_up`   | `80`    | Threshold in percent for adding an instance.                                  |
| `scale_down` | `40`    | Threshold in percent for removing an instance; must be below `scale_up`.     |
| `window`     | `0`     | Number of recent samples per instance to average; `0` uses the latest value. |

The utilization is relative to the CPU cores the service requests per instance (its `vcpus`, 1 by default): an
instance keeping one core busy is at 100% with `vcpus: 1` and at 50% with `vcpus: 2`, whatever the size of its worker.
It can exceed 100% if the runtime lets instances use more than they requested. The cluster autoscaler converts what
the workers report, which for containers is relative to all of the worker's cores, and for unikernels and crosvm to
one core. Container instances on workers the cluster's resource abstractor doesn't know are left out.

After each scaling action, a service isn't scaled again for `SCALE_COOLDOWN`, and not while new instances are still
being scheduled or deployed.

## Extending

- **Scaling algorithms** live at root level in [`internal/root/scaling`](internal/root/scaling). Implement
  `scaling.Algorithm` (the metrics it needs per cluster, and a decision from their values) and `scaling.Register` it
  from an `init` function. Applications select it by its name.
- **Metrics** live at cluster level in [`internal/cluster/metrics`](internal/cluster/metrics). Implement
  `metrics.Calculator` and `metrics.Register` it; algorithms request it by its name. The root–cluster contract is in
  [`internal/api`](internal/api).

## Environment variables

### root-autoscaler

| Variable                                             | Default   | Meaning                                                                     |
|------------------------------------------------------|-----------|-----------------------------------------------------------------------------|
| `RESOURCE_ABSTRACTOR_URL`, `RESOURCE_ABSTRACTOR_PORT` | required  | Root resource abstractor.                                                   |
| `SYSTEM_MANAGER_URL`, `SYSTEM_MANAGER_PORT`         | required  | System Manager.                                                             |
| `SYSTEM_MANAGER_USER`, `SYSTEM_MANAGER_PASSWORD`    | `Admin`   | Account the autoscaler scales services with.                               |
| `AUTOSCALER_URL`                                     | required  | Host under which the root resource abstractor reaches this autoscaler's hooks. |
| `AUTOSCALER_PORT`                                    | required  | Port the hook endpoints listen on.                                          |
| `CLUSTER_AUTOSCALER_PORT`                            | `10006`   | Port of the cluster autoscalers, on the address each cluster registered with. |
| `CLUSTER_AUTOSCALER_ADDRS`                           | unset     | Addresses for clusters whose autoscaler isn't reachable on their registered address, as `cluster=host:port,…`; `cluster` is a cluster's ID or name, and the ID wins if both are given. |
| `DEFAULT_MAX_REPLICAS`                               | `5`       | `max_replicas` of services that don't set it.                               |
| `SCALING_INTERVAL`                                   | `15s`     | How often services are scaled.                                              |
| `SCALE_COOLDOWN`                                     | `1m`      | Minimum time between two scaling actions on a service.                      |
| `SLA_SYNC_INTERVAL`                                  | `30s`     | How often the configuration is re-read from all applications.              |
| `DEBUG`                                              | unset     | Set to log debug messages.                                                  |

### cluster-autoscaler

| Variable                                             | Default  | Meaning                         |
|------------------------------------------------------|----------|---------------------------------|
| `RESOURCE_ABSTRACTOR_URL`, `RESOURCE_ABSTRACTOR_PORT` | required | Cluster resource abstractor.    |
| `AUTOSCALER_PORT`                                    | `10006`  | Port the metrics API listens on. |

## Building and running

```sh
go test ./...
docker build -t ghcr.io/gonsoos/oakestra-autoscaler:latest .
```

The image runs `/root-autoscaler` by default and contains `/cluster-autoscaler`. Install the components as Oakestra
addons with [`autoscaler.json`](autoscaler.json) at root level and [`autoscaler-cluster.json`](autoscaler-cluster.json)
at cluster level.

To run them outside containers against a local stack, point them at the published ports, and set `AUTOSCALER_URL` to
an address the resource abstractor container can reach the host on, such as the `oakestra` Docker network's gateway:

```sh
go build -o bin/ ./cmd/...
RESOURCE_ABSTRACTOR_URL=localhost RESOURCE_ABSTRACTOR_PORT=11012 bin/cluster-autoscaler &
RESOURCE_ABSTRACTOR_URL=localhost RESOURCE_ABSTRACTOR_PORT=11011 \
SYSTEM_MANAGER_URL=localhost SYSTEM_MANAGER_PORT=10000 \
AUTOSCALER_URL=$(docker network inspect -f '{{range .IPAM.Config}}{{.Gateway}}{{end}}' oakestra) AUTOSCALER_PORT=10005 \
bin/root-autoscaler
```

## Limitations

- The System Manager only lets an account scale services of applications it owns, so the autoscaler only scales
  services of applications owned by `SYSTEM_MANAGER_USER`.
- A cluster that registered with the hostname of its cluster manager container, such as `test-cluster` on a local
  oak-dev stack (`cluster_manager`), needs an override: set
  `CLUSTER_AUTOSCALER_ADDRS=test-cluster=cluster_autoscaler:10006` in the root autoscaler's environment.
- New instances are placed by Oakestra's scheduler, not necessarily in the cluster whose metrics triggered scaling up.
- See [`TODO`](TODO) for changing the configuration of existing applications.
