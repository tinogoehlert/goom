package kube

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

type fakeCluster struct {
	mu      sync.Mutex
	pods    []Pod
	deleted []string
}

func (f *fakeCluster) List(context.Context) ([]Pod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Pod(nil), f.pods...), nil
}

func (f *fakeCluster) Delete(_ context.Context, p Pod) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, p.ID())
	for i := range f.pods {
		if f.pods[i].UID == p.UID {
			f.pods = append(f.pods[:i], f.pods[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeCluster) add(p Pod) {
	f.mu.Lock()
	f.pods = append(f.pods, p)
	f.mu.Unlock()
}

func TestParseQuantity(t *testing.T) {
	for s, want := range map[string]Quantity{"100m": 100, "2": 2000, "0.5": 500, "1Ki": 1024000, "128Mi": 128 << 20 * 1000, "1G": 1e12} {
		if q, err := ParseQuantity(s); err != nil || q != want {
			t.Errorf("%s: %d %v, want %d", s, q, err, want)
		}
	}
}

func TestParsePodList(t *testing.T) {
	data := []byte(`{"items":[
	 {"metadata":{"uid":"1","name":"web-7d9f8c6b5-abcde","namespace":"shop","labels":{"pod-template-hash":"7d9f8c6b5","app":"web"},
	   "ownerReferences":[{"kind":"ReplicaSet","name":"web-7d9f8c6b5","controller":true}]},
	  "spec":{"containers":[{"resources":{"requests":{"cpu":"250m","memory":"256Mi"}}},{"resources":{"limits":{"memory":"64Mi"}}}]},
	  "status":{"phase":"Running","containerStatuses":[{"restartCount":4,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}},
	 {"metadata":{"uid":"2","name":"db-0","namespace":"shop","ownerReferences":[{"kind":"StatefulSet","name":"db","controller":true}],
	   "deletionTimestamp":"2026-01-01T00:00:00Z"},"spec":{"containers":[]},"status":{"phase":"Running"}},
	 {"metadata":{"uid":"3","name":"debug","namespace":"default","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"containers":[]},
	  "status":{"phase":"Pending","conditions":[{"type":"PodScheduled","status":"False","reason":"Unschedulable"}]}},
	 {"metadata":{"uid":"4","name":"fresh","namespace":"default","creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"containers":[]},
	  "status":{"phase":"Pending","containerStatuses":[{"state":{"waiting":{"reason":"ContainerCreating"}}}]}}
	]}`)
	pods, err := parsePodList(data)
	if err != nil {
		t.Fatal(err)
	}
	web := pods[0]
	if web.Kind != "Deployment" || web.Workload != "web" || web.CPU != 250 || web.Memory != 320<<20*1000 ||
		web.Restarts != 4 || web.Reason != "CrashLoopBackOff" {
		t.Errorf("web: %+v", web)
	}
	if pods[1].Kind != "StatefulSet" || pods[1].Workload != "db" || !pods[1].Deleting {
		t.Errorf("db: %+v", pods[1])
	}
	if pods[2].Kind != "Pod" || pods[2].Workload != "debug" {
		t.Errorf("debug: %+v", pods[2])
	}
	if pods[2].Reason != "Unschedulable" || !pods[2].Created.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("debug: %+v", pods[2])
	}
	cfg, _ := Load("")
	created := pods[3].Created
	for i, want := range []string{"lostsoul", "hellknight", "zombieman", "zombieman"} {
		// the fresh pod is 5 seconds old: no spectre yet
		if got := cfg.monsterFor(&pods[i], created.Add(5*time.Second)); got != want {
			t.Errorf("pod %d: %s, want %s", i, got, want)
		}
	}
	if got := cfg.monsterFor(&pods[3], created.Add(2*time.Minute)); got != "spectre" {
		t.Errorf("pod pending for 2 minutes: %s", got)
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "k.yaml")
	os.WriteFile(f, []byte("action: delete\nnamespaces: [shop]\nmonsters:\n  - match: {workload: \"db*\"}\n    monster: Baron\n  - monster: imp\n"), 0o644)
	cfg, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Action != ActionDelete || len(cfg.Monsters) != 2 || cfg.MaxMonsters != 64 || !cfg.ReplaceMapMonsters {
		t.Errorf("%+v", cfg)
	}
	if !cfg.namespaceWanted("shop") || cfg.namespaceWanted("kube-system") || cfg.namespaceWanted("other") {
		t.Error("namespace filter")
	}
	os.WriteFile(f, []byte("kubeconfig: ~/.kube/x.yaml\n"), 0o644)
	if cfg, err = Load(f); err != nil || cfg.Kubeconfig == "~/.kube/x.yaml" || !filepath.IsAbs(cfg.Kubeconfig) {
		t.Errorf("kubeconfig not expanded: %q %v", cfg.Kubeconfig, err)
	}
	os.WriteFile(f, []byte("monsters:\n  - monster: dragon\n"), 0o644)
	if _, err := Load(f); err == nil {
		t.Error("unknown monster accepted")
	}
	os.WriteFile(f, []byte("acton: delete\n"), 0o644)
	if _, err := Load(f); err == nil {
		t.Error("misspelled field accepted")
	}
}

func TestPodsBecomeMonsters(t *testing.T) {
	path := filepath.Join("..", "..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, _ := gfx.Load(a)
	w, err := game.NewWorld(a, g, game.SinglePlayer(game.DetectMode(a), 1, 1, game.SkillMedium, nil, game.Flags{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	cl := &fakeCluster{}
	for i, mem := range []string{"0", "200Mi", "600Mi", "4Gi"} {
		q, _ := ParseQuantity(mem)
		cl.add(Pod{UID: string(rune('a' + i)), Namespace: "shop", Name: "pod-" + mem, Phase: "Running", Kind: "Deployment", Memory: q})
	}
	cl.add(Pod{UID: "x", Namespace: "kube-system", Name: "coredns", Phase: "Running"})
	cfg, _ := Load("")
	cfg.Action = ActionDelete
	cfg.Poll = Duration(10 * time.Millisecond)
	e := New(cfg, cl, nil)
	defer e.Close()
	e.Attach(w)

	monsters := func() map[string]game.MobjType {
		m := map[string]game.MobjType{}
		w.Tagged(func(mo *game.Mobj) { m[mo.Tag] = mo.Type })
		return m
	}
	untagged := 0
	w.Mobjs(func(mo *game.Mobj) {
		if mo.Tag == "" && game.IsMonster(mo.Type) && mo.Health > 0 {
			untagged++
		}
	})
	if untagged != 0 {
		t.Errorf("%d map monsters left", untagged)
	}
	run := func(tics int) {
		for i := 0; i < tics; i++ {
			e.Tic(w)
			w.Tick(game.TicCmd{})
			time.Sleep(time.Millisecond)
		}
	}
	run(60)
	m := monsters()
	want := map[string]string{"a": "POSSESSED", "b": "TROOP", "c": "SERGEANT", "d": "BRUISER"}
	if len(m) != len(want) {
		t.Fatalf("monsters %v", m)
	}
	for uid, typ := range want {
		if m[uid] != game.TypeByName(typ) {
			t.Errorf("pod %s: type %d, want %s", uid, m[uid], typ)
		}
	}

	// shoot the imp: the pod gets deleted and its monster stays dead
	var imp *game.Mobj
	w.Tagged(func(mo *game.Mobj) {
		if mo.Tag == "b" {
			imp = mo
		}
	})
	w.DamageMobj(imp, nil, w.Player.Mo, 1000)
	run(40)
	e.deletes.Wait()
	if len(cl.deleted) != 1 || cl.deleted[0] != "shop/pod-200Mi" {
		t.Errorf("deleted %v", cl.deleted)
	}
	if _, ok := monsters()["b"]; ok {
		t.Error("killed pod respawned")
	}

	// a new pod appears, another one vanishes from the cluster; the new
	// pod is still being created but gets its final monster right away
	mem200, _ := ParseQuantity("200Mi")
	cl.add(Pod{UID: "n", Namespace: "shop", Name: "new", Phase: "Pending", Reason: "ContainerCreating",
		Memory: mem200, Created: time.Now()})
	cl.add(Pod{UID: "s", Namespace: "shop", Name: "stuck", Phase: "Pending", Created: time.Now().Add(-5 * time.Minute)})
	cl.mu.Lock()
	cl.pods = cl.pods[1:] // pod a
	cl.mu.Unlock()
	run(60)
	m = monsters()
	if m["n"] != game.TypeByName("TROOP") {
		t.Errorf("fresh pod: %v", m)
	}
	if m["s"] != game.TypeByName("SHADOWS") {
		t.Errorf("stuck pod: %v", m)
	}
	newMo := func(uid string) (mo *game.Mobj) {
		w.Tagged(func(m *game.Mobj) {
			if m.Tag == uid {
				mo = m
			}
		})
		return mo
	}
	first := newMo("n")

	// it starts running: same monster, no second teleport
	setPod := func(uid string, fn func(*Pod)) {
		cl.mu.Lock()
		for i := range cl.pods {
			if cl.pods[i].UID == uid {
				fn(&cl.pods[i])
			}
		}
		cl.mu.Unlock()
	}
	setPod("n", func(p *Pod) { p.Phase, p.Reason = "Running", "" })
	run(30)
	if newMo("n") != first {
		t.Error("monster of the fresh pod was replaced")
	}

	// a crash loop changes the monster, but only once it lasts
	e.swapDelay = 300 * time.Millisecond
	demon := newMo("c")
	setPod("c", func(p *Pod) { p.Reason = "CrashLoopBackOff" })
	run(20)
	if newMo("c") != demon {
		t.Error("monster swapped at once")
	}
	time.Sleep(400 * time.Millisecond)
	run(30)
	// the shareware IWAD has no lost souls, they fall back to shotgun guys
	soul, _ := resolveMonster(w, "lostsoul")
	if mo := newMo("c"); mo == nil || mo == demon || mo.Type != soul {
		t.Errorf("crash looping pod did not become a lost soul (or its fallback)")
	}
	m = monsters()
	if _, ok := m["a"]; ok {
		t.Error("vanished pod still has a monster")
	}
	if w.Player.Message == "" {
		t.Error("no HUD message")
	}
	if l := e.Label(imp); l != "" {
		t.Errorf("label of dead pod %q", l)
	}
	t.Logf("monsters now: %v, last message %q", m, w.Player.Message)
}

// TestKubectl runs against a real cluster when GOOM_TEST_KUBECONFIG is set.
// It expects the Deployment shop/web.
func TestKubectl(t *testing.T) {
	kc := os.Getenv("GOOM_TEST_KUBECONFIG")
	if kc == "" {
		t.Skip("GOOM_TEST_KUBECONFIG not set")
	}
	cfg, _ := Load("")
	cfg.Kubeconfig = kc
	cfg.Namespaces = []string{"shop"}
	src := NewKubectl(cfg)
	ctx := context.Background()
	pods, err := src.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var victim *Pod
	for i := range pods {
		p := &pods[i]
		t.Logf("%-28s %-12s %-6s cpu=%dm mem=%dMi -> %s", p.ID(), p.Kind, p.Workload, p.CPU, p.Memory/1000>>20, cfg.monsterFor(p, time.Now()))
		if p.Workload == "web" && victim == nil {
			victim = p
		}
	}
	if victim == nil || victim.Kind != "Deployment" {
		t.Fatal("no web pod of the Deployment")
	}
	if err := src.Delete(ctx, *victim); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(60 * time.Second)
	seen := map[string]bool{}
	for time.Now().Before(deadline) {
		pods, _ := src.List(ctx)
		gone, replaced := true, 0
		for _, p := range pods {
			if p.Workload == "web" && p.UID != victim.UID {
				state := p.Phase + "/" + p.Reason + " -> " + cfg.monsterFor(&p, time.Now())
				if !seen[p.UID+state] {
					seen[p.UID+state] = true
					t.Logf("%s: %s", p.Name, state)
				}
				if cfg.monsterFor(&p, time.Now()) != "imp" {
					t.Errorf("replacement %s would be a %s", p.Name, cfg.monsterFor(&p, time.Now()))
				}
			}
			if p.UID == victim.UID && !p.Deleting {
				gone = false
			}
			if p.Workload == "web" && p.UID != victim.UID && !p.Deleting && p.Phase == "Running" {
				replaced++
			}
		}
		if gone && replaced >= 4 {
			t.Logf("deleted %s, the Deployment replaced it", victim.ID())
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("pod was not replaced")
}
