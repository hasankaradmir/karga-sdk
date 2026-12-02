// Package archive packs and unpacks package .tgz archives.
package archive

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Limits bounds what Unpack accepts from an untrusted archive.
type Limits struct {
	MaxBytes int64
	MaxFiles int
}

// DefaultLimits is used for package archives.
var DefaultLimits = Limits{MaxBytes: 32 << 20, MaxFiles: 10000}

// IgnoreFile lists patterns, one per line, of paths left out of a package directory. "#" starts a
// comment; a trailing "/" matches directories only. A pattern matches the slash-separated relative
// path or any single path element, as path.Match does. .git and the ignore file itself are always left out.
// shortcut: no "**" and no "!" negation; add them if packages need finer rules.
const IgnoreFile = ".kargaignore"

// ReadDir returns the regular files of a package directory keyed by slash-separated relative path.
// It applies IgnoreFile and the same limits Unpack applies, so a directory and its archive load alike.
func ReadDir(dir string, lim Limits) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := walk(dir, lim, func(rel string, _ fs.FileInfo, data []byte) error {
		files[rel] = data
		return nil
	})
	return files, err
}

// readAtMost reads the file name of fsys, at most n+1 bytes (one more than allowed shows it is too large).
func readAtMost(fsys fs.FS, name string, n int64) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only
	return io.ReadAll(io.LimitReader(f, max(n, 0)+1))
}

// Pack writes dir as a gzip-compressed tar with entries under "<base name of dir>/".
// It packs what ReadDir reads. Output is byte-for-byte reproducible: sorted entries, zero timestamps
// and owners, normalized modes.
func Pack(dir string, w io.Writer, lim Limits) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	prefix := filepath.Base(abs)

	gz := gzip.NewWriter(w) // empty Name and zero ModTime in the gzip header
	tw := tar.NewWriter(gz)
	err = walk(abs, lim, func(rel string, info fs.FileInfo, data []byte) error {
		mode := int64(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     path.Join(prefix, rel),
			Mode:     mode,
			Size:     int64(len(data)),
			ModTime:  time.Unix(0, 0),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// walk calls fn for every packaged file of dir in lexical order.
func walk(dir string, lim Limits, fn func(rel string, info fs.FileInfo, data []byte) error) error {
	fsys := os.DirFS(dir)
	ignore, err := readIgnore(fsys)
	if err != nil {
		return err
	}
	budget := &walkBudget{}
	// WalkDir visits entries in lexical order.
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skip, err := skipEntry(p, d, ignore); skip {
			return err
		}
		if !d.Type().IsRegular() {
			// Symlinks could point outside the package (e.g. files/ -> /etc).
			return fmt.Errorf("%s: only regular files can be packaged", p)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := budget.read(fsys, p, lim)
		if err != nil {
			return err
		}
		return fn(p, info, data)
	})
}

// skipEntry reports whether walk passes over entry p: the root, a directory (an ignored one with
// fs.SkipDir, so its files are not visited) and an ignored file.
func skipEntry(p string, d fs.DirEntry, ignore []string) (skip bool, err error) {
	switch {
	case p == ".":
		return true, nil
	case ignored(p, d.IsDir(), ignore) && d.IsDir():
		return true, fs.SkipDir
	case ignored(p, d.IsDir(), ignore), d.IsDir():
		return true, nil
	}
	return false, nil
}

// walkBudget is how many files and bytes a walk has read so far.
type walkBudget struct {
	count int
	total int64
}

// read reads file p, refusing more files or bytes than lim allows. The limit counts what is read:
// a file growing after Info cannot get past it.
func (b *walkBudget) read(fsys fs.FS, p string, lim Limits) ([]byte, error) {
	if b.count++; b.count > lim.MaxFiles {
		return nil, fmt.Errorf("package has more than %d files; list unneeded ones in %s", lim.MaxFiles, IgnoreFile)
	}
	data, err := readAtMost(fsys, p, lim.MaxBytes-b.total)
	if err != nil {
		return nil, err
	}
	if b.total += int64(len(data)); b.total > lim.MaxBytes {
		return nil, fmt.Errorf("package is larger than %d bytes; list unneeded files in %s", lim.MaxBytes, IgnoreFile)
	}
	return data, nil
}

func readIgnore(fsys fs.FS) ([]string, error) {
	data, err := fs.ReadFile(fsys, IgnoreFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pats []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			pats = append(pats, line)
		}
	}
	return pats, nil
}

func ignored(p string, isDir bool, pats []string) bool {
	if p == IgnoreFile || (isDir && path.Base(p) == ".git") {
		return true
	}
	for _, pat := range pats {
		dirOnly := strings.HasSuffix(pat, "/")
		pat = strings.TrimSuffix(pat, "/")
		if dirOnly && !isDir {
			continue
		}
		if ok, _ := path.Match(pat, p); ok {
			return true
		}
		if ok, _ := path.Match(pat, path.Base(p)); ok {
			return true
		}
	}
	return false
}

// Unpack reads a package archive into memory, keyed by path with the single top-level directory removed.
// It rejects anything that could escape the package or exhaust memory.
func Unpack(r io.Reader, lim Limits) (map[string][]byte, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("not a gzip archive: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)

	u := unpacker{lim: lim, files: map[string][]byte{}}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return u.files, nil
		}
		if err != nil {
			return nil, err
		}
		if err := u.add(tr, hdr); err != nil {
			return nil, err
		}
	}
}

