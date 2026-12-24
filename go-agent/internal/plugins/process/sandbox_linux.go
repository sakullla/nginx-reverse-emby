//go:build linux

package process

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	linuxCgroupRoot        = "/sys/fs/cgroup"
	linuxLauncherChildArg  = "--nre-plugin-launcher-child-v1"
	linuxLauncherFinalArg  = "--nre-plugin-launcher-final-v1"
	linuxNamespaceProbeArg = "--nre-plugin-namespace-probe-v1"
	linuxNamespaceFinalArg = "--nre-plugin-namespace-final-probe-v1"
	linuxLauncherVersion   = 4
	linuxLauncherTasks     = 8
)

type linuxSandbox struct {
	prepareCgroup   func(Budget) (string, *os.File, error)
	openLauncher    func() (*os.File, error)
	probeNamespaces func(*os.File, *os.File, bool, int) bool
}

var errLinuxCgroupUnavailable = errors.New("plugin cgroup v2 controllers are unavailable")

type linuxFDIdentity struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
	Mode   uint32 `json:"mode"`
	Size   int64  `json:"size"`
}

type linuxDirectoryBinding struct {
	FD        int             `json:"fd"`
	Identity  linuxFDIdentity `json:"identity"`
	GuestPath string          `json:"guest_path"`
	ReadOnly  bool            `json:"read_only"`
}

type linuxLaunchProtocol struct {
	Version                int                     `json:"version"`
	ParentPID              int                     `json:"parent_pid"`
	Generation             string                  `json:"generation"`
	ArtifactDigest         string                  `json:"artifact_digest"`
	LauncherDigest         string                  `json:"launcher_digest"`
	CookieDigest           string                  `json:"cookie_digest,omitempty"`
	GenerationCookieDigest string                  `json:"generation_cookie_digest,omitempty"`
	Artifact               linuxFDIdentity         `json:"artifact"`
	Launcher               linuxFDIdentity         `json:"launcher"`
	Endpoint               linuxFDIdentity         `json:"endpoint,omitempty"`
	Credential             linuxFDIdentity         `json:"credential,omitempty"`
	Temp                   linuxFDIdentity         `json:"temp"`
	ArtifactFD             int                     `json:"artifact_fd"`
	LauncherFD             int                     `json:"launcher_fd"`
	EndpointFD             int                     `json:"endpoint_fd,omitempty"`
	CredentialFD           int                     `json:"credential_fd,omitempty"`
	TempFD                 int                     `json:"temp_fd"`
	Directories            []linuxDirectoryBinding `json:"directories,omitempty"`
	Arguments              []string                `json:"arguments,omitempty"`
	Environment            []string                `json:"environment"`
	Budget                 Budget                  `json:"budget"`
	EndpointRequired       bool                    `json:"endpoint_required,omitempty"`
	Namespaces             bool                    `json:"namespaces"`
	SandboxRoot            string                  `json:"sandbox_root,omitempty"`
	SandboxUID             int                     `json:"sandbox_uid,omitempty"`
	AllowProcessExec       bool                    `json:"allow_process_exec,omitempty"`
	ParentNamespaces       map[string]string       `json:"parent_namespaces,omitempty"`
	HardRlimits            bool                    `json:"hard_rlimits,omitempty"`
}

func init() {
	if len(os.Args) == 4 && os.Args[1] == linuxNamespaceProbeArg {
		hostUID, err := strconv.Atoi(os.Args[2])
		network, networkErr := strconv.ParseBool(os.Args[3])
		if err != nil || networkErr != nil {
			os.Exit(126)
		}
		if err := probeLinuxFDMounts(4, 5, 4); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "validate namespace descriptor mounts: %v\n", err)
			os.Exit(126)
		}
		finalHostUID, err := linuxProbeFinalHostUID(hostUID)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "resolve nested namespace uid mapping: %v\n", err)
			os.Exit(126)
		}
		if err := probeLinuxFinalUserNamespace(3, finalHostUID, network); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "validate namespace final uid mapping: %v\n", err)
			os.Exit(126)
		}
		os.Exit(0)
	}
	if len(os.Args) == 4 && os.Args[1] == linuxNamespaceFinalArg {
		hostUID, err := strconv.Atoi(os.Args[2])
		network, networkErr := strconv.ParseBool(os.Args[3])
		if err != nil || networkErr != nil || validateLinuxFinalUserNamespace(hostUID, network) != nil {
			os.Exit(126)
		}
		os.Exit(0)
	}
	if len(os.Args) == 3 && os.Args[1] == linuxLauncherChildArg {
		protocolFD, err := strconv.Atoi(os.Args[2])
		if err == nil {
			err = runLinuxLauncherChild(protocolFD, false)
		}
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "plugin launcher child rejected request: %v\n", err)
			os.Exit(125)
		}
		os.Exit(0)
	}
	if len(os.Args) == 3 && os.Args[1] == linuxLauncherFinalArg {
		protocolFD, err := strconv.Atoi(os.Args[2])
		if err == nil {
			err = runLinuxLauncherChild(protocolFD, true)
		}
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "plugin final launcher child rejected request: %v\n", err)
			os.Exit(125)
		}
		os.Exit(0)
	}
}

func newPlatformSandbox() Sandbox         { return linuxSandbox{prepareCgroup: prepareLinuxCgroup} }
func (linuxSandbox) Available() bool      { return linuxSandboxArchSupported }
func (linuxSandbox) Provider() string     { return "linux-reexec-kernel-v1" }
func (linuxSandbox) DefenseInDepth() bool { return false }

func (linuxSandbox) Validate(security Security) error {
	if !linuxSandboxArchSupported {
		return errors.New("linux plugin isolation is unavailable on this architecture")
	}
	budget := security.Requirement.Budget()
	if budget.CPUMillis <= 0 || budget.CPUMillis > 1000 {
		return errors.New("linux plugin isolation requires cpu_millis within 1..1000")
	}
	if budget.MemoryBytes <= 0 {
		return errors.New("linux plugin isolation requires memory_bytes")
	}
	if budget.Processes <= 0 {
		return errors.New("linux plugin isolation requires a positive process limit")
	}
	if budget.Files <= 0 {
		return errors.New("linux plugin isolation requires a positive file limit")
	}
	if !validSHA256(security.ArtifactDigest) {
		return errors.New("linux plugin isolation requires a canonical artifact digest")
	}
	if strings.TrimSpace(security.Generation) == "" {
		return errors.New("linux plugin isolation requires a generation binding")
	}
	if security.CredentialDirectory != "" && !validSHA256(security.CookieDigest) {
		return errors.New("linux plugin isolation requires a cookie digest binding")
	}
	if len(security.DirectoryBindings) > 0 && !security.Requirement.Filesystem() {
		return errors.New("plugin directory bindings require an authorized storage permission")
	}
	for _, binding := range security.DirectoryBindings {
		if err := validateDirectoryBinding(binding); err != nil {
			return err
		}
	}
	return nil
}

