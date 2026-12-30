// Gachi-lab-ring is the scheduler's part of the browser labs: the tag team
// rule of gachi-scheduler, in a scheduling cycle small enough for a page.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/informers"
	"k8s.io/klog/v2"
	fwk "k8s.io/kube-scheduler/framework"
	"sigs.k8s.io/yaml"

	"github.com/tym83/gachinetes/scheduler/plugins"
)

type node struct {
	name string
	cpu  int64 // in thousandths
	pods []*v1.Pod
}

func (n *node) free() int64 {
	free := n.cpu
	for _, p := range n.pods {
		free -= cpuOf(p)
	}
	return free
}

func cpuOf(p *v1.Pod) int64 {
	var sum int64
	for _, c := range p.Spec.Containers {
		sum += c.Resources.Requests.Cpu().MilliValue()
	}
	return sum
}

// ring is what the plugin sees of a cluster: its fwk.Handle. The methods the
// tag team does not use are not there.
type ring struct {
	fwk.Handle
	factory informers.SharedInformerFactory
	nodes   []*node
	waiting map[types.UID]*waiting
	order   []*v1.Pod
	status  map[types.UID]string
}

type waiting struct {
	fwk.WaitingPod
	pod     *v1.Pod
	allowed bool
}

func (w *waiting) GetPod() *v1.Pod { return w.pod }
func (w *waiting) Allow(string)    { w.allowed = true }

type podInfo struct {
	fwk.PodInfo
	pod *v1.Pod
}

func (p podInfo) GetPod() *v1.Pod { return p.pod }

type nodeInfo struct {
	fwk.NodeInfo
	node *node
}

func (n nodeInfo) GetPods() []fwk.PodInfo {
	var out []fwk.PodInfo
	for _, p := range n.node.pods {
		out = append(out, podInfo{pod: p})
	}
	return out
}

type nodeLister struct {
	fwk.NodeInfoLister
	ring *ring
}

func (l nodeLister) List() ([]fwk.NodeInfo, error) {
	var out []fwk.NodeInfo
	for _, n := range l.ring.nodes {
		out = append(out, nodeInfo{node: n})
	}
	return out, nil
}

type snapshot struct {
	fwk.SharedLister
	ring *ring
}

func (s snapshot) NodeInfos() fwk.NodeInfoLister { return nodeLister{ring: s.ring} }

func (r *ring) SharedInformerFactory() informers.SharedInformerFactory { return r.factory }
func (r *ring) SnapshotSharedLister() fwk.SharedLister                 { return snapshot{ring: r} }
func (r *ring) Activate(klog.Logger, map[string]*v1.Pod)               {} // every round tries every pod
func (r *ring) IterateOverWaitingPods(callback func(fwk.WaitingPod)) {
	for _, p := range r.order {
		if w := r.waiting[p.UID]; w != nil {
			callback(w)
		}
	}
}

