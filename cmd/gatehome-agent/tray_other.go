//go:build !windows

package main

import "context"

func showInfoMessageBox(_, _ string, _ bool) {}

func runWithTray(_ context.Context, _ context.CancelFunc, _ string, _ chan<- struct{}, worker func(updateStatus func(statusLine, tooltip string))) {
	worker(func(_, _ string) {})
}