func (s linuxSandbox) Configure(cmd *exec.Cmd, security Security) (func() error, func() error, func(int) error, error) {
	if cmd == nil {
		return nil, nil, nil, errors.New("plugin process command is required")
	}
	if err := s.Validate(security); err != nil {
		return nil, nil, nil, err
	}
	if len(cmd.ExtraFiles) != 0 {
		return nil, nil, nil, errors.New("plugin process inherited file descriptors are reserved by the launcher")
	}

	sourceArtifact, err := os.Open(cmd.Path)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open verified plugin artifact: %w", err)
	}
	sourceIdentity, err := linuxFileIdentity(sourceArtifact)
	if err != nil || sourceIdentity.Mode&unix.S_IFMT != unix.S_IFREG || sourceIdentity.Mode&0o222 != 0 {
		_ = sourceArtifact.Close()
		return nil, nil, nil, errors.New("verified plugin artifact must be a read-only regular file")
	}
	if digest, digestErr := digestOpenFile(sourceArtifact); digestErr != nil || digest != security.ArtifactDigest {
		_ = sourceArtifact.Close()
		if digestErr == nil {
			digestErr = errors.New("verified plugin artifact digest changed before launch")
		}
		return nil, nil, nil, digestErr
	}
	artifact, artifactPath, err := createLinuxArtifactImage(sourceArtifact)
	_ = sourceArtifact.Close()
	if err != nil {
		return nil, nil, nil, err
	}
	files := []*os.File{artifact}
	privateTempPath := ""
	sandboxUID := security.SandboxUID
	closeFiles := func() error {
		var result error
		for _, file := range files {
			result = errors.Join(result, file.Close())
		}
		return result
	}
	fail := func(err error) (func() error, func() error, func(int) error, error) {
		return nil, nil, nil, errors.Join(err, closeFiles(), os.Remove(artifactPath), os.RemoveAll(privateTempPath))
	}

	artifactIdentity, err := linuxFileIdentity(artifact)
	if err != nil {
		return fail(fmt.Errorf("identify verified plugin artifact: %w", err))
	}
	if artifactIdentity.Mode&unix.S_IFMT != unix.S_IFREG || artifactIdentity.Mode&0o222 != 0 {
		return fail(errors.New("private plugin artifact image must be a read-only regular file"))
	}

	protocol := linuxLaunchProtocol{
		Version:          linuxLauncherVersion,
		ParentPID:        os.Getpid(),
		Generation:       security.Generation,
		ArtifactDigest:   security.ArtifactDigest,
		CookieDigest:     security.CookieDigest,
		Artifact:         artifactIdentity,
		ArtifactFD:       3,
		Arguments:        append([]string(nil), cmd.Args[1:]...),
		Environment:      append([]string(nil), cmd.Env...),
		Budget:           security.Requirement.Budget(),
		SandboxUID:       sandboxUID,
		AllowProcessExec: security.AllowProcessExec,
	}
	nextFD := 4
	for _, binding := range security.DirectoryBindings {
		directory, identity, openErr := openLinuxDirectoryBinding(binding, sandboxUID)
		if openErr != nil {
			return fail(openErr)
		}
		files = append(files, directory)
		protocol.Directories = append(protocol.Directories, linuxDirectoryBinding{
			FD: nextFD, Identity: identity, GuestPath: binding.GuestPath, ReadOnly: binding.ReadOnly,
		})
		nextFD++
	}
	var endpoint *os.File
	if security.EndpointDirectory != "" {
		var openErr error
		endpoint, openErr = os.Open(security.EndpointDirectory)
		if openErr != nil {
			return fail(fmt.Errorf("open plugin endpoint directory: %w", openErr))
		}
		files = append(files, endpoint)
		protocol.EndpointFD = nextFD
		nextFD++
		protocol.EndpointRequired = true
		protocol.Endpoint, err = linuxFileIdentity(endpoint)
		if err != nil || protocol.Endpoint.Mode&unix.S_IFMT != unix.S_IFDIR {
			return fail(errors.New("plugin endpoint descriptor is not a directory"))
		}
	}
	var credential *os.File
	if security.CredentialDirectory != "" {
		var openErr error
		credential, openErr = os.Open(security.CredentialDirectory)
		if openErr != nil {
			return fail(fmt.Errorf("open plugin credential directory: %w", openErr))
		}
		files = append(files, credential)
		protocol.CredentialFD = nextFD
		nextFD++
		protocol.Credential, err = linuxFileIdentity(credential)
		if err != nil || protocol.Credential.Mode&unix.S_IFMT != unix.S_IFDIR {
			return fail(errors.New("plugin credential descriptor is not a directory"))
		}
		cookieDigest, digestErr := digestAt(int(credential.Fd()), "cookie")
		if digestErr != nil || cookieDigest != security.CookieDigest {
			if digestErr == nil {
				digestErr = errors.New("plugin cookie digest changed before launch")
			}
			return fail(digestErr)
		}
		protocol.GenerationCookieDigest, err = digestGenerationCookieAt(int(credential.Fd()), protocol.Generation)
		if err != nil {
			return fail(err)
		}
	}
	privateTempPath, err = os.MkdirTemp("", ".nre-plugin-tmp-")
	if err != nil {
		return fail(fmt.Errorf("create plugin private temporary directory: %w", err))
	}
	if err := os.Chmod(privateTempPath, 0o700); err != nil {
		return fail(err)
	}
	if sandboxUID != 0 {
		if err := os.Chown(privateTempPath, sandboxUID, sandboxUID); err != nil {
			return fail(fmt.Errorf("own plugin private temporary directory: %w", err))
		}
	}
	privateTemp, err := os.Open(privateTempPath)
	if err != nil {
		return fail(fmt.Errorf("open plugin private temporary directory: %w", err))
	}
	files = append(files, privateTemp)
	protocol.TempFD = nextFD
	nextFD++
	protocol.Temp, err = linuxFileIdentity(privateTemp)
	if err != nil || protocol.Temp.Mode&unix.S_IFMT != unix.S_IFDIR {
		return fail(errors.New("plugin temporary descriptor is not a directory"))
	}
	openLauncher := s.openLauncher
	if openLauncher == nil {
		openLauncher = openLinuxLauncher
	}
	launcher, err := openLauncher()
	if err != nil {
		return fail(fmt.Errorf("open plugin host launcher image: %w", err))
	}
	files = append(files, launcher)
	protocol.LauncherFD = nextFD
	nextFD++
	protocol.Launcher, err = linuxFileIdentity(launcher)
	if err != nil || protocol.Launcher.Mode&unix.S_IFMT != unix.S_IFREG {
		return fail(errors.New("plugin host launcher image must be a regular file"))
	}
	protocol.LauncherDigest, err = digestOpenFile(launcher)
	if err != nil {
		return fail(fmt.Errorf("digest plugin host launcher image: %w", err))
	}
	prepareCgroup := s.prepareCgroup
	if prepareCgroup == nil {
		prepareCgroup = prepareLinuxCgroup
	}
	cgroupDir, cgroupFile, cgroupErr := prepareCgroup(protocol.Budget)
	if cgroupErr != nil && !linuxCgroupUnavailable(cgroupErr) {
		return fail(fmt.Errorf("prepare plugin cgroup: %w", cgroupErr))
	}
	probeNamespaces := s.probeNamespaces
	if probeNamespaces == nil {
		probeNamespaces = probeLinuxNamespaces
	}
	mappingUID := sandboxUID
	if mappingUID == 0 {
		mappingUID = os.Geteuid()
	}
	protocol.Namespaces = probeNamespaces(launcher, privateTemp, protocol.Budget.Network, mappingUID)
	if protocol.Namespaces {
		protocol.SandboxUID = mappingUID
		protocol.ParentNamespaces, err = captureLinuxNamespaceIDs(protocol.Budget.Network)
		if err != nil {
			return fail(err)
		}
		protocol.SandboxRoot, err = os.MkdirTemp("", ".nre-plugin-root-")
		if err != nil {
			return fail(fmt.Errorf("create plugin mount root: %w", err))
		}
		if sandboxUID != 0 {
			if err := os.Chown(protocol.SandboxRoot, sandboxUID, sandboxUID); err != nil {
				_ = os.Remove(protocol.SandboxRoot)
				return fail(fmt.Errorf("own plugin mount root: %w", err))
			}
		}
	} else if err := requireLinuxLandlock(sandboxUID); err != nil {
		return fail(err)
	}
	if cgroupFile == nil && sandboxUID == 0 {
		return fail(errors.New("plugin hard process limits require delegated cgroup v2 or an isolated uid"))
	}
	protocol.HardRlimits = cgroupFile == nil
	protocol.Environment = linuxChildEnvironmentForIsolation(protocol.Environment, protocol.EndpointFD, protocol.CredentialFD, protocol.TempFD, security.GuestEndpoint, protocol.Namespaces)
	protocol.Environment = setLinuxEnvironment(protocol.Environment, "GOMAXPROCS", strconv.Itoa(linuxGuestGOMAXPROCS(protocol.Budget)))
	// Leave room for stacks, mappings and the process wrapper below the hard RSS limit.
	protocol.Environment = setLinuxEnvironment(protocol.Environment, "GOMEMLIMIT", strconv.FormatInt(protocol.Budget.MemoryBytes*3/4, 10))

	protocolFile, err := createLinuxProtocolFile(protocol)
	if err != nil {
		return fail(err)
	}
	files = append(files, protocolFile)
	protocolFD := nextFD

	launcherPath := "/proc/self/fd/" + strconv.Itoa(protocol.LauncherFD)
	cmd.Path = launcherPath
	cmd.Args = []string{launcherPath, linuxLauncherChildArg, strconv.Itoa(protocolFD)}
	cmd.ExtraFiles = files
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "HOME=/nonexistent", "TMPDIR=/tmp", "GOMAXPROCS=1"}

	cmd.SysProcAttr = linuxSandboxSysProcAttrForUID(cgroupFile, protocol.Budget.Network, protocol.Namespaces, mappingUID)
	governor := newLinuxResourceGovernor(protocol.Budget)
	startCleanup := func() error {
		if cgroupFile != nil {
			return errors.Join(closeFiles(), cgroupFile.Close())
		}
		return closeFiles()
	}
	processCleanup := func() error {
		governorErr := governor.TerminateAndStop()
		artifactErr := os.Remove(artifactPath)
		if errors.Is(artifactErr, os.ErrNotExist) {
			artifactErr = nil
		}
		rootErr := error(nil)
		if protocol.SandboxRoot != "" {
			rootErr = os.Remove(protocol.SandboxRoot)
			if errors.Is(rootErr, os.ErrNotExist) {
				rootErr = nil
			}
		}
		tempErr := os.RemoveAll(privateTempPath)
		if cgroupDir == "" {
			return errors.Join(governorErr, artifactErr, rootErr, tempErr)
		}
		return errors.Join(governorErr, artifactErr, rootErr, tempErr, removeLinuxCgroup(cgroupDir))
	}
	afterStart := func(pid int) error {
		if err := governor.Start(pid); err != nil {
			return fmt.Errorf("start plugin resource governor: %w", err)
		}
		if cgroupDir == "" {
			return nil
		}
		body, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cgroup"))
		if err != nil {
			return fmt.Errorf("verify plugin cgroup membership: %w", err)
		}
		if !strings.Contains(string(body), filepath.Base(cgroupDir)) {
			return errors.New("plugin child did not enter its assigned cgroup")
		}
		return nil
	}
	return startCleanup, processCleanup, afterStart, nil
}

