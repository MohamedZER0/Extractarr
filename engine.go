package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

var locked = errors.New("Password required or incorrect")
var corrupt = errors.New("Archive damaged, incomplete or unsupported")
var limit = errors.New("Safety limit or available disk space exceeded")
var conflict = errors.New("Destination exists or publication denied. Check for partial output before retrying.")

const maxBytes int64 = 1 << 40
const reserve = 512 << 20

type capped struct{ bytes.Buffer }

func (b *capped) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 16<<20 {
		return 0, limit
	}
	return b.Buffer.Write(p)
}

type run struct {
	ctx           context.Context
	job           *Job
	dir           *os.File
	inputs        []*os.File
	source, stage string
	count         int
	done, ceiling int64
}

func (r *run) command(action string, consume func(io.Reader) error) error {
	args := []string{action, "-mmt=2", "-bd"}
	if action == "l" {
		args = append(args, "-ba", "-slt")
	} else {
		args = append(args, "-so")
	}
	cmd := exec.CommandContext(r.ctx, "7zz", append(args, "--", r.source)...)
	cmd.ExtraFiles = r.inputs
	cmd.Env = []string{"LANG=C.UTF-8"}
	cmd.Stdin = strings.NewReader(r.job.password + "\n")
	var diag capped
	cmd.Stderr = &diag
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	err := consume(pipe)
	if err != nil {
		pipe.Close()
	}
	e = cmd.Wait()
	if e != nil && strings.Contains(strings.ToLower(diag.String()), "password") {
		return locked
	}
	if err != nil {
		return err
	}
	if e != nil {
		return corrupt
	}
	return nil
}
func (r *run) check(n int64) error {
	if n < 0 || n > r.ceiling-r.done || free(r.dir) < reserve+n {
		return limit
	}
	return r.ctx.Err()
}
func (r *run) Write(p []byte) (int, error) {
	if e := r.check(int64(len(p))); e != nil {
		return 0, e
	}
	r.done += int64(len(p))
	mu.Lock()
	r.job.Done = r.done
	mu.Unlock()
	return len(p), nil
}
func (r *run) put(name string, dir bool, n int64, crc string, src io.Reader) error {
	r.count++
	if r.count > 100000 {
		return limit
	}
	name = strings.TrimSuffix(name, "/")
	for _, s := range strings.Split(name, "/") {
		if !safe(s) {
			return invalid
		}
	}
	if n >= 0 {
		if e := r.check(n); e != nil {
			return e
		}
	}
	path := filepath.Join(r.stage, name)
	if dir {
		return os.MkdirAll(path, 0750)
	}
	if e := os.MkdirAll(filepath.Dir(path), 0750); e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if e != nil {
		return conflict
	}
	defer f.Close()
	mu.Lock()
	r.job.File = name
	mu.Unlock()
	h := crc32.NewIEEE()
	if n >= 0 {
		src = io.LimitReader(src, n)
	}
	w, e := io.Copy(io.MultiWriter(r, f, h), src)
	if e != nil {
		return e
	}
	if n >= 0 && n != w || crc != "" && fmt.Sprintf("%08X", h.Sum32()) != crc {
		return corrupt
	}
	return f.Sync()
}
func (r *run) untar(in io.Reader) error {
	tr := tar.NewReader(in)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			_, e = io.Copy(io.Discard, io.LimitReader(in, 1<<20))
			return e
		}
		if e != nil {
			return corrupt
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			return invalid
		}
		n := strings.TrimPrefix(h.Name, "./")
		if n == "" && h.Typeflag == tar.TypeDir {
			continue
		}
		if e = r.put(n, h.Typeflag == tar.TypeDir, h.Size, "", tr); e != nil {
			return e
		}
	}
}

type member struct {
	name, crc string
	size      int64
	dir       bool
}

