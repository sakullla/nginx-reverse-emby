package dockerproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	maxInspectTargets   = 64
	maxHealthLogEntries = 5
	maxHealthLogOutput  = 256
)

// ScrubbedContainer is the host-mediated, secret-free container inspection
// projection returned by `container inspect-safe`. Raw Config.Env values are
// never serialized; only variable names are exposed via EnvKeys.
type ScrubbedContainer struct {
	ID            string                     `json:"id"`
	Name          string                     `json:"name"`
	Image         string                     `json:"image,omitempty"`
	ImageID       string                     `json:"image_id,omitempty"`
	Created       string                     `json:"created,omitempty"`
	StartedAt     string                     `json:"started_at,omitempty"`
	FinishedAt    string                     `json:"finished_at,omitempty"`
	State         string                     `json:"state,omitempty"`
	Status        string                     `json:"status,omitempty"`
	Health        string                     `json:"health,omitempty"`
	HealthLog     []ScrubbedHealthLogEntry   `json:"health_log,omitempty"`
	RestartCount  int                        `json:"restart_count,omitempty"`
	OOMKilled     bool                       `json:"oom_killed,omitempty"`
	ExitCode      int                        `json:"exit_code,omitempty"`
	Platform      string                     `json:"platform,omitempty"`
	RestartPolicy string                     `json:"restart_policy,omitempty"`
	Entrypoint    []string                   `json:"entrypoint,omitempty"`
	Cmd           []string                   `json:"cmd,omitempty"`
	WorkingDir    string                     `json:"working_dir,omitempty"`
	User          string                     `json:"user,omitempty"`
	EnvKeys       []string                   `json:"env_keys,omitempty"`
	Ports         []ScrubbedContainerPort    `json:"ports,omitempty"`
	Mounts        []ScrubbedContainerMount   `json:"mounts,omitempty"`
	Networks      []ScrubbedContainerNetwork `json:"networks,omitempty"`
	Labels        map[string]string          `json:"labels,omitempty"`
	MemoryLimit   int64                      `json:"memory_limit,omitempty"`
	NanoCPUs      int64                      `json:"nano_cpus,omitempty"`
	Privileged    bool                       `json:"privileged,omitempty"`
	CapAdd        []string                   `json:"cap_add,omitempty"`
	NetworkMode   string                     `json:"network_mode,omitempty"`
}

// ScrubbedHealthLogEntry is a bounded health check probe record.
type ScrubbedHealthLogEntry struct {
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
	Output   string `json:"output,omitempty"`
}

// ScrubbedContainerPort describes one exposed or published container port.
type ScrubbedContainerPort struct {
	ContainerPort string `json:"container_port"`
	Protocol      string `json:"protocol,omitempty"`
	HostIP        string `json:"host_ip,omitempty"`
	HostPort      string `json:"host_port,omitempty"`
}

// ScrubbedContainerMount describes one container mount point.
type ScrubbedContainerMount struct {
	Type        string `json:"type,omitempty"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination,omitempty"`
	Mode        string `json:"mode,omitempty"`
	RW          bool   `json:"rw"`
}

// ScrubbedContainerNetwork describes one attached container network endpoint.
type ScrubbedContainerNetwork struct {
	Name       string   `json:"name"`
	IPAddress  string   `json:"ip_address,omitempty"`
	Gateway    string   `json:"gateway,omitempty"`
	Aliases    []string `json:"aliases,omitempty"`
	MacAddress string   `json:"mac_address,omitempty"`
}

type rawContainerInspect struct {
	ID              string                   `json:"Id"`
	Created         string                   `json:"Created"`
	Name            string                   `json:"Name"`
	Image           string                   `json:"Image"`
	RestartCount    int                      `json:"RestartCount"`
	Platform        string                   `json:"Platform"`
	State           rawContainerState        `json:"State"`
	Config          rawContainerConfig       `json:"Config"`
	HostConfig      rawContainerHostConfig   `json:"HostConfig"`
	Mounts          []rawContainerMount      `json:"Mounts"`
	NetworkSettings rawContainerNetworkState `json:"NetworkSettings"`
}

type rawContainerState struct {
	Status     string                   `json:"Status"`
	OOMKilled  bool                     `json:"OOMKilled"`
	ExitCode   int                      `json:"ExitCode"`
	StartedAt  string                   `json:"StartedAt"`
	FinishedAt string                   `json:"FinishedAt"`
	Health     *rawContainerHealthState `json:"Health"`
}

type rawContainerHealthState struct {
	Status string                   `json:"Status"`
	Log    []rawContainerHealthItem `json:"Log"`
}

type rawContainerHealthItem struct {
	Start    string `json:"Start"`
	End      string `json:"End"`
	ExitCode int    `json:"ExitCode"`
	Output   string `json:"Output"`
}

type rawContainerConfig struct {
	Image      string            `json:"Image"`
	Env        []string          `json:"Env"`
	Entrypoint []string          `json:"Entrypoint"`
	Cmd        []string          `json:"Cmd"`
	WorkingDir string            `json:"WorkingDir"`
	User       string            `json:"User"`
	Labels     map[string]string `json:"Labels"`
}