func runLinuxLauncherChild(protocolFD int, final bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if protocolFD < 4 {
		return errors.New("protocol descriptor is outside the inherited range")
	}
	protocolFile := os.NewFile(uintptr(protocolFD), "launcher-protocol")
	if protocolFile == nil {
		return errors.New("protocol descriptor is invalid")
	}
	defer protocolFile.Close()
	if err := verifySealedLinuxProtocol(protocolFD); err != nil {
		return err
	}
	decoder := json.NewDecoder(io.LimitReader(protocolFile, 1<<20))
	decoder.DisallowUnknownFields()
	var protocol linuxLaunchProtocol
	if err := decoder.Decode(&protocol); err != nil {
		return fmt.Errorf("decode launcher protocol: %w", err)
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return err
	}
	if protocol.Version != linuxLauncherVersion || protocol.ParentPID <= 0 || strings.TrimSpace(protocol.Generation) == "" || !validSHA256(protocol.ArtifactDigest) || !validSHA256(protocol.LauncherDigest) {
		return errors.New("launcher protocol identity is invalid")
	}
	if protocol.ArtifactFD != 3 || protocol.TempFD < 4 || protocol.LauncherFD < 4 || !distinctLinuxProtocolFDs(protocol, protocolFD) {
		return errors.New("launcher protocol descriptor binding is invalid")
	}
	// Own each inherited descriptor exactly once until exec. Re-wrapping
	// an fd with os.NewFile lets an earlier wrapper's cleanup close it
	// during mount setup, before the final namespace can inherit it.
	if protocol.LauncherFD != protocolFD-1 {
		return errors.New("launcher descriptor must precede the protocol")
	}
	inherited := make([]*os.File, 0, protocolFD-2)
	for fd := 3; fd < protocolFD; fd++ {
		inherited = append(inherited, os.NewFile(uintptr(fd), "plugin-launcher-inherited"))
	}
	inherited = append(inherited, protocolFile)
	defer runtime.KeepAlive(inherited)
	launcher := inherited[protocol.LauncherFD-3]
	launcherIdentity, err := linuxFileIdentity(launcher)
	if err != nil || launcherIdentity != protocol.Launcher || launcherIdentity.Mode&unix.S_IFMT != unix.S_IFREG {
		return errors.New("launcher image descriptor identity mismatch")
	}
	launcherDigest, err := digestOpenFile(launcher)
	if err != nil || launcherDigest != protocol.LauncherDigest {
		return errors.New("launcher image descriptor digest mismatch")
	}
	artifact := inherited[protocol.ArtifactFD-3]
	identity, err := linuxFileIdentity(artifact)
	if err != nil || identity != protocol.Artifact || identity.Mode&unix.S_IFMT != unix.S_IFREG || identity.Mode&0o222 != 0 {
		return errors.New("artifact descriptor identity mismatch")
	}
	digest, err := digestOpenFile(artifact)
	if err != nil || digest != protocol.ArtifactDigest {
		return errors.New("artifact descriptor digest mismatch")
	}
	if protocol.EndpointRequired {
		if err := verifyLinuxDirectoryFD(protocol.EndpointFD, protocol.Endpoint); err != nil {
			return fmt.Errorf("endpoint descriptor: %w", err)
		}
	}
	if protocol.CredentialFD != 0 {
		if err := verifyLinuxDirectoryFD(protocol.CredentialFD, protocol.Credential); err != nil {
			return fmt.Errorf("credential descriptor: %w", err)
		}
		cookieDigest, err := digestAt(protocol.CredentialFD, "cookie")
		if err != nil || cookieDigest != protocol.CookieDigest {
			return errors.New("credential cookie digest mismatch")
		}
		generationDigest, err := digestGenerationCookieAt(protocol.CredentialFD, protocol.Generation)
		if err != nil || generationDigest != protocol.GenerationCookieDigest {
			return errors.New("credential generation binding mismatch")
		}
	}
	if err := verifyLinuxDirectoryFD(protocol.TempFD, protocol.Temp); err != nil {
		return fmt.Errorf("temporary descriptor: %w", err)
	}
	for _, binding := range protocol.Directories {
		if err := verifyLinuxDirectoryFD(binding.FD, binding.Identity); err != nil {
			return fmt.Errorf("storage directory descriptor: %w", err)
		}
		if err := validateGuestDirectoryPath(binding.GuestPath); err != nil {
			return err
		}
	}
	if err := validateLinuxBudget(protocol.Budget); err != nil {
		return err
	}
	if protocol.Namespaces && !final {
		runtime.GOMAXPROCS(1)
	}
	if !final && os.Getppid() != protocol.ParentPID {
		return errors.New("launcher parent identity changed")
	}
	if err := unix.Prctl(unix.PR_SET_PDEATHSIG, uintptr(unix.SIGKILL), 0, 0, 0); err != nil {
		return fmt.Errorf("bind launcher child lifetime: %w", err)
	}
	if !final && os.Getppid() != protocol.ParentPID {
		return errors.New("launcher parent identity changed")
	}
	if err := applyLinuxRlimits(protocol.Budget, protocol.HardRlimits); err != nil {
		return err
	}
	execPath := "/proc/self/fd/3"
	if protocol.Namespaces {
		if !final {
			if err := prepareLinuxMinimalRoot(protocol, inherited); err != nil {
				return err
			}
			if _, err := protocolFile.Seek(0, 0); err != nil {
				return fmt.Errorf("rewind immutable launcher protocol for final stage: %w", err)
			}
			return runLinuxLauncherFinal(protocol, protocolFD, inherited)
		}
		if err := enterLinuxMinimalRoot(protocol); err != nil {
			return err
		}
		execPath = "/plugin/plugin"
	} else {
		if err := applyLinuxLandlock(protocol); err != nil {
			return err
		}
		if err := dropLinuxSandboxIdentity(protocol.SandboxUID); err != nil {
			return err
		}
	}
	if err := installLinuxSeccomp(protocol.Budget.Network, protocol.AllowProcessExec); err != nil {
		return err
	}
	if protocol.EndpointFD != 0 && !protocol.Namespaces {
		if err := unix.Fchdir(protocol.EndpointFD); err != nil {
			return fmt.Errorf("enter plugin runtime directory: %w", err)
		}
	}
	argv := append([]string{execPath}, protocol.Arguments...)
	if err := protocolFile.Close(); err != nil {
		return fmt.Errorf("close launcher protocol before plugin exec: %w", err)
	}
	return syscall.Exec(argv[0], argv, protocol.Environment)
}

