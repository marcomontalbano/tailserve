package discovery

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestPublishedPorts(t *testing.T) {
	for column, want := range map[string][]uint16{
		"0.0.0.0:8000->80/tcp, [::]:8000->80/tcp": {8000, 8000},
		"127.0.0.1:5432->5432/tcp":                {5432},
		"3306/tcp, 33060/tcp":                     nil,
		"0.0.0.0:8000-8002->80-82/tcp":            {8000, 8001, 8002},
		"":                                        nil,
	} {
		if got := publishedPorts(column); !slices.Equal(got, want) {
			t.Errorf("publishedPorts(%q) = %v, want %v", column, got, want)
		}
	}
}

func TestParseDockerPS(t *testing.T) {
	out := []byte("shop-adminer-1\tadminer\t0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp\tadminer\t/Users/me/shop\n" +
		"shop-db-1\tmysql:5.7\t3306/tcp, 33060/tcp\tdb\t/Users/me/shop\n" +
		"web\tnginx:latest\t0.0.0.0:9090->80/tcp\t\t\n")

	containers := parseDockerPS(out)
	if got := containers[8080]; got.name != "shop-adminer-1" || got.composeService != "adminer" || got.composeFolder != "/Users/me/shop" {
		t.Errorf("port 8080 = %+v, want the adminer container of the shop project", got)
	}
	if got := containers[9090]; got.name != "web" || got.image != "nginx:latest" || got.composeFolder != "" {
		t.Errorf("port 9090 = %+v, want the plain nginx container", got)
	}
	if _, found := containers[3306]; found {
		t.Error("an unpublished port is listed")
	}
}

func TestNameContainers(t *testing.T) {
	scanner := &LsofScanner{
		listedContainers: map[uint16]container{
			8080: {name: "shop-adminer-1", image: "adminer", composeService: "adminer", composeFolder: "/Users/me/shop"},
			9090: {name: "web", image: "nginx:latest"},
		},
		containersListedAt: time.Now(),
	}
	services := []Service{
		{Port: 8080, ProcessName: "com.docker.backend", Folder: "/Users/me/Library/Containers/com.docker.docker/Data"},
		{Port: 9090, ProcessName: "docker-proxy"},
		{Port: 5173, ProcessName: "node", Tool: "vite"},
		{Port: 7777, ProcessName: "com.docker.backend"},
	}

	scanner.nameContainers(context.Background(), services)

	if got := services[0]; got.Container != "shop-adminer-1" || got.Folder != "/Users/me/shop" || got.ToolWithProcessName() != "adminer (docker)" {
		t.Errorf("Compose container = %+v, want named after its Compose service and folder", got)
	}
	if got := services[1]; got.Container != "web" || got.Folder != "" || got.ToolWithProcessName() != "nginx:latest (docker)" {
		t.Errorf("plain container = %+v, want named after its image", got)
	}
	if got := services[2]; got.Container != "" || got.ToolWithProcessName() != "vite (node)" {
		t.Errorf("a process other than Docker changed: %+v", got)
	}
	if got := services[3]; got.Container != "" {
		t.Errorf("a Docker port without a container got one: %+v", got)
	}
}

func TestAddUnseenContainers(t *testing.T) {
	containers := map[uint16]container{
		8080: {name: "shop-adminer-1", image: "adminer", composeService: "adminer", composeFolder: "/Users/me/shop"},
		3000: {name: "web", image: "nginx:latest"},
	}
	services := []Service{
		{Port: 3000, ProcessName: "rootlesskit", PID: 42, Container: "web", Tool: "nginx:latest"},
		{Port: 5173, ProcessName: "node", PID: 7, Tool: "vite"},
	}

	services = addUnseenContainers(services, containers)

	if len(services) != 3 {
		t.Fatalf("got %d Services, want the 2 seen plus the unseen 8080: %+v", len(services), services)
	}
	if got := services[0]; got.Port != 3000 || got.ProcessName != "rootlesskit" {
		t.Errorf("the port lsof saw was replaced: %+v", got)
	}
	if got := services[2]; got.Port != 8080 || got.ProcessName != "docker-proxy" || got.Container != "shop-adminer-1" || got.Folder != "/Users/me/shop" || got.ToolWithProcessName() != "adminer (docker)" {
		t.Errorf("unseen container = %+v, want the adminer container held by docker-proxy", got)
	}
	if !slices.IsSortedFunc(services, func(a, b Service) int { return int(a.Port) - int(b.Port) }) {
		t.Errorf("Services are not sorted by port: %+v", services)
	}
}
