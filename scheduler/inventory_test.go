// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestInventoryReadsTaskAndNodeStateOnce(t *testing.T) {
	server, calls := fixture(t, false)
	records, matched, err := Inventory(server, Target("admin.local"), Recursive())
	if err != nil || !matched {
		t.Fatalf("inventory = %+v, %t, %v", records, matched, err)
	}
	rows := map[string]Record{}
	for _, record := range records {
		rows[record.Address] = record
	}
	if len(rows) != 5 {
		t.Fatalf("unexpected records: %+v", rows)
	}
	if router := rows["admin.local"]; router.Kind != block.GATEWAY || router.Status != "running" ||
		router.Node != "worker" || router.IP != "10.45.0.2" || router.Image != "example:1" || router.Created.IsZero() {
		t.Fatalf("router = %+v", router)
	}
	if service := rows["admin.local/mysql/2"]; service.Status != "failed" || service.Node != "worker" {
		t.Fatalf("service = %+v; task failure should be displayed, not returned as a query error", service)
	}
	if link := rows["admin.local/peer"]; link.Status != "linked" || link.Target != "admin.local/mysql" {
		t.Fatalf("internal dependency = %+v", link)
	}
	if link := rows["admin.local/external"]; link.Status != "unbound" || link.Target != "" {
		t.Fatalf("external dependency = %+v", link)
	}
	for _, request := range []string{"nodes", "tasks/router", "tasks/root", "tasks/mysql"} {
		if got := calls(request); got != 1 {
			t.Fatalf("%s queried %d times, want 1", request, got)
		}
	}
	for _, request := range []string{"tasks/peer", "tasks/external"} {
		if got := calls(request); got != 0 {
			t.Fatalf("%s queried %d times, want 0", request, got)
		}
	}
}

func TestInventorySelection(t *testing.T) {
	server, _ := fixture(t, false)
	for _, example := range []struct {
		target    string
		recursive bool
		matched   bool
		addresses []string
	}{
		{"", false, true, []string{"admin.local"}},
		{"admin.local", false, true, []string{"admin.local"}},
		{"admin.local/mysql", true, true, []string{"admin.local/mysql/2"}},
		{"admin.local/peer", false, true, []string{"admin.local/peer"}},
		{"admin.local/missing", false, true, nil},
		{"unknown.local", true, false, nil},
	} {
		options := []Listing{Target(example.target)}
		if example.recursive {
			options = append(options, Recursive())
		}
		records, matched, err := Inventory(server, options...)
		var addresses []string
		for _, record := range records {
			addresses = append(addresses, record.Address)
		}
		if err != nil || matched != example.matched || !slices.Equal(addresses, example.addresses) {
			t.Errorf("inventory for %q recursive=%t: got %v, %t, %v", example.target, example.recursive, addresses, matched, err)
		}
	}
}

func TestInventoryPropagatesTaskQueryFailure(t *testing.T) {
	server, calls := fixture(t, true)
	_, _, err := Inventory(server, Target("admin.local"))
	if err == nil || !strings.Contains(err.Error(), "task API unavailable") {
		t.Fatalf("inventory error = %v, want the task API error", err)
	}
	if got := calls("tasks/router"); got != 1 {
		t.Fatalf("router tasks queried %d times, want 1", got)
	}
}

func fixture(t *testing.T, failure bool) (string, func(string) int) {
	t.Helper()
	var mutex sync.Mutex
	requests := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		endpoint := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		if endpoint == "_ping" {
			writer.Header().Set("API-Version", "1.47")
			fmt.Fprint(writer, "OK")
			return
		}
		service := ""
		if endpoint == "tasks" {
			filter, err := filters.FromJSON(request.URL.Query().Get("filters"))
			if err != nil || len(filter.Get("service")) != 1 {
				t.Errorf("invalid task filter: %q", request.URL.RawQuery)
				http.Error(writer, "invalid task filter", http.StatusBadRequest)
				return
			}
			service = filter.Get("service")[0]
		}
		key := endpoint
		if service != "" {
			key += "/" + service
		}
		mutex.Lock()
		requests[key]++
		mutex.Unlock()

		writer.Header().Set("Content-Type", "application/json")
		switch endpoint {
		case "networks":
			fmt.Fprint(writer, `[{"Id":"network","Labels":{"com.microstacks.vector.map":"admin.local"}}]`)
		case "nodes":
			fmt.Fprint(writer, `[{"ID":"node","Description":{"Hostname":"worker"},"Status":{"Addr":"10.45.0.2"}}]`)
		case "services":
			json.NewEncoder(writer).Encode([]swarm.Service{
				instance("router", "/admin.local", block.GATEWAY, "1", ""),
				instance("root", "/", block.COMPONENT, "1", ""),
				instance("mysql", "/mysql", block.SERVICE, "2", ""),
				instance("peer", "/peer", block.SERVICE, "", "mysql"),
				instance("external", "/external", block.SERVICE, "", "outside"),
			})
		case "tasks":
			if failure && service == "router" {
				writer.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(writer, `{"message":"task API unavailable"}`)
				return
			}
			switch service {
			case "router":
				fmt.Fprint(writer, `[{"DesiredState":"shutdown","Status":{"State":"failed"}},{"NodeID":"node","DesiredState":"running","Status":{"State":"running","Timestamp":"2026-08-13T12:00:00Z"}}]`)
			case "mysql":
				fmt.Fprint(writer, `[{"NodeID":"node","DesiredState":"running","Status":{"State":"failed","Err":"process exited"}}]`)
			default:
				fmt.Fprint(writer, "[]")
			}
		default:
			t.Errorf("unexpected endpoint %s", request.URL.Path)
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	return "tcp://" + server.Listener.Addr().String(), func(endpoint string) int {
		mutex.Lock()
		defer mutex.Unlock()
		return requests[endpoint]
	}
}

func instance(id, path, kind, index, link string) swarm.Service {
	return swarm.Service{
		ID: id, Meta: swarm.Meta{CreatedAt: time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)},
		Spec: swarm.ServiceSpec{
			Annotations: swarm.Annotations{Labels: map[string]string{
				vector.MapLabel: "admin.local", vector.BlockLabel: id, vector.IndexLabel: index,
				block.PATH: path, block.TYPE: kind, block.LINK: link,
			}},
			TaskTemplate: swarm.TaskSpec{ContainerSpec: &swarm.ContainerSpec{Image: "example:1"}},
		},
	}
}
