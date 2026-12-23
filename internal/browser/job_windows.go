//go:build windows

package browser

import (
	"syscall"
	"unsafe"
)

var (
	kernel32Job            = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObject    = kernel32Job.NewProc("CreateJobObjectW")
	procSetInformationJob  = kernel32Job.NewProc("SetInformationJobObject")
	procAssignProcessToJob = kernel32Job.NewProc("AssignProcessToJobObject")
)

const (
	jobInfoClassExtendedLimit = 9
	jobLimitKillOnJobClose    = 0x00002000
	processSetQuota           = 0x0100
	processTerminate          = 0x0001
)

type jobBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobIOCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobExtendedLimitInformation struct {
	BasicLimitInformation jobBasicLimitInformation
	IOCounters            jobIOCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// browserJobForProcess puts a freshly launched browser (and every child it
// spawns) into a kill-on-close Job Object. Closing the returned handle — or
// the browser's owner process dying — terminates the whole browser tree, so
// no helper process outlives a killed CLI, server or daemon.
func browserJobForProcess(pid int) uintptr {
	job, _, _ := procCreateJobObject.Call(0, 0)
	if job == 0 {
		return 0
	}
	var info jobExtendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobLimitKillOnJobClose
	if r, _, _ := procSetInformationJob.Call(job, jobInfoClassExtendedLimit, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	defer syscall.CloseHandle(h)
	if r, _, _ := procAssignProcessToJob.Call(job, uintptr(h)); r == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	return job
}

func closeBrowserJob(handle uintptr) {
	if handle != 0 {
		_ = syscall.CloseHandle(syscall.Handle(handle))
	}
}
