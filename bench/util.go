package main

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func runtimeNumCPU() int { return runtime.NumCPU() }

// genName — имя исполняемого файла генератора с учётом ОС.
func genName() string {
	if runtime.GOOS == "windows" {
		return "ipcgen.exe"
	}
	return "ipcgen"
}

// capture запускает программу и возвращает весь её вывод (stdout+stderr).
// Отключаем лишние переменные окружения Go, чтобы они не влияли на замер.
func capture(path string, args ...string) (string, error) {
	cmd := exec.Command(path, args...)
	cmd.Env = append(os.Environ(), "GODEBUG=")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	err := cmd.Run()
	return buf.String(), err
}