func newRing(pods []*v1.Pod) (*ring, error) {
	r := &ring{
		factory: informers.NewSharedInformerFactory(nil, 0),
		nodes:   []*node{{name: "ring-1", cpu: 4000}, {name: "ring-2", cpu: 6000}},
		waiting: map[types.UID]*waiting{}, order: pods, status: map[types.UID]string{},
	}
	for _, p := range pods {
		if err := r.factory.Core().V1().Pods().Informer().GetIndexer().Add(p); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *ring) leave(p *v1.Pod) {
	for _, n := range r.nodes {
		n.pods = slices.DeleteFunc(n.pods, func(q *v1.Pod) bool { return q.UID == p.UID })
	}
	delete(r.waiting, p.UID)
}

// play is one scheduling round: every pod without a node, in order, and then
// the ropes: whoever still waits there when the minute is over goes back.
func (r *ring) play(team *plugins.TagTeam, over bool) {
	ctx := context.Background()
	for _, p := range r.order {
		if p.Spec.NodeName != "" || p.Status.Phase == v1.PodSucceeded || r.waiting[p.UID] != nil {
			continue
		}
		if _, s := team.PreFilter(ctx, nil, p, nil); !s.IsSuccess() {
			r.status[p.UID] = "Pending: " + s.Message()
			continue
		}
		var place *node
		for _, n := range r.nodes {
			if n.free() >= cpuOf(p) && (place == nil || n.free() > place.free()) {
				place = n
			}
		}
		if place == nil {
			r.status[p.UID] = "Pending: 0/2 nodes are available: 2 Insufficient cpu"
			continue
		}
		s, _ := team.Permit(ctx, nil, p, place.name)
		place.pods = append(place.pods, p)
		if s.IsWait() {
			r.waiting[p.UID] = &waiting{pod: p}
			r.status[p.UID] = "Pending: " + s.Message()
			continue
		}
		r.bind(p, place)
		for id, w := range r.waiting {
			if w.allowed {
				delete(r.waiting, id)
				for _, n := range r.nodes {
					if slices.Contains(n.pods, w.pod) {
						r.bind(w.pod, n)
					}
				}
			}
		}
	}
	if over {
		for _, w := range r.waiting {
			r.leave(w.pod)
		}
	}
}

func (r *ring) bind(p *v1.Pod, n *node) {
	p.Spec.NodeName = n.name
	r.status[p.UID] = "Running on " + n.name
}

type podRow struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type answer struct {
	Before  []podRow `json:"before"`
	After   []podRow `json:"after"`
	Missing string   `json:"missing"`
}

func podsOf(file string) ([]*v1.Pod, error) {
	var pods []*v1.Pod
	for i, doc := range strings.Split(file, "\n---") {
		if strings.TrimSpace(doc) == "" {
			continue
		}
		p := &v1.Pod{}
		if err := yaml.Unmarshal([]byte(doc), p); err != nil {
			return nil, err
		}
		if p.Kind != "Pod" || p.Name == "" {
			return nil, fmt.Errorf("document %d has to be a Pod with a name", i+1)
		}
		p.Namespace, p.UID = "training", types.UID(p.Name)
		pods = append(pods, p)
	}
	return pods, nil
}

func (r *ring) rows() []podRow {
	var out []podRow
	for _, p := range r.order {
		out = append(out, podRow{Name: p.Name, Status: r.status[p.UID]})
	}
	return out
}

func (r *ring) running(job string) (n int) {
	for _, p := range r.order {
		if strings.HasPrefix(p.Name, job+"-") && p.Spec.NodeName != "" {
			n++
		}
	}
	return n
}

// tagTeam plays two training jobs of three pods on two nodes with room for five:
// first together, then after whichever job is in whole has finished.
func tagTeam(file string) (answer, error) {
	pods, err := podsOf(file)
	if err != nil {
		return answer{}, err
	}
	jobs := map[string]int{}
	for _, p := range pods {
		job, _, _ := strings.Cut(p.Name, "-")
		jobs[job]++
		if cpuOf(p) != 2000 {
			return answer{}, fmt.Errorf("a learner needs its 2 CPUs: %s asks for something else", p.Name)
		}
	}
	if len(pods) != 6 || jobs["red"] != 3 || jobs["blue"] != 3 {
		return answer{}, fmt.Errorf("the file has to keep the three red and the three blue pods")
	}
	r, err := newRing(pods)
	if err != nil {
		return answer{}, err
	}
	p, err := plugins.NewTagTeam(context.Background(), nil, r)
	if err != nil {
		return answer{}, err
	}
	team := p.(*plugins.TagTeam)
	for range 3 {
		r.play(team, true)
	}
	a := answer{Before: r.rows()}
	red, blue := r.running("red"), r.running("blue")
	first, second := "red", "blue"
	if blue > red {
		first, second = second, first
	}
	switch {
	case r.running(first) == 3 && r.running(second) == 0:
	case red+blue == 0:
		a.Missing = "Nobody got in: a team waits for as many members as its size says."
	case red == 3 || blue == 3:
		a.Missing = fmt.Sprintf("The %s job runs whole, and %d %s pods hold places without their third.", first, r.running(second), second)
	default:
		a.Missing = fmt.Sprintf("%d red and %d blue pods run: neither job can train, and each holds what the other needs.", red, blue)
	}
	if r.running(first) == 3 {
		for _, p := range pods {
			if strings.HasPrefix(p.Name, first+"-") {
				r.leave(p)
				p.Status.Phase = v1.PodSucceeded
				r.status[p.UID] = "Completed"
			}
		}
		for range 3 {
			r.play(team, true)
		}
		if a.Missing == "" && r.running(second) != 3 {
			a.Missing = fmt.Sprintf("The %s job does not get in after the %s one has finished.", second, first)
		}
		a.After = r.rows()
	}
	return a, nil
}

func reply(in string) (string, error) {
	var q struct {
		File string `json:"file"`
	}
	if err := json.Unmarshal([]byte(in), &q); err != nil {
		return "", err
	}
	a, err := tagTeam(q.File)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(a)
	return string(raw), err
}
