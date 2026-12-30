package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/yaml"

	"github.com/tym83/gachinetes/pkg/tape"
)

// rewindLab is a cluster with a tape and a morning behind it: at 09:20
// somebody changed the shop's configuration, at 09:40 somebody deleted the
// shop. The commands are gachictl's and kubectl's; the tape is pkg/tape.
type rewindLab struct {
	mem   *memory
	store *tape.Store
	now   time.Time
	uid   int
	err   error // the first failure of the cluster itself; run returns it
}

// broken notes a failure of the cluster itself, which no command causes.
func (l *rewindLab) broken(what string, err error) {
	if l.err == nil {
		l.err = fmt.Errorf("the lab is broken, start it again: %s: %w", what, err)
	}
}

var morning = time.Date(2027, 1, 11, 9, 0, 0, 0, time.UTC)

const shop = `
{apiVersion: v1, kind: Namespace, metadata: {name: shop}}
---
{apiVersion: v1, kind: ServiceAccount, metadata: {name: default, namespace: shop}}
---
{apiVersion: v1, kind: Secret, metadata: {name: db, namespace: shop}, type: Opaque, data: {password: dGhyZWUtaHVuZHJlZC1idWNrcw==}}
---
{apiVersion: v1, kind: ConfigMap, metadata: {name: app, namespace: shop}, data: {currency: USD, payments: "https://pay.example/v2"}}
---
{apiVersion: v1, kind: Service, metadata: {name: web, namespace: shop}, spec: {clusterIP: 10.112.7.20, clusterIPs: [10.112.7.20], selector: {app: web}, ports: [{port: 80}]}}
---
{apiVersion: apps/v1, kind: Deployment, metadata: {name: web, namespace: shop}, spec: {replicas: 2, selector: {matchLabels: {app: web}}, template: {metadata: {labels: {app: web}}, spec: {containers: [{name: web, image: "registry.example/shop/web:1.4"}]}}}}
`

func newRewindLab() *rewindLab {
	l := &rewindLab{mem: &memory{}, now: morning}
	l.store = &tape.Store{URL: "http://tape", Client: &http.Client{Transport: l.mem}}
	for doc := range strings.SplitSeq(shop, "\n---\n") {
		u := &unstructured.Unstructured{}
		if err := yaml.Unmarshal([]byte(doc), &u.Object); err != nil {
			l.broken("read the shop", err)
			return l
		}
		l.create(u)
	}
	l.controllers()
	l.now = morning.Add(20 * time.Minute)
	app := l.live(kindConfigMap, shopName, "app")
	if app == nil {
		return l
	}
	_ = unstructured.SetNestedField(app.Object, "https://pay.example/v1", "data", "payments")
	l.put(app)
	l.now = morning.Add(40 * time.Minute)
	l.deleteNamespace(shopName)
	l.now = morning.Add(45 * time.Minute)
	return l
}

// The kinds this cluster has.
const (
	kindNamespace      = "Namespace"
	kindServiceAccount = "ServiceAccount"
	kindSecret         = "Secret"
	kindConfigMap      = "ConfigMap"
	kindService        = "Service"
	kindDeployment     = "Deployment"
	kindReplicaSet     = "ReplicaSet"
	kindPod            = "Pod"
)

const (
	fieldMetadata = "metadata"
	fieldSpec     = "spec"

	shopName = "shop" // the namespace of every exercise
	webName  = "web"  // its deployment
)

var plurals = map[string]string{
	kindNamespace: "namespaces", kindServiceAccount: "serviceaccounts", kindSecret: "secrets", kindConfigMap: "configmaps",
	kindService: "services/specs", kindDeployment: "deployments", kindReplicaSet: "replicasets", kindPod: "pods",
}

// kindOf reads a kind as kubectl does.
func kindOf(s string) (string, bool) {
	short := map[string]string{"ns": kindNamespace, "sa": kindServiceAccount, "cm": kindConfigMap, "svc": kindService, "deploy": kindDeployment, "rs": kindReplicaSet, "po": kindPod}
	s = strings.ToLower(s)
	if k, ok := short[s]; ok {
		return k, true
	}
	for k := range plurals {
		if l := strings.ToLower(k); s == l || s == l+"s" {
			return k, true
		}
	}
	return "", false
}

