package rpc

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

const (
	guestEndpointDirectory   = "/run/nre-plugin"
	guestCredentialDirectory = "/run/nre-plugin-credentials"
)

type attemptSecurity struct {
	dial                DialConfig
	endpointDirectory   string
	endpointRoot        string
	credentialDirectory string
	guestEndpoint       string
	environment         []string
	sandboxUID          int
	providers           map[string]httpBackendProviderSecurity
	cleanup             func() error
}

type attemptSecurityOps struct {
	writeTLS      func(string) (*tls.Config, []string, error)
	cleanup       func(string, string) error
	transportMode pkicrypto.TransportMode
}

func provisionAttemptSecurity(runtimeDirectory string, dial DialConfig) (attemptSecurity, error) {
	return provisionAttemptSecurityForIdentity(runtimeDirectory, dial, "")
}

func provisionAttemptSecurityWithOps(runtimeDirectory string, dial DialConfig, ops attemptSecurityOps) (attemptSecurity, error) {
	return provisionAttemptSecurityForIdentityWithOps(runtimeDirectory, dial, "", ops)
}

func provisionAttemptSecurityForIdentity(runtimeDirectory string, dial DialConfig, identity string) (attemptSecurity, error) {
	return provisionAttemptSecurityForIdentityWithOps(runtimeDirectory, dial, identity, attemptSecurityOps{})
}