func runLinuxLauncherFinal(protocol linuxLaunchProtocol, protocolFD int, inherited []*os.File) error {
	launcherPath := "/proc/self/fd/" + strconv.Itoa(protocol.LauncherFD)
	command := exec.Command(launcherPath, linuxLauncherFinalArg, strconv.Itoa(protocolFD))
	command.ExtraFiles = inherited
	command.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "HOME=/nonexistent", "TMPDIR=/tmp", "GOMAXPROCS=1"}
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	hostUID, err := linuxFinalNamespaceHostUID(protocol)
	if err != nil {
		return err
	}
	command.SysProcAttr = linuxFinalUserNamespaceSysProcAttr(hostUID, protocol.Budget.Network)
	if err := command.Run(); err != nil {
		return fmt.Errorf("run plugin final namespace stage: %w", err)
	}
	return nil
}

func openLinuxLauncher() (*os.File, error) {
	return os.Open("/proc/self/exe")
}

func distinctLinuxFDs(values ...int) bool {
	seen := make(map[int]struct{}, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, exists := seen[value]; exists {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func distinctLinuxProtocolFDs(protocol linuxLaunchProtocol, protocolFD int) bool {
	values := []int{protocol.ArtifactFD, protocol.EndpointFD, protocol.CredentialFD, protocol.TempFD, protocol.LauncherFD, protocolFD}
	for _, binding := range protocol.Directories {
		values = append(values, binding.FD)
	}
	return distinctLinuxFDs(values...)
}

func validateDirectoryBinding(binding DirectoryBinding) error {
	if err := validateGuestDirectoryPath(binding.GuestPath); err != nil {
		return err
	}
	host := filepath.Clean(strings.TrimSpace(binding.HostPath))
	if !filepath.IsAbs(host) || host == string(filepath.Separator) || host != filepath.Clean(binding.GuestPath) {
		return errors.New("plugin storage binding must use the same non-root absolute Host and guest path")
	}
	return nil
}

func validateGuestDirectoryPath(value string) error {
	value = strings.TrimSpace(value)
	if value == "" || !filepath.IsAbs(value) || filepath.Clean(value) != value || value == string(filepath.Separator) || strings.ContainsRune(value, '\x00') {
		return errors.New("plugin storage guest path must be a canonical non-root absolute path")
	}
	for _, protected := range []string{"/dev", "/proc", "/sys", "/run/nre-plugin", "/run/nre-plugin-credentials", "/plugin"} {
		if value == protected || strings.HasPrefix(value, protected+"/") {
			return errors.New("plugin storage guest path overlaps a protected sandbox path")
		}
	}
	return nil
}

func openLinuxDirectoryBinding(binding DirectoryBinding, sandboxUID int) (*os.File, linuxFDIdentity, error) {
	if err := validateDirectoryBinding(binding); err != nil {
		return nil, linuxFDIdentity{}, err
	}
	path := filepath.Clean(binding.HostPath)
	_, statErr := os.Lstat(path)
	created := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !created {
		return nil, linuxFDIdentity{}, fmt.Errorf("inspect plugin storage directory: %w", statErr)
	}
	if created {
		if binding.ReadOnly {
			return nil, linuxFDIdentity{}, errors.New("read-only plugin storage directory does not exist")
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nil, linuxFDIdentity{}, fmt.Errorf("create plugin storage directory: %w", err)
		}
		if sandboxUID != 0 {
			if err := os.Chown(path, sandboxUID, sandboxUID); err != nil {
				return nil, linuxFDIdentity{}, fmt.Errorf("own plugin storage directory: %w", err)
			}
		}
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || filepath.Clean(resolved) != path {
		return nil, linuxFDIdentity{}, errors.New("plugin storage directory must not contain symbolic links")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil, linuxFDIdentity{}, errors.New("plugin storage binding is not a directory")
	}
	if !binding.ReadOnly && sandboxUID != 0 {
		stat, ok := info.Sys().(*syscall.Stat_t)
		writable := ok && int(stat.Uid) == sandboxUID && info.Mode().Perm()&0o200 != 0 || info.Mode().Perm()&0o002 != 0
		if !writable {
			return nil, linuxFDIdentity{}, errors.New("plugin storage directory is not writable by the stable plugin identity")
		}
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, linuxFDIdentity{}, fmt.Errorf("open plugin storage directory: %w", err)
	}
	file := os.NewFile(uintptr(fd), "plugin-storage-directory")
	identity, err := linuxFileIdentity(file)
	if err != nil || identity.Mode&unix.S_IFMT != unix.S_IFDIR {
		_ = file.Close()
		return nil, linuxFDIdentity{}, errors.New("plugin storage descriptor is not a directory")
	}
	return file, identity, nil
}

func setLinuxEnvironment(environment []string, key, value string) []string {
	prefix := key + "="
	for index, entry := range environment {
		if strings.HasPrefix(entry, prefix) {
			environment[index] = prefix + value
			return environment
		}
	}
	return append(environment, prefix+value)
}

func createLinuxProtocolFile(protocol linuxLaunchProtocol) (*os.File, error) {
	fd, err := unix.MemfdCreate("nre-plugin-launch", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, fmt.Errorf("create immutable plugin launch protocol: %w", err)
	}
	file := os.NewFile(uintptr(fd), "nre-plugin-launch")
	failed := true
	defer func() {
		if failed {
			_ = file.Close()
		}
	}()
	if err := json.NewEncoder(file).Encode(protocol); err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	seals := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(file.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		return nil, fmt.Errorf("seal immutable plugin launch protocol: %w", err)
	}
	failed = false
	return file, nil
}

func createLinuxArtifactImage(source *os.File) (*os.File, string, error) {
	file, err := os.CreateTemp("", ".nre-plugin-artifact-")
	if err != nil {
		return nil, "", fmt.Errorf("create private plugin artifact image: %w", err)
	}
	failed := true
	defer func() {
		if failed {
			_ = file.Close()
			_ = os.Remove(file.Name())
		}
	}()
	if _, err := source.Seek(0, 0); err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(file, source); err != nil {
		return nil, "", err
	}
	if err := file.Chmod(0o555); err != nil {
		return nil, "", err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return nil, "", err
	}
	artifact, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	failed = false
	return artifact, path, nil
}

func verifySealedLinuxProtocol(fd int) error {
	seals, err := unix.FcntlInt(uintptr(fd), unix.F_GET_SEALS, 0)
	if err != nil {
		return fmt.Errorf("inspect immutable plugin launch protocol: %w", err)
	}
	required := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if seals&required != required {
		return errors.New("plugin launch protocol is not immutable")
	}
	return nil
}

func linuxChildEnvironment(environment []string, endpointFD, credentialFD int, guestEndpoint string) []string {
	values := make(map[string]string, len(environment))
	for _, entry := range environment {
		if key, value, ok := strings.Cut(entry, "="); ok {
			values[key] = value
		}
	}
	if endpointFD != 0 && guestEndpoint != "" {
		endpointRoot := "/proc/self/fd/" + strconv.Itoa(endpointFD)
		values["NRE_PLUGIN_ENDPOINT"] = "unix:" + endpointRoot + "/" + filepath.Base(guestEndpoint)
		if endpoint := strings.TrimSpace(values["NRE_PLUGIN_HOST_ENDPOINT"]); endpoint != "" {
			if _, address, ok := strings.Cut(endpoint, ":"); ok {
				values["NRE_PLUGIN_HOST_ENDPOINT"] = "unix:" + endpointRoot + "/" + filepath.Base(address)
			}
		}
		if uiEndpoint := strings.TrimSpace(values["NRE_PLUGIN_UI_ENDPOINT"]); uiEndpoint != "" {
			if network, address, ok := strings.Cut(uiEndpoint, ":"); ok && network == "unix" {
				values["NRE_PLUGIN_UI_ENDPOINT"] = "unix:" + endpointRoot + "/" + filepath.Base(address)
			}
		}
	}
	if credentialFD != 0 {
		root := "/proc/self/fd/" + strconv.Itoa(credentialFD)
		values["NRE_PLUGIN_COOKIE_FILE"] = root + "/cookie"
		values["NRE_PLUGIN_TLS_CA_FILE"] = root + "/ca.crt"
		values["NRE_PLUGIN_TLS_CERT_FILE"] = root + "/server.crt"
		values["NRE_PLUGIN_TLS_KEY_FILE"] = root + "/server.key"
	}
	if cli := strings.TrimSpace(values["NRE_PLUGIN_DOCKER_CLI"]); filepath.IsAbs(cli) {
		values["PATH"] = filepath.Dir(cli) + ":/usr/bin:/bin"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slicesSort(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+values[key])
	}
	return result
}

func slicesSort(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("launcher protocol has trailing data")
	}
	return nil
}

func validSHA256(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && value == strings.ToLower(value)
}

func linuxFileIdentity(file *os.File) (linuxFDIdentity, error) {
	defer runtime.KeepAlive(file)
	return linuxDescriptorIdentity(int(file.Fd()))
}

func linuxDescriptorIdentity(fd int) (linuxFDIdentity, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return linuxFDIdentity{}, err
	}
	return linuxFDIdentity{Device: uint64(stat.Dev), Inode: stat.Ino, Mode: stat.Mode, Size: stat.Size}, nil
}

func verifyLinuxDirectoryFD(fd int, expected linuxFDIdentity) error {
	if fd < 3 {
		return errors.New("descriptor is outside the inherited range")
	}
	actual, err := linuxDescriptorIdentity(fd)
	if err != nil || actual != expected || actual.Mode&unix.S_IFMT != unix.S_IFDIR {
		return errors.New("descriptor identity mismatch")
	}
	return nil
}

func digestOpenFile(file *os.File) (string, error) {
	if _, err := file.Seek(0, 0); err != nil {
		return "", err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func digestAt(directoryFD int, name string) (string, error) {
	fd, err := unix.Openat(directoryFD, name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	return digestOpenFile(file)
}

func digestGenerationCookieAt(directoryFD int, generation string) (string, error) {
	fd, err := unix.Openat(directoryFD, "cookie", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	file := os.NewFile(uintptr(fd), "cookie")
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write([]byte(generation))
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func validateLinuxBudget(budget Budget) error {
	if budget.CPUMillis <= 0 || budget.CPUMillis > 1000 || budget.MemoryBytes <= 0 || budget.Processes <= 0 || budget.Files <= 0 {
		return errors.New("launcher resource profile is invalid")
	}
	return nil
}

func linuxGuestGOMAXPROCS(budget Budget) int {
	return int((budget.CPUMillis + 999) / 1000)
}

func linuxProcessTreeLimit(budget Budget) int {
	return budget.Processes + linuxLauncherTasks
}

func applyLinuxRlimits(budget Budget, hardResources bool) error {
	limits := []struct {
		resource int
		value    uint64
	}{
		{unix.RLIMIT_NOFILE, uint64(budget.Files)},
		{unix.RLIMIT_CORE, 0},
		{unix.RLIMIT_NPROC, uint64(budget.Processes)},
	}
	if hardResources {
		limits = append(limits,
			struct {
				resource int
				value    uint64
			}{unix.RLIMIT_DATA, uint64(budget.MemoryBytes)},
		)
	}
	for _, limit := range limits {
		if err := unix.Setrlimit(limit.resource, &unix.Rlimit{Cur: limit.value, Max: limit.value}); err != nil {
			return fmt.Errorf("apply plugin rlimit %d: %w", limit.resource, err)
		}
	}
	return nil
}

func applyLinuxNamespaces(network, required bool) error {
	if !required {
		return nil
	}
	namespaces := []string{"user", "mnt", "ipc", "uts", "cgroup"}
	if !network {
		namespaces = append(namespaces, "net")
	}
	for _, namespace := range namespaces {
		child, err := os.Readlink("/proc/self/ns/" + namespace)
		if err != nil {
			return fmt.Errorf("read plugin %s namespace: %w", namespace, err)
		}
		parent, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(os.Getppid()), "ns", namespace))
		if err != nil {
			return fmt.Errorf("read plugin parent %s namespace: %w", namespace, err)
		}
		if child == parent {
			return fmt.Errorf("plugin %s namespace was not isolated", namespace)
		}
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make plugin mount namespace private: %w", err)
	}
	return nil
}

func installLinuxSeccomp(network, allowProcessExec bool) error {
	filters := linuxSeccompFilters(network, allowProcessExec)
	program := unix.SockFprog{Len: uint16(len(filters)), Filter: &filters[0]}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("enable plugin no-new-privileges: %w", err)
	}
	if err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program)), 0, 0); err != nil {
		return fmt.Errorf("install plugin seccomp filter: %w", err)
	}
	return nil
}

func linuxSeccompFilters(network, allowProcessExec bool) []unix.SockFilter {
	// RPC guests are single-OS-process binaries. CLONE_THREAD remains available to the Go runtime.
	denied := []uint32{}
	if !allowProcessExec {
		denied = append(denied, linuxSeccompProcessCreationSyscalls...)
	}
	denied = append(denied, unix.SYS_MOUNT, unix.SYS_UMOUNT2, unix.SYS_OPEN_TREE, unix.SYS_MOVE_MOUNT, unix.SYS_FSOPEN, unix.SYS_FSCONFIG, unix.SYS_FSMOUNT, unix.SYS_FSPICK, unix.SYS_MOUNT_SETATTR, unix.SYS_PTRACE, unix.SYS_BPF, unix.SYS_KEXEC_LOAD, unix.SYS_OPEN_BY_HANDLE_AT, unix.SYS_INIT_MODULE, unix.SYS_FINIT_MODULE, unix.SYS_DELETE_MODULE, unix.SYS_REBOOT, unix.SYS_SWAPON, unix.SYS_SWAPOFF, unix.SYS_SETSID, unix.SYS_SETPGID, unix.SYS_UNSHARE, unix.SYS_SETNS, unix.SYS_KILL, unix.SYS_PIDFD_SEND_SIGNAL, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV, unix.SYS_KCMP, unix.SYS_SETUID, unix.SYS_SETGID, unix.SYS_SETRESUID, unix.SYS_SETRESGID)
	if !network {
		denied = append(denied, unix.SYS_IO_URING_SETUP, unix.SYS_IO_URING_ENTER, unix.SYS_IO_URING_REGISTER)
	}
	deny := uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.EPERM)
	filters := []unix.SockFilter{
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 4},
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 1, K: linuxSeccompAuditArch},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_KILL_PROCESS},
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0},
	}
	if linuxSeccompX32Bit != 0 {
		filters = append(filters,
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K, Jf: 1, K: linuxSeccompX32Bit},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: deny},
		)
	}
	for _, number := range denied {
		filters = append(filters,
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 0, Jf: 1, K: number},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: deny},
		)
	}
	if !allowProcessExec {
		filters = append(filters,
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 0, Jf: 4, K: unix.SYS_CLONE},
			unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 16},
			unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K, Jt: 1, Jf: 0, K: unix.CLONE_THREAD},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: deny},
			unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
			unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0},
		)
	}
	if !network {
		for _, syscallNumber := range []uint32{unix.SYS_SOCKET, unix.SYS_SOCKETPAIR} {
			filters = append(filters,
				unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 0, Jf: 4, K: syscallNumber},
				unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 16},
				unix.SockFilter{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 1, Jf: 0, K: unix.AF_UNIX},
				unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: deny},
				unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
				unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0},
			)
		}
	}
	filters = append(filters, unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW})
	return filters
}

