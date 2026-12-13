package downloads

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// CreationFlags for every yt-dlp process:
//   - CREATE_NO_WINDOW: a console program started from the GUI app would
//     otherwise open a console window;
//   - CREATE_SUSPENDED: the process is put into its job object before its
//     first instruction runs. yt-dlp.exe is a PyInstaller onefile binary whose
//     bootloader starts a second yt-dlp.exe (Python), which starts node and
//     ffmpeg; a child started before the assignment would escape the job.
const (
	createNoWindow  = 0x08000000
	createSuspended = 0x00000004
)

var procNtResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

// process is a started command together with its whole process tree.
type process struct {
	cmd *exec.Cmd

	mu  sync.Mutex
	job windows.Handle // closed (0) once the process has been waited for
}

// startProcess starts cmd hidden, inside a job object that kills the whole
// tree when it is terminated or when its last handle closes (also when the
// app itself dies).
func startProcess(cmd *exec.Cmd) (*process, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create job object: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return nil, fmt.Errorf("configure job object: %w", err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | createSuspended}
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	fail := func(step string, err error) (*process, error) {
		_ = cmd.Process.Kill() // a suspended process can be terminated
		_ = cmd.Wait()
		windows.CloseHandle(job)
		return nil, fmt.Errorf("%s: %w", step, err)
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
	if err != nil {
		return fail("open process", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fail("assign process to job object", err)
	}
	if status, _, _ := procNtResumeProcess.Call(uintptr(h)); status != 0 {
		return fail("resume process", fmt.Errorf("NTSTATUS 0x%08x", status))
	}
	return &process{cmd: cmd, job: job}, nil
}

// kill terminates the whole process tree. It is safe to call at any time and
// more than once.
func (p *process) kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job != 0 {
		_ = windows.TerminateJobObject(p.job, 1)
	}
}

// wait waits for the process to exit and releases the job object, which
// kills any process of the tree still running.
func (p *process) wait() error {
	err := p.cmd.Wait()
	p.mu.Lock()
	if p.job != 0 {
		windows.CloseHandle(p.job)
		p.job = 0
	}
	p.mu.Unlock()
	return err
}
