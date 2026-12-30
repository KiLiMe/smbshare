//go:build linux

package ui

import (
	"reflect"
	"testing"
)

func TestSplitDesktop(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"KDE", []string{"KDE"}},
		{"ubuntu:GNOME", []string{"UBUNTU", "GNOME"}},
		{"X-Cinnamon", []string{"CINNAMON"}},
		{"", []string{}},
		{" : ", []string{}},
	}
	for _, c := range cases {
		if got := splitDesktop(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitDesktop(%q) = %v, 期望 %v", c.in, got, c.want)
		}
	}
}

func TestDesktopPicker(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"KDE", "kdialog"},
		{"ubuntu:GNOME", "zenity"},
		{"X-Cinnamon", "zenity"},
		{"sway", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := desktopPicker(c.in); got != c.want {
			t.Errorf("desktopPicker(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

// TestCurrentDesktop 锁住「XDG_CURRENT_DESKTOP 空着时退回 KDE_FULL_SESSION」这条，
// 少了它 KDE 会话里第二层就永远不生效。
func TestCurrentDesktop(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu:GNOME")
	t.Setenv("KDE_FULL_SESSION", "true")
	if got := currentDesktop(); got != "ubuntu:GNOME" {
		t.Errorf("有 XDG_CURRENT_DESKTOP 时应当用它，得到 %q", got)
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	if got := currentDesktop(); got != "KDE" {
		t.Errorf("退回 KDE_FULL_SESSION 时应当是 KDE，得到 %q", got)
	}
	t.Setenv("KDE_FULL_SESSION", "")
	if got := currentDesktop(); got != "" {
		t.Errorf("两个都没设时应当为空，得到 %q", got)
	}
}

func TestPickerArgs(t *testing.T) {
	cases := []struct {
		bin, title, start string
		want              []string
	}{
		{"kdialog", "选目录", "/home/a", []string{"--title", "选目录", "--getexistingdirectory", "/home/a"}},
		{"kdialog", "选目录", "", []string{"--title", "选目录", "--getexistingdirectory"}},
		{"zenity", "选目录", "/home/a", []string{"--file-selection", "--directory", "--title=选目录", "--filename=/home/a"}},
		{"zenity", "选目录", "", []string{"--file-selection", "--directory", "--title=选目录"}},
	}
	for _, c := range cases {
		if got := pickerArgs(c.bin, c.title, c.start); !reflect.DeepEqual(got, c.want) {
			t.Errorf("pickerArgs(%q,%q,%q) = %v, 期望 %v", c.bin, c.title, c.start, got, c.want)
		}
	}
}
