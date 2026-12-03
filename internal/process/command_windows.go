package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

func configureCommand(cmd *exec.Cmd) {
	ext := strings.ToLower(filepath.Ext(cmd.Path))
	if ext != ".cmd" && ext != ".bat" {
		return
	}
	values := append([]string{cmd.Path}, cmd.Args[1:]...)
	var parts []string
	for i, value := range values {
		if strings.ContainsAny(value, "\"\r\n\x00") {
			cmd.Err = i18n.Errorf("argumento no compatible con un lanzador de Windows")
			return
		}
		if value == "" {
			parts = append(parts, `""`)
			continue
		}
		key := "USAGE_DESK_BATCH_ARG_" + strconv.Itoa(i)
		cmd.Env = append(cmd.Environ(), key+"="+value)
		parts = append(parts, `"%`+key+`%"`)
	}
	// Environment expansion does not recursively expand % inside the values.
	// Disable AutoRun and delayed expansion; never use CALL (which expands twice).
	cmd.Path = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	cmd.Args = []string{cmd.Path}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + strings.Join(parts, " ") + `"`}
	cmd.Cancel = func() error {
		// A batch launcher has a child process. Killing only cmd.exe leaves the
		// provider running with inherited pipes after the query has timed out.
		kill := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		if err := kill.Run(); err == nil {
			return nil
		}
		return cmd.Process.Kill()
	}
}
