package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type NetworkDebugger struct {
	clientset *kubernetes.Clientset
	namespace string
}

func NewNetworkDebugger(namespace string) (*NetworkDebugger, error) {
	config, err := getK8sConfig()
	if err != nil {
		return nil, err
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return &NetworkDebugger{clientset: clientset, namespace: namespace}, nil
}

func getK8sConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		kubeconfig = os.Getenv("HOME") + "/.kube/config"
	}
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

// CheckPodConnectivity tests if pods can reach each other
func (d *NetworkDebugger) CheckPodConnectivity(ctx context.Context) error {
	fmt.Println("\n=== Pod Connectivity Check ===")

	pods, err := d.clientset.CoreV1().Pods(d.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	runningPods := []corev1.Pod{}
	for _, pod := range pods.Items {
		if pod.Status.Phase == corev1.PodRunning && pod.Status.PodIP != "" {
			runningPods = append(runningPods, pod)
		}
	}

	fmt.Printf("Found %d running pods in namespace %s\n\n", len(runningPods), d.namespace)

	for _, pod := range runningPods {
		fmt.Printf("Pod: %s\n", pod.Name)
		fmt.Printf("  IP: %s\n", pod.Status.PodIP)
		fmt.Printf("  Node: %s\n", pod.Spec.NodeName)
		fmt.Printf("  Status: %s\n", pod.Status.Phase)

		// Check DNS resolution
		if addrs, err := net.LookupHost(pod.Status.PodIP); err == nil {
			fmt.Printf("  DNS: OK (%v)\n", addrs)
		} else {
			fmt.Printf("  DNS: FAIL (%v)\n", err)
		}
		fmt.Println()
	}
	return nil
}

// CheckServices validates service endpoints
func (d *NetworkDebugger) CheckServices(ctx context.Context) error {
	fmt.Println("\n=== Service Health Check ===")

	services, err := d.clientset.CoreV1().Services(d.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	for _, svc := range services.Items {
		fmt.Printf("Service: %s\n", svc.Name)
		fmt.Printf("  Type: %s\n", svc.Spec.Type)
		fmt.Printf("  ClusterIP: %s\n", svc.Spec.ClusterIP)

		// Get endpoints
		endpoints, err := d.clientset.CoreV1().Endpoints(d.namespace).Get(ctx, svc.Name, metav1.GetOptions{})
		if err != nil {
			fmt.Printf("  Endpoints: ERROR - %v\n", err)
			continue
		}

		totalEndpoints := 0
		for _, subset := range endpoints.Subsets {
			totalEndpoints += len(subset.Addresses)
		}

		if totalEndpoints == 0 {
			fmt.Printf("  Endpoints: NONE (no healthy pods!)\n")
		} else {
			fmt.Printf("  Endpoints: %d healthy\n", totalEndpoints)
			for _, subset := range endpoints.Subsets {
				for _, addr := range subset.Addresses {
					fmt.Printf("    - %s", addr.IP)
					if addr.TargetRef != nil {
						fmt.Printf(" (%s)", addr.TargetRef.Name)
					}
					fmt.Println()
				}
			}
		}

		// Check service DNS
		svcDNS := fmt.Sprintf("%s.%s.svc.cluster.local", svc.Name, d.namespace)
		if _, err := net.LookupHost(svcDNS); err == nil {
			fmt.Printf("  DNS (%s): OK\n", svcDNS)
		} else {
			fmt.Printf("  DNS (%s): FAIL\n", svcDNS)
		}
		fmt.Println()
	}
	return nil
}

// CheckNetworkPolicies lists network policies
func (d *NetworkDebugger) CheckNetworkPolicies(ctx context.Context) error {
	fmt.Println("\n=== Network Policies ===")

	policies, err := d.clientset.NetworkingV1().NetworkPolicies(d.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}

	if len(policies.Items) == 0 {
		fmt.Println("No network policies found (all traffic allowed)")
		return nil
	}

	for _, policy := range policies.Items {
		fmt.Printf("Policy: %s\n", policy.Name)
		fmt.Printf("  Pod Selector: %v\n", policy.Spec.PodSelector.MatchLabels)

		if len(policy.Spec.Ingress) > 0 {
			fmt.Printf("  Ingress Rules: %d\n", len(policy.Spec.Ingress))
		}
		if len(policy.Spec.Egress) > 0 {
			fmt.Printf("  Egress Rules: %d\n", len(policy.Spec.Egress))
		}
		fmt.Println()
	}
	return nil
}

// CheckDNS tests cluster DNS
func (d *NetworkDebugger) CheckDNS(ctx context.Context) error {
	fmt.Println("\n=== DNS Health Check ===")

	testDomains := []string{
		"kubernetes.default.svc.cluster.local",
		"kube-dns.kube-system.svc.cluster.local",
	}

	for _, domain := range testDomains {
		start := time.Now()
		addrs, err := net.LookupHost(domain)
		latency := time.Since(start)

		if err != nil {
			fmt.Printf("✗ %s: FAIL (%v)\n", domain, err)
		} else {
			fmt.Printf("✓ %s: %v (%v)\n", domain, addrs, latency)
		}
	}
	return nil
}

// DiagnosePod runs full diagnostics on a specific pod
func (d *NetworkDebugger) DiagnosePod(ctx context.Context, podName string) error {
	fmt.Printf("\n=== Diagnostics for Pod: %s ===\n", podName)

	pod, err := d.clientset.CoreV1().Pods(d.namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("pod not found: %w", err)
	}

	fmt.Printf("\nBasic Info:\n")
	fmt.Printf("  Name: %s\n", pod.Name)
	fmt.Printf("  Namespace: %s\n", pod.Namespace)
	fmt.Printf("  Node: %s\n", pod.Spec.NodeName)
	fmt.Printf("  IP: %s\n", pod.Status.PodIP)
	fmt.Printf("  Status: %s\n", pod.Status.Phase)

	fmt.Printf("\nContainers:\n")
	for _, c := range pod.Spec.Containers {
		fmt.Printf("  - %s (image: %s)\n", c.Name, c.Image)
		for _, port := range c.Ports {
			fmt.Printf("      Port: %d/%s\n", port.ContainerPort, port.Protocol)
		}
	}

	fmt.Printf("\nNetwork:\n")
	fmt.Printf("  Host Network: %v\n", pod.Spec.HostNetwork)
	fmt.Printf("  DNS Policy: %s\n", pod.Spec.DNSPolicy)

	// Check events
	events, _ := d.clientset.CoreV1().Events(d.namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fmt.Sprintf("involvedObject.name=%s", podName),
	})

	if len(events.Items) > 0 {
		fmt.Printf("\nRecent Events:\n")
		for _, e := range events.Items {
			if strings.Contains(strings.ToLower(e.Reason), "network") ||
				strings.Contains(strings.ToLower(e.Message), "network") {
				fmt.Printf("  [%s] %s: %s\n", e.LastTimestamp.Format("15:04:05"), e.Reason, e.Message)
			}
		}
	}

	return nil
}

func main() {
	var namespace string

	rootCmd := &cobra.Command{
		Use:   "k8s-network-debug",
		Short: "Kubernetes network troubleshooting tool",
	}

	rootCmd.PersistentFlags().StringVarP(&namespace, "namespace", "n", "default", "Kubernetes namespace")

	rootCmd.AddCommand(&cobra.Command{
		Use:   "pods",
		Short: "Check pod connectivity",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			return d.CheckPodConnectivity(context.Background())
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "services",
		Short: "Check service health and endpoints",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			return d.CheckServices(context.Background())
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "policies",
		Short: "List network policies",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			return d.CheckNetworkPolicies(context.Background())
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "dns",
		Short: "Test cluster DNS",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			return d.CheckDNS(context.Background())
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "diagnose [pod-name]",
		Short: "Full diagnostics for a specific pod",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			return d.DiagnosePod(context.Background(), args[0])
		},
	})

	rootCmd.AddCommand(&cobra.Command{
		Use:   "all",
		Short: "Run all checks",
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := NewNetworkDebugger(namespace)
			if err != nil {
				return err
			}
			ctx := context.Background()
			d.CheckDNS(ctx)
			d.CheckPodConnectivity(ctx)
			d.CheckServices(ctx)
			d.CheckNetworkPolicies(ctx)
			return nil
		},
	})

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
