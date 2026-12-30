package main

import (
	"fmt"
	"strings"
	"testing"
)

// jobs is the lab's file, the red pods first.
func jobs(labels func(job string) string) string {
	var docs []string
	for _, job := range []string{"red", "blue"} {
		for i := 1; i <= 3; i++ {
			docs = append(docs, fmt.Sprintf("apiVersion: v1\nkind: Pod\nmetadata:\n  name: %s-%d\n%sspec:\n  containers:\n    - {name: c, image: train:1, resources: {requests: {cpu: 2}}}\n", job, i, labels(job)))
		}
	}
	return strings.Join(docs, "---\n")
}

func team(size string) func(string) string {
	return func(job string) string {
		return fmt.Sprintf("  labels: {gym.gachinetes.dev/team: %s}\n  annotations: {gym.gachinetes.dev/team-size: %q}\n", job, size)
	}
}

func TestTagTeam(t *testing.T) {
	for _, c := range []struct {
		name, file, missing string
	}{
		{"without teams two pods of the second job take places in vain", jobs(func(string) string { return "" }), "hold places"},
		{"a team of two leaves the third behind", jobs(team("2")), "hold places"},
		{"a team larger than the job never goes in", jobs(team("4")), "Nobody got in"},
		{"one team for both does not fit", jobs(func(string) string { return team("6")("all") }), "Nobody got in"},
		{"a team per job", jobs(team("3")), ""},
	} {
		a, err := tagTeam(c.file)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if (c.missing == "") != (a.Missing == "") || !strings.Contains(a.Missing, c.missing) {
			t.Errorf("%s: %q\nbefore %v\nafter %v", c.name, a.Missing, a.Before, a.After)
		}
	}
}
