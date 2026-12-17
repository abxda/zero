//go:build windows

package sandbox

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	windowsDisableMaxPrivilege = 0x01
	windowsLUAToken            = 0x04
	windowsWriteRestricted     = 0x08
)

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

// procSetEntriesInAclW merges new ACEs into an existing ACL. Not wrapped by
// x/sys/windows (its internal setEntriesInAcl is unexported), so it is
// declared directly the same way procCreateRestrictedToken is.
var procSetEntriesInAclW = windows.NewLazySystemDLL("advapi32.dll").NewProc("SetEntriesInAclW")

type windowsLocalSID struct {
	sid *windows.SID
}

func newWindowsLocalSID(value string) (windowsLocalSID, error) {
	ptr, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return windowsLocalSID{}, err
	}
	var sid *windows.SID
	if err := windows.ConvertStringSidToSid(ptr, &sid); err != nil {
		return windowsLocalSID{}, err
	}
	return windowsLocalSID{sid: sid}, nil
}

func (sid windowsLocalSID) close() {
	if sid.sid != nil {
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(sid.sid)))
	}
}

func createWindowsRestrictedTokenForCapabilitySIDs(capabilitySIDStrings []string, writeRestricted bool) (windows.Token, error) {
	if len(capabilitySIDStrings) == 0 {
		return 0, errors.New("windows restricted token requires at least one capability SID")
	}
	capabilitySIDs := make([]windowsLocalSID, 0, len(capabilitySIDStrings))
	for _, value := range capabilitySIDStrings {
		sid, err := newWindowsLocalSID(value)
		if err != nil {
			for _, existing := range capabilitySIDs {
				existing.close()
			}
			return 0, fmt.Errorf("parse windows capability SID %q: %w", value, err)
		}
		capabilitySIDs = append(capabilitySIDs, sid)
	}
	defer func() {
		for _, sid := range capabilitySIDs {
			sid.close()
		}
	}()

	var base windows.Token
	desired := uint32(windows.TOKEN_DUPLICATE |
		windows.TOKEN_QUERY |
		windows.TOKEN_ASSIGN_PRIMARY |
		windows.TOKEN_ADJUST_DEFAULT |
		windows.TOKEN_ADJUST_SESSIONID |
		windows.TOKEN_ADJUST_PRIVILEGES)
	if err := windows.OpenProcessToken(windows.CurrentProcess(), desired, &base); err != nil {
		return 0, fmt.Errorf("open process token: %w", err)
	}
	defer base.Close()
	return createWindowsRestrictedTokenFromBase(base, capabilitySIDs, writeRestricted)
}

func createWindowsRestrictedTokenFromBase(base windows.Token, capabilitySIDs []windowsLocalSID, writeRestricted bool) (windows.Token, error) {
	if len(capabilitySIDs) == 0 {
		return 0, errors.New("missing capability")
	}
	entries := make([]windows.SIDAndAttributes, 0, len(capabilitySIDs))
	for _, sid := range capabilitySIDs {
		entries = append(entries, windows.SIDAndAttributes{Sid: sid.sid})
	}
	// WRITE_RESTRICTED scopes the restricted-SID check to write-type accesses:
	// reads use only the normal token identity, so the sandboxed process can
	// open executables, DLLs, and per-user config the user can read, while
	// writes still require a restricted-SID match (the workspace write-jail).
	// Without it the restricted-SID check applies to READS too, and because
	// default Windows DACLs grant BUILTIN\Users rather than any SID in the
	// restricted list, the token cannot open ANY executable outside the
	// ACL-granted write roots — every spawned command dies silently.
	//
	// The flag also makes the kernel skip restricted-SID deny ACEs for reads,
	// which is the DenyRead bypass fixed in #612 — so it is only safe when the
	// profile has no DenyRead paths. The caller passes writeRestricted=false
	// whenever DenyRead is configured, keeping #612's enforcement for exactly
	// the profiles that need it.
	flags := uint32(windowsDisableMaxPrivilege | windowsLUAToken)
	if writeRestricted {
		flags |= windowsWriteRestricted
	}
	var restricted windows.Token
	result, _, callErr := procCreateRestrictedToken.Call(
		uintptr(base),
		uintptr(flags),
		0,
		0,
		0,
		0,
		uintptr(len(entries)),
		uintptr(unsafe.Pointer(&entries[0])),
		uintptr(unsafe.Pointer(&restricted)),
	)

	runtime.KeepAlive(entries)
	runtime.KeepAlive(capabilitySIDs)
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return 0, fmt.Errorf("CreateRestrictedToken: %w", callErr)
		}
		return 0, errors.New("CreateRestrictedToken failed")
	}
	if err := enableWindowsTokenPrivilege(restricted, "SeChangeNotifyPrivilege"); err != nil {
		_ = restricted.Close()
		return 0, err
	}
	if err := broadenWindowsRestrictedTokenDefaultDacl(restricted, capabilitySIDs[0].sid); err != nil {
		_ = restricted.Close()
		return 0, err
	}

	return restricted, nil
}

