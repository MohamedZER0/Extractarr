package main

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVolumes(t *testing.T) {
	p := t.TempDir()
	for _, n := range strings.Fields("A.part1.rar A.part2.rar A.part3.rar B.part01.rar B.part02.rar C.part001.rar C.part002.rar D.rar D.r00 D.r01 E.7z.001 E.7z.002 F.7z.002 G.part1.rar G.part3.rar") {
		if e := os.WriteFile(filepath.Join(p, n), []byte("x"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	f, _ := os.Open(p)
	defer f.Close()
	ls, e := browse(f)
	if e != nil || len(ls) != 7 {
		t.Fatal(e, len(ls))
	}
	for _, a := range ls {
		if a.Missing != (a.Base == "F" || a.Base == "G") || a.Size != int64(len(a.Parts)) {
			t.Fatal(a)
		}
	}
}
func TestExtract(t *testing.T) {
	p := t.TempDir()
	roots = []string{p}
	if e := os.Symlink("/", p+"/link"); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"/", p + "/..", p + "/link"} {
		if _, e := directory(s); e == nil {
			t.Fatal(s)
		}
	}
	for i, n := range []string{"folder/file", "../escape", "/absolute", "link/file"} {
		f, e := os.Create(p + "/data.zip")
		if e != nil {
			t.Fatal(e)
		}
		w := zip.NewWriter(f)
		v, _ := w.Create(n)
		v.Write([]byte("example"))
		w.Close()
		f.Close()
		j := &Job{Path: p, Name: "data.zip", Here: true}
		if db == nil {
			initQueue(":memory:")
		}
		e = extract(context.Background(), j)
		if i == 0 {
			if e != nil {
				t.Fatal(e)
			}
			if e = extract(context.Background(), j); !errors.Is(e, conflict) {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal(n)
		}
	}
	if _, e := os.Stat(p + "/data.zip"); e != nil {
		t.Fatal(e)
	}
}
func TestEncryptedSplit(t *testing.T) {
	p := t.TempDir()
	roots = []string{p}
	os.WriteFile(p+"/sample", []byte("hello"), 0600)
	cmd := exec.Command("7zz", "a", "-p", "-mhe", "-v80b", "game.7z", "sample")
	cmd.Dir = p
	cmd.Stdin = strings.NewReader("example\nexample\n")
	if e := cmd.Run(); e != nil {
		t.Fatal(e)
	}
	if db == nil {
		initQueue(":memory:")
	}
	j := &Job{Path: p, Name: "game.7z.001", password: "wrong"}
	if e := extract(context.Background(), j); e != locked {
		t.Fatal(e)
	}
	j.password = "example"
	if e := extract(context.Background(), j); e != nil {
		t.Fatal(e)
	}
	if data, _ := os.ReadFile(p + "/game/sample"); string(data) != "hello" {
		t.Fatal(string(data))
	}
}
