package fileinput

import (
	"bytes"
	"io"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// File is one file of a file input: the core.File the platform gave (its
// name, media type, size, time and path or opener) and, for a file read
// from a folder, its path inside it.
type File struct {
	core.File
	// RelativePath is the slash-separated path of a file read from a
	// folder, starting with the folder's name ("photos/2024/a.jpg"); ""
	// for a file chosen, dropped or pasted on its own.
	RelativePath string
}

// RelativePath returns f's path inside the folder it was read from, or its
// name for a file chosen on its own.
func RelativePath(f File) string {
	if f.RelativePath != "" {
		return f.RelativePath
	}
	return f.Name
}

// FormatFileSize formats size in bytes with decimal units, as the macOS
// Finder does: "0 B", "999 B", "1.5 KB", "12 MB".
func FormatFileSize(size int64) string {
	return formatSize(size, 1000, []string{"KB", "MB", "GB", "TB", "PB", "EB"})
}

// FormatFileSizeBinary formats size in bytes with binary units: "1 KiB" is
// 1024 bytes.
func FormatFileSizeBinary(size int64) string {
	return formatSize(size, 1024, []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"})
}

func formatSize(size int64, base float64, units []string) string {
	sign := ""
	if size < 0 {
		sign, size = "-", -size
	}
	if float64(size) < base {
		return sign + strconv.FormatInt(size, 10) + " B"
	}
	v, i := float64(size)/base, 0
	for v >= base-0.05 && i < len(units)-1 {
		v /= base
		i++
	}
	s := strconv.FormatFloat(v, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return sign + s + " " + units[i]
}

// IsSystemFile reports whether name, a file or folder name, is one the
// operating system keeps for itself, which a folder read skips:
// .DS_Store, AppleDouble "._" files, Thumbs.db, desktop.ini and folders
// such as __MACOSX, .Spotlight-V100, .Trashes and $RECYCLE.BIN.
func IsSystemFile(name string) bool {
	if strings.HasPrefix(name, "._") {
		return true
	}
	switch strings.ToLower(name) {
	case ".ds_store", "thumbs.db", "ehthumbs.db", "ehthumbs_vista.db", "desktop.ini", ".localized",
		".directory", "icon\r", "__macosx", ".spotlight-v100", ".trashes", ".fseventsd",
		".temporaryitems", ".documentrevisions-v100", "$recycle.bin", "system volume information":
		return true
	}
	return false
}

// mimeOf is the media type of a file named name, from its extension.
func mimeOf(name string) string {
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		if i := strings.IndexByte(t, ';'); i >= 0 {
			t = t[:i]
		}
		return strings.TrimSpace(t)
	}
	return "application/octet-stream"
}

// typeOf is f's media type, from its name when the platform said nothing.
func typeOf(f File) string {
	t := strings.ToLower(f.MIME)
	if t == "" || t == "application/octet-stream" {
		return mimeOf(f.Name)
	}
	return t
}

// accepts reports whether f matches one of accept's entries: a media type
// ("image/png"), a family ("image/*"), an extension (".pdf" or "pdf"), or
// "*" for any. No entries accept every file.
func accepts(accept []string, f File) bool {
	if len(accept) == 0 {
		return true
	}
	name, typ := strings.ToLower(f.Name), typeOf(f)
	for _, a := range accept {
		a = strings.ToLower(strings.TrimSpace(a))
		switch {
		case a == "":
		case a == "*" || a == "*/*" || a == ".*":
			return true
		case strings.HasSuffix(a, "/*"):
			if strings.HasPrefix(typ, strings.TrimSuffix(a, "*")) {
				return true
			}
		case strings.Contains(a, "/"):
			if typ == a {
				return true
			}
		default:
			if !strings.HasPrefix(a, ".") {
				a = "." + a
			}
			if strings.HasSuffix(name, a) {
				return true
			}
		}
	}
	return false
}

// dataFile is a file held in memory, as a photo or a pasted image.
func dataFile(name, typ string, data []byte, modified time.Time) File {
	if typ == "" {
		typ = mimeOf(name)
	}
	data = slices.Clone(data)
	return File{File: core.File{
		Name: name, MIME: typ, Size: int64(len(data)), Modified: modified,
		Opener: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil },
	}}
}

// localPath is the path on disk of a file: URL, or "" for another URL.
func localPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Path == "" {
		return ""
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return `\\` + u.Host + filepath.FromSlash(p)
		}
		p = strings.TrimPrefix(p, "/")
	}
	return filepath.FromSlash(p)
}

// isDir reports whether p is a folder on disk.
func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// walk reads every regular file under the folder fsys holds, named name,
// skipping system files and folders; base is the folder's path on disk,
// "" when only fsys reads it.
func walk(fsys fs.FS, name, base string) []File {
	var out []File
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != "." {
				return fs.SkipDir
			}
			return nil
		}
		if p != "." && IsSystemFile(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		f := File{RelativePath: name + "/" + p}
		f.Name = d.Name()
		f.MIME = mimeOf(f.Name)
		if info, err := d.Info(); err == nil {
			f.Size, f.Modified = info.Size(), info.ModTime()
		}
		if base != "" {
			f.Path = filepath.Join(base, filepath.FromSlash(p))
		} else {
			rel := p
			f.Opener = func() (io.ReadCloser, error) { return fsys.Open(rel) }
		}
		out = append(out, f)
		return nil
	})
	return out
}

// walkDirectory reads a folder the user picked.
func walkDirectory(d core.Directory) []File {
	if d.Path != "" {
		name := d.Name
		if name == "" {
			name = filepath.Base(d.Path)
		}
		return walk(os.DirFS(d.Path), name, d.Path)
	}
	return walk(d, d.Name, "")
}

// walkPath reads a folder dropped from disk.
func walkPath(dir string) []File {
	return walk(os.DirFS(dir), filepath.Base(dir), dir)
}

// sameFile reports whether a and b are the same file as far as a value
// compares them: their opener is not compared.
func sameFile(a, b File) bool {
	return a.Name == b.Name && a.MIME == b.MIME && a.Size == b.Size && a.Modified.Equal(b.Modified) &&
		a.Path == b.Path && a.Temporary == b.Temporary && a.RelativePath == b.RelativePath
}

func sameFiles(a, b []File) bool { return slices.EqualFunc(a, b, sameFile) }

// keys returns an identity per file of files: its path on disk, or its
// relative path and name, made unique by its place among equal ones.
func keys(files []File) []string {
	out := make([]string, len(files))
	seen := map[string]int{}
	for i, f := range files {
		k := f.Path
		if k == "" {
			k = "\x00" + RelativePath(f) + "\x00" + strconv.FormatInt(f.Size, 10)
		}
		n := seen[k]
		seen[k]++
		if n > 0 {
			k += "\x00" + strconv.Itoa(n)
		}
		out[i] = k
	}
	return out
}
