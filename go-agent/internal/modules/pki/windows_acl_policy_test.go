package pki

import (
	"strings"
	"testing"
)

const (
	testSystemSID   = "S-1-5-18"
	testAdminsSID   = "S-1-5-32-544"
	testAdminUser   = "S-1-5-21-1000-1000-1000-500"
	testRegularUser = "S-1-5-21-1000-1000-1000-1001"
	testOtherUser   = "S-1-5-21-1000-1000-1000-1002"
	testEveryoneSID = "S-1-1-0"
)

func TestWindowsPrivateACLPolicyAdminSystemHandoff(t *testing.T) {
	systemPolicy := windowsPrivateACLPolicy{
		Privileged:        true,
		CurrentUserSID:    testSystemSID,
		SystemSID:         testSystemSID,
		AdministratorsSID: testAdminsSID,
	}
	adminPolicy := windowsPrivateACLPolicy{
		Privileged:        true,
		CurrentUserSID:    testAdminUser,
		SystemSID:         testSystemSID,
		AdministratorsSID: testAdminsSID,
	}

	// Privileged SDDL grants only SY and BA (no individual admin SID).
	if got := adminPolicy.sddl(true); got != "D:P(A;OICI;GA;;;SY)(A;OICI;GA;;;BA)" {
		t.Fatalf("admin dir SDDL = %q", got)
	}
	if got := systemPolicy.sddl(false); got != "D:P(A;;GA;;;SY)(A;;GA;;;BA)" {
		t.Fatalf("system file SDDL = %q", got)
	}

	// Admin installs with owner BA and (SY, BA) -> SYSTEM service accepts.
	if err := systemPolicy.verifyOwner(testAdminsSID, `C:\ProgramData\nre-agent\pki`); err != nil {
		t.Fatalf("SYSTEM rejected BA owner: %v", err)
	}
	if err := systemPolicy.verifyPrincipals([]string{testSystemSID, testAdminsSID}, `C:\ProgramData\nre-agent\pki`); err != nil {
		t.Fatalf("SYSTEM rejected (SY, BA) DACL: %v", err)
	}

	// SYSTEM rotates with owner SY and (SY, BA) -> elevated Admin check-control accepts.
	if err := adminPolicy.verifyOwner(testSystemSID, `C:\ProgramData\nre-agent\pki`); err != nil {
		t.Fatalf("Admin rejected SY owner: %v", err)
	}
	if err := adminPolicy.verifyPrincipals([]string{testSystemSID, testAdminsSID}, `C:\ProgramData\nre-agent\pki`); err != nil {
		t.Fatalf("Admin rejected (SY, BA) DACL: %v", err)
	}

	// Everyone or unrelated user SID is still strictly rejected for privileged callers.
	if err := systemPolicy.verifyPrincipals([]string{testSystemSID, testAdminsSID, testEveryoneSID}, "key.pem"); err == nil || !strings.Contains(err.Error(), "unexpected principal") {
		t.Fatalf("SYSTEM accepted Everyone ACE: %v", err)
	}
	if err := systemPolicy.verifyPrincipals([]string{testSystemSID, testAdminsSID, testRegularUser}, "key.pem"); err == nil || !strings.Contains(err.Error(), "unexpected principal") {
		t.Fatalf("SYSTEM accepted unrelated user ACE: %v", err)
	}
}

func TestWindowsPrivateACLPolicyNonAdminStrictIsolation(t *testing.T) {
	userPolicy := windowsPrivateACLPolicy{
		Privileged:        false,
		CurrentUserSID:    testRegularUser,
		SystemSID:         testSystemSID,
		AdministratorsSID: testAdminsSID,
	}

	if got := userPolicy.sddl(false); got != "D:P(A;;GA;;;"+testRegularUser+")(A;;GA;;;SY)(A;;GA;;;BA)" {
		t.Fatalf("non-admin SDDL = %q", got)
	}
	if err := userPolicy.verifyOwner(testRegularUser, "key.pem"); err != nil {
		t.Fatalf("non-admin rejected own owner: %v", err)
	}
	if err := userPolicy.verifyOwner(testAdminsSID, "key.pem"); err == nil {
		t.Fatal("non-admin unexpectedly accepted BA owner")
	}
	if err := userPolicy.verifyOwner(testSystemSID, "key.pem"); err == nil {
		t.Fatal("non-admin unexpectedly accepted SY owner")
	}
	if err := userPolicy.verifyOwner(testOtherUser, "key.pem"); err == nil {
		t.Fatal("non-admin unexpectedly accepted other user owner")
	}
	if err := userPolicy.verifyPrincipals([]string{testRegularUser, testSystemSID, testAdminsSID}, "key.pem"); err != nil {
		t.Fatalf("non-admin rejected valid DACL: %v", err)
	}
	if err := userPolicy.verifyPrincipals([]string{testSystemSID, testAdminsSID}, "key.pem"); err == nil || !strings.Contains(err.Error(), "omits required principal") {
		t.Fatalf("non-admin accepted DACL missing user SID: %v", err)
	}
	if err := userPolicy.verifyPrincipals([]string{testRegularUser, testOtherUser, testSystemSID, testAdminsSID}, "key.pem"); err == nil || !strings.Contains(err.Error(), "unexpected principal") {
		t.Fatalf("non-admin accepted other user ACE: %v", err)
	}
}