type linuxResourceGovernor struct {
	budget Budget
	mu     sync.Mutex
	pid    int
	stop   chan struct{}
	done   chan struct{}
}

type linuxResourceSample struct {
	processes int
	rssBytes  int64
	totalCPU  uint64
	members   map[linuxProcessIdentity]uint64
}

type linuxProcessIdentity struct {
	pid       int
	startTime uint64
}

func newLinuxResourceGovernor(budget Budget) *linuxResourceGovernor {
	return &linuxResourceGovernor{budget: budget, stop: make(chan struct{}), done: make(chan struct{})}
}

func (g *linuxResourceGovernor) Start(pid int) error {
	initial, err := sampleLinuxProcessGroup(pid)
	if err != nil {
		return fmt.Errorf("sample plugin process group: %w", err)
	}
	if initial.processes == 0 {
		return errors.New("plugin process group is not observable")
	}
	if initial.processes > linuxProcessTreeLimit(g.budget) || initial.rssBytes > g.budget.MemoryBytes {
		_ = unix.Kill(-pid, unix.SIGKILL)
		return errors.New("plugin process group exceeds its resource budget at startup")
	}
	g.mu.Lock()
	if g.pid != 0 {
		g.mu.Unlock()
		return errors.New("plugin resource governor is already active")
	}
	g.pid = pid
	g.mu.Unlock()
	go g.run(pid, initial)
	return nil
}