// unpacker is what Unpack read so far: the files, and what counts toward the limits.
type unpacker struct {
	lim     Limits
	files   map[string][]byte
	total   int64
	entries int
	top     string
}

// add reads entry hdr of tr into the files, refusing what the limits or the package layout do not
// allow. Every entry counts toward the limits, skipped ones too: tar still inflates their bodies.
func (u *unpacker) add(tr *tar.Reader, hdr *tar.Header) error {
	u.entries++
	u.total += hdr.Size
	if err := checkLimits(u.entries, u.total, hdr.Size, u.lim); err != nil {
		return err
	}
	skip, err := entryKind(hdr)
	if err != nil || skip {
		return err
	}
	dir, rel, err := entryPath(hdr.Name)
	if err != nil {
		return err
	}
	if err := checkTop(&u.top, dir, hdr.Name); err != nil {
		return err
	}
	if _, dup := u.files[rel]; dup {
		return fmt.Errorf("%s: duplicate entry", hdr.Name)
	}
	data, err := io.ReadAll(io.LimitReader(tr, hdr.Size))
	if err != nil {
		return err
	}
	u.files[rel] = data
	return nil
}

// checkLimits refuses an archive past lim after entries entries of total bytes, the last of size.
func checkLimits(entries int, total, size int64, lim Limits) error {
	if entries > lim.MaxFiles {
		return fmt.Errorf("archive has more than %d files", lim.MaxFiles)
	}
	if size < 0 || total > lim.MaxBytes {
		return fmt.Errorf("archive is larger than %d bytes", lim.MaxBytes)
	}
	return nil
}

// entryKind refuses an entry that is not a regular file or a directory, and reports one Unpack
// passes over: a directory, or macOS tar's AppleDouble metadata ("._name"), never package content.
func entryKind(hdr *tar.Header) (skip bool, err error) {
	switch hdr.Typeflag {
	case tar.TypeDir:
		return true, nil
	case tar.TypeReg:
		return strings.HasPrefix(path.Base(hdr.Name), "._"), nil
	}
	return false, fmt.Errorf("%s: only regular files are allowed in a package archive", hdr.Name)
}

// entryPath splits an entry's name into its top-level directory and its path below it, refusing a
// path that is absolute, uses backslashes or escapes the package.
func entryPath(name string) (dir, rel string, err error) {
	if strings.Contains(name, `\`) || path.IsAbs(name) {
		return "", "", fmt.Errorf("%s: invalid path in archive", name)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", "", fmt.Errorf("%s: path escapes the package", name)
	}
	dir, rel, ok := strings.Cut(clean, "/")
	if !ok {
		return "", "", fmt.Errorf("%s: files must be inside a single top-level directory", name)
	}
	return dir, rel, nil
}

// checkTop refuses entry name in a top-level directory dir other than the first entry's (*top).
func checkTop(top *string, dir, name string) error {
	if *top == "" {
		*top = dir
		return nil
	}
	if dir != *top {
		return fmt.Errorf("%s: archive has more than one top-level directory", name)
	}
	return nil
}

// ContentDigest returns "sha256:<hex>" of the files of a package: their paths and contents, in
// path order. It does not depend on how the files were read (a directory, an archive however it
// was compressed), so the same package always has the same digest.
func ContentDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		// Each length is written before what it measures, so no two packages hash the same bytes.
		_, _ = fmt.Fprintf(h, "%d:%s%d:", len(p), p, len(files[p]))
		_, _ = h.Write(files[p])
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
