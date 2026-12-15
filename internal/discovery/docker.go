package discovery

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// dockerProcessNames are the processes that open a container's published ports
// on the host: Docker Desktop on macOS, docker-proxy on Linux, and rootless Docker.
var dockerProcessNames = map[string]bool{
	"com.docker.backend": true,
	"docker-proxy":       true,
	"rootlesskit":        true,
}

// containersTTL is how long the containers `docker ps` listed stay valid, so a
// poll every 2 seconds does not run docker every time.
const containersTTL = 10 * time.Second

// container is a running container that publishes ports on the host.
type container struct {
	name  string
	image string
	// composeService and composeFolder come from Docker Compose's labels; empty without Compose.
	composeService string
	composeFolder  string
}

// dockerFormat asks `docker ps` for one tab-separated line per container.
const dockerFormat = `{{.Names}}	{{.Image}}	{{.Ports}}	{{.Label "com.docker.compose.service"}}	{{.Label "com.docker.compose.project.working_dir"}}`

// containersByPort returns the containers by the host port they publish, from
// `docker ps`, remembered for containersTTL; empty when docker cannot be asked.
func (s *LsofScanner) containersByPort(ctx context.Context) map[uint16]container {
	if s.containersListedAt.IsZero() || time.Since(s.containersListedAt) > containersTTL {
		s.containersListedAt = time.Now()
		s.listedContainers = nil
		commandCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		// No docker command, or Docker not running, means no container to name.
		if out, err := exec.CommandContext(commandCtx, "docker", "ps", "--format", dockerFormat).Output(); err == nil {
			s.listedContainers = parseDockerPS(out)
		}
	}
	return s.listedContainers
}

// nameContainers describes each Service a Docker process opens by the container
// behind its port: its Compose project folder, and its Compose service or image as Tool.
func (s *LsofScanner) nameContainers(ctx context.Context, services []Service) {
	var containers map[uint16]container
	for index := range services {
		if !dockerProcessNames[services[index].ProcessName] {
			continue
		}
		if containers == nil {
			containers = s.containersByPort(ctx)
		}
		found, isPublished := containers[services[index].Port]
		if !isPublished {
			continue
		}
		services[index].Container = found.name
		services[index].Tool = cmp.Or(found.composeService, found.image)
		services[index].Folder = found.composeFolder
		services[index].Repository = findRepository(found.composeFolder)
	}
}

// unseenProcessName is the Process name of a container's port that lsof did not
// report: docker-proxy is what holds it on Linux, so a Rule can name it.
const unseenProcessName = "docker-proxy"

// addUnseenContainers adds to services a Service for each port in containers that
// services lacks, sorted by port like lsof's; its PID is 0, being unknown.
func addUnseenContainers(services []Service, containers map[uint16]container) []Service {
	seenPorts := map[uint16]bool{}
	for _, service := range services {
		seenPorts[service.Port] = true
	}
	added := false
	for port, found := range containers {
		if seenPorts[port] {
			continue
		}
		services = append(services, Service{
			Port:        port,
			ProcessName: unseenProcessName,
			Container:   found.name,
			Tool:        cmp.Or(found.composeService, found.image),
			Folder:      found.composeFolder,
			Repository:  findRepository(found.composeFolder),
		})
		added = true
	}
	if added {
		slices.SortFunc(services, func(a, b Service) int {
			return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.PID, b.PID))
		})
	}
	return services
}

// parseDockerPS reads the output of `docker ps --format dockerFormat` into the containers by host port.
func parseDockerPS(out []byte) map[uint16]container {
	containersByPort := map[uint16]container{}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) != 5 {
			continue
		}
		found := container{name: fields[0], image: fields[1], composeService: fields[3], composeFolder: fields[4]}
		for _, port := range publishedPorts(fields[2]) {
			containersByPort[port] = found
		}
	}
	return containersByPort
}

// publishedPorts returns the host ports of Docker's Ports column, such as
// "0.0.0.0:8000->80/tcp, [::]:8000->80/tcp, 9000/tcp" (8000); a range
// "0.0.0.0:8000-8002->80-82/tcp" gives each port, and unpublished ports none.
func publishedPorts(column string) []uint16 {
	var ports []uint16
	for _, mapping := range strings.Split(column, ",") {
		hostSide, _, isPublished := strings.Cut(strings.TrimSpace(mapping), "->")
		if !isPublished {
			continue
		}
		separator := strings.LastIndexByte(hostSide, ':')
		if separator < 0 {
			continue
		}
		firstText, lastText, isRange := strings.Cut(hostSide[separator+1:], "-")
		if !isRange {
			lastText = firstText
		}
		first, firstErr := strconv.ParseUint(firstText, 10, 16)
		last, lastErr := strconv.ParseUint(lastText, 10, 16)
		if firstErr != nil || lastErr != nil || first > last {
			continue
		}
		for port := first; port <= last; port++ {
			ports = append(ports, uint16(port))
		}
	}
	return ports
}