// Use a narrow capability for self-created pipes and events, never a session-wide SID.
func broadenWindowsRestrictedTokenDefaultDacl(token windows.Token, capability *windows.SID) error {
	oldDacl, oldDaclBuf, err := windowsTokenDefaultDacl(token)
	if err != nil {
		return fmt.Errorf("read token default DACL: %w", err)
	}
	// The second (WRITE-type) access check only needs a read/write match; a
	// full GENERIC_ALL grant (which also implies DELETE, WRITE_DAC, and
	// WRITE_OWNER) is broader than the pipe/event/mutex use case this exists
	// for actually requires.
	access := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_READ | windows.GENERIC_WRITE,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			MultipleTrusteeOperation: windows.NO_MULTIPLE_TRUSTEE,
			TrusteeForm:              windows.TRUSTEE_IS_SID,
			TrusteeType:              windows.TRUSTEE_IS_USER,
			TrusteeValue:             windows.TrusteeValueFromSID(capability),
		},
	}}
	newDacl, err := setEntriesInACL(access, oldDacl)
	// oldDacl points INTO oldDaclBuf (see windowsTokenDefaultDacl) and is
	// dereferenced by native code inside setEntriesInACL, above. Nothing in Go
	// references oldDaclBuf once windowsTokenDefaultDacl returned, so without
	// this KeepAlive it is eligible for GC the moment an allocation in this
	// function (the EXPLICIT_ACCESS literal, TrusteeValueFromSID) hits a
	// safepoint, before the native call ever reads it - a real, if narrow,
	// use-after-free window in security-boundary code.
	runtime.KeepAlive(oldDaclBuf)
	if err != nil {
		return fmt.Errorf("merge token default DACL: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(newDacl))) }()
	if err := windowsSetTokenDefaultDacl(token, newDacl); err != nil {
		return fmt.Errorf("set token default DACL: %w", err)
	}
	return nil
}

type windowsTokenDefaultDaclInfo struct {
	DefaultDacl *windows.ACL
}

// windowsTokenDefaultDacl returns the token's current default DACL along with
// the buffer backing it. TOKEN_DEFAULT_DACL embeds the ACL data inside the
// same allocation GetTokenInformation fills, so the returned *windows.ACL is
// only valid for as long as the returned buffer stays reachable: the caller
// must runtime.KeepAlive(buf) until every native call that dereferences the
// ACL has completed. A KeepAlive inside this function, ending at its own
// return, would not protect any use by the caller after that.
func windowsTokenDefaultDacl(token windows.Token) (*windows.ACL, []byte, error) {
	var size uint32
	err := windows.GetTokenInformation(token, windows.TokenDefaultDacl, nil, 0, &size)
	if err == nil || err != windows.ERROR_INSUFFICIENT_BUFFER {
		return nil, nil, fmt.Errorf("size TokenDefaultDacl: %w", err)
	}
	buf := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenDefaultDacl, &buf[0], size, &size); err != nil {
		return nil, nil, fmt.Errorf("get TokenDefaultDacl: %w", err)
	}
	info := (*windowsTokenDefaultDaclInfo)(unsafe.Pointer(&buf[0]))
	return info.DefaultDacl, buf, nil
}

func windowsSetTokenDefaultDacl(token windows.Token, dacl *windows.ACL) error {
	info := windowsTokenDefaultDaclInfo{DefaultDacl: dacl}
	err := windows.SetTokenInformation(token, windows.TokenDefaultDacl, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	runtime.KeepAlive(info)
	return err
}

// setEntriesInACL merges entries into oldACL via Win32 SetEntriesInAclW,
// returning a newly allocated ACL the caller must free with windows.LocalFree.
func setEntriesInACL(entries []windows.EXPLICIT_ACCESS, oldACL *windows.ACL) (*windows.ACL, error) {
	if len(entries) == 0 {
		return nil, errors.New("setEntriesInACL requires at least one entry")
	}
	var newACL *windows.ACL
	// SetEntriesInAclW reports failure directly in its return value (ERROR_SUCCESS
	// on success, a Win32 error code otherwise); unlike many Win32 APIs it does not
	// set the thread's last-error, so the syscall trio's second/third return
	// values (which surface GetLastError) are not meaningful here.
	ret, _, _ := procSetEntriesInAclW.Call(
		uintptr(len(entries)),
		uintptr(unsafe.Pointer(&entries[0])),
		uintptr(unsafe.Pointer(oldACL)),
		uintptr(unsafe.Pointer(&newACL)),
	)
	runtime.KeepAlive(entries)
	if ret != 0 {
		return nil, fmt.Errorf("SetEntriesInAclW: %w", syscall.Errno(ret))
	}
	return newACL, nil
}

func enableWindowsTokenPrivilege(token windows.Token, name string) error {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, namePtr, &luid); err != nil {
		return fmt.Errorf("lookup token privilege %s: %w", name, err)
	}
	privileges := windows.Tokenprivileges{PrivilegeCount: 1}
	privileges.Privileges[0] = windows.LUIDAndAttributes{
		Luid:       luid,
		Attributes: windows.SE_PRIVILEGE_ENABLED,
	}
	if err := windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil); err != nil {
		return fmt.Errorf("enable token privilege %s: %w", name, err)
	}
	return nil
}
