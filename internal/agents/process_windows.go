package agents

import (
	"errors"
	"os/exec"

	"github.com/monkeyWie/goswarm/internal/system"
)

func isolateProcess(cmd *exec.Cmd) { system.HideConsole(cmd) }

func lookupExecutable(command string) (string, error) {
	path, err := system.LookNativePath(command)
	if errors.Is(err, system.ErrScriptLauncher) {
		return "", errors.New("请配置 Agent 的 .exe 或使用 node.exe 加脚本路径启动，避免通过 shell 解释参数")
	}
	return path, err
}
