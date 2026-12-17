package sandbox

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Create one fresh directory relative to an open workspace handle. Never
// change the ACL of an existing object, including a reparse point.
func prepareCommandTemp(c WindowsSandboxCommandConfig) (func(), string, error) {
	var root string
	for _, w := range c.PermissionProfile.FileSystem.WriteRoots {
		if windowsRootMatchesWorkspace(w.Root, c.WorkspaceRoots) && filepath.IsAbs(w.Root) {
			root = filepath.Clean(w.Root)
			break
		}
	}
	if root == "" {
		return nil, "", nil
	}
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, "", err
	}
	parent, err := windows.CreateFile(ptr, windows.FILE_APPEND_DATA|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, "", err
	}
	defer windows.CloseHandle(parent)
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(parent, &info); err != nil {
		return nil, "", err
	}
	resolved, err := windowsFinalPathByHandle(parent)
	if err != nil {
		return nil, "", err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || !strings.EqualFold(strings.TrimPrefix(resolved, "\\\\?\\"), root) {
		return nil, "", fmt.Errorf("workspace redirected")
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf(".rx-temp-%x", nonce)
	relative, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, "", err
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, "", err
	}
	sid := randomWindowsCapabilitySID()
	// DELETE applies to children only. Never grant FILE_DELETE_CHILD on
	// the workspace or WRITE_DAC/WRITE_OWNER to the restricting SID.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;0x1201bf;;;" + sid + ")(A;OICIIO;SD;;;" + sid + ")")
	if err != nil {
		return nil, "", err
	}
	oa := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: parent, ObjectName: relative, SecurityDescriptor: sd}
	var dir windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&dir, windows.DELETE, &oa, &status, nil, windows.FILE_ATTRIBUTE_NORMAL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_CREATE, windows.FILE_DIRECTORY_FILE, 0, 0)
	if err != nil {
		return nil, "", err
	}
	for k := range c.Env {
		for _, key := range []string{"TEMP", "TMP", "TMPDIR", "MPLCONFIGDIR"} {
			if strings.EqualFold(k, key) {
				delete(c.Env, k)
			}
		}
	}
	for _, key := range []string{"TEMP", "TMP", "TMPDIR", "MPLCONFIGDIR"} {
		c.Env[key] = filepath.Join(root, name)
	}
	return func() {
		// Remove only the empty directory we created, by handle. Do not
		// recursively traverse anything a child might have left behind.
		flag := byte(1)
		_ = windows.SetFileInformationByHandle(dir, windows.FileDispositionInfo, &flag, 1)
		windows.CloseHandle(dir)
	}, sid, nil
}
