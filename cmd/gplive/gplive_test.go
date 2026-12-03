package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOptionParsing(t *testing.T) {
	opts := "-v /a/b:/data\n--link dokku.postgres.db1:db1\n--link dokku.redis.cache:cache\n"
	if v := volumesFromOptions(opts); !reflect.DeepEqual(v, []obj{{"host": "/a/b", "container": "/data"}}) {
		t.Errorf("volumes: %v", v)
	}
	want := []obj{{"type": "postgres", "name": "db1"}, {"type": "redis", "name": "cache"}}
	if s := servicesFromOptions(opts); !reflect.DeepEqual(s, want) {
		t.Errorf("services: %v", s)
	}
}

func TestSkipMountAndNesting(t *testing.T) {
	for _, p := range []string{"/", "/var", "/var/lib/docker", "/proc", "/etc/ssl", "/run/x"} {
		if !skipMount(p) {
			t.Errorf("%s should be skipped", p)
		}
	}
	for _, p := range []string{"/var/lib/dokku/services/postgres/db/data", "/var/lib/docker/volumes/v/_data", "/home/dokku/app/storage"} {
		if skipMount(p) {
			t.Errorf("%s should not be skipped", p)
		}
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755)
	got := pathsToMeasure([]mount{{Source: filepath.Join(dir, "a", "b")}, {Source: filepath.Join(dir, "a")}})
	if len(got) != 1 || got[0] != filepath.Join(dir, "a") {
		t.Errorf("nested mounts not collapsed: %v", got)
	}
}

func TestDirSizeCountsHardlinksOnce(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "f")
	os.WriteFile(f, make([]byte, 1<<20), 0o644)
	one, _ := dirSize(context.Background(), dir)
	os.Link(f, filepath.Join(dir, "g"))
	two, _ := dirSize(context.Background(), dir)
	if one < 1<<20 {
		t.Errorf("size too small: %d", one)
	}
	if two-one > 8192 { // only the extra directory entry may differ
		t.Errorf("hardlink double counted: %d vs %d", one, two)
	}
}

func TestCpuPercent(t *testing.T) {
	cases := []struct {
		prev, cur cpuSample
		want      int
	}{
		{cpuSample{Total: 1000, Idle: 800}, cpuSample{Total: 1100, Idle: 850}, 50},
		{cpuSample{Total: 1000, Idle: 800}, cpuSample{Total: 1100, Idle: 900}, 0},
		{cpuSample{Total: 1000, Idle: 800}, cpuSample{Total: 1100, Idle: 800}, 100},
		{cpuSample{Total: 1000, Idle: 800}, cpuSample{Total: 1000, Idle: 800}, 0},
		{cpuSample{Total: 1000, Idle: 800}, cpuSample{Total: 500, Idle: 100}, 0},
	}
	for i, c := range cases {
		if got := cpuPercent(c.prev, c.cur); int(got) != c.want {
			t.Errorf("case %d: got %v want %d", i, got, c.want)
		}
	}
}
func TestAppName(t *testing.T) {
	known := map[string]bool{"app1": true, "dokku": false}
	cases := []struct {
		c    container
		want string
	}{
		{container{Names: []string{"/web.1"}, Image: "dokku/app1:latest"}, "app1"},
		{container{Names: []string{"/web.1"}, Image: "sha256:abc", Labels: map[string]string{"com.dokku.app-name": "app1"}}, "app1"},
		{container{Names: []string{"/x.ambassador"}, Image: "dokku/ambassador"}, ""},
		{container{Names: []string{"/app1.web.1"}, Image: "sha256:abc"}, "app1"},
		{container{Names: []string{"/other.web.1"}, Image: "sha256:abc"}, ""},
		{container{Names: []string{"/dokku.postgres.db"}, Image: "postgres:14"}, ""},
	}
	for _, tc := range cases {
		if got := tc.c.appName(known); got != tc.want {
			t.Errorf("%v: got %q want %q", tc.c.Names, got, tc.want)
		}
	}
}

func TestOptionsToLines(t *testing.T) {
	in := "--link dokku.mariadb.app:dokku-mariadb-app -v /home/dokku/app/storage/:/app/storage -e A=1\n"
	want := "--link dokku.mariadb.app:dokku-mariadb-app\n-v /home/dokku/app/storage/:/app/storage\n-e A=1\n"
	if got := optionsToLines(in); got != want {
		t.Errorf("got %q", got)
	}
	if optionsToLines("  \n") != "" {
		t.Error("empty input should give empty output")
	}
}