func storeKey(kind, namespace, name string) string {
	k := "/registry/" + plurals[kind] + "/"
	if namespace != "" && kind != kindNamespace {
		k += namespace + "/"
	}
	return k + name
}

func keyOf(u *unstructured.Unstructured) string {
	return storeKey(u.GetKind(), u.GetNamespace(), u.GetName())
}

func (l *rewindLab) put(u *unstructured.Unstructured) {
	raw, err := json.Marshal(u.Object)
	if err != nil {
		l.broken("write "+keyOf(u), err)
		return
	}
	l.mem.write(keyOf(u), raw, l.now)
}

func (l *rewindLab) create(u *unstructured.Unstructured) {
	l.uid++
	u.SetUID(types.UID(fmt.Sprintf("00000000-0000-4000-8000-%012d", l.uid)))
	_ = unstructured.SetNestedField(u.Object, l.now.Format(time.RFC3339), fieldMetadata, "creationTimestamp")
	if u.GetKind() == kindService {
		if ip, _, _ := unstructured.NestedString(u.Object, fieldSpec, "clusterIP"); ip == "" {
			ip = fmt.Sprintf("10.112.9.%d", l.uid)
			_ = unstructured.SetNestedField(u.Object, ip, fieldSpec, "clusterIP")
			_ = unstructured.SetNestedStringSlice(u.Object, []string{ip}, fieldSpec, "clusterIPs")
		}
	}
	l.put(u)
}

func (l *rewindLab) objects(kind, namespace string) []*unstructured.Unstructured {
	_, objs, err := tape.Objects(context.Background(), l.store, "/registry/", tape.Point{}, tape.Filter{Kind: kind, Namespace: namespace, Reveal: true})
	if err != nil {
		l.broken("read the cluster", err)
		return nil
	}
	out := make([]*unstructured.Unstructured, 0, len(objs))
	for _, o := range objs {
		out = append(out, &unstructured.Unstructured{Object: o.Object})
	}
	return out
}

func (l *rewindLab) live(kind, namespace, name string) *unstructured.Unstructured {
	kv := l.mem.at(storeKey(kind, namespace, name), int64(len(l.mem.log)))
	if kv == nil {
		return nil
	}
	u, err := tape.Decode(kv.Value)
	if err != nil {
		l.broken("read "+kv.Key, err)
		return nil
	}
	return u
}

func child(kind, name string, owner *unstructured.Unstructured) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetAPIVersion("apps/v1")
	if kind == kindPod {
		u.SetAPIVersion("v1")
	}
	u.SetKind(kind)
	u.SetName(name)
	u.SetNamespace(owner.GetNamespace())
	u.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: owner.GetAPIVersion(), Kind: owner.GetKind(), Name: owner.GetName(), UID: owner.GetUID(), Controller: new(true),
	}})
	return u
}

// controllers do what the controller manager does here: a service account in
// a namespace, a ReplicaSet for a Deployment, pods for a ReplicaSet.
func (l *rewindLab) controllers() {
	for _, ns := range l.objects(kindNamespace, "") {
		if l.live(kindServiceAccount, ns.GetName(), "default") == nil {
			account := &unstructured.Unstructured{Object: map[string]any{}}
			account.SetAPIVersion("v1")
			account.SetKind(kindServiceAccount)
			account.SetName("default")
			account.SetNamespace(ns.GetName())
			l.create(account)
		}
	}
	for _, d := range l.objects(kindDeployment, "") {
		if len(l.ownedBy(kindReplicaSet, d)) == 0 {
			l.create(child(kindReplicaSet, d.GetName()+"-7c9f6d", d))
		}
		n, _, _ := unstructured.NestedFieldNoCopy(d.Object, fieldSpec, "replicas")
		replicas := asInt(n)
		for _, rs := range l.ownedBy(kindReplicaSet, d) {
			for i := len(l.ownedBy(kindPod, rs)); i < replicas; i++ {
				l.create(child(kindPod, fmt.Sprintf("%s-%05d", rs.GetName(), 10007*(l.uid+1)), rs))
			}
		}
	}
}

func asInt(v any) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func (l *rewindLab) ownedBy(kind string, owner *unstructured.Unstructured) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for _, u := range l.objects(kind, owner.GetNamespace()) {
		for _, ref := range u.GetOwnerReferences() {
			if ref.UID == owner.GetUID() {
				out = append(out, u)
			}
		}
	}
	return out
}

