package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestOptions(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"-h"}, 0, "repldemo"}, {[]string{"--help"}, 0, "repldemo"}, {[]string{"-help"}, 0, "repldemo"},
		{[]string{"-v"}, 0, "repldemo"}, {[]string{"--version"}, 0, "repldemo"},
		{[]string{"-l"}, 0, "Redistribution"}, {[]string{"--license"}, 0, "Redistribution"},
		{[]string{"-nope"}, 2, ""}, {[]string{"extra"}, 2, ""},
	} {
		var out, errw bytes.Buffer
		code := run(context.Background(), c.args, &out, &errw)
		if code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%v: exit %d, out %q, err %q", c.args, code, out.String(), errw.String())
		}
		if code != 0 && (!strings.HasPrefix(errw.String(), "repldemo: ") || strings.Count(errw.String(), "\n") != 1) {
			t.Errorf("%v: error output %q", c.args, errw.String())
		}
	}
}

func TestTheme(t *testing.T) {
	for _, name := range []string{"default", "yellow", "example.css"} {
		if _, err := theme(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"", "nope", "missing.css"} {
		if _, err := theme(name); err == nil {
			t.Errorf("%q: no error", name)
		}
	}
}