func (g *linuxResourceGovernor) Stop() {
	g.mu.Lock()
	pid := g.pid
	if pid == 0 {
		g.mu.Unlock()
		return
	}
	select {
	case <-g.stop:
	default:
		close(g.stop)
	}
	g.mu.Unlock()
	_ = unix.Kill(-pid, unix.SIGCONT)
	<-g.done
}

func (g *linuxResourceGovernor) TerminateAndStop() error {
	g.mu.Lock()
	pid := g.pid
	g.mu.Unlock()
	if pid == 0 {
		return nil
	}
	if err := unix.Kill(-pid, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) {
		g.Stop()
		return fmt.Errorf("kill plugin process group: %w", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var remaining int
	for {
		sample, err := sampleLinuxProcessGroup(pid)
		if err == nil {
			remaining = sample.processes
			if remaining == 0 {
				break
			}
		}
		if time.Now().After(deadline) {
			g.Stop()
			return fmt.Errorf("plugin process group still has %d tasks after termination", remaining)
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.Stop()
	return nil
}

func (g *linuxResourceGovernor) run(pid int, previous linuxResourceSample) {
	defer close(g.done)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-g.stop:
			return
		case <-ticker.C:
		}
		current, err := sampleLinuxProcessGroup(pid)
		if err != nil || current.processes == 0 {
			_ = unix.Kill(-pid, unix.SIGKILL)
			return
		}
		if current.processes > linuxProcessTreeLimit(g.budget) || current.rssBytes > g.budget.MemoryBytes {
			_ = unix.Kill(-pid, unix.SIGKILL)
			return
		}
		cpuDelta := linuxProcessCPUDelta(previous.members, current.members)
		var totalDelta uint64
		if current.totalCPU >= previous.totalCPU {
			totalDelta = current.totalCPU - previous.totalCPU
		}
		stopFor := linuxCPUThrottleDuration(cpuDelta, totalDelta, g.budget.CPUMillis)
		if stopFor > 0 {
			if stopFor > 0 && unix.Kill(-pid, unix.SIGSTOP) == nil {
				timer := time.NewTimer(stopFor)
				select {
				case <-g.stop:
					timer.Stop()
					_ = unix.Kill(-pid, unix.SIGCONT)
					return
				case <-timer.C:
					_ = unix.Kill(-pid, unix.SIGCONT)
				}
			}
		}
		previous = current
	}
}

func linuxCPUThrottleDuration(cpuDelta, totalDelta uint64, cpuMillis int64) time.Duration {
	if totalDelta == 0 || cpuDelta == 0 {
		return 0
	}
	allowed := totalDelta * uint64(cpuMillis) / uint64(1000*runtime.NumCPU())
	if cpuDelta <= allowed {
		return 0
	}
	stopFor := time.Duration((cpuDelta - allowed) * uint64(100*time.Millisecond) / cpuDelta)
	if stopFor > 90*time.Millisecond {
		return 90 * time.Millisecond
	}
	return stopFor
}

func sampleLinuxProcessGroup(group int) (linuxResourceSample, error) {
	totalCPU, err := readLinuxTotalCPU()
	if err != nil {
		return linuxResourceSample{}, err
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return linuxResourceSample{}, err
	}
	sample := linuxResourceSample{totalCPU: totalCPU, members: make(map[linuxProcessIdentity]uint64)}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		body, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
		if err != nil {
			continue
		}
		end := strings.LastIndexByte(string(body), ')')
		if end < 0 {
			continue
		}
		fields := strings.Fields(string(body[end+1:]))
		if len(fields) <= 21 {
			continue
		}
		if fields[0] == "Z" {
			continue
		}
		processGroup, err := strconv.Atoi(fields[2])
		if err != nil || processGroup != group {
			continue
		}
		userTicks, userErr := strconv.ParseUint(fields[11], 10, 64)
		systemTicks, systemErr := strconv.ParseUint(fields[12], 10, 64)
		startTime, startErr := strconv.ParseUint(fields[19], 10, 64)
		rssPages, rssErr := strconv.ParseInt(fields[21], 10, 64)
		if userErr != nil || systemErr != nil || startErr != nil || rssErr != nil {
			continue
		}
		tasks, taskErr := os.ReadDir(filepath.Join("/proc", strconv.Itoa(pid), "task"))
		if taskErr != nil || len(tasks) == 0 {
			sample.processes++
		} else {
			sample.processes += len(tasks)
		}
		sample.members[linuxProcessIdentity{pid: pid, startTime: startTime}] = userTicks + systemTicks
		sample.rssBytes += rssPages * int64(os.Getpagesize())
	}
	return sample, nil
}

func linuxProcessCPUDelta(previous, current map[linuxProcessIdentity]uint64) uint64 {
	var delta uint64
	for identity, ticks := range current {
		prior, exists := previous[identity]
		if !exists {
			delta += ticks
			continue
		}
		if ticks >= prior {
			delta += ticks - prior
		}
	}
	return delta
}

func readLinuxTotalCPU() (uint64, error) {
	body, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, err
	}
	line, _, _ := strings.Cut(string(body), "\n")
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[0] != "cpu" {
		return 0, errors.New("Linux aggregate CPU statistics are unavailable")
	}
	var total uint64
	for _, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, err
		}
		total += value
	}
	return total, nil
}

