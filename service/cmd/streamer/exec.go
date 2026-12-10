package main

import (
	"bytes"
	"os/exec"
)

func execPath(cmd string, args []string, input []byte) error {
	c := exec.Command(cmd, args...)
	c.Stdin = bytes.NewReader(input)
	return c.Run()
}
