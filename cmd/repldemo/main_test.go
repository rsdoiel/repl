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
		code := run(context.Background(), c.args, strings.NewReader(""), &out, &errw)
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

func TestScriptFromStandardInput(t *testing.T) {
	for _, c := range []struct {
		in, out, err string
		code         int
	}{
		{"/count 2\nhello\n//etc\n", "1\n2\nhello\n/etc\n", "", 0},
		{"/help count\n", "/count N", "", 0},
		{"/quit\nnot reached\n", "", "", 0},
		{"/nope\n", "", "repldemo: line 1: unknown command /nope\n", 2},
		{"/count x\n", "", "repldemo: line 1: usage: /count N\n", 2},
		{"/theme missing.css\n", "", "no such file", 66},
		{"/run sh -c 'exit 3'\n", "", "repldemo: line 1: exit status 3\n", 3},
	} {
		var out, errw bytes.Buffer
		code := run(context.Background(), nil, strings.NewReader(c.in), &out, &errw)
		if code != c.code || !strings.Contains(out.String(), c.out) || !strings.Contains(errw.String(), c.err) {
			t.Errorf("%q: exit %d, out %q, err %q", c.in, code, out.String(), errw.String())
		}
		if strings.Contains(out.String(), "not reached") {
			t.Errorf("%q: the script did not stop", c.in)
		}
	}
}
