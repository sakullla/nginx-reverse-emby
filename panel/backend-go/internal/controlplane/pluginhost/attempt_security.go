package pluginhost

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	controlGuestEndpointDirectory   = "/run/nre-plugin"
	controlGuestCredentialDirectory = "/run/nre-plugin-credentials"
)

type controlAttemptSecurity struct {
	endpoint            Endpoint
	uiEndpoint          Endpoint
	hostEndpoint        Endpoint
	endpointDirectory   string
	credentialDirectory string
	guestEndpoint       string
	environment         []string
	sandboxUID          int
	cleanup             func() error
}

type controlAttemptSecurityOps struct {
	writeTLS      func(string) (*tls.Config, []string, error)
	cleanup       func(string, string) error
	transportMode pkicrypto.TransportMode
}

func provisionControlAttemptSecurity(runtimeDirectory string, endpoint Endpoint) (controlAttemptSecurity, error) {
	return provisionControlAttemptSecurityWithOps(runtimeDirectory, endpoint, controlAttemptSecurityOps{})
}

func provisionControlAttemptSecurityWithOps(runtimeDirectory string, endpoint Endpoint, ops controlAttemptSecurityOps) (controlAttemptSecurity, error) {
	runtimeDirectory, err := filepath.Abs(runtimeDirectory)
	if err != nil || strings.TrimSpace(runtimeDirectory) == "" {
		return controlAttemptSecurity{}, errors.New("control-plane plugin attempt requires a managed runtime directory")
	}
	root, err := os.MkdirTemp(runtimeDirectory, ".p-")
	if err != nil {
		return controlAttemptSecurity{}, err
	}
	cleanup := ops.cleanup
	if cleanup == nil {
		cleanup = cleanupControlAttemptDirectory
	}
	sandboxUID, releaseSandboxUID, err := allocateAttemptSandboxUID()
	if err != nil {
		_ = cleanup(runtimeDirectory, root)
		return controlAttemptSecurity{}, err
	}
	var endpointHandle *os.File
	var cleanupMu sync.Mutex
	security := controlAttemptSecurity{endpoint: endpoint, cleanup: func() error {
		cleanupMu.Lock()
		defer cleanupMu.Unlock()
		var closeErr error
		if endpointHandle != nil {
			closeErr = endpointHandle.Close()
			endpointHandle = nil
		}
		cleanupErr := cleanup(runtimeDirectory, root)
		if cleanupErr == nil {
			releaseSandboxUID()
		}
		return errors.Join(closeErr, cleanupErr)
	}}
	security.sandboxUID = sandboxUID
	if err := os.Chmod(root, 0o700); err != nil {
		return security, err
	}
	endpointDirectory := filepath.Join(root, "e")
	credentialDirectory := filepath.Join(root, "c")
	security.endpointDirectory = endpointDirectory
	security.credentialDirectory = credentialDirectory
	if err := os.Mkdir(endpointDirectory, 0o700); err != nil {
		return security, err
	}
	if err := os.Mkdir(credentialDirectory, 0o700); err != nil {
		return security, err
	}
	cookieBytes := make([]byte, 32)
	if _, err := rand.Read(cookieBytes); err != nil {
		return security, err
	}
	endpoint.Cookie = hex.EncodeToString(cookieBytes)
	cookieFile := filepath.Join(credentialDirectory, "cookie")
	if err := os.WriteFile(cookieFile, []byte(endpoint.Cookie), 0o600); err != nil {
		return security, err
	}
	environment := []string{"NRE_PLUGIN_COOKIE_FILE=" + cookieFile}
	guestEndpoint := ""
	if strings.EqualFold(endpoint.Network, "unix") {
		socketName := "r-" + endpoint.Cookie[:16] + ".sock"
		uiSocketName := "u-" + endpoint.Cookie[:16] + ".sock"
		hostSocketName := "h-" + endpoint.Cookie[:16] + ".sock"
		endpoint.Address = filepath.Join(endpointDirectory, socketName)
		security.uiEndpoint = Endpoint{Network: "unix", Address: filepath.Join(endpointDirectory, uiSocketName), Cookie: endpoint.Cookie}
		security.hostEndpoint = Endpoint{Network: "unix", Address: filepath.Join(endpointDirectory, hostSocketName), Cookie: endpoint.Cookie}
		if runtime.GOOS == "linux" {
			endpointHandle, err = os.Open(endpointDirectory)
			if err != nil {
				return security, err
			}
			endpoint.Address = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), socketName)
			security.uiEndpoint.Address = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), uiSocketName)
			security.hostEndpoint.Address = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), hostSocketName)
		} else if runtime.GOOS != "windows" && len(endpoint.Address) >= 104 {
			return security, errors.New("control-plane plugin managed unix endpoint path is too long")
		}
		guestEndpoint = controlGuestEndpointDirectory + "/" + socketName
		environment = append(environment, "NRE_PLUGIN_ENDPOINT=unix:"+endpoint.Address)
		environment = append(environment, pluginsdk.EnvPluginUIEndpoint+"=unix:"+security.uiEndpoint.Address)
		environment = append(environment, pluginsdk.EnvPluginHostEndpoint+"=unix:"+security.hostEndpoint.Address)
	} else {
		environment = append(environment, "NRE_PLUGIN_ENDPOINT="+endpoint.Network+":"+endpoint.Address)
	}
	if strings.EqualFold(endpoint.Network, "tcp") {
		writeTLS := ops.writeTLS
		if writeTLS == nil {
			writeTLS = func(directory string) (*tls.Config, []string, error) {
				return pkicrypto.WritePluginAttemptTLS(directory, ops.transportMode)
			}
		}
		clientTLS, tlsEnvironment, err := writeTLS(credentialDirectory)
		if err != nil {
			security.endpoint = endpoint
			security.guestEndpoint = guestEndpoint
			security.environment = environment
			return security, err
		}
		endpoint.TLSConfig = clientTLS
		endpoint.transportMode = ops.transportMode
		environment = append(environment, tlsEnvironment...)
	}
	security.endpoint = endpoint
	security.guestEndpoint = guestEndpoint
	security.environment = environment
	if err := ownAttemptSandboxPaths(root, sandboxUID); err != nil {
		return security, err
	}
	return security, nil
}

func cleanupControlAttemptDirectory(runtimeDirectory, root string) error {
	runtimeDirectory, err := filepath.Abs(runtimeDirectory)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(runtimeDirectory, root)
	if err != nil || filepath.Dir(relative) != "." || !strings.HasPrefix(filepath.Base(relative), ".p-") {
		return errors.New("refusing to clean control-plane RPC attempt outside managed runtime directory")
	}
	return os.RemoveAll(root)
}
