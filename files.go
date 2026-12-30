package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Entry struct {
	Name, Format, Base string
	Dir, Missing       bool
	Size, Modified     int64
	Parts              []string
}

var roots []string
var formats = strings.Fields("tar.gz tar.bz2 tar.xz rar 7z zip tar gz bz2 xz")
var volume = regexp.MustCompile(`(?i)^(.+?)(?:\.part([0-9]+)\.rar|\.r([0-9]{2,})|\.7z\.([0-9]{3,}))$`)

const prefix = ".extractarr-"

var invalid = errors.New("invalid or inaccessible path")

func safe(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.HasPrefix(s, prefix) && !strings.ContainsAny(s, "/\\:\x00\r\n") && utf8.ValidString(s)
}
func directory(p string) (*os.File, error) {
	for _, root := range roots {
		if p == root || strings.HasPrefix(p, root+"/") {
			f, e := os.Open(root)
			if e != nil {
				return nil, e
			}
			if p == root {
				return f, nil
			}
			for _, n := range strings.Split(p[len(root)+1:], "/") {
				if !safe(n) {
					f.Close()
					return nil, invalid
				}
				fd, e := unix.Openat(int(f.Fd()), n, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
				f.Close()
				if e != nil {
					return nil, e
				}
				f = os.NewFile(uintptr(fd), filepath.Join(f.Name(), n))
			}
			return f, nil
		}
	}
	return nil, invalid
}
func ref(f *os.File) string { return fmt.Sprintf("/proc/self/fd/%d", f.Fd()) }
func free(f *os.File) int64 {
	var s unix.Statfs_t
	if unix.Fstatfs(int(f.Fd()), &s) != nil {
		return 0
	}
	return int64(s.Bavail) * s.Bsize
}
func identify(n string) (base, format, key string, i int) {
	low := strings.ToLower(n)
	if m := volume.FindStringSubmatch(n); m != nil {
		for j, v := range m[2:] {
			if v != "" {
				k, _ := strconv.Atoi(v)
				if j == 1 {
					k += 2
				}
				return m[1], []string{"rar", "rar", "7z"}[j], m[1] + []string{"#part", "#legacy", "#split"}[j], k
			}
		}
	}
	for _, ext := range formats {
		if strings.HasSuffix(low, "."+ext) {
			b := n[:len(n)-len(ext)-1]
			if ext == "rar" {
				return b, ext, b + "#legacy", 1
			}
			return b, ext, n, 1
		}
	}
	return "", "", n, 1
}
func browse(f *os.File) ([]*Entry, error) {
	ls, e := os.ReadDir(ref(f))
	if e != nil {
		return nil, e
	}
	out := []*Entry{}
	groups := map[string]*Entry{}
	for _, d := range ls {
		n := d.Name()
		s, e := d.Info()
		if e != nil || !safe(n) || (!s.IsDir() && !s.Mode().IsRegular()) {
			continue
		}
		a := &Entry{Name: n, Dir: s.IsDir(), Modified: s.ModTime().Unix()}
		if !a.Dir {
			b, x, key, i := identify(n)
			a.Base = b
			a.Format = x
			if x != "" {
				if old := groups[key]; old != nil {
					a = old
				} else {
					groups[key] = a
					out = append(out, a)
				}
				a.Parts = append(a.Parts, n)
				a.Size += s.Size()
				if i == 1 {
					a.Name = n
				}
				continue
			}
			a.Size = s.Size()
		}
		out = append(out, a)
	}
	for _, a := range groups {
		sort.Slice(a.Parts, func(i, j int) bool {
			_, _, _, x := identify(a.Parts[i])
			_, _, _, y := identify(a.Parts[j])
			return x < y
		})
		for i, n := range a.Parts {
			_, _, _, k := identify(n)
			if k != i+1 {
				a.Missing = true
			}
		}
	}
	return out, nil
}
