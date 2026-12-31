package main

import "testing"

func TestRemoteCopyPath(t *testing.T) {
	for _, p := range []string{"C:/files/a.txt", "C:\\files\\a.txt", "/tmp/file", "./local.txt", "a", "sandbox:relative"} {
		if isRemoteCopyPath(p) {
			t.Errorf("local path detected as remote: %q", p)
		}
	}
	for _, p := range []string{"sandbox-id:/home/agent/file", "1234-5678:/tmp/a"} {
		if !isRemoteCopyPath(p) {
			t.Errorf("remote path detected as local: %q", p)
		}
	}
}
