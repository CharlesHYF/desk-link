// 读取并核实 macOS 上属于 DeskLink 的 Sunshine 进程身份
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

/*
#include "native_darwin.h"
*/
import "C"

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const maximumProcessArgumentBytes = 1 << 20

func listSunshineProcesses(target sunshineProcessTarget) ([]ProcessIdentity, error) {
	binaryPath, err := filepath.EvalSymlinks(target.binaryPath)
	isBinaryMissing := errors.Is(err, os.ErrNotExist)
	if !isBinaryMissing && err != nil {
		return nil, fmt.Errorf("校验 Sunshine 进程路径失败: %w", err)
	}

	pids, err := getProcessIDs(target.uid)
	if err != nil {
		return nil, err
	}

	var processes []ProcessIdentity

	for _, pid := range pids {
		process, isOwned, err := getSunshineProcess(int(pid), target, binaryPath)
		if err != nil {
			return nil, err
		}

		if isOwned {
			processes = append(processes, process)
		}
	}

	return processes, nil
}

func getProcessIDs(uid uint32) ([]C.int, error) {
	var entry C.int
	entrySize := int(unsafe.Sizeof(entry))
	count, err := C.desklink_list_process_ids(C.uint32_t(uid), nil, 0)
	if count == 0 && err != nil {
		return nil, fmt.Errorf("查询 Sunshine 运行用户进程失败: %w", err)
	}

	for attempt := 0; attempt < 3; attempt++ {
		pids := make([]C.int, int(count)/entrySize+64)
		written, err := C.desklink_list_process_ids(C.uint32_t(uid), unsafe.Pointer(&pids[0]), C.int(len(pids)*entrySize))
		if written == 0 && err != nil {
			return nil, fmt.Errorf("读取 Sunshine 运行用户进程失败: %w", err)
		}

		used := int(written) / entrySize
		if used < len(pids) {
			return pids[:used], nil
		}

		count = written * 2
	}

	return nil, errors.New("运行用户进程列表在查询期间持续变化")
}

func getSunshineProcess(pid int, target sunshineProcessTarget, binaryPath string) (ProcessIdentity, bool, error) {
	identity, isOwnedUID := getProcessIdentity(pid, target.uid)
	if !isOwnedUID {
		return ProcessIdentity{}, false, nil
	}

	hasVerifiedPath := false
	if binaryPath != "" {
		var path [C.PROC_PIDPATHINFO_MAXSIZE]C.char
		if C.proc_pidpath(C.int(pid), unsafe.Pointer(&path[0]), C.uint32_t(len(path))) > 0 {
			if !isSameProcessExecutablePath(C.GoString(&path[0]), binaryPath) {
				return ProcessIdentity{}, false, nil
			}

			hasVerifiedPath = true
		}
	}

	arguments, isObserved := getProcessArguments(pid)
	current, isOwnedUID := getProcessIdentity(pid, target.uid)
	if !isOwnedUID || !identity.IsSameInstance(current) {
		return ProcessIdentity{}, false, nil
	}

	if !isObserved && hasVerifiedPath {
		return ProcessIdentity{}, false, fmt.Errorf("无法读取归属程序的启动参数（进程 %d）", pid)
	}

	if len(arguments) != 2 || arguments[0] != target.binaryPath || arguments[1] != target.configPath {
		return ProcessIdentity{}, false, nil
	}

	if !hasVerifiedPath {
		return ProcessIdentity{}, false, fmt.Errorf("无法核验仍在运行的 Sunshine 程序路径（进程 %d）", pid)
	}

	return current, true, nil
}

func isSameProcessExecutablePath(actual string, expected string) bool {
	if actual == expected {
		return true
	}

	if !strings.EqualFold(actual, expected) {
		return false
	}

	actualInfo, actualErr := os.Stat(actual)
	expectedInfo, expectedErr := os.Stat(expected)

	return actualErr == nil && expectedErr == nil && os.SameFile(actualInfo, expectedInfo)
}

func getProcessIdentity(pid int, uid uint32) (ProcessIdentity, bool) {
	if pid <= 1 {
		return ProcessIdentity{}, false
	}

	var info C.struct_proc_bsdinfo
	size := C.int(unsafe.Sizeof(info))

	if C.proc_pidinfo(C.int(pid), C.PROC_PIDTBSDINFO, 0, unsafe.Pointer(&info), size) != size ||
		info.pbi_status == C.SZOMB || uint32(info.pbi_uid) != uid || uint32(info.pbi_ruid) != uid {
		return ProcessIdentity{}, false
	}

	return ProcessIdentity{
		PID:         pid,
		ParentPID:   int(info.pbi_ppid),
		StartedSec:  uint64(info.pbi_start_tvsec),
		StartedUsec: uint64(info.pbi_start_tvusec),
	}, true
}

func getProcessArguments(pid int) ([]string, bool) {
	var size C.size_t
	if C.desklink_get_process_arguments(C.int(pid), nil, &size) != 0 || size < 4 || size > maximumProcessArgumentBytes {
		return nil, false
	}

	buffer := make([]byte, int(size))
	if C.desklink_get_process_arguments(C.int(pid), (*C.char)(unsafe.Pointer(&buffer[0])), &size) != 0 || size < 4 {
		return nil, false
	}

	return parseProcessArguments(buffer[:int(size)]), true
}

func parseProcessArguments(content []byte) []string {
	if len(content) < 4 || binary.NativeEndian.Uint32(content[:4]) != 2 {
		return nil
	}

	_, remainder, hasExecutable := bytes.Cut(content[4:], []byte{0})
	if !hasExecutable {
		return nil
	}

	command, remainder, hasCommand := bytes.Cut(bytes.TrimLeft(remainder, "\x00"), []byte{0})
	config, _, hasConfig := bytes.Cut(remainder, []byte{0})

	if !hasCommand || !hasConfig {
		return nil
	}

	return []string{string(command), string(config)}
}

func signalSunshineProcess(target sunshineProcessTarget, process ProcessIdentity, signal syscall.Signal) error {
	binaryPath, err := filepath.EvalSymlinks(target.binaryPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	current, isOwned, err := getSunshineProcess(process.PID, target, binaryPath)
	if err != nil {
		return err
	}

	if !isOwned || !process.IsSameInstance(current) {
		return nil
	}

	if err := syscall.Kill(process.PID, signal); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}

	return nil
}
