package main

import (
	"errors"
	"net/url"
	"os"
	"testing"
)

func TestClassifyHTTP(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{200, "OK"}, {204, "OK"}, {301, "OK"}, {302, "OK"}, {304, "OK"},
		{403, "BANNED"}, {429, "BANNED"},
		{404, "HTTP_ERR"}, {500, "HTTP_ERR"}, {502, "HTTP_ERR"}, {0, "HTTP_ERR"},
	}
	for _, c := range cases {
		if got := classifyHTTP(c.code); got != c.want {
			t.Errorf("classifyHTTP(%d) = %s, want %s", c.code, got, c.want)
		}
	}
}

func TestIsTimeout(t *testing.T) {
	if !isTimeout(os.ErrDeadlineExceeded) {
		t.Error("os.ErrDeadlineExceeded должен быть timeout")
	}
	if !isTimeout(&url.Error{Op: "Get", URL: "https://x/", Err: os.ErrDeadlineExceeded}) {
		t.Error("url.Error с deadline должен быть timeout")
	}
	if isTimeout(errors.New("connection reset by peer")) {
		t.Error("обрыв соединения не должен быть timeout")
	}
	if isTimeout(nil) {
		t.Error("nil не timeout")
	}
}