type rawContainerHostConfig struct {
	NetworkMode   string                      `json:"NetworkMode"`
	Memory        int64                       `json:"Memory"`
	NanoCPUs      int64                       `json:"NanoCpus"`
	Privileged    bool                        `json:"Privileged"`
	CapAdd        []string                    `json:"CapAdd"`
	RestartPolicy rawContainerRestartPolicy   `json:"RestartPolicy"`
	PortBindings  map[string][]rawPortBinding `json:"PortBindings"`
}

type rawContainerRestartPolicy struct {
	Name              string `json:"Name"`
	MaximumRetryCount int    `json:"MaximumRetryCount"`
}

type rawPortBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type rawContainerMount struct {
	Type        string `json:"Type"`
	Name        string `json:"Name"`
	Source      string `json:"Source"`
	Destination string `json:"Destination"`
	Mode        string `json:"Mode"`
	RW          bool   `json:"RW"`
}

type rawContainerNetworkState struct {
	Ports    map[string][]rawPortBinding     `json:"Ports"`
	Networks map[string]rawContainerEndpoint `json:"Networks"`
}

type rawContainerEndpoint struct {
	IPAddress  string   `json:"IPAddress"`
	Gateway    string   `json:"Gateway"`
	Aliases    []string `json:"Aliases"`
	MacAddress string   `json:"MacAddress"`
}

func containerInspectSafeRequest(args []string) bool {
	return len(args) >= 3 && len(args) <= maxInspectTargets+2 && args[0] == "container" && args[1] == "inspect-safe"
}

func validContainerTarget(value string) bool {
	if !validIdentity(value) {
		return false
	}
	first := value[0]
	return (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')
}

func validContainerTargets(targets []string) bool {
	if len(targets) == 0 || len(targets) > maxInspectTargets {
		return false
	}
	for _, target := range targets {
		if !validContainerTarget(target) {
			return false
		}
	}
	return true
}

func validContainerID(value string) bool {
	if len(value) < 12 || len(value) > 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return true
}

// inspectSafeOp runs `docker container inspect <ids...>` on the host and
// returns a scrubbed JSON projection whose Config.Env values are stripped to
// env_keys only. Raw docker inspect stdout is never returned to the plugin,
// even when docker exits non-zero on partial failures.
func (handler *handler) inspectSafeOp(ctx context.Context, input Request) (Response, error) {
	if err := validateArgs(input.Args); err != nil {
		return Response{}, err
	}
	if !containerInspectSafeRequest(input.Args) {
		return Response{}, errors.New("Docker command is not allowed")
	}
	if input.AppID != "" || input.Compose != "" || input.Env != "" {
		return Response{}, errors.New("Docker non-compose command included workspace data")
	}
	args := append([]string{"container", "inspect"}, input.Args[2:]...)
	rawOutput, runErr := handler.runner.Run(ctx, "", args...)
	if runErr != nil {
		return Response{ExitCode: 1, Error: boundedError(runErr)}, nil
	}
	scrubbed, err := scrubDockerInspectJSON(rawOutput)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker container inspect output is invalid"}, nil
	}
	encoded, err := json.Marshal(scrubbed)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker container inspect output could not be encoded"}, nil
	}
	if len(encoded) > maxOutputBytes {
		return Response{ExitCode: 1, Error: "Docker command output exceeds the limit"}, nil
	}
	return Response{Output: encoded}, nil
}

func scrubDockerInspectJSON(raw []byte) ([]ScrubbedContainer, error) {
	var parsed []rawContainerInspect
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	result := make([]ScrubbedContainer, 0, len(parsed))
	for _, item := range parsed {
		image := item.Config.Image
		if image == "" {
			image = item.Image
		}
		entry := ScrubbedContainer{
			ID:            item.ID,
			Name:          strings.TrimPrefix(item.Name, "/"),
			Image:         image,
			ImageID:       item.Image,
			Created:       normalizeInspectTimestamp(item.Created),
			StartedAt:     normalizeInspectTimestamp(item.State.StartedAt),
			FinishedAt:    normalizeInspectTimestamp(item.State.FinishedAt),
			State:         item.State.Status,
			Status:        item.State.Status,
			RestartCount:  item.RestartCount,
			OOMKilled:     item.State.OOMKilled,
			ExitCode:      item.State.ExitCode,
			Platform:      item.Platform,
			RestartPolicy: formatRestartPolicy(item.HostConfig.RestartPolicy),
			Entrypoint:    slices.Clone(item.Config.Entrypoint),
			Cmd:           slices.Clone(item.Config.Cmd),
			WorkingDir:    item.Config.WorkingDir,
			User:          item.Config.User,
			EnvKeys:       scrubEnvKeys(item.Config.Env),
			Ports:         scrubContainerPorts(item.NetworkSettings.Ports, item.HostConfig.PortBindings),
			Mounts:        scrubContainerMounts(item.Mounts),
			Networks:      scrubContainerNetworks(item.NetworkSettings.Networks),
			MemoryLimit:   item.HostConfig.Memory,
			NanoCPUs:      item.HostConfig.NanoCPUs,
			Privileged:    item.HostConfig.Privileged,
			CapAdd:        slices.Clone(item.HostConfig.CapAdd),
			NetworkMode:   item.HostConfig.NetworkMode,
		}
		if len(item.Config.Labels) > 0 {
			entry.Labels = maps.Clone(item.Config.Labels)
		}
		if item.State.Health != nil {
			entry.Health = item.State.Health.Status
			entry.HealthLog = scrubHealthLog(item.State.Health.Log)
		}
		result = append(result, entry)
	}
	return result, nil
}