func (r *run) unpack(a *Entry) error {
	switch a.Format {
	case "tar":
		return r.untar(r.inputs[0])
	case "tar.gz", "tar.bz2", "tar.xz":
		return r.command("x", r.untar)
	case "gz", "xz", "bz2":
		return r.command("x", func(rd io.Reader) error { return r.put(a.Base, false, -1, "", rd) })
	}
	var b capped
	if e := r.command("l", func(in io.Reader) error { _, e := io.Copy(&b.Buffer, io.LimitReader(in, 16<<20)); return e }); e != nil {
		return e
	}
	if b.Len() >= 16<<20 {
		return limit
	}
	var files []member
	var total int64
	for _, block := range strings.Split(strings.Trim(strings.TrimPrefix(strings.Trim(b.String(), "\n"), "Enter password:"), "\n"), "\n\n") {
		m := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			k, v, ok := strings.Cut(line, " = ")
			if _, dup := m[k]; !ok || dup {
				return invalid
			}
			m[k] = v
		}
		if m["Encrypted"] == "+" && r.job.password == "" {
			return locked
		}
		if m["Copy Link"] != "" || m["Alternate Stream"] == "+" || m["Symbolic Link"] != "" || m["Hard Link"] != "" || strings.Contains(m["Attributes"], " lr") {
			return invalid
		}
		n, e := strconv.ParseInt(m["Size"], 10, 64)
		if e != nil || n < 0 || n > r.ceiling-total {
			return limit
		}
		total += n
		files = append(files, member{m["Path"], m["CRC"], n, m["Folder"] == "+" || strings.HasPrefix(m["Attributes"], "D")})
	}
	// The decoder streams concatenated members. Refuse ambiguous boundaries
	// when several nonempty files lack independent checksums.
	unchecked := 0
	for _, v := range files {
		if !v.dir && v.size > 0 && v.crc == "" {
			unchecked++
		}
	}
	if unchecked > 1 {
		return errors.New("Multiple members without CRCs cannot be safely separated")
	}
	if e := r.check(total); e != nil {
		return e
	}
	mu.Lock()
	r.job.Total = total
	r.job.State = "Extracting"
	mu.Unlock()
	return r.command("x", func(in io.Reader) error {
		for _, v := range files {
			if e := r.put(v.name, v.dir, v.size, v.crc, in); e != nil {
				return e
			}
		}
		if n, e := io.Copy(io.Discard, io.LimitReader(in, 1)); n != 0 || e != nil {
			return corrupt
		}
		return nil
	})
}
func extract(ctx context.Context, j *Job) error {
	d, e := directory(j.Path)
	if e != nil {
		return invalid
	}
	defer d.Close()
	ls, e := browse(d)
	if e != nil {
		return invalid
	}
	var a *Entry
	for _, v := range ls {
		if v.Name == j.Name && v.Format != "" {
			a = v
		}
	}
	if a == nil || a.Missing || len(a.Parts) > 900 {
		return errors.New("Missing or invalid archive volumes")
	}
	if !safe(a.Base) {
		return invalid
	}
	tmp, e := os.MkdirTemp("", "volumes")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	// Only expose validated, pinned volumes as sibling paths in a private directory.
	r := &run{ctx: ctx, dir: d, job: j, source: filepath.Join(tmp, j.Name), ceiling: maxBytes}
	if a.Size < maxBytes/2000 {
		r.ceiling = a.Size*2000 + 64<<20
	}
	for i, n := range a.Parts {
		fd, e := unix.Openat(int(d.Fd()), n, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if e != nil {
			return invalid
		}
		f := os.NewFile(uintptr(fd), n)
		defer f.Close()
		s, e := f.Stat()
		if e != nil || !s.Mode().IsRegular() {
			return invalid
		}
		r.inputs = append(r.inputs, f)
		if e = os.Symlink(fmt.Sprintf("/proc/self/fd/%d", 3+i), filepath.Join(tmp, n)); e != nil {
			return e
		}
	}
	// Publish via renameat2 on the same filesystem. The decoder never writes paths.
	r.stage, e = os.MkdirTemp(ref(d), prefix)
	if e != nil {
		return errors.New("Cannot create staging directory")
	}
	defer os.RemoveAll(r.stage)
	mu.Lock()
	j.Size = a.Size
	j.Parts = a.Parts
	if strings.Contains(a.Format, "tar") || a.Format == "gz" || a.Format == "bz2" || a.Format == "xz" {
		j.State = "Extracting"
	}
	mu.Unlock()
	if e = r.unpack(a); e != nil {
		return e
	}
	items, e := os.ReadDir(r.stage)
	if e != nil || len(items) == 0 {
		return corrupt
	}
	mu.Lock()
	if ctx.Err() != nil {
		mu.Unlock()
		return ctx.Err()
	}
	j.State = "Publishing"
	j.save()
	mu.Unlock()
	move := func(from, to string) error {
		if unix.Renameat2(unix.AT_FDCWD, from, int(d.Fd()), to, unix.RENAME_NOREPLACE) != nil {
			return conflict
		}
		return nil
	}
	if !j.Here {
		if e = os.Chmod(r.stage, 0750); e != nil {
			return e
		}
		return move(r.stage, a.Base)
	}
	for _, item := range items {
		if _, e = os.Lstat(filepath.Join(ref(d), item.Name())); !os.IsNotExist(e) {
			return conflict
		}
	}
	for _, item := range items {
		if e = move(filepath.Join(r.stage, item.Name()), item.Name()); e != nil {
			return e
		}
	}
	return nil
}
