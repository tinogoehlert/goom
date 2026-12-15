package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Pod struct {
	UID       string
	Namespace string
	Name      string
	Kind      string // owner kind, Deployment for pods of a ReplicaSet, Pod when unowned
	Workload  string // owner name
	Labels    map[string]string
	Phase     string
	Reason    string // first container waiting reason
	Restarts  int
	CPU       Quantity
	Memory    Quantity
	Deleting  bool
	Created   time.Time // zero when unknown
}

func (p *Pod) ID() string { return p.Namespace + "/" + p.Name }

type Source interface {
	List(ctx context.Context) ([]Pod, error)
	Delete(ctx context.Context, p Pod) error
}

type Kubectl struct{ cfg *Config }

func NewKubectl(cfg *Config) *Kubectl { return &Kubectl{cfg: cfg} }

func (k *Kubectl) run(ctx context.Context, args ...string) ([]byte, error) {
	var pre []string
	if k.cfg.Kubeconfig != "" {
		pre = append(pre, "--kubeconfig", k.cfg.Kubeconfig)
	}
	if k.cfg.Context != "" {
		pre = append(pre, "--context", k.cfg.Context)
	}
	cmd := exec.CommandContext(ctx, k.cfg.Kubectl, append(pre, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("kubectl %s: %s", args[0], msg)
	}
	return out, nil
}

func (k *Kubectl) List(ctx context.Context) ([]Pod, error) {
	args := []string{"get", "pods", "-o", "json"}
	if k.cfg.Selector != "" {
		args = append(args, "-l", k.cfg.Selector)
	}
	// exact namespaces are listed one by one, globs filtered later
	var lists [][]string
	exact := len(k.cfg.Namespaces) > 0
	for _, ns := range k.cfg.Namespaces {
		if strings.ContainsAny(ns, "*?[") {
			exact = false
		}
	}
	if exact {
		for _, ns := range k.cfg.Namespaces {
			lists = append(lists, append(append([]string{}, args...), "-n", ns))
		}
	} else {
		lists = append(lists, append(args, "-A"))
	}
	var pods []Pod
	for _, a := range lists {
		out, err := k.run(ctx, a...)
		if err != nil {
			return nil, err
		}
		ps, err := parsePodList(out)
		if err != nil {
			return nil, err
		}
		pods = append(pods, ps...)
	}
	return pods, nil
}

func (k *Kubectl) Delete(ctx context.Context, p Pod) error {
	args := []string{"delete", "pod", "-n", p.Namespace, p.Name, "--wait=false"}
	if g := k.cfg.GracePeriod; g != nil {
		args = append(args, "--grace-period="+strconv.Itoa(*g))
	}
	_, err := k.run(ctx, args...)
	return err
}

// kubectl get pods -o json
type podList struct {
	Items []struct {
		Metadata struct {
			UID               string            `json:"uid"`
			Name              string            `json:"name"`
			Namespace         string            `json:"namespace"`
			Labels            map[string]string `json:"labels"`
			DeletionTimestamp *time.Time        `json:"deletionTimestamp"`
			CreationTimestamp time.Time         `json:"creationTimestamp"`
			OwnerReferences   []struct {
				Kind       string `json:"kind"`
				Name       string `json:"name"`
				Controller bool   `json:"controller"`
			} `json:"ownerReferences"`
		} `json:"metadata"`
		Spec struct {
			Containers []struct {
				Resources struct {
					Requests map[string]string `json:"requests"`
					Limits   map[string]string `json:"limits"`
				} `json:"resources"`
			} `json:"containers"`
		} `json:"spec"`
		Status struct {
			Phase      string `json:"phase"`
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
				Reason string `json:"reason"`
			} `json:"conditions"`
			ContainerStatuses []struct {
				RestartCount int `json:"restartCount"`
				State        struct {
					Waiting *struct {
						Reason string `json:"reason"`
					} `json:"waiting"`
				} `json:"state"`
			} `json:"containerStatuses"`
		} `json:"status"`
	} `json:"items"`
}

func parsePodList(data []byte) ([]Pod, error) {
	var l podList
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, fmt.Errorf("pod list: %w", err)
	}
	pods := make([]Pod, 0, len(l.Items))
	for _, it := range l.Items {
		m := it.Metadata
		p := Pod{UID: m.UID, Namespace: m.Namespace, Name: m.Name, Labels: m.Labels,
			Phase: it.Status.Phase, Deleting: m.DeletionTimestamp != nil, Kind: "Pod", Workload: m.Name,
			Created: m.CreationTimestamp}
		for _, o := range m.OwnerReferences {
			if !o.Controller && len(m.OwnerReferences) > 1 {
				continue
			}
			p.Kind, p.Workload = o.Kind, o.Name
			switch o.Kind {
			case "ReplicaSet":
				// web-7d9f8c6b5 → Deployment web
				if h := m.Labels["pod-template-hash"]; h != "" && strings.HasSuffix(o.Name, "-"+h) {
					p.Kind, p.Workload = "Deployment", strings.TrimSuffix(o.Name, "-"+h)
				}
			case "Job":
				// nightly-28391040 → CronJob nightly
				if i := strings.LastIndexByte(o.Name, '-'); i > 0 {
					if _, err := strconv.Atoi(o.Name[i+1:]); err == nil && m.Labels["batch.kubernetes.io/controller-uid"] != "" {
						p.Kind, p.Workload = "CronJob", o.Name[:i]
					}
				}
			}
			break
		}
		for _, c := range it.Spec.Containers {
			p.CPU += quantityOf(c.Resources.Requests, c.Resources.Limits, "cpu")
			p.Memory += quantityOf(c.Resources.Requests, c.Resources.Limits, "memory")
		}
		for _, cs := range it.Status.ContainerStatuses {
			p.Restarts += cs.RestartCount
			if cs.State.Waiting != nil && p.Reason == "" {
				p.Reason = cs.State.Waiting.Reason
			}
		}
		// unscheduled pods have their reason on the PodScheduled condition
		for _, c := range it.Status.Conditions {
			if c.Type == "PodScheduled" && c.Status == "False" && c.Reason != "" && p.Reason == "" {
				p.Reason = c.Reason
			}
		}
		pods = append(pods, p)
	}
	return pods, nil
}

func quantityOf(req, lim map[string]string, key string) Quantity {
	s, ok := req[key]
	if !ok {
		s = lim[key]
	}
	if s == "" {
		return 0
	}
	q, _ := ParseQuantity(s)
	return q
}
