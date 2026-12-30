package engine

import (
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dop251/goja"
)

// Permissions controls which host capabilities scripts may access.
// Empty allowlist slices mean "all allowed" when the corresponding Allow* bool is true.
type Permissions struct {
	AllowNet   bool
	AllowRead  bool
	AllowWrite bool
	AllowEnv   bool
	NetHosts   []string
	ReadPaths  []string
	WritePaths []string
	EnvVars    []string
}

// AllPermissions enables every capability (default backward-compatible mode).
func AllPermissions() Permissions {
	return Permissions{
		AllowNet:   true,
		AllowRead:  true,
		AllowWrite: true,
		AllowEnv:   true,
	}
}

// NoPermissions disables every capability (--sandbox mode).
func NoPermissions() Permissions {
	return Permissions{}
}

// CanNet reports whether network access to target (URL or host:port) is allowed.
func (p Permissions) CanNet(target string) bool {
	if !p.AllowNet {
		return false
	}
	if len(p.NetHosts) == 0 {
		return true
	}

	targetHost := target
	targetHostPort := target
	if u, err := url.Parse(target); err == nil && u.Host != "" {
		targetHost = u.Hostname()
		targetHostPort = u.Host
	} else if idx := strings.LastIndex(target, ":"); idx > 0 {
		targetHost = target[:idx]
	}

	tHost := strings.ToLower(strings.Trim(targetHost, "[]"))
	tHostPort := strings.ToLower(targetHostPort)

	for _, allowed := range p.NetHosts {
		a := strings.ToLower(strings.TrimSpace(allowed))
		if a == "" {
			continue
		}
		if a == "*" || a == tHost || a == tHostPort {
			return true
		}
		if u, err := url.Parse("http://" + a); err == nil && strings.ToLower(u.Hostname()) == tHost && u.Port() == "" {
			return true
		}
	}
	return false
}

// CanRead reports whether reading path is allowed.
func (p Permissions) CanRead(path string) bool {
	if !p.AllowRead {
		return false
	}
	if len(p.ReadPaths) == 0 {
		return true
	}
	return pathAllowed(path, p.ReadPaths)
}

// CanWrite reports whether writing/removing path is allowed.
func (p Permissions) CanWrite(path string) bool {
	if !p.AllowWrite {
		return false
	}
	if len(p.WritePaths) == 0 {
		return true
	}
	return pathAllowed(path, p.WritePaths)
}

// CanEnv reports whether reading environment variable key is allowed.
func (p Permissions) CanEnv(key string) bool {
	if !p.AllowEnv {
		return false
	}
	if len(p.EnvVars) == 0 {
		return true
	}
	for _, allowed := range p.EnvVars {
		a := strings.TrimSpace(allowed)
		if a == "*" {
			return true
		}
		if runtime.GOOS == "windows" {
			if strings.EqualFold(a, key) {
				return true
			}
		} else if a == key {
			return true
		}
	}
	return false
}

func pathAllowed(target string, allowed []string) bool {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	absTarget = filepath.Clean(absTarget)

	for _, entry := range allowed {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		absAllowed, err := filepath.Abs(entry)
		if err != nil {
			continue
		}
		absAllowed = filepath.Clean(absAllowed)

		rel, err := filepath.Rel(absAllowed, absTarget)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

// PermissionDeniedError is returned when JS tries to use a blocked capability.
type PermissionDeniedError struct {
	Capability string
	Target     string
}

func (e *PermissionDeniedError) Error() string {
	if e.Target != "" {
		return fmt.Sprintf("PermissionDenied: %s access to %q is not allowed", e.Capability, e.Target)
	}
	return fmt.Sprintf("PermissionDenied: %s access is not allowed", e.Capability)
}

func newPermissionError(vm *goja.Runtime, capability, target string) *goja.Object {
	goErr := &PermissionDeniedError{Capability: capability, Target: target}
	obj := vm.NewGoError(goErr)
	_ = obj.Set("name", "PermissionDenied")
	return obj
}
