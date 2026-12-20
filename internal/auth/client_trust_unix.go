//go:build !windows

package auth

import (
	"fmt"
	"os"
	"syscall"
)

// checkSavedClientTrusted refuses a saved OAuth client file that glasp did not
// write for the current user: it must be owned by the current user and not
// accessible by group or others (glasp writes it as 0600). This rejects a
// .glasp/client_secret.json planted in a repository under the usual umask
// (022 or 002), where a Git checkout creates files as 0644 or 0664.
//
// The check is a heuristic, not proof that glasp wrote the file: Git applies
// the user's umask, so with umask 077 a checked-out file is 0600, owned by
// the user, and passes. Such a client can only start a login with someone
// else's OAuth client; the issued tokens stay in the local .glasp/access.json.
// Commands print the (masked) ID of the saved client they use on stderr so the
// user can notice it.
func checkSavedClientTrusted(path string, info os.FileInfo) error {
	if perm := info.Mode().Perm(); perm&0077 != 0 {
		return fmt.Errorf("saved OAuth client %s has mode %s but must be 0600 (only files written by 'glasp login --creds' are trusted); run 'glasp login --creds <client_secret.json>' again, or delete the file", path, perm)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("saved OAuth client %s is not owned by the current user; run 'glasp login --creds <client_secret.json>' again, or delete the file", path)
	}
	return nil
}

// restrictToCurrentUser has nothing to add on Unix: the 0600 mode set when
// the file is created already limits it to the current user.
func restrictToCurrentUser(string) error {
	return nil
}