func (l *rewindLab) remove(u *unstructured.Unstructured) {
	for _, kind := range []string{kindReplicaSet, kindPod} {
		for _, c := range l.ownedBy(kind, u) {
			l.remove(c)
		}
	}
	l.mem.write(keyOf(u), nil, l.now)
}

func (l *rewindLab) deleteNamespace(name string) {
	ns := l.live(kindNamespace, "", name)
	if ns == nil {
		return
	}
	_ = unstructured.SetNestedField(ns.Object, l.now.Format(time.RFC3339), fieldMetadata, "deletionTimestamp")
	l.put(ns)
	for _, u := range l.objects("", name) {
		if u.GetKind() != kindNamespace && l.live(u.GetKind(), name, u.GetName()) != nil {
			l.remove(u)
		}
	}
	l.mem.write(keyOf(ns), nil, l.now)
}

// words splits a command line, and takes the flags with a value out of it.
type words struct {
	args  []string
	flags map[string]string
}

func parse(line string) (words, error) {
	w := words{flags: map[string]string{}}
	fields := strings.Fields(line)
	long := map[string]string{"-n": "namespace", "--namespace": "namespace", "-o": "output", "--output": "output", "--at": "at", "--to": "to", "-f": "file", "--filename": "file"}
	for i := 0; i < len(fields); i++ {
		name, value, has := strings.Cut(fields[i], "=")
		switch {
		case name == "--dry-run":
			w.flags["dry-run"] = "true"
		case long[name] != "":
			if !has {
				if i++; i == len(fields) {
					return w, fmt.Errorf("flag needs an argument: %s", name)
				}
				value = fields[i]
			}
			w.flags[long[name]] = value
		case strings.HasPrefix(fields[i], "-"):
			return w, fmt.Errorf("unknown flag: %s", fields[i])
		default:
			w.args = append(w.args, fields[i])
		}
	}
	return w, nil
}

// target reads KIND, KIND/NAME or KIND NAME.
func target(args []string) (kind, name string, err error) {
	if len(args) == 0 {
		return "", "", nil
	}
	k, name, _ := strings.Cut(args[0], "/")
	if len(args) > 1 {
		name = args[1]
	}
	kind, ok := kindOf(k)
	if !ok {
		return "", "", fmt.Errorf("the server doesn't have a resource type %q", k)
	}
	return kind, name, nil
}

func (l *rewindLab) when(ms int64) string {
	t := time.UnixMilli(ms).UTC()
	return fmt.Sprintf("%s (%s ago)", t.Format(time.DateTime), l.now.Sub(t).Round(time.Second))
}

func (l *rewindLab) point(v string) (tape.Point, error) {
	if d, err := time.ParseDuration(v); err == nil {
		return tape.Point{At: l.now.Add(-d)}, nil
	}
	p, err := tape.ParsePoint(v)
	if err != nil {
		return p, fmt.Errorf("%q: a revision, an RFC 3339 time or a duration ago", v)
	}
	return p, nil
}

// notFoundError is the API server's answer about an object that is not there.
type notFoundError struct{ resource, name string }

func (e notFoundError) Error() string {
	return fmt.Sprintf("Error from server (NotFound): %s %q not found", e.resource, e.name)
}

func asYAML(v any) (string, error) {
	raw, err := yaml.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("write YAML: %w", err)
	}
	return string(raw), nil
}

// run is the lab's shell.
func (l *rewindLab) run(line string, files map[string]string) (string, error) {
	out, err := l.command(line, files)
	if l.err != nil {
		return "", l.err
	}
	return out, err
}

