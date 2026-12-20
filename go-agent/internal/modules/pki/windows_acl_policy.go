package pki

import "fmt"

type windowsPrivateACLPolicy struct {
	Privileged        bool
	CurrentUserSID    string
	SystemSID         string
	AdministratorsSID string
}

func (p windowsPrivateACLPolicy) sddl(directory bool) string {
	inheritance := ""
	if directory {
		inheritance = "OICI"
	}
	if p.Privileged {
		return fmt.Sprintf(
			"D:P(A;%s;GA;;;SY)(A;%s;GA;;;BA)",
			inheritance, inheritance,
		)
	}
	return fmt.Sprintf(
		"D:P(A;%s;GA;;;%s)(A;%s;GA;;;SY)(A;%s;GA;;;BA)",
		inheritance, p.CurrentUserSID, inheritance, inheritance,
	)
}

func (p windowsPrivateACLPolicy) verifyOwner(ownerSID, path string) error {
	if ownerSID == "" {
		return fmt.Errorf("PKI path owner is not the current process identity: %s", path)
	}
	if ownerSID == p.CurrentUserSID {
		return nil
	}
	if p.Privileged && (ownerSID == p.SystemSID || ownerSID == p.AdministratorsSID) {
		return nil
	}
	return fmt.Errorf("PKI path owner is not the current process identity: %s", path)
}

func (p windowsPrivateACLPolicy) verifyPrincipals(aceSIDs []string, path string) error {
	allowed := map[string]struct{}{
		p.CurrentUserSID:    {},
		p.SystemSID:         {},
		p.AdministratorsSID: {},
	}
	required := map[string]struct{}{
		p.SystemSID:         {},
		p.AdministratorsSID: {},
	}
	if !p.Privileged {
		required[p.CurrentUserSID] = struct{}{}
	}

	seen := make(map[string]struct{}, len(allowed))
	for _, name := range aceSIDs {
		if _, ok := allowed[name]; !ok {
			return fmt.Errorf("PKI path DACL grants an unexpected principal %s: %s", name, path)
		}
		seen[name] = struct{}{}
	}
	for name := range required {
		if _, ok := seen[name]; !ok {
			return fmt.Errorf("PKI path DACL omits required principal %s: %s", name, path)
		}
	}
	return nil
}
