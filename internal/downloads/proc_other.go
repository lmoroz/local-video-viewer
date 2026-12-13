//go:build !windows

package downloads

import (
	"os/exec"
	"sync"
)

// process is a started command. Outside Windows only the direct child is
// killed; the app ships for Windows only, this keeps the package portable
// for tests and vet.
type process struct {
	cmd    *exec.Cmd
	mu     sync.Mutex
	exited bool
}

func startProcess(cmd *exec.Cmd) (*process, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &process{cmd: cmd}, nil
}

func (p *process) kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.exited {
		_ = p.cmd.Process.Kill()
	}
}

func (p *process) wait() error {
	err := p.cmd.Wait()
	p.mu.Lock()
	p.exited = true
	p.mu.Unlock()
	return err
}