func (l *rewindLab) command(line string, files map[string]string) (string, error) {
	w, err := parse(line)
	if err != nil {
		return "", err
	}
	if len(w.args) < 2 {
		return "", errors.New("this shell has kubectl get, apply and delete, and gachictl tape, get, rewind, history, graveyard and undelete")
	}
	l.now = l.now.Add(5 * time.Second)
	namespace := w.flags["namespace"]
	if namespace == "" {
		namespace = "default"
	}
	rest := w.args[2:]
	switch w.args[0] + " " + w.args[1] {
	case "kubectl get":
		return l.kubectlGet(rest, namespace, w.flags["output"])
	case "kubectl apply":
		return l.kubectlApply(files, w.flags["file"])
	case "kubectl delete":
		return l.kubectlDelete(rest, namespace)
	case "gachictl tape":
		i, err := l.store.Info(context.Background())
		return fmt.Sprintf("TAPE  revisions %d … %d  (%s … %s)\n", i.From, i.Current, l.when(i.FromTime), l.when(i.CurrentTime)), err
	case "gachictl get", "gachictl rewind", "gachictl history", "gachictl graveyard", "gachictl undelete":
		return l.gachictl(w.args[1], rest, namespace, w.flags)
	}
	return "", fmt.Errorf("unknown command %q", strings.Join(w.args[:2], " "))
}

func (l *rewindLab) kubectlGet(args []string, namespace, output string) (string, error) {
	kind, name, err := target(args)
	if err != nil {
		return "", err
	}
	if kind == "" {
		return "", errors.New("say what to get, such as kubectl get pods -n shop")
	}
	var found []*unstructured.Unstructured
	if kind == kindNamespace {
		namespace = ""
	}
	for _, u := range l.objects(kind, namespace) {
		if name == "" || u.GetName() == name {
			found = append(found, u)
		}
	}
	if len(found) == 0 {
		if name != "" {
			return "", notFoundError{strings.Split(plurals[kind], "/")[0], name}
		}
		if namespace == "" {
			return "No resources found\n", nil
		}
		return fmt.Sprintf("No resources found in %s namespace.\n", namespace), nil
	}
	if output == "yaml" {
		var parts []string
		for _, u := range found {
			text, err := asYAML(u.Object)
			if err != nil {
				return "", err
			}
			parts = append(parts, text)
		}
		return strings.Join(parts, "---\n"), nil
	}
	return table(func(tw io.Writer) {
		fmt.Fprintln(tw, "NAME\tAGE")
		for _, u := range found {
			fmt.Fprintf(tw, "%s\t%s\n", u.GetName(), l.now.Sub(u.GetCreationTimestamp().Time).Round(time.Second))
		}
	})
}

func (l *rewindLab) kubectlApply(files map[string]string, file string) (string, error) {
	text, ok := files[file]
	if !ok {
		return "", fmt.Errorf("error: the path %q does not exist", file)
	}
	u := &unstructured.Unstructured{}
	if err := yaml.Unmarshal([]byte(text), &u.Object); err != nil {
		return "", fmt.Errorf("error: error parsing %s: %w", file, err)
	}
	if _, ok := plurals[u.GetKind()]; !ok || u.GetName() == "" {
		return "", fmt.Errorf("error: %s needs a kind this cluster has and a name", file)
	}
	if u.GetKind() != kindNamespace {
		if u.GetNamespace() == "" {
			u.SetNamespace("default")
		}
		if l.live(kindNamespace, "", u.GetNamespace()) == nil {
			return "", notFoundError{"namespaces", u.GetNamespace()}
		}
	}
	what := strings.ToLower(u.GetKind()) + "/" + u.GetName()
	old := l.live(u.GetKind(), u.GetNamespace(), u.GetName())
	if old == nil {
		l.create(u)
		l.controllers()
		return what + " created\n", nil
	}
	u.SetUID(old.GetUID())
	u.SetCreationTimestamp(old.GetCreationTimestamp())
	l.put(u)
	l.controllers()
	return what + " configured\n", nil
}

func (l *rewindLab) kubectlDelete(args []string, namespace string) (string, error) {
	kind, name, err := target(args)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", errors.New("error: resource(s) were provided, but no name was specified")
	}
	if kind == kindNamespace {
		namespace = ""
	}
	u := l.live(kind, namespace, name)
	if u == nil {
		return "", notFoundError{strings.Split(plurals[kind], "/")[0], name}
	}
	if kind == kindNamespace {
		l.deleteNamespace(name)
	} else {
		l.remove(u)
	}
	l.controllers()
	return fmt.Sprintf("%s %q deleted\n", strings.ToLower(kind), name), nil
}

