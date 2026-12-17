//go:build windows

package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

const plantedClient = `{"installed":{"client_id":"planted-id","client_secret":"planted-secret"}}`

// A file checked out by Git inherits its folder's ACL, as os.WriteFile does.
// Depending on the shell it is refused for the inherited ACL or, when the
// process is elevated (files are then owned by Administrators), for its owner.
func TestConfigForProjectRejectsSavedClientWithInheritedACL(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".glasp"), 0700); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(ClientSecretPath(root), []byte(plantedClient), 0600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	_, err := ConfigForProject(root)
	if err == nil || !strings.Contains(err.Error(), "only files written by 'glasp login --creds' are trusted") {
		t.Fatalf("expected the planted client to be refused, got %v", err)
	}
}

func TestSaveProjectClientWritesProtectedOwnerOnlyACL(t *testing.T) {
	root := t.TempDir()
	if err := SaveProjectClient(root, buildOAuthConfig("saved-id", "saved-secret")); err != nil {
		t.Fatalf("SaveProjectClient failed: %v", err)
	}
	if err := checkSavedClientTrusted(ClientSecretPath(root), nil); err != nil {
		t.Fatalf("a client glasp saved must be trusted: %v", err)
	}
	sd, err := windows.GetNamedSecurityInfo(ClientSecretPath(root), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo failed: %v", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("expected a DACL, got %v (err %v)", dacl, err)
	}
	if dacl.AceCount != 1 {
		t.Fatalf("expected exactly one entry (the current user), got %d", dacl.AceCount)
	}
}

func TestCheckSavedClientTrustedRejectsEveryoneEntry(t *testing.T) {
	root := t.TempDir()
	if err := SaveProjectClient(root, buildOAuthConfig("saved-id", "saved-secret")); err != nil {
		t.Fatalf("SaveProjectClient failed: %v", err)
	}
	path := ClientSecretPath(root)
	userSID, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	grant := func(sid *windows.SID, typ windows.TRUSTEE_TYPE) windows.EXPLICIT_ACCESS {
		return windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_READ,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  typ,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		}
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{
		grant(userSID, windows.TRUSTEE_IS_USER),
		grant(everyone, windows.TRUSTEE_IS_WELL_KNOWN_GROUP),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}

	_, err = ConfigForProject(root)
	if err == nil || !strings.Contains(err.Error(), "accessible by other users") {
		t.Fatalf("expected an other-users error, got %v", err)
	}
}
