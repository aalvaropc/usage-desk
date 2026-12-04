package process

import (
	"os/exec"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

// StartDetached starts a native worker with no terminal streams. The worker owns
// its lifetime and will continue after this short-lived CLI exits.
func (r Runner) StartDetached(c Command) error {
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Dir, cmd.Env = r.Dir, c.Env
	configureDetached(cmd)
	if err := cmd.Start(); err != nil {
		return i18n.Errorf("no se pudo ejecutar: %w", err)
	}
	return cmd.Process.Release()
}