// gachictl reads the tape as the program of that name does.
func (l *rewindLab) gachictl(command string, args []string, namespace string, flags map[string]string) (string, error) {
	kind, name, err := target(args)
	if err != nil {
		return "", err
	}
	f := tape.Filter{Kind: kind, Name: name, Namespace: namespace}
	if kind == kindNamespace {
		f.Namespace = name
	}
	switch command {
	case "get":
		return l.tapeGet(f, flags["at"], flags["output"])
	case "rewind":
		return l.tapeRewind(f, flags["to"])
	case "history":
		return l.tapeHistory(kind, namespace, name)
	case "graveyard":
		graves, err := tape.Graves(context.Background(), l.store, "/registry/", f)
		if err != nil {
			return "", shown(err)
		}
		return l.list(graves, "DELETED", func(o tape.Object) int64 { return o.DeletedTime })
	}
	steps, text, err := l.exhume(kind, name, f)
	if err != nil || flags["dry-run"] != "" {
		return text, err
	}
	return l.restore(steps, text)
}

// table is what write puts into columns.
func table(write func(io.Writer)) (string, error) {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	write(tw)
	if err := tw.Flush(); err != nil {
		return b.String(), fmt.Errorf("write the table: %w", err)
	}
	return b.String(), nil
}

func (l *rewindLab) list(objs []tape.Object, column string, at func(tape.Object) int64) (string, error) {
	return table(func(tw io.Writer) {
		fmt.Fprintf(tw, "KIND\tNAMESPACE\tNAME\t%s\n", column)
		for _, o := range objs {
			u := unstructured.Unstructured{Object: o.Object}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.GetKind(), u.GetNamespace(), u.GetName(), l.when(at(o)))
		}
	})
}

func (l *rewindLab) tapeGet(f tape.Filter, at, output string) (string, error) {
	if at == "" {
		return "", errors.New(`required flag(s) "at" not set`)
	}
	p, err := l.point(at)
	if err != nil {
		return "", err
	}
	rev, objs, err := tape.Objects(context.Background(), l.store, "/registry/", p, f)
	if err != nil {
		return "", shown(err)
	}
	if output == "yaml" {
		all := []any{}
		for _, o := range objs {
			all = append(all, o.Object)
		}
		return asYAML(all)
	}
	out, err := l.list(objs, "WRITTEN", func(o tape.Object) int64 { return o.Time })
	return fmt.Sprintf("PLAY ▶ revision %d\n", rev) + out, err
}

func (l *rewindLab) tapeRewind(f tape.Filter, to string) (string, error) {
	if to == "" {
		return "", errors.New(`required flag(s) "to" not set`)
	}
	p, err := l.point(to)
	if err != nil {
		return "", err
	}
	d, err := tape.DiffBetween(context.Background(), l.store, "/registry/", p, tape.Point{}, f)
	if err != nil {
		return "", shown(err)
	}
	out, err := table(func(tw io.Writer) {
		fmt.Fprintln(tw, "CHANGE\tKIND\tNAMESPACE\tNAME")
		for _, set := range []struct {
			mark    string
			changes []tape.Change
		}{{"+ added", d.Added}, {"- removed", d.Removed}, {"~ changed", d.Changed}} {
			for _, ch := range set.changes {
				o := ch.To
				if o == nil {
					o = ch.From
				}
				u := unstructured.Unstructured{Object: o.Object}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", set.mark, u.GetKind(), u.GetNamespace(), u.GetName())
			}
		}
	})
	return fmt.Sprintf("◀◀ REW  revision %d → %d\n", d.FromRev, d.ToRev) + out, err
}

func (l *rewindLab) tapeHistory(kind, namespace, name string) (string, error) {
	if name == "" {
		return "", errors.New("name one object, such as configmap/app")
	}
	kvs, err := l.store.History(context.Background(), storeKey(kind, namespace, name))
	if err != nil {
		return "", shown(err)
	}
	if len(kvs) == 0 {
		return "", fmt.Errorf("%s %s: not on the tape", kind, name)
	}
	return table(func(tw io.Writer) {
		fmt.Fprintln(tw, "REVISION\tWRITTEN\tWHAT")
		for _, kv := range kvs {
			what := "written"
			if kv.Deleted {
				what = "deleted — rest in peace"
			} else if u, err := tape.Decode(kv.Value); err == nil && u.GetDeletionTimestamp() != nil {
				what = "being deleted"
			}
			fmt.Fprintf(tw, "%d\t%s\t%s\n", kv.ModRevision, l.when(kv.Time), what)
		}
	})
}

