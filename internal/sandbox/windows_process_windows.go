//go:build windows

package sandbox

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func runWindowsCommandAsUser(token windows.Token, config WindowsSandboxCommandConfig, capability string) (int, error) {
	if len(config.Command) == 0 {
		return 1, errorsNewWindowsProcess("missing command")
	}
	commandLine, err := windowsCommandLine(config.Command)
	if err != nil {
		return 1, err
	}
	commandLinePtr, err := windows.UTF16PtrFromString(commandLine)
	if err != nil {
		return 1, fmt.Errorf("encode command line: %w", err)
	}
	cwdPtr, err := windows.UTF16PtrFromString(config.CommandCWD)
	if err != nil {
		return 1, fmt.Errorf("encode command cwd: %w", err)
	}
	envBlock, err := windowsEnvironmentBlock(config.Env)
	if err != nil {
		return 1, err
	}
	desktopPtr, closeDesktop, err := privateCommandDesktop(token, capability)
	if err != nil {
		return 1, fmt.Errorf("create private desktop: %w", err)
	}
	defer closeDesktop()

	stdin := windows.Handle(os.Stdin.Fd())
	stdout := windows.Handle(os.Stdout.Fd())
	stderr := windows.Handle(os.Stderr.Fd())
	for _, handle := range []windows.Handle{stdin, stdout, stderr} {
		if err := windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return 1, fmt.Errorf("make stdio handle inheritable: %w", err)
		}
	}

	var startup windows.StartupInfo
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Desktop = desktopPtr
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput = stdin
	startup.StdOutput = stdout
	startup.StdErr = stderr
	var event windows.Handle
	if n, err := strconv.ParseUint(os.Getenv("ZERO_STARTED_EVENT"), 10, 64); err == nil && n != 0 {
		h := windows.Handle(n)
		if windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, 0) == nil {
			event = h
		}
	}
	var process windows.ProcessInformation
	envPtr := &envBlock[0]
	if err := windows.CreateProcessAsUser(
		token,
		nil,
		commandLinePtr,
		nil,
		nil,
		true,
		windows.CREATE_UNICODE_ENVIRONMENT,
		envPtr,
		cwdPtr,
		&startup,
		&process,
	); err != nil {
		return 1, fmt.Errorf("CreateProcessAsUser: %w", err)
	}
	if event != 0 {
		_ = windows.SetEvent(event)
		windows.CloseHandle(event)
	}
	defer windows.CloseHandle(process.Process)
	defer windows.CloseHandle(process.Thread)
	if _, err := windows.WaitForSingleObject(process.Process, windows.INFINITE); err != nil {
		return 1, fmt.Errorf("wait for sandboxed process: %w", err)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(process.Process, &exitCode); err != nil {
		return 1, fmt.Errorf("read sandboxed process exit code: %w", err)
	}
	return int(exitCode), nil
}

func windowsCommandLine(args []string) (string, error) {
	if len(args) == 0 {
		return "", errorsNewWindowsProcess("missing command")
	}
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return "", errorsNewWindowsProcess("command argument contains NUL")
		}
	}
	// Zero's cmd.exe shell invocation needs its final element (the shell
	// command text) reaching cmd.exe raw, not escaped like a normal argv
	// element: see WindowsShellCommandLine for why. Every other command this
	// runner might launch is escaped normally below.
	if len(args) == 4 && filepath.IsAbs(args[0]) && strings.EqualFold(filepath.Base(args[0]), "cmd.exe") && args[1] == "/d" && args[2] == "/c" {
		return syscall.EscapeArg(args[0]) + " /d /c " + args[3], nil
	}
	if commandLine, ok := windowsShellCommandLineFromArgs(args); ok {
		return commandLine, nil
	}
	out := make([]string, 0, len(args))
	for _, arg := range args {
		out = append(out, syscall.EscapeArg(arg))
	}
	return strings.Join(out, " "), nil
}

func windowsEnvironmentBlock(env map[string]string) ([]uint16, error) {
	keys := make([]string, 0, len(env))
	for key := range env {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if strings.ContainsRune(key, 0) || strings.ContainsRune(env[key], 0) {
			return nil, errorsNewWindowsProcess("environment contains NUL")
		}
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left := strings.ToUpper(keys[i])
		right := strings.ToUpper(keys[j])
		if left == right {
			return keys[i] < keys[j]
		}
		return left < right
	})
	block := make([]uint16, 0)
	for _, key := range keys {
		entry, err := syscall.UTF16FromString(key + "=" + env[key])
		if err != nil {
			return nil, fmt.Errorf("encode environment variable %s: %w", key, err)
		}
		block = append(block, entry...)
	}
	block = append(block, 0)
	return block, nil
}

func errorsNewWindowsProcess(message string) error {
	return fmt.Errorf("windows sandbox process: %s", message)
}

// GUI-linked runtimes need a desktop during DLL initialization. Never grant
// the restricted token access to the user's interactive desktop. The private
// desktop allows only reading, creating windows and writing objects (0x83).
func privateCommandDesktop(token windows.Token, capability string) (*uint16, func(), error) {
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;0x83;;;" + user.User.Sid.String() + ")(A;;0x83;;;" + capability + ")")
	if err != nil {
		return nil, nil, err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return nil, nil, err
	}
	name := fmt.Sprintf("Zero%x", id)
	ptr, _ := windows.UTF16PtrFromString(name)
	dll := windows.NewLazySystemDLL("user32.dll")
	h, _, err := dll.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(ptr)), 0, 0, 0, 0x83, uintptr(unsafe.Pointer(&sa)))
	runtime.KeepAlive(sd)
	if h == 0 {
		return nil, nil, fmt.Errorf("CreateDesktopW: %w", err)
	}
	closeDesktop := func() { dll.NewProc("CloseDesktop").Call(h) }
	desktopPtr, err := windows.UTF16PtrFromString("winsta0\\" + name)
	if err != nil {
		closeDesktop()
		return nil, nil, err
	}
	return desktopPtr, closeDesktop, nil
}
