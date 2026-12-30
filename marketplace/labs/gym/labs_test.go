package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func ask(t *testing.T, l *labs, r request, out any) {
	t.Helper()
	in, _ := json.Marshal(r)
	raw, err := l.answer(string(in))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), out); err != nil {
		t.Fatal(err)
	}
}

func TestRewind(t *testing.T) {
	l := &labs{}
	run := func(command string, files map[string]string) reply {
		var r reply
		ask(t, l, request{Lab: "rewind", Op: "run", Command: command, Files: files}, &r)
		return r
	}
	if r := run("kubectl get pods -n shop", nil); !strings.Contains(r.Output, "No resources") || r.Missing == "" {
		t.Fatalf("the shop should be gone: %+v", r)
	}
	if r := run("gachictl rewind -n shop --to 2027-01-11T09:10:00Z", nil); !strings.Contains(r.Output, "- removed") {
		t.Fatalf("rewind shows nothing removed: %s", r.Output)
	}
	if r := run("gachictl undelete ns/shop --dry-run", nil); r.Failed || strings.Contains(r.Output, "back") || r.Missing == "" {
		t.Fatalf("a dry run: %+v", r)
	}
	r := run("gachictl undelete ns/shop", nil)
	if r.Failed || !strings.Contains(r.Output, "6 back") && !strings.Contains(r.Output, "5 back") {
		t.Fatalf("undelete: %s", r.Output)
	}
	if !strings.Contains(r.Missing, "payments address") {
		t.Fatalf("the later configuration should not pass: %q", r.Missing)
	}
	if r := run("gachictl get cm/app -n shop --at 2027-01-11T09:10:00Z -o yaml", nil); !strings.Contains(r.Output, "pay.example/v2") {
		t.Fatalf("the past has no v2: %s", r.Output)
	}
	file := map[string]string{"app.yaml": "{apiVersion: v1, kind: ConfigMap, metadata: {name: app, namespace: shop}, data: {currency: USD, payments: 'https://pay.example/v2'}}"}
	if r := run("kubectl apply -f app.yaml", file); r.Missing != "" {
		t.Fatalf("solved, and yet: %s", r.Missing)
	}
	if r := run("kubectl get pods -n shop", nil); strings.Count(r.Output, "web-") != 2 {
		t.Fatalf("pods: %s", r.Output)
	}
	if r := run("gachictl get cm/app -n shop --at 2020-01-01T00:00:00Z", nil); !r.Failed {
		t.Fatal("a moment before the tape should be refused")
	}
}

const git = `{apiVersion: apps/v1, kind: Deployment, metadata: {name: web, namespace: shop}, spec: {REPLICAS template: {spec: {containers: [{name: web, image: web:1.5}]}}}}`

func TestBout(t *testing.T) {
	var a boutAnswer
	ask(t, &labs{}, request{Lab: "bout", File: strings.Replace(git, "REPLICAS", "replicas: 2,", 1)}, &a)
	if len(a.Bouts) != 1 || !strings.Contains(a.Bouts[0], "argocd") || !strings.Contains(a.Bouts[0], "spec.replicas") || a.Missing == "" {
		t.Fatalf("no bout: %+v", a)
	}
	ask(t, &labs{}, request{Lab: "bout", File: strings.Replace(git, "REPLICAS", "", 1)}, &a)
	if len(a.Bouts) != 0 || a.Missing != "" || a.Image != "web:1.5" {
		t.Fatalf("still a bout: %+v", a)
	}
}

func TestBelt(t *testing.T) {
	policy := func(belts string) string {
		return `{apiVersion: gym.gachinetes.dev/v1, kind: BeltPolicy, metadata: {name: web}, spec: {match: {group: apps, kind: Deployment, names: [web]}, belts: [` + belts + `]}}`
	}
	var a beltAnswer
	ask(t, &labs{}, request{Lab: "belt", File: policy("{path: spec.replicas, holders: {managers: [argocd]}}")}, &a)
	if a.Missing == "" {
		t.Fatal("the wrong holder passes")
	}
	ask(t, &labs{}, request{Lab: "belt", File: policy("{path: spec.replicas, holders: {managers: [hpa]}}, {path: spec.template.spec.containers, action: Warn, holders: {users: ['system:serviceaccount:ci:deployer']}}")}, &a)
	if a.Missing != "" {
		t.Fatal(a.Missing)
	}
}

func TestBucks(t *testing.T) {
	file := func(replicas, cpu, memory string) string {
		return `{apiVersion: apps/v1, kind: Deployment, metadata: {name: web}, spec: {replicas: ` + replicas + `, template: {spec: {containers: [{name: web, resources: {requests: {cpu: "` + cpu + `", memory: ` + memory + `}}}]}}}}`
	}
	for _, c := range []struct{ replicas, cpu, memory, missing string }{
		{"6", "4", "8Gi", "refuses"}, {"3", "2", "4Gi", "at least 4"}, {"4", "100m", "2Gi", "1.5 CPUs"}, {"4", "2", "4Gi", ""},
	} {
		var a bucksAnswer
		ask(t, &labs{}, request{Lab: "bucks", File: file(c.replicas, c.cpu, c.memory)}, &a)
		if (c.missing == "") != (a.Missing == "") || !strings.Contains(a.Missing, c.missing) {
			t.Errorf("%+v: %+v", c, a)
		}
	}
}

func TestAniki(t *testing.T) {
	var a anikiAnswer
	ask(t, &labs{}, request{Lab: "aniki", File: `{apiVersion: apps/v1, kind: Deployment, metadata: {name: web}, spec: {template: {spec: {containers: [{name: web, image: web}]}}}}`}, &a)
	if len(a.Findings) < 4 || a.Missing == "" {
		t.Fatalf("%+v", a)
	}
	ask(t, &labs{}, request{Lab: "aniki", File: `{apiVersion: apps/v1, kind: Deployment, metadata: {name: web}, spec: {replicas: 2, template: {spec: {topologySpreadConstraints: [], containers: [{name: web, image: "web:1", resources: {requests: {cpu: 1}}, readinessProbe: {}, securityContext: {allowPrivilegeEscalation: false}}]}}}}`}, &a)
	if a.Missing != "" {
		t.Fatalf("%+v", a)
	}
}