func provisionAttemptSecurityForIdentityWithOps(runtimeDirectory string, dial DialConfig, identity string, ops attemptSecurityOps) (attemptSecurity, error) {
	runtimeDirectory, err := filepath.Abs(runtimeDirectory)
	if err != nil || strings.TrimSpace(runtimeDirectory) == "" {
		return attemptSecurity{}, errors.New("RPC plugin attempt requires a managed runtime directory")
	}
	root, err := os.MkdirTemp(runtimeDirectory, ".p-")
	if err != nil {
		return attemptSecurity{}, err
	}
	cleanup := ops.cleanup
	if cleanup == nil {
		cleanup = cleanupAttemptDirectory
	}
	sandboxUID, releaseSandboxUID, err := allocateAttemptSandboxUID(identity)
	if err != nil {
		_ = cleanup(runtimeDirectory, root)
		return attemptSecurity{}, err
	}
	var endpointHandle *os.File
	var cleanupMu sync.Mutex
	security := attemptSecurity{dial: dial, cleanup: func() error {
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
	cookie := hex.EncodeToString(cookieBytes)
	cookieFile := filepath.Join(credentialDirectory, "cookie")
	if err := os.WriteFile(cookieFile, []byte(cookie), 0o600); err != nil {
		return security, err
	}
	dial.Cookie = cookie
	environment := []string{"NRE_PLUGIN_COOKIE_FILE=" + cookieFile}
	guestEndpoint := ""
	if strings.EqualFold(dial.Network, "unix") {
		socketName := "r-" + cookie[:16] + ".sock"
		dial.Address = filepath.Join(endpointDirectory, socketName)
		if runtime.GOOS == "linux" {
			endpointHandle, err = os.Open(endpointDirectory)
			if err != nil {
				return security, err
			}
			dial.Address = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), socketName)
			security.endpointRoot = fmt.Sprintf("/proc/self/fd/%d", endpointHandle.Fd())
		} else if runtime.GOOS != "windows" && len(dial.Address) >= 104 {
			return security, errors.New("RPC plugin managed unix endpoint path is too long")
		}
		dial.RuntimeRoot = endpointDirectory
		guestEndpoint = guestEndpointDirectory + "/" + socketName
		environment = append(environment, "NRE_PLUGIN_ENDPOINT=unix:"+dial.Address)
		if dial.UIRoute {
			if endpointHandle == nil {
				endpointHandle, err = os.Open(endpointDirectory)
				if err != nil {
					return security, err
				}
				dial.Address = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), socketName)
			}
			if security.endpointRoot == "" && runtime.GOOS == "linux" {
				security.endpointRoot = fmt.Sprintf("/proc/self/fd/%d", endpointHandle.Fd())
			}
			uiSocketName := "u-" + cookie[:16] + ".sock"
			uiAddress := filepath.Join(endpointDirectory, uiSocketName)
			if runtime.GOOS == "linux" {
				uiAddress = fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), uiSocketName)
			}
			environment = append(environment, pluginsdk.EnvPluginUIEndpoint+"=unix:"+uiAddress)
		}
	} else {
		environment = append(environment, "NRE_PLUGIN_ENDPOINT="+dial.Network+":"+dial.Address)
	}
	if len(dial.HTTPBackendProviders) > 0 {
		if runtime.GOOS != "linux" {
			return security, errors.New("HTTP backend provider private Unix endpoints are unavailable on this platform")
		}
		if endpointHandle == nil {
			endpointHandle, err = os.Open(endpointDirectory)
			if err != nil {
				return security, err
			}
		}
		if security.endpointRoot == "" && runtime.GOOS == "linux" {
			security.endpointRoot = fmt.Sprintf("/proc/self/fd/%d", endpointHandle.Fd())
		}
		providerConfig := pluginsdk.HTTPBackendProviderEndpointConfig{Version: pluginsdk.HTTPBackendProviderEndpointConfigVersion}
		security.providers = make(map[string]httpBackendProviderSecurity, len(dial.HTTPBackendProviders))
		for index, identity := range dial.HTTPBackendProviders {
			credentialBytes := make([]byte, 32)
			if _, err := rand.Read(credentialBytes); err != nil {
				return security, err
			}
			credential := hex.EncodeToString(credentialBytes)
			socketName := fmt.Sprintf("h-%02d-%s.sock", index, credential[:12])
			hostEndpoint := fmt.Sprintf("/proc/self/fd/%d/%s", endpointHandle.Fd(), socketName)
			providerConfig.Providers = append(providerConfig.Providers, pluginsdk.HTTPBackendProviderEndpoint{
				InstanceID: identity.InstanceID, ProviderID: identity.ProviderID, Generation: identity.Generation,
				Endpoint: socketName, Credential: credential,
			})
			security.providers[identity.ProviderID] = httpBackendProviderSecurity{
				identity: identity, endpoint: hostEndpoint, credential: credential,
			}
		}
		payload, err := json.Marshal(providerConfig)
		if err != nil {
			return security, err
		}
		configFile := filepath.Join(credentialDirectory, "http-backend-providers.json")
		if err := os.WriteFile(configFile, payload, 0o600); err != nil {
			return security, err
		}
		environment = append(environment, pluginsdk.EnvHTTPBackendProviderConfigFile+"="+configFile)
		environment = append(environment, pluginsdk.EnvHTTPBackendProviderEndpointDirectory+"="+endpointDirectory)
	}
	if strings.EqualFold(dial.Network, "tcp") {
		writeTLS := ops.writeTLS
		if writeTLS == nil {
			writeTLS = func(directory string) (*tls.Config, []string, error) {
				return pkicrypto.WritePluginAttemptTLS(directory, ops.transportMode)
			}
		}
		clientTLS, tlsEnvironment, err := writeTLS(credentialDirectory)
		if err != nil {
			security.dial = dial
			security.guestEndpoint = guestEndpoint
			security.environment = environment
			return security, err
		}
		dial.TLSConfig = clientTLS
		dial.transportMode = ops.transportMode
		environment = append(environment, tlsEnvironment...)
	}
	security.dial = dial
	security.guestEndpoint = guestEndpoint
	security.environment = environment
	if err := ownAttemptSandboxPaths(root, sandboxUID); err != nil {
		return security, err
	}
	return security, nil
}

func cleanupAttemptDirectory(runtimeDirectory, root string) error {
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
		return errors.New("refusing to clean RPC attempt outside managed runtime directory")
	}
	var removeErr error
	for attempt := 0; attempt < 5; attempt++ {
		if removeErr = os.RemoveAll(root); removeErr == nil {
			return nil
		}
		if attempt < 4 {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
		}
	}
	return removeErr
}

func replaceGeneratedEnvironment(current, replacement []string) []string {
	result := make([]string, 0, len(current)+len(replacement))
	for _, entry := range current {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(key)), "NRE_PLUGIN_") {
			result = append(result, entry)
		}
	}
	return append(result, replacement...)
}
