package kube

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
)

const (
	spawnsPerTic  = 2                // do not drop a whole cluster in at once
	reconcileTics = game.TicRate / 2 // reconcile at least twice a second
	killedTTL     = 2 * time.Minute  // how long a killed pod stays excluded
	swapDelay     = 10 * time.Second // a pod must fit another rule this long before its monster changes
)

type change struct {
	typ   game.MobjType
	since time.Time
}

// Ext reads the cluster in the background; the world is only touched in Attach and Tic.
type Ext struct {
	cfg *Config
	src Source
	log *log.Logger

	mu      sync.Mutex
	pods    []Pod // latest listing
	version int   // bumped with every listing
	err     error // last listing error
	results []string

	seen      int // version reconciled last
	ticsSince int
	synced    bool                 // first listing applied
	known     map[string]bool      // pod UIDs announced already
	killed    map[string]time.Time // pods whose monster died
	byUID     map[string]*Pod
	lastErr   string
	cancel    context.CancelFunc
	deletes   sync.WaitGroup
	spawnFail map[string]bool   // reported once per pod
	changing  map[string]change // pods whose rule points to another monster
	swapDelay time.Duration
}

func New(cfg *Config, src Source, logger *log.Logger) *Ext {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Ext{cfg: cfg, src: src, log: logger, cancel: cancel,
		known: map[string]bool{}, killed: map[string]time.Time{}, spawnFail: map[string]bool{},
		changing: map[string]change{}, swapDelay: swapDelay}
	go e.poll(ctx)
	return e
}

func (e *Ext) logf(format string, args ...any) {
	if e.log != nil {
		e.log.Printf(format, args...)
	}
}

