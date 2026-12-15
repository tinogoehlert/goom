// Package kube turns pods into monsters; killing one deletes its pod (psDooM style).
package kube

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultConfig []byte

type Action string

const (
	ActionLog    Action = "log"    // only report it
	ActionDelete Action = "delete" // delete the pod
)

// Config is documented in default.yaml.
type Config struct {
	Kubectl    string `yaml:"kubectl"`    // kubectl binary, default "kubectl"
	Kubeconfig string `yaml:"kubeconfig"` // default: kubectl's default
	Context    string `yaml:"context"`    // default: current context

	Namespaces        []string `yaml:"namespaces"`         // empty: all namespaces
	ExcludeNamespaces []string `yaml:"exclude_namespaces"` // globs
	Selector          string   `yaml:"selector"`           // label selector, e.g. "app.kubernetes.io/part-of=shop"

	Poll        Duration `yaml:"poll"`         // interval between pod listings
	Action      Action   `yaml:"action"`       // log or delete
	GracePeriod *int     `yaml:"grace_period"` // seconds, default: the pod's own

	MaxMonsters        int  `yaml:"max_monsters"`
	ReplaceMapMonsters bool `yaml:"replace_map_monsters"` // remove the map's own monsters
	ShowNames          bool `yaml:"show_names"`           // show the pod under the crosshair
	Announce           bool `yaml:"announce"`             // HUD message for new pods

	Monsters []Rule `yaml:"monsters"` // first matching rule wins
}

type Rule struct {
	Match   Match  `yaml:"match"`
	Monster string `yaml:"monster"`
}

// Match fields are ANDed; empty ones match all.
type Match struct {
	Namespace  string            `yaml:"namespace"`  // glob
	Workload   string            `yaml:"workload"`   // glob over the owning Deployment/StatefulSet/DaemonSet/Job name
	Kind       string            `yaml:"kind"`       // owner kind: Deployment, StatefulSet, DaemonSet, Job, CronJob, Pod
	Pod        string            `yaml:"pod"`        // glob over the pod name
	Labels     map[string]string `yaml:"labels"`     // values are globs
	Phase      string            `yaml:"phase"`      // Pending, Running, Succeeded, Failed, Unknown
	Status     string            `yaml:"status"`     // container waiting reason, e.g. CrashLoopBackOff, or Unschedulable
	MinCPU     Quantity          `yaml:"min_cpu"`    // sum of CPU requests (or limits), e.g. 500m
	MinMemory  Quantity          `yaml:"min_memory"` // sum of memory requests (or limits), e.g. 1Gi
	MinRestart int               `yaml:"min_restarts"`
	MinAge     Duration          `yaml:"min_age"` // time since the pod was created, e.g. 60s
}

type Duration time.Duration

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// Quantity is in milli units: millicores, millibytes.
type Quantity int64

func (q *Quantity) UnmarshalYAML(n *yaml.Node) error {
	v, err := ParseQuantity(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*q = v
	return nil
}

var suffixes = []struct {
	s string
	f float64
}{
	{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40}, {"Pi", 1 << 50}, {"Ei", 1 << 60},
	{"n", 1e-9}, {"u", 1e-6}, {"m", 1e-3}, {"k", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12}, {"P", 1e15}, {"E", 1e18},
}

// ParseQuantity parses "100m", "0.5", "128Mi", "1G" and the like.
func ParseQuantity(s string) (Quantity, error) {
	s = strings.TrimSpace(s)
	f := 1.0
	for _, x := range suffixes {
		if strings.HasSuffix(s, x.s) {
			s, f = strings.TrimSuffix(s, x.s), x.f
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid quantity %q", s)
	}
	return Quantity(v * f * 1000), nil
}

// Load applies file on top of the defaults. Its rules replace the default rules.
func Load(file string) (*Config, error) {
	cfg, err := parse(defaultConfig)
	if err != nil {
		return nil, fmt.Errorf("default config: %w", err)
	}
	if file == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	defRules := cfg.Monsters
	cfg.Monsters = nil
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && err != io.EOF {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if len(cfg.Monsters) == 0 {
		cfg.Monsters = defRules
	}
	return cfg, cfg.validate()
}

func parse(data []byte) (*Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, cfg.validate()
}

// expandPath is needed since kubectl runs without a shell.
func expandPath(p string) string {
	p = os.ExpandEnv(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[1:])
		}
	}
	return p
}

func (c *Config) validate() error {
	if c.Kubectl == "" {
		c.Kubectl = "kubectl"
	}
	c.Kubectl = expandPath(c.Kubectl)
	c.Kubeconfig = expandPath(c.Kubeconfig)
	if c.Poll <= 0 {
		c.Poll = Duration(2 * time.Second)
	}
	if c.MaxMonsters <= 0 {
		c.MaxMonsters = 64
	}
	switch c.Action {
	case "":
		c.Action = ActionLog
	case ActionLog, ActionDelete:
	default:
		return fmt.Errorf("action must be %q or %q, not %q", ActionLog, ActionDelete, c.Action)
	}
	for i, r := range c.Monsters {
		if _, ok := monsterTypes[strings.ToLower(r.Monster)]; !ok {
			return fmt.Errorf("monsters[%d]: unknown monster %q (known: %s)", i, r.Monster, strings.Join(MonsterNames(), ", "))
		}
		for _, g := range []string{r.Match.Namespace, r.Match.Workload, r.Match.Pod} {
			if _, err := path.Match(g, ""); err != nil {
				return fmt.Errorf("monsters[%d]: bad pattern %q", i, g)
			}
		}
	}
	return nil
}

func glob(pattern, s string) bool {
	if pattern == "" {
		return true
	}
	ok, _ := path.Match(pattern, s)
	return ok
}

func (m *Match) matches(p *Pod, now time.Time) bool {
	if !glob(m.Namespace, p.Namespace) || !glob(m.Workload, p.Workload) || !glob(m.Pod, p.Name) {
		return false
	}
	if m.Kind != "" && !strings.EqualFold(m.Kind, p.Kind) {
		return false
	}
	if m.Phase != "" && !strings.EqualFold(m.Phase, p.Phase) {
		return false
	}
	if m.Status != "" && !strings.EqualFold(m.Status, p.Reason) {
		return false
	}
	for k, v := range m.Labels {
		lv, ok := p.Labels[k]
		if !ok || !glob(v, lv) {
			return false
		}
	}
	if m.MinAge > 0 && (p.Created.IsZero() || now.Sub(p.Created) < time.Duration(m.MinAge)) {
		return false
	}
	return p.CPU >= m.MinCPU && p.Memory >= m.MinMemory && p.Restarts >= m.MinRestart
}

func (c *Config) monsterFor(p *Pod, now time.Time) string {
	for i := range c.Monsters {
		if c.Monsters[i].Match.matches(p, now) {
			return strings.ToLower(c.Monsters[i].Monster)
		}
	}
	return "zombieman"
}

func (c *Config) namespaceWanted(ns string) bool {
	for _, x := range c.ExcludeNamespaces {
		if glob(x, ns) {
			return false
		}
	}
	if len(c.Namespaces) == 0 {
		return true
	}
	for _, x := range c.Namespaces {
		if glob(x, ns) {
			return true
		}
	}
	return false
}