func removeLinuxCgroup(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, "cgroup.kill"), []byte("1"), 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("kill plugin cgroup: %w", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := os.Remove(dir)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if (!errors.Is(err, syscall.EBUSY) && !errors.Is(err, syscall.ENOTEMPTY)) || time.Now().After(deadline) {
			return fmt.Errorf("remove plugin cgroup: %w", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func linuxSandboxSysProcAttr(cgroup *os.File, network, namespaces bool) *syscall.SysProcAttr {
	return linuxSandboxSysProcAttrForUID(cgroup, network, namespaces, os.Geteuid())
}

func linuxCgroupUnavailable(err error) bool {
	return errors.Is(err, errLinuxCgroupUnavailable) || errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.ENODEV)
}

func prepareLinuxCgroup(budget Budget) (string, *os.File, error) {
	root, err := currentLinuxCgroupRoot("nre-plugins")
	if err != nil {
		return "", nil, err
	}
	return prepareLinuxCgroupAt(root, budget)
}

func currentLinuxCgroupRoot(child string) (string, error) {
	body, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", fmt.Errorf("read current plugin host cgroup: %w", err)
	}
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "0::") {
			continue
		}
		relative := strings.TrimPrefix(filepath.Clean(strings.TrimPrefix(line, "0::")), string(filepath.Separator))
		if relative == "." {
			relative = ""
		}
		return filepath.Join(linuxCgroupRoot, relative, child), nil
	}
	return "", errors.New("unified cgroup v2 membership is unavailable")
}