func normalizeInspectTimestamp(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "0001-01-01T00:00:00Z" {
		return ""
	}
	return trimmed
}

func formatRestartPolicy(policy rawContainerRestartPolicy) string {
	name := strings.TrimSpace(policy.Name)
	if name == "on-failure" && policy.MaximumRetryCount > 0 {
		return fmt.Sprintf("on-failure:%d", policy.MaximumRetryCount)
	}
	return name
}

func scrubEnvKeys(entries []string) []string {
	if len(entries) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(entries))
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil
	}
	slices.Sort(keys)
	return keys
}

func scrubHealthLog(entries []rawContainerHealthItem) []ScrubbedHealthLogEntry {
	if len(entries) == 0 {
		return nil
	}
	start := 0
	if len(entries) > maxHealthLogEntries {
		start = len(entries) - maxHealthLogEntries
	}
	trimmed := entries[start:]
	result := make([]ScrubbedHealthLogEntry, 0, len(trimmed))
	for _, item := range trimmed {
		result = append(result, ScrubbedHealthLogEntry{
			Start:    normalizeInspectTimestamp(item.Start),
			End:      normalizeInspectTimestamp(item.End),
			ExitCode: item.ExitCode,
			Output:   truncateUTF8Bytes(item.Output, maxHealthLogOutput),
		})
	}
	return result
}

func truncateUTF8Bytes(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	if limit <= 0 {
		return ""
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}

func scrubContainerPorts(runtimePorts, hostBindings map[string][]rawPortBinding) []ScrubbedContainerPort {
	merged := make(map[string][]rawPortBinding, len(runtimePorts)+len(hostBindings))
	for key, bindings := range hostBindings {
		merged[key] = bindings
	}
	for key, bindings := range runtimePorts {
		if len(bindings) > 0 {
			merged[key] = bindings
		} else if _, exists := merged[key]; !exists {
			merged[key] = nil
		}
	}
	if len(merged) == 0 {
		return nil
	}
	ports := make([]ScrubbedContainerPort, 0, len(merged))
	for spec, bindings := range merged {
		containerPort, proto, found := strings.Cut(spec, "/")
		if !found || proto == "" {
			proto = "tcp"
		}
		if len(bindings) == 0 {
			ports = append(ports, ScrubbedContainerPort{
				ContainerPort: containerPort,
				Protocol:      proto,
			})
			continue
		}
		for _, binding := range bindings {
			ports = append(ports, ScrubbedContainerPort{
				ContainerPort: containerPort,
				Protocol:      proto,
				HostIP:        binding.HostIP,
				HostPort:      binding.HostPort,
			})
		}
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].ContainerPort != ports[j].ContainerPort {
			return ports[i].ContainerPort < ports[j].ContainerPort
		}
		if ports[i].Protocol != ports[j].Protocol {
			return ports[i].Protocol < ports[j].Protocol
		}
		if ports[i].HostIP != ports[j].HostIP {
			return ports[i].HostIP < ports[j].HostIP
		}
		return ports[i].HostPort < ports[j].HostPort
	})
	return ports
}

func scrubContainerMounts(mounts []rawContainerMount) []ScrubbedContainerMount {
	if len(mounts) == 0 {
		return nil
	}
	result := make([]ScrubbedContainerMount, 0, len(mounts))
	for _, mount := range mounts {
		result = append(result, ScrubbedContainerMount{
			Type:        mount.Type,
			Name:        mount.Name,
			Source:      mount.Source,
			Destination: mount.Destination,
			Mode:        mount.Mode,
			RW:          mount.RW,
		})
	}
	return result
}

func scrubContainerNetworks(networks map[string]rawContainerEndpoint) []ScrubbedContainerNetwork {
	if len(networks) == 0 {
		return nil
	}
	names := make([]string, 0, len(networks))
	for name := range networks {
		names = append(names, name)
	}
	slices.Sort(names)
	result := make([]ScrubbedContainerNetwork, 0, len(names))
	for _, name := range names {
		endpoint := networks[name]
		result = append(result, ScrubbedContainerNetwork{
			Name:       name,
			IPAddress:  endpoint.IPAddress,
			Gateway:    endpoint.Gateway,
			Aliases:    slices.Clone(endpoint.Aliases),
			MacAddress: endpoint.MacAddress,
		})
	}
	return result
}
