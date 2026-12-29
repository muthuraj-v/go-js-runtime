package engine

import (
	"fmt"

	"github.com/dop251/goja"
)

// Permissions controls which host capabilities scripts may access.
type Permissions struct {
	AllowNet   bool
	AllowRead  bool
	AllowWrite bool
	AllowEnv   bool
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
