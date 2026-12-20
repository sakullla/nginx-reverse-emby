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
	"unicode"
	"unicode/utf8"
)

const (
	maxInspectTargets        = 64
	maxHealthLogEntries      = 5
	maxHealthLogOutput       = 256
	maxStateErrorBytes       = 256
	maxInspectMapEntries     = 64
	maxInspectKeyBytes       = 128
	maxInspectValBytes       = 256
	maxInspectPathBytes      = 512
	maxInspectOptionValBytes = 512
	inspectRedactedValue     = "[REDACTED]"
)

// ScrubbedContainer is the host-mediated, secret-free container inspection
// projection returned by `container inspect-safe`. Raw Config.Env values are
// never serialized; only variable names are exposed via EnvKeys.
type ScrubbedContainer struct {
	ID                  string                     `json:"id"`
	Name                string                     `json:"name"`
	Image               string                     `json:"image,omitempty"`
	ImageID             string                     `json:"image_id,omitempty"`
	Created             string                     `json:"created,omitempty"`
	StartedAt           string                     `json:"started_at,omitempty"`
	FinishedAt          string                     `json:"finished_at,omitempty"`
	State               string                     `json:"state,omitempty"`
	Status              string                     `json:"status,omitempty"`
	StateError          string                     `json:"state_error,omitempty"`
	Health              string                     `json:"health,omitempty"`
	HealthFailingStreak int                        `json:"health_failing_streak,omitempty"`
	HealthLog           []ScrubbedHealthLogEntry   `json:"health_log,omitempty"`
	RestartCount        int                        `json:"restart_count,omitempty"`
	OOMKilled           bool                       `json:"oom_killed,omitempty"`
	ExitCode            int                        `json:"exit_code,omitempty"`
	Platform            string                     `json:"platform,omitempty"`
	RestartPolicy       string                     `json:"restart_policy,omitempty"`
	Entrypoint          []string                   `json:"entrypoint,omitempty"`
	Cmd                 []string                   `json:"cmd,omitempty"`
	WorkingDir          string                     `json:"working_dir,omitempty"`
	User                string                     `json:"user,omitempty"`
	EnvKeys             []string                   `json:"env_keys,omitempty"`
	Ports               []ScrubbedContainerPort    `json:"ports,omitempty"`
	Mounts              []ScrubbedContainerMount   `json:"mounts,omitempty"`
	Networks            []ScrubbedContainerNetwork `json:"networks,omitempty"`
	Labels              map[string]string          `json:"labels,omitempty"`
	MemoryLimit         int64                      `json:"memory_limit,omitempty"`
	NanoCPUs            int64                      `json:"nano_cpus,omitempty"`
	Privileged          bool                       `json:"privileged,omitempty"`
	CapAdd              []string                   `json:"cap_add,omitempty"`
	NetworkMode         string                     `json:"network_mode,omitempty"`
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

// ScrubbedVolume is the host-mediated, read-only volume inspection projection
// returned by `volume inspect-safe`. Sensitive label/option values are redacted.
type ScrubbedVolume struct {
	Name       string            `json:"name"`
	Driver     string            `json:"driver,omitempty"`
	Scope      string            `json:"scope,omitempty"`
	Mountpoint string            `json:"mountpoint,omitempty"`
	CreatedAt  string            `json:"created_at,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Options    map[string]string `json:"options,omitempty"`
}

// ScrubbedNetwork is the host-mediated, read-only network inspection projection
// returned by `network inspect-safe`. Only whitelisted metadata, IPAM subnets,
// and attached container summaries are exported.
type ScrubbedNetwork struct {
	ID         string                     `json:"id"`
	Name       string                     `json:"name"`
	Driver     string                     `json:"driver,omitempty"`
	Scope      string                     `json:"scope,omitempty"`
	Created    string                     `json:"created,omitempty"`
	Internal   bool                       `json:"internal,omitempty"`
	Attachable bool                       `json:"attachable,omitempty"`
	Ingress    bool                       `json:"ingress,omitempty"`
	EnableIPv6 bool                       `json:"enable_ipv6,omitempty"`
	Subnets    []ScrubbedNetworkSubnet    `json:"subnets,omitempty"`
	Containers []ScrubbedNetworkContainer `json:"containers,omitempty"`
}

// ScrubbedNetworkSubnet describes one IPAM subnet/gateway entry on a network.
type ScrubbedNetworkSubnet struct {
	Subnet  string `json:"subnet,omitempty"`
	Gateway string `json:"gateway,omitempty"`
}

// ScrubbedNetworkContainer describes one container attached to a network.
type ScrubbedNetworkContainer struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	IPv4Address string `json:"ipv4_address,omitempty"`
	IPv6Address string `json:"ipv6_address,omitempty"`
	MacAddress  string `json:"mac_address,omitempty"`
}

type rawVolumeInspect struct {
	Name       string            `json:"Name"`
	Driver     string            `json:"Driver"`
	Scope      string            `json:"Scope"`
	Mountpoint string            `json:"Mountpoint"`
	CreatedAt  string            `json:"CreatedAt"`
	Labels     map[string]string `json:"Labels"`
	Options    map[string]string `json:"Options"`
}

type rawNetworkInspect struct {
	ID         string                         `json:"Id"`
	Name       string                         `json:"Name"`
	Driver     string                         `json:"Driver"`
	Scope      string                         `json:"Scope"`
	Created    string                         `json:"Created"`
	Internal   bool                           `json:"Internal"`
	Attachable bool                           `json:"Attachable"`
	Ingress    bool                           `json:"Ingress"`
	EnableIPv6 bool                           `json:"EnableIPv6"`
	IPAM       rawNetworkIPAM                 `json:"IPAM"`
	Containers map[string]rawNetworkContainer `json:"Containers"`
}

type rawNetworkIPAM struct {
	Config []rawNetworkIPAMConfig `json:"Config"`
}

type rawNetworkIPAMConfig struct {
	Subnet  string `json:"Subnet"`
	Gateway string `json:"Gateway"`
}

type rawNetworkContainer struct {
	Name        string `json:"Name"`
	IPv4Address string `json:"IPv4Address"`
	IPv6Address string `json:"IPv6Address"`
	MacAddress  string `json:"MacAddress"`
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
	Error      string                   `json:"Error"`
	StartedAt  string                   `json:"StartedAt"`
	FinishedAt string                   `json:"FinishedAt"`
	Health     *rawContainerHealthState `json:"Health"`
}

type rawContainerHealthState struct {
	Status        string                   `json:"Status"`
	FailingStreak int                      `json:"FailingStreak"`
	Log           []rawContainerHealthItem `json:"Log"`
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

func volumeInspectSafeRequest(args []string) bool {
	return len(args) >= 3 && len(args) <= maxInspectTargets+2 && args[0] == "volume" && args[1] == "inspect-safe"
}

func networkInspectSafeRequest(args []string) bool {
	return len(args) >= 3 && len(args) <= maxInspectTargets+2 && args[0] == "network" && args[1] == "inspect-safe"
}

func inspectSafeRequest(args []string) bool {
	return containerInspectSafeRequest(args) || volumeInspectSafeRequest(args) || networkInspectSafeRequest(args)
}

func validInspectTarget(value string) bool {
	if !validIdentity(value) {
		return false
	}
	first := value[0]
	return (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')
}

func validInspectTargets(targets []string) bool {
	if len(targets) == 0 || len(targets) > maxInspectTargets {
		return false
	}
	for _, target := range targets {
		if !validInspectTarget(target) {
			return false
		}
	}
	return true
}

func validContainerTarget(value string) bool {
	return validInspectTarget(value)
}

func validContainerTargets(targets []string) bool {
	return validInspectTargets(targets)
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

// volumeInspectSafeOp runs `docker volume inspect <names...>` on the host and
// returns a scrubbed, whitelisted JSON projection with sensitive label/option
// values redacted. Raw stdout is never returned on error.
func (handler *handler) volumeInspectSafeOp(ctx context.Context, input Request) (Response, error) {
	if err := validateArgs(input.Args); err != nil {
		return Response{}, err
	}
	if !volumeInspectSafeRequest(input.Args) {
		return Response{}, errors.New("Docker command is not allowed")
	}
	if input.AppID != "" || input.Compose != "" || input.Env != "" {
		return Response{}, errors.New("Docker non-compose command included workspace data")
	}
	args := append([]string{"volume", "inspect"}, input.Args[2:]...)
	rawOutput, runErr := handler.runner.Run(ctx, "", args...)
	if runErr != nil {
		return Response{ExitCode: 1, Error: boundedError(runErr)}, nil
	}
	scrubbed, err := scrubDockerVolumeInspectJSON(rawOutput)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker volume inspect output is invalid"}, nil
	}
	encoded, err := json.Marshal(scrubbed)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker volume inspect output could not be encoded"}, nil
	}
	if len(encoded) > maxOutputBytes {
		return Response{ExitCode: 1, Error: "Docker command output exceeds the limit"}, nil
	}
	return Response{Output: encoded}, nil
}

// networkInspectSafeOp runs `docker network inspect <names...>` on the host and
// returns a scrubbed, whitelisted JSON projection. Raw stdout is never returned
// on error.
func (handler *handler) networkInspectSafeOp(ctx context.Context, input Request) (Response, error) {
	if err := validateArgs(input.Args); err != nil {
		return Response{}, err
	}
	if !networkInspectSafeRequest(input.Args) {
		return Response{}, errors.New("Docker command is not allowed")
	}
	if input.AppID != "" || input.Compose != "" || input.Env != "" {
		return Response{}, errors.New("Docker non-compose command included workspace data")
	}
	args := append([]string{"network", "inspect"}, input.Args[2:]...)
	rawOutput, runErr := handler.runner.Run(ctx, "", args...)
	if runErr != nil {
		return Response{ExitCode: 1, Error: boundedError(runErr)}, nil
	}
	scrubbed, err := scrubDockerNetworkInspectJSON(rawOutput)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker network inspect output is invalid"}, nil
	}
	encoded, err := json.Marshal(scrubbed)
	if err != nil {
		return Response{ExitCode: 1, Error: "Docker network inspect output could not be encoded"}, nil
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
			StateError:    scrubSingleLineText(scrubURLUserinfo(item.State.Error), maxStateErrorBytes),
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
			if item.State.Health.FailingStreak > 0 {
				entry.HealthFailingStreak = item.State.Health.FailingStreak
			}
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

func scrubDockerVolumeInspectJSON(raw []byte) ([]ScrubbedVolume, error) {
	var parsed []rawVolumeInspect
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	result := make([]ScrubbedVolume, 0, len(parsed))
	for _, item := range parsed {
		result = append(result, ScrubbedVolume{
			Name:       scrubSingleLineText(item.Name, maxInspectKeyBytes),
			Driver:     scrubSingleLineText(item.Driver, maxInspectKeyBytes),
			Scope:      scrubSingleLineText(item.Scope, maxInspectKeyBytes),
			Mountpoint: scrubSingleLineText(item.Mountpoint, maxInspectPathBytes),
			CreatedAt:  normalizeInspectTimestamp(item.CreatedAt),
			Labels:     scrubInspectMap(item.Labels, false),
			Options:    scrubInspectMap(item.Options, true),
		})
	}
	return result, nil
}

func scrubDockerNetworkInspectJSON(raw []byte) ([]ScrubbedNetwork, error) {
	var parsed []rawNetworkInspect
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	result := make([]ScrubbedNetwork, 0, len(parsed))
	for _, item := range parsed {
		entry := ScrubbedNetwork{
			ID:         scrubSingleLineText(item.ID, maxInspectKeyBytes),
			Name:       scrubSingleLineText(strings.TrimPrefix(item.Name, "/"), maxInspectKeyBytes),
			Driver:     scrubSingleLineText(item.Driver, maxInspectKeyBytes),
			Scope:      scrubSingleLineText(item.Scope, maxInspectKeyBytes),
			Created:    normalizeInspectTimestamp(item.Created),
			Internal:   item.Internal,
			Attachable: item.Attachable,
			Ingress:    item.Ingress,
			EnableIPv6: item.EnableIPv6,
			Subnets:    scrubNetworkSubnets(item.IPAM.Config),
			Containers: scrubNetworkContainers(item.Containers),
		}
		result = append(result, entry)
	}
	return result, nil
}

func scrubNetworkSubnets(configs []rawNetworkIPAMConfig) []ScrubbedNetworkSubnet {
	if len(configs) == 0 {
		return nil
	}
	result := make([]ScrubbedNetworkSubnet, 0, len(configs))
	for _, cfg := range configs {
		subnet := scrubSingleLineText(cfg.Subnet, maxInspectKeyBytes)
		gateway := scrubSingleLineText(cfg.Gateway, maxInspectKeyBytes)
		if subnet == "" && gateway == "" {
			continue
		}
		result = append(result, ScrubbedNetworkSubnet{
			Subnet:  subnet,
			Gateway: gateway,
		})
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func scrubNetworkContainers(containers map[string]rawNetworkContainer) []ScrubbedNetworkContainer {
	if len(containers) == 0 {
		return nil
	}
	result := make([]ScrubbedNetworkContainer, 0, len(containers))
	for id, item := range containers {
		result = append(result, ScrubbedNetworkContainer{
			ID:          scrubSingleLineText(id, maxInspectKeyBytes),
			Name:        scrubSingleLineText(strings.TrimPrefix(item.Name, "/"), maxInspectKeyBytes),
			IPv4Address: scrubSingleLineText(item.IPv4Address, maxInspectKeyBytes),
			IPv6Address: scrubSingleLineText(item.IPv6Address, maxInspectKeyBytes),
			MacAddress:  scrubSingleLineText(item.MacAddress, maxInspectKeyBytes),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Name != result[j].Name {
			return result[i].Name < result[j].Name
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func scrubSingleLineText(value string, limit int) string {
	if value == "" || limit <= 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(value), limit))
	prevSpace := false
	for _, r := range value {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			if b.Len() > 0 && !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	cleaned := strings.TrimSpace(b.String())
	if len(cleaned) <= limit {
		return cleaned
	}
	return strings.TrimRight(truncateUTF8Bytes(cleaned, limit), " ")
}

func scrubInspectMap(values map[string]string, isMountOptions bool) map[string]string {
	if len(values) == 0 {
		return nil
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if len(keys) > maxInspectMapEntries {
		keys = keys[:maxInspectMapEntries]
	}
	result := make(map[string]string, len(keys))
	for _, rawKey := range keys {
		cleanKey := scrubSingleLineText(rawKey, maxInspectKeyBytes)
		if cleanKey == "" {
			continue
		}
		rawVal := values[rawKey]
		unboundedKey := scrubSingleLineText(rawKey, len(rawKey))
		switch {
		case isSensitiveInspectKey(rawKey) || isSensitiveInspectKey(cleanKey) || isSensitiveInspectKey(unboundedKey):
			result[cleanKey] = inspectRedactedValue
		case result[cleanKey] == inspectRedactedValue:
			// Keep redaction if another key truncated to cleanKey was sensitive.
		case isMountOptions && strings.EqualFold(cleanKey, "o"):
			result[cleanKey] = scrubMountOptionsValue(rawVal)
		default:
			valLimit := maxInspectValBytes
			if isMountOptions {
				valLimit = maxInspectOptionValBytes
			}
			result[cleanKey] = scrubSingleLineText(scrubURLUserinfo(rawVal), valLimit)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func scrubMountOptionsValue(raw string) string {
	cleaned := scrubSingleLineText(raw, 4096)
	if cleaned == "" {
		return ""
	}
	segments := strings.Split(cleaned, ",")
	out := make([]string, 0, len(segments))
	for _, segment := range segments {
		part := strings.TrimSpace(segment)
		if part == "" {
			continue
		}
		if key, val, hasEq := strings.Cut(part, "="); hasEq {
			key = strings.TrimSpace(key)
			val = strings.TrimSpace(val)
			if key == "" {
				if val != "" {
					out = append(out, inspectRedactedValue)
				}
				continue
			}
			if isSensitiveInspectKey(key) || ((strings.EqualFold(key, "user") || strings.EqualFold(key, "username")) && strings.ContainsAny(val, ":%")) {
				out = append(out, key+"="+inspectRedactedValue)
			} else {
				out = append(out, key+"="+scrubURLUserinfo(val))
			}
			continue
		}
		if isSensitiveInspectKey(part) {
			out = append(out, inspectRedactedValue)
		} else {
			out = append(out, scrubURLUserinfo(part))
		}
	}
	if len(out) == 0 {
		return ""
	}
	joined := strings.Join(out, ",")
	if len(joined) <= maxInspectOptionValBytes {
		return joined
	}
	return strings.TrimRight(truncateUTF8Bytes(joined, maxInspectOptionValBytes), " ")
}

func isSensitiveInspectKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "" {
		return false
	}
	for _, marker := range []string{
		"password",
		"passwd",
		"secret",
		"token",
		"credential",
		"apikey",
		"privatekey",
		"accesskey",
		"authorization",
		"bearer",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == '/' || r == ':' || r == ' '
	})
	for _, tok := range tokens {
		switch tok {
		case "pass", "pwd", "auth", "cred", "creds", "key", "keys", "cookie", "session", "sig", "signature":
			return true
		}
	}
	return false
}

func scrubURLUserinfo(value string) string {
	if !strings.Contains(value, "://") || !strings.Contains(value, "@") {
		return value
	}
	var out strings.Builder
	remaining := value
	for {
		schemeIdx := strings.Index(remaining, "://")
		if schemeIdx < 0 {
			out.WriteString(remaining)
			break
		}
		authStart := schemeIdx + 3
		out.WriteString(remaining[:authStart])
		rest := remaining[authStart:]
		authEnd := strings.IndexAny(rest, "/?# \t\r\n,")
		if authEnd < 0 {
			authEnd = len(rest)
		}
		authority := rest[:authEnd]
		if atIdx := strings.LastIndexByte(authority, '@'); atIdx >= 0 {
			out.WriteString(inspectRedactedValue)
			out.WriteString(authority[atIdx:])
		} else {
			out.WriteString(authority)
		}
		remaining = rest[authEnd:]
	}
	return out.String()
}