// exhume plans an undelete, and says what it would bring back.
func (l *rewindLab) exhume(kind, name string, f tape.Filter) ([]tape.Step, string, error) {
	if name == "" {
		return nil, "", errors.New("name what to bring back, such as ns/shop")
	}
	f.Reveal = true
	if kind == kindNamespace {
		f.Kind, f.Name = "", ""
	}
	graves, err := tape.Graves(context.Background(), l.store, "/registry/", f)
	if err != nil {
		return nil, "", shown(err)
	}
	if kind == kindNamespace {
		if graves = lastDeletion(l.mem, graves, storeKey(kindNamespace, "", name)); graves == nil {
			return nil, "", fmt.Errorf("namespace %s is not in the graveyard (still terminating?)", name)
		}
	}
	if len(graves) == 0 {
		return nil, "", fmt.Errorf("%s %s is not in the graveyard", kind, name)
	}
	steps, skipped := tape.Plan(graves)
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].Key < skipped[j].Key })
	text, err := table(func(tw io.Writer) {
		fmt.Fprintln(tw, "RESTORE\tKIND\tNAMESPACE\tNAME")
		for _, s := range steps {
			fmt.Fprintf(tw, "+\t%s\t%s\t%s\n", s.Object.GetKind(), s.Object.GetNamespace(), s.Object.GetName())
		}
		for _, s := range skipped {
			fmt.Fprintf(tw, "·\t%s\t\t(%s)\n", s.Key, s.Why)
		}
	})
	return steps, text, err
}

// restore creates what exhume planned, and adds to its text how much came back.
func (l *rewindLab) restore(steps []tape.Step, text string) (string, error) {
	uids := map[types.UID]types.UID{}
	for _, s := range steps {
		tape.Rewire(s.Object, uids)
		if s.Object.GetNamespace() != "" && l.live(kindNamespace, "", s.Object.GetNamespace()) == nil {
			return text, fmt.Errorf("✗ %s %s: namespaces %q not found", s.Object.GetKind(), s.Object.GetName(), s.Object.GetNamespace())
		}
		l.create(s.Object)
		uids[s.OldUID] = s.Object.GetUID()
	}
	l.controllers()
	return text + fmt.Sprintf("♂ Rest in peace? Not today: %d back\n", len(steps)), nil
}

// lastDeletion keeps what was deleted from the moment the namespace started
// being deleted; nil when the namespace has no grave.
func lastDeletion(m *memory, graves []tape.Object, key string) []tape.Object {
	start := int64(0)
	for _, g := range graves {
		if g.Key == key {
			start = g.DeletedAt
		}
	}
	if start == 0 {
		return nil
	}
	for i := start - 2; i >= 0 && (m.log[i].Key != key || !m.log[i].Deleted); i-- {
		if m.log[i].Key != key {
			continue
		}
		if u, err := tape.Decode(m.log[i].Value); err == nil && u.GetDeletionTimestamp() != nil {
			start = m.log[i].ModRevision
		}
	}
	var out []tape.Object
	for _, g := range graves {
		if g.DeletedAt >= start {
			out = append(out, g)
		}
	}
	return out
}

// check is what is still missing.
func (l *rewindLab) check() string {
	if l.live(kindNamespace, "", shopName) == nil {
		return "The namespace shop is not back."
	}
	if d := l.live(kindDeployment, shopName, webName); d == nil || len(l.objects(kindPod, shopName)) < 2 {
		return "The shop's deployment web is not running its two pods."
	}
	if l.live(kindService, shopName, webName) == nil {
		return "The shop has no service web."
	}
	secret := l.live(kindSecret, shopName, "db")
	if secret == nil {
		return "The shop has no secret db."
	}
	if v, _, _ := unstructured.NestedString(secret.Object, "data", "password"); v != "dGhyZWUtaHVuZHJlZC1idWNrcw==" {
		return "The secret db does not hold the password it had."
	}
	app := l.live(kindConfigMap, shopName, "app")
	if app == nil {
		return "The shop has no configmap app."
	}
	data, _, _ := unstructured.NestedStringMap(app.Object, "data")
	if data["payments"] != "https://pay.example/v2" {
		return "The shop is back with the payments address it had when it was deleted. Find the one it had at 09:10."
	}
	if data["currency"] != "USD" {
		return "The configmap app lost its currency."
	}
	return ""
}
