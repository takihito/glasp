//go:build windows

package auth

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows the mode bits only toggle the read-only attribute, and a file
// created by Git (or by an unpatched writer) gets an ACL inherited from its
// directory, owned by the user who checked it out. Owner and mode alone
// therefore cannot tell a planted .glasp/client_secret.json from one glasp
// wrote. Instead, glasp writes the file with a protected DACL (no inherited
// entries) that grants access to the current user only, and trusts a saved
// client only if its security descriptor still looks like that.

// currentUserSID returns the SID of the user the process runs as.
func currentUserSID() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("failed to get the current user: %w", err)
	}
	return user.User.Sid, nil
}

// restrictToCurrentUser gives path a protected DACL that grants full access
// to the current user only, and makes that user its owner (an elevated shell
// would otherwise make BUILTIN\Administrators the owner). The DACL is set
// first so that the user holds WRITE_OWNER when the owner is changed.
func restrictToCurrentUser(path string) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, nil)
	if err != nil {
		return fmt.Errorf("failed to build ACL: %w", err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil); err != nil {
		return fmt.Errorf("failed to restrict %s to the current user: %w", path, err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION, sid, nil, nil, nil); err != nil {
		return fmt.Errorf("failed to set the owner of %s: %w", path, err)
	}
	return nil
}

// checkSavedClientTrusted refuses a saved OAuth client file that glasp did not
// write for the current user: it must be owned by the current user and have a
// protected DACL whose allow entries name only the current user, SYSTEM or
// Administrators. A file checked out by Git inherits its directory's ACL, so a
// .glasp/client_secret.json planted in a repository is refused.
func checkSavedClientTrusted(path string, _ os.FileInfo) error {
	refuse := func(reason string) error {
		return fmt.Errorf("saved OAuth client %s %s (only files written by 'glasp login --creds' are trusted); run 'glasp login --creds <client_secret.json>' again, or delete the file", path, reason)
	}
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("failed to read the security of saved OAuth client %s: %w", path, err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(sid) {
		return refuse("is not owned by the current user")
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return refuse("inherits its access rules from its folder")
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		// A NULL DACL grants everyone full access.
		return refuse("is accessible by everyone")
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("failed to read the access rules of saved OAuth client %s: %w", path, err)
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			aceSID := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if aceSID.Equals(sid) ||
				aceSID.IsWellKnown(windows.WinLocalSystemSid) ||
				aceSID.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
				continue
			}
			return refuse("is accessible by other users")
		default:
			return refuse("has access rules glasp does not write")
		}
	}
	return nil
}
