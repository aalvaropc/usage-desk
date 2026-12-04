package cli

import (
	"os"

	"github.com/aalvaropc/usage-desk/internal/process"
)

const backgroundRefreshEnv = "USAGE_BACKGROUND_REFRESH"

func (a *app) startRefresh() error {
	if a.env.StartRefresh != nil {
		return a.env.StartRefresh()
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	return (process.Runner{Dir: a.workDir()}).StartDetached(process.Command{
		Path: path, Args: []string{"--fresh", "--json"},
		Env: append(process.Environ(backgroundRefreshEnv), backgroundRefreshEnv+"=1"),
	})
}
