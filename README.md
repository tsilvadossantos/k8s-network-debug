# K8s Network Debug

CLI tool for Kubernetes network troubleshooting.

## Quick Start

```bash
go build -o k8s-network-debug .

# Run all checks
./k8s-network-debug all -n default

# Specific checks
./k8s-network-debug dns
./k8s-network-debug pods -n my-namespace
./k8s-network-debug services
./k8s-network-debug policies

# Diagnose specific pod
./k8s-network-debug diagnose my-pod -n default
```

## Commands

| Command | Description |
|---------|-------------|
| `dns` | Test cluster DNS resolution |
| `pods` | Check pod IPs and connectivity |
| `services` | Validate service endpoints |
| `policies` | List network policies |
| `diagnose` | Full diagnostics for a pod |
| `all` | Run all checks |

## Output Example

```
=== DNS Health Check ===
✓ kubernetes.default.svc.cluster.local: [10.96.0.1] (2ms)
✓ kube-dns.kube-system.svc.cluster.local: [10.96.0.10] (1ms)

=== Service Health Check ===
Service: my-app
  Type: ClusterIP
  ClusterIP: 10.96.45.123
  Endpoints: 3 healthy
    - 10.244.0.5 (my-app-abc123)
    - 10.244.1.8 (my-app-def456)
```

## Extend

- Add TCP port connectivity tests
- Add latency measurements between pods
- Add CNI-specific diagnostics
