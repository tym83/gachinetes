package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/tym83/gachinetes/pkg/tape"
)

// memory is a store with its whole history, answering what pkg/tape asks of
// kuberoot-store (/tape/v1), without a network.
type memory struct {
	log []tape.KV // the version with revision r is log[r-1]
}

func (m *memory) write(key string, value []byte, at time.Time) int64 {
	kv := tape.KV{Key: key, Value: value, ModRevision: int64(len(m.log) + 1), Time: at.UnixMilli(), Deleted: value == nil}
	if last := m.at(key, kv.ModRevision); last != nil && value != nil {
		kv.CreateRevision, kv.Version = last.CreateRevision, last.Version+1
	} else if value != nil {
		kv.CreateRevision, kv.Version = kv.ModRevision, 1
	}
	m.log = append(m.log, kv)
	return kv.ModRevision
}

// at is the version of key at a revision; nil when there was none.
func (m *memory) at(key string, rev int64) *tape.KV {
	for i := min(rev, int64(len(m.log))) - 1; i >= 0; i-- {
		if m.log[i].Key == key {
			if m.log[i].Deleted {
				return nil
			}
			return &m.log[i]
		}
	}
	return nil
}

func (m *memory) keys(q url.Values) []string {
	seen := map[string]bool{}
	var out []string
	for _, kv := range m.log {
		if kv.Key >= q.Get("key") && kv.Key < q.Get("end") && !seen[kv.Key] {
			seen[kv.Key] = true
			out = append(out, kv.Key)
		}
	}
	sort.Strings(out)
	return out
}

func (m *memory) revision(q url.Values) (int64, error) {
	now := int64(len(m.log))
	if v := q.Get("rev"); v != "" {
		rev, err := strconv.ParseInt(v, 10, 64)
		if err == nil && (rev < 1 || rev > now) {
			err = fmt.Errorf("the tape holds revisions 1 … %d", now)
		}
		return rev, err
	}
	if v := q.Get("at"); v != "" {
		at, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return 0, err
		}
		for now > 0 && m.log[now-1].Time > at.UnixMilli() {
			now--
		}
		if now == 0 {
			return 0, fmt.Errorf("the tape starts at %s", time.UnixMilli(m.log[0].Time).UTC().Format(time.RFC3339))
		}
	}
	return now, nil
}

// RoundTrip makes memory the transport of a tape.Store.
func (m *memory) RoundTrip(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	var body any
	switch r.URL.Path {
	case "/tape/v1/info":
		last := m.log[len(m.log)-1]
		body = tape.Info{Current: last.ModRevision, From: 1, Started: true, FromTime: m.log[0].Time, CurrentTime: last.Time}
	case "/tape/v1/range":
		rev, err := m.revision(q)
		if err != nil {
			return answer(http.StatusRequestedRangeNotSatisfiable, []byte(err.Error())), nil
		}
		out := tape.Range{Revision: rev, KVs: []tape.KV{}}
		for _, key := range m.keys(q) {
			if kv := m.at(key, rev); kv != nil {
				out.KVs = append(out.KVs, *kv)
			}
		}
		out.Count = int64(len(out.KVs))
		body = out
	case "/tape/v1/history":
		out := []tape.KV{}
		for _, kv := range m.log {
			if kv.Key == q.Get("key") {
				out = append(out, kv)
			}
		}
		body = out
	case "/tape/v1/graveyard":
		out := []tape.Grave{}
		for _, key := range m.keys(q) {
			if m.at(key, int64(len(m.log))) != nil {
				continue
			}
			for i := len(m.log) - 1; i >= 0; i-- {
				if kv := m.log[i]; kv.Key == key {
					out = append(out, tape.Grave{Key: key, DeletedAt: kv.ModRevision, Time: kv.Time, Last: m.at(key, kv.ModRevision-1)})
					break
				}
			}
		}
		body = out
	default:
		return answer(http.StatusNotFound, []byte(r.URL.Path)), nil
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return answer(http.StatusOK, raw), nil
}

func answer(code int, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}
}
