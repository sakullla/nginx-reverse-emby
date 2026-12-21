//go:build windows

package config

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsCurrentProcessPrivileged reports whether the current Windows process runs
// as NT AUTHORITY\SYSTEM or a member of BUILTIN\Administrators.
func IsCurrentProcessPrivileged() bool {
	policy, _, _, _, err := currentWindowsPrivateACLPolicy()
	return err == nil && policy.Privileged
}

func currentWindowsPrivateACLPolicy() (windowsPrivateACLPolicy, *windows.SID, *windows.SID, *windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return windowsPrivateACLPolicy{}, nil, nil, nil, err
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return windowsPrivateACLPolicy{}, nil, nil, nil, err
	}
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return windowsPrivateACLPolicy{}, nil, nil, nil, err
	}
	isSystem := user.User.Sid.Equals(system)
	isAdmin := false
	if !isSystem {
		isAdmin, _ = windows.Token(0).IsMember(administrators)
	}
	policy := windowsPrivateACLPolicy{
		Privileged:        isSystem || isAdmin,
		CurrentUserSID:    user.User.Sid.String(),
		SystemSID:         system.String(),
		AdministratorsSID: administrators.String(),
	}
	return policy, user.User.Sid, system, administrators, nil
}

// EnsurePrivateDataDir creates dir and enforces a protected restrictive NTFS
// DACL (SYSTEM + Administrators for privileged processes, or current user +
// SYSTEM + Administrators for standard users).
func EnsurePrivateDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create private data directory: %w", err)
	}
	return restrictWindowsPath(dir, true)
}

// RestrictPrivateFile applies a protected restrictive NTFS DACL to a sensitive
// file such as bootstrap.json or panel.env.
func RestrictPrivateFile(path string) error {
	return restrictWindowsPath(path, false)
}

// VerifyPrivatePath validates that path has a protected restrictive NTFS DACL
// matching the current process privilege policy.
func VerifyPrivatePath(path string, directory bool) error {
	descriptor, err := windows.GetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return err
	}
	return verifyPrivateSecurityDescriptor(descriptor, directory, path)
}

func restrictWindowsPath(path string, directory bool) error {
	policy, userSID, systemSID, administratorsSID, err := currentWindowsPrivateACLPolicy()
	if err != nil {
		return err
	}
	descriptor, err := windows.SecurityDescriptorFromString(policy.sddl(directory))
	if err != nil {
		return err
	}
	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	ownerSID := userSID
	if policy.Privileged {
		if userSID.Equals(systemSID) {
			ownerSID = systemSID
		} else {
			ownerSID = administratorsSID
		}
	}
	if err := windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		ownerSID,
		nil,
		acl,
		nil,
	); err != nil {
		return err
	}
	return VerifyPrivatePath(path, directory)
}

func verifyPrivateSecurityDescriptor(descriptor *windows.SECURITY_DESCRIPTOR, directory bool, path string) error {
	if descriptor == nil {
		return fmt.Errorf("control plane path has no security descriptor: %s", path)
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		return fmt.Errorf("control plane path DACL inherits broad access: %s", path)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("control plane path has no restrictive DACL: %s", path)
	}
	policy, _, _, _, err := currentWindowsPrivateACLPolicy()
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("control plane path owner is not the current process identity: %s", path)
	}
	if err := policy.verifyOwner(owner.String(), path); err != nil {
		return err
	}
	aceSIDs := make([]string, 0, dacl.AceCount)
	for index := uint32(0); index < uint32(dacl.AceCount); index++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, index, &ace); err != nil {
			return err
		}
		if ace == nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&windows.INHERITED_ACE != 0 {
			return fmt.Errorf("control plane path DACL contains an unsafe ACE: %s", path)
		}
		inheritance := ace.Header.AceFlags & (windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
		if !directory && inheritance != 0 {
			return fmt.Errorf("control plane file DACL has unsafe inheritance flags %#x: %s", ace.Header.AceFlags, path)
		}
		expandedFullControl := windows.ACCESS_MASK(windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff)
		if ace.Mask&windows.GENERIC_ALL == 0 && ace.Mask&expandedFullControl != expandedFullControl {
			return fmt.Errorf("control plane path DACL mask %#x does not grant full control: %s", ace.Mask, path)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		aceSIDs = append(aceSIDs, sid.String())
	}
	return policy.verifyPrincipals(aceSIDs, path)
}
