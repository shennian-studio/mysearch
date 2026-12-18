package main

// showCommandHelp 已知命令分支补测（未知命令走 os.Exit，不测）。

import "testing"

func TestShowCommandHelpKnown(t *testing.T) {
	// 已知命令 → 打印 Usage，不 panic
	showCommandHelp("search")
	showCommandHelp("status")
}
