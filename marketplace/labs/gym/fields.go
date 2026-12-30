package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"

	"github.com/tym83/gachinetes/pkg/aniki"
	"github.com/tym83/gachinetes/pkg/belts"
	"github.com/tym83/gachinetes/pkg/bucks"
	"github.com/tym83/gachinetes/pkg/wrestling"
)

func object(text string) (*unstructured.Unstructured, error) {
	u := &unstructured.Unstructured{}
	if err := yaml.Unmarshal([]byte(text), &u.Object); err != nil {
		return nil, shown(err)
	}
	if u.Object == nil || u.GetKind() == "" || u.GetName() == "" {
		return nil, errors.New("the file needs a kind and a metadata.name")
	}
	return u, nil
}

// merge lays a manifest over an object, as a merge patch does.
func merge(into, from map[string]any) {
	for k, v := range from {
		if m, ok := v.(map[string]any); ok {
			if old, ok := into[k].(map[string]any); ok {
				merge(old, m)
				continue
			}
		}
		into[k] = runtime.DeepCopyJSONValue(v)
	}
}

// round is a write in the story of the bout.
type round struct {
	Minute   int    `json:"minute"`
	Manager  string `json:"manager"`
	Changed  string `json:"changed"`
	Replicas int    `json:"replicas"`
}

type boutAnswer struct {
	Rounds   []round  `json:"rounds"`
	Bouts    []string `json:"bouts"`
	Image    string   `json:"image"`
	Replicas int      `json:"replicas"`
	Missing  string   `json:"missing"`
}

// bout plays a quarter of an hour: every minute the autoscaler sets the
// replicas the load asks for and Argo CD applies the manifest in Git. The
// referee of pkg/wrestling watches the writes.
func bout(manifest string) (boutAnswer, error) {
	git, err := object(manifest)
	if err != nil {
		return boutAnswer{}, err
	}
	if git.GetKind() != kindDeployment || git.GetName() != webName || git.GetNamespace() != shopName {
		return boutAnswer{}, errors.New("the manifest has to stay the deployment web of the namespace shop")
	}
	// The API server gives a new Deployment one replica when it names none.
	live := &unstructured.Unstructured{Object: map[string]any{
		fieldSpec: map[string]any{"replicas": int64(2), "template": map[string]any{fieldSpec: map[string]any{"containers": []any{}}}},
	}}
	live.SetAPIVersion("apps/v1")
	live.SetKind(kindDeployment)
	live.SetName(webName)
	live.SetNamespace(shopName)
	referee := &wrestling.Referee{Window: 5 * time.Minute, Switches: 4, Skip: []string{"status"}}
	a := boutAnswer{Rounds: []round{}, Bouts: []string{}}
	at := morning
	write := func(manager string, change func(map[string]any)) {
		next := live.DeepCopy()
		change(next.Object)
		if changed := wrestling.Changed(live.Object, next.Object); len(changed) > 0 {
			now := metav1.NewTime(at)
			var kept []metav1.ManagedFieldsEntry
			for _, e := range live.GetManagedFields() {
				if e.Manager != manager {
					kept = append(kept, e)
				}
			}
			next.SetManagedFields(append(kept, metav1.ManagedFieldsEntry{Manager: manager, Operation: metav1.ManagedFieldsOperationUpdate, Time: &now}))
			referee.Observe(live, next, at)
			live = next
			a.Rounds = append(a.Rounds, round{Minute: int(at.Sub(morning).Minutes()), Manager: manager, Changed: strings.Join(changed, ", "), Replicas: replicasOf(live)})
		}
	}
	for minute := range 15 {
		at = morning.Add(time.Duration(minute) * time.Minute)
		write("argocd", func(o map[string]any) { merge(o, git.Object) })
		at = at.Add(30 * time.Second)
		write("hpa", func(o map[string]any) {
			_ = unstructured.SetNestedField(o, int64(5+minute/5), fieldSpec, "replicas")
		})
	}
	for _, b := range referee.Bouts(at) {
		var fighters []string
		for m, n := range b.Fighters {
			fighters = append(fighters, fmt.Sprintf("%s ×%d", m, n))
		}
		sort.Strings(fighters)
		a.Bouts = append(a.Bouts, fmt.Sprintf("Deployment shop/web  %s  %s", b.Path, strings.Join(fighters, " vs ")))
	}
	containers, _, _ := unstructured.NestedSlice(live.Object, fieldSpec, "template", fieldSpec, "containers")
	if len(containers) > 0 {
		c, _ := containers[0].(map[string]any)
		a.Image, _ = c["image"].(string)
	}
	a.Replicas = replicasOf(live)
	switch {
	case a.Image == "":
		a.Missing = "Argo CD no longer delivers the image: the manifest has to keep its container."
	case len(a.Bouts) > 0:
		a.Missing = "The bout goes on: both still write the field the referee names."
	case a.Replicas != 7:
		a.Missing = fmt.Sprintf("The load asks for 7 replicas at the end, and the deployment has %d.", a.Replicas)
	}
	return a, nil
}