func prepareLinuxCgroupAt(root string, budget Budget) (string, *os.File, error) {
	if err := os.Mkdir(root, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", nil, err
	}
	if err := enableLinuxCgroupControllers(root); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, "instance-")
	if err != nil {
		return "", nil, err
	}
	failed := true
	defer func() {
		if failed {
			_ = os.Remove(dir)
		}
	}()
	values := map[string]string{"memory.max": strconv.FormatInt(budget.MemoryBytes, 10), "memory.swap.max": "0", "pids.max": strconv.Itoa(linuxProcessTreeLimit(budget)), "cpu.max": fmt.Sprintf("%d 100000", budget.CPUMillis*100)}
	for name, value := range values {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
			return "", nil, err
		}
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, err
	}
	failed = false
	return dir, os.NewFile(uintptr(fd), dir), nil
}

func enableLinuxCgroupControllers(root string) error {
	controllers, err := os.ReadFile(filepath.Join(root, "cgroup.controllers"))
	if err != nil {
		return fmt.Errorf("read plugin cgroup controllers: %w", err)
	}
	available := make(map[string]struct{})
	for _, controller := range strings.Fields(string(controllers)) {
		available[controller] = struct{}{}
	}
	for _, required := range []string{"cpu", "memory", "pids"} {
		if _, ok := available[required]; !ok {
			return fmt.Errorf("%w: %s", errLinuxCgroupUnavailable, required)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "cgroup.subtree_control"), []byte("+cpu +memory +pids"), 0o600); err != nil {
		return fmt.Errorf("enable plugin cgroup controllers: %w", err)
	}
	return nil
}