func (e *Ext) poll(ctx context.Context) {
	t := time.NewTicker(time.Duration(e.cfg.Poll))
	defer t.Stop()
	for {
		lctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		pods, err := e.src.List(lctx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		e.mu.Lock()
		if err == nil {
			var keep []Pod
			for _, p := range pods {
				if e.cfg.namespaceWanted(p.Namespace) {
					keep = append(keep, p)
				}
			}
			sortPods(keep)
			e.pods = keep
			e.version++
		}
		e.err = err
		e.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (e *Ext) Close() {
	e.cancel()
	e.deletes.Wait()
}

func (e *Ext) Attach(w *game.World) {
	w.Hooks = e
	if e.cfg.ReplaceMapMonsters {
		w.RemoveMapMonsters()
	}
	e.seen = -1 // reconcile at the next tic
}

func (e *Ext) Tic(w *game.World) {
	e.mu.Lock()
	pods, version, err := e.pods, e.version, e.err
	results := e.results
	e.results = nil
	e.mu.Unlock()

	for _, r := range results {
		e.message(w, r)
	}
	if err != nil && err.Error() != e.lastErr {
		e.lastErr = err.Error()
		e.logf("k8s: %v", err)
		e.message(w, "k8s: "+err.Error())
	} else if err == nil {
		e.lastErr = ""
	}
	e.ticsSince++
	if version == 0 || (version == e.seen && e.ticsSince < reconcileTics) {
		return
	}
	e.seen, e.ticsSince = version, 0
	e.reconcile(w, pods)
}

func (e *Ext) message(w *game.World, msg string) {
	if w.Player != nil {
		w.Player.Message = msg
	}
}

func (e *Ext) reconcile(w *game.World, pods []Pod) {
	now := time.Now()
	e.byUID = e.wanted(pods, now)
	alive := e.removeStale(w, now)
	e.spawnMissing(w, pods, alive, now)
}

// wanted returns the pods that should have a live monster.
func (e *Ext) wanted(pods []Pod, now time.Time) map[string]*Pod {
	want := make(map[string]*Pod, len(pods))
	listed := make(map[string]bool, len(pods))
	for i := range pods {
		p := &pods[i]
		listed[p.UID] = true
		if p.Deleting || p.Phase == "Succeeded" || p.Phase == "Failed" {
			continue
		}
		if t, ok := e.killed[p.UID]; ok && now.Sub(t) < killedTTL {
			continue
		}
		want[p.UID] = p
	}
	for uid, t := range e.killed {
		if !listed[uid] || now.Sub(t) >= killedTTL {
			delete(e.killed, uid)
		}
	}
	for uid := range e.changing {
		if want[uid] == nil {
			delete(e.changing, uid)
		}
	}
	return want
}

// removeStale returns the remaining monsters by UID.
func (e *Ext) removeStale(w *game.World, now time.Time) map[string]*game.Mobj {
	alive := map[string]*game.Mobj{}
	var stale []*game.Mobj
	w.Tagged(func(mo *game.Mobj) {
		p, ok := e.byUID[mo.Tag]
		if !ok || e.swapDue(w, mo, p, now) {
			stale = append(stale, mo)
			return
		}
		alive[mo.Tag] = mo
	})
	for _, mo := range stale {
		w.RemoveTagged(mo)
	}
	return alive
}

// swapDue reports whether the pod has fit another monster's rule for swapDelay.
func (e *Ext) swapDue(w *game.World, mo *game.Mobj, p *Pod, now time.Time) bool {
	t, ok := resolveMonster(w, e.cfg.monsterFor(p, now))
	c, seen := e.changing[mo.Tag]
	switch {
	case !ok || t == mo.Type:
		delete(e.changing, mo.Tag)
	case !seen || c.typ != t:
		e.changing[mo.Tag] = change{t, now}
	case now.Sub(c.since) >= e.swapDelay:
		delete(e.changing, mo.Tag)
		return true
	}
	return false
}

func (e *Ext) spawnMissing(w *game.World, pods []Pod, alive map[string]*game.Mobj, now time.Time) {
	spawned := 0
	for i := range pods {
		p := &pods[i]
		if e.byUID[p.UID] == nil || alive[p.UID] != nil {
			continue
		}
		if len(alive) >= e.cfg.MaxMonsters {
			break
		}
		if spawned == spawnsPerTic {
			e.seen = -1 // go on next tic
			return
		}
		name := e.cfg.monsterFor(p, now)
		t, ok := resolveMonster(w, name)
		if !ok {
			continue
		}
		mo := w.SpawnTagged(t, p.UID)
		if mo == nil {
			if !e.spawnFail[p.UID] {
				e.spawnFail[p.UID] = true
				e.logf("k8s: no room for %s", p.ID())
			}
			continue
		}
		alive[p.UID] = mo
		spawned++
		if e.synced && e.cfg.Announce && !e.known[p.UID] {
			e.message(w, fmt.Sprintf("%s appeared (%s)", p.ID(), name))
		}
		e.known[p.UID] = true
	}
	e.synced = true
}

func (e *Ext) MobjKilled(w *game.World, mo, source *game.Mobj) {
	p := e.byUID[mo.Tag]
	if p == nil {
		return
	}
	e.killed[p.UID] = time.Now()
	who := "infighting"
	if source != nil && source.Player != nil {
		who = "you"
	}
	if e.cfg.Action != ActionDelete {
		e.logf("k8s: %s killed %s (action: log, pod kept)", who, p.ID())
		e.message(w, "killed "+p.ID()+" (not deleted)")
		return
	}
	e.logf("k8s: %s killed %s, deleting", who, p.ID())
	e.message(w, "killed "+p.ID())
	pod := *p
	e.deletes.Add(1)
	go func() {
		defer e.deletes.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := e.src.Delete(ctx, pod); err != nil {
			e.logf("k8s: %v", err)
			e.mu.Lock()
			e.results = append(e.results, "k8s: "+err.Error())
			e.mu.Unlock()
		}
	}()
}

func (e *Ext) Label(mo *game.Mobj) string {
	if !e.cfg.ShowNames || mo == nil || mo.Tag == "" {
		return ""
	}
	if p := e.byUID[mo.Tag]; p != nil {
		return p.ID()
	}
	return ""
}
