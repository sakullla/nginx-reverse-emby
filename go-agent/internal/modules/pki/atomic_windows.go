//go:build windows

package pki

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func replaceActiveFile(source, target string) error {
	return moveFileWriteThrough(source, target, true)
}

func publishDirectory(source, target string) error {
	return moveFileWriteThrough(source, target, false)
}

func publishImmutableFile(source, target string) error {
	return moveFileWriteThrough(source, target, false)
}

func moveFileWriteThrough(source, target string, replace bool) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_WRITE_THROUGH)
	if replace {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	return windows.MoveFileEx(from, to, flags)
}

// Every durable file replacement and directory publication uses MoveFileEx
// with MOVEFILE_WRITE_THROUGH. Opening directories for FlushFileBuffers is not
// portable across supported Windows versions, so callers establish ordering
// through these write-through commit operations instead.
func syncDirectory(string) error { return nil }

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
		// Token(0) asks CheckTokenMembership to evaluate the current thread or
		// process token safely without failing with ERROR_NO_IMPERSONATION_TOKEN.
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

func restrictPath(path string, directory bool) error {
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
		path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		ownerSID, nil, acl, nil,
	); err != nil {
		return err
	}
	return verifyPrivatePath(path, directory)
}

func verifyPrivatePath(path string, directory bool) error {
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return verifyPrivateSecurityDescriptor(descriptor, directory, path)
}

func verifyPrivateFile(file *os.File) error {
	descriptor, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return verifyPrivateSecurityDescriptor(descriptor, false, file.Name())
}

func verifyPrivateSecurityDescriptor(descriptor *windows.SECURITY_DESCRIPTOR, directory bool, path string) error {
	if descriptor == nil {
		return fmt.Errorf("PKI path has no security descriptor: %s", path)
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		return fmt.Errorf("PKI path DACL inherits broad access: %s", path)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("PKI path has no restrictive DACL: %s", path)
	}
	policy, _, _, _, err := currentWindowsPrivateACLPolicy()
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil || owner == nil {
		return fmt.Errorf("PKI path owner is not the current process identity: %s", path)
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
			return fmt.Errorf("PKI path DACL contains an unsafe ACE: %s", path)
		}
		inheritance := ace.Header.AceFlags & (windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE)
		if !directory && inheritance != 0 {
			return fmt.Errorf("PKI file DACL has unsafe inheritance flags %#x: %s", ace.Header.AceFlags, path)
		}
		expandedFullControl := windows.ACCESS_MASK(windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff)
		if ace.Mask&windows.GENERIC_ALL == 0 && ace.Mask&expandedFullControl != expandedFullControl {
			return fmt.Errorf("PKI path DACL mask %#x does not grant its owner full control: %s", ace.Mask, path)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		aceSIDs = append(aceSIDs, sid.String())
	}
	return policy.verifyPrincipals(aceSIDs, path)
}

func migratePrivatePath(path string, directory bool) error {
	return restrictPath(path, directory)
}