func replicasOf(u *unstructured.Unstructured) int {
	v, _, _ := unstructured.NestedFieldNoCopy(u.Object, fieldSpec, "replicas")
	return asInt(v)
}

// challenge is a write somebody tries on the deployment.
type challenge struct {
	Who      string   `json:"who"`
	What     string   `json:"what"`
	Verdict  string   `json:"verdict"`
	Message  string   `json:"message,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Right    bool     `json:"right"`
}

// The verdicts on a write.
const (
	allowed = "allowed"
	refused = "refused"
	warned  = "allowed with a warning"
)

type beltAnswer struct {
	Writes  []challenge `json:"writes"`
	Missing string      `json:"missing"`
}

// belt sends writes past the learner's BeltPolicy, judged by pkg/belts.
func belt(policy string) (beltAnswer, error) {
	u, err := object(policy)
	if err != nil {
		return beltAnswer{}, err
	}
	if u.GetKind() != "BeltPolicy" || u.GetAPIVersion() != belts.Group+"/"+belts.Version {
		return beltAnswer{}, fmt.Errorf("the file has to hold a BeltPolicy of %s/%s", belts.Group, belts.Version)
	}
	p, err := belts.FromObject(u)
	if err != nil {
		return beltAnswer{}, shown(err)
	}
	deployment := func(replicas int, image string) map[string]any {
		return map[string]any{fieldSpec: map[string]any{"replicas": int64(replicas), "template": map[string]any{fieldSpec: map[string]any{
			"containers": []any{map[string]any{"name": webName, "image": image}},
		}}}}
	}
	old := deployment(3, "web:1.4")
	const ci = "system:serviceaccount:ci:deployer"
	a := beltAnswer{Writes: []challenge{}}
	for _, w := range []struct {
		who, what, want, name, manager, user string
		new                                  map[string]any
	}{
		{"the autoscaler", "scales web to 6", allowed, webName, "hpa", "system:serviceaccount:kube-system:horizontal-pod-autoscaler", deployment(6, "web:1.4")},
		{"Argo CD", "scales web back to 2", refused, webName, "argocd", "system:serviceaccount:argocd:controller", deployment(2, "web:1.4")},
		{"the CI's service account", "rolls out web:1.5", allowed, webName, "helm", ci, deployment(3, "web:1.5")},
		{"alice with kubectl", "sets the image web:debug", warned, webName, "kubectl-set", "alice", deployment(3, "web:debug")},
		{"alice with kubectl", "scales another deployment, batch, to 1", allowed, "batch", "kubectl", "alice", deployment(1, "web:1.4")},
	} {
		v := belts.Judge([]belts.Policy{p}, belts.Write{Group: "apps", Kind: kindDeployment, Namespace: shopName, Name: w.name, Manager: w.manager, User: w.user, Old: old, New: w.new})
		c := challenge{Who: w.who, What: w.what, Verdict: allowed, Message: v.Message, Warnings: v.Warnings}
		if !v.Allowed {
			c.Verdict = refused
		} else if len(v.Warnings) > 0 {
			c.Verdict = warned
		}
		c.Right = c.Verdict == w.want
		if !c.Right && a.Missing == "" {
			a.Missing = fmt.Sprintf("When %s %s, the write should be %s, and it is %s.", w.who, w.what, w.want, c.Verdict)
		}
		a.Writes = append(a.Writes, c)
	}
	return a, nil
}

type bucksAnswer struct {
	Pods    []string `json:"pods"`
	Refused string   `json:"refused,omitempty"`
	Spent   string   `json:"spent"`
	Missing string   `json:"missing"`
}

// threeHundred makes the pods of a deployment one by one, as its ReplicaSet
// does, each past the budget of pkg/bucks.
func threeHundred(manifest string) (bucksAnswer, error) {
	u, err := object(manifest)
	if err != nil {
		return bucksAnswer{}, err
	}
	if u.GetKind() != kindDeployment {
		return bucksAnswer{}, errors.New("the file has to hold a Deployment")
	}
	raw, ok, _ := unstructured.NestedMap(u.Object, fieldSpec, "template", fieldSpec)
	if !ok {
		return bucksAnswer{}, errors.New("the deployment has no spec.template.spec")
	}
	var spec corev1.PodSpec
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(raw, &spec); err != nil {
		return bucksAnswer{}, err
	}
	replicas := replicasOf(u)
	if replicas < 0 || replicas > 50 {
		return bucksAnswer{}, errors.New("replicas has to be between 0 and 50 here")
	}
	prices := bucks.Prices{Currency: "$", CPU: 0.04, MemoryGi: 0.005}
	const budget = 300.0
	a := bucksAnswer{Pods: []string{}}
	var pods []*corev1.Pod
	for i := range replicas {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-%d", u.GetName(), i+1), Namespace: shopName}, Spec: spec}
		fits, why := bucks.Check(prices, budget, pods, pod)
		if !fits {
			a.Refused = why
			break
		}
		pods = append(pods, pod)
		a.Pods = append(a.Pods, fmt.Sprintf("%s  $%.2f a month", pod.Name, prices.Hourly(pod)*bucks.HoursPerMonth))
	}
	a.Spent = fmt.Sprintf("$%.2f of $%.2f a month", prices.Monthly(pods), budget)
	var cpu, memory float64
	for _, c := range spec.Containers {
		cpu += float64(c.Resources.Requests.Cpu().MilliValue()) / 1000
		memory += float64(c.Resources.Requests.Memory().Value()) / (1 << 30)
	}
	switch {
	case a.Refused != "":
		a.Missing = "The budget refuses a pod, so the deployment stays short of its replicas."
	case replicas < 4:
		a.Missing = "The shop needs at least 4 replicas."
	case cpu < 1.5 || memory < 2:
		a.Missing = fmt.Sprintf("A pod uses 1.5 CPUs and 2Gi of memory under load, and it asks for %s CPUs and %sGi.", short(cpu), short(memory))
	}
	return a, nil
}

func short(f float64) string { return fmt.Sprint(math.Round(f*100) / 100) }

type anikiAnswer struct {
	Findings []aniki.Finding `json:"findings"`
	Missing  string          `json:"missing"`
}

// mentor is what Aniki (pkg/aniki) says about the learner's deployment.
func mentor(manifest string) (anikiAnswer, error) {
	u, err := object(manifest)
	if err != nil {
		return anikiAnswer{}, err
	}
	if u.GetKind() != kindDeployment || u.GetName() != webName {
		return anikiAnswer{}, errors.New("the manifest has to stay the deployment web")
	}
	containers, _, err := unstructured.NestedSlice(u.Object, fieldSpec, "template", fieldSpec, "containers")
	if err != nil {
		return anikiAnswer{}, err
	}
	a := anikiAnswer{Findings: aniki.Review(u)}
	if a.Findings == nil {
		a.Findings = []aniki.Finding{}
	}
	switch {
	case len(containers) == 0:
		a.Missing = "The deployment has no container left."
	case len(a.Findings) > 0:
		a.Missing = "Aniki still has something to say."
	}
	return a, nil
}
