package runtimeintegrity

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type ExtractLimits struct {
	Entries int
	Bytes   int64
}

type extractor struct {
	root string
	left ExtractLimits
}

func (e *extractor) entry(name string, mode os.FileMode, size int64, r io.Reader) error {
	e.left.Entries--
	name = strings.TrimSuffix(name, "/")
	if e.left.Entries < 0 || size < 0 || size > e.left.Bytes || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
		return fmt.Errorf("unsafe or oversized archive entry: %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part {
			return fmt.Errorf("unsafe archive path: %q", name)
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return fmt.Errorf("reserved archive path: %q", name)
		}
	}
	dst := filepath.Join(e.root, filepath.FromSlash(name))
	if mode.IsDir() {
		return os.MkdirAll(dst, 0755)
	}
	if !mode.IsRegular() {
		return fmt.Errorf("unsupported archive entry type: %q", name)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|mode.Perm()&0755)
	if err != nil {
		return err
	}
	n, err := io.CopyN(out, r, size)
	closeErr := out.Close()
	e.left.Bytes -= n
	if err != nil {
		return err
	}
	return closeErr
}

// Extract verifies the opened archive and returns a new staging directory.
// The caller owns the directory and must remove it or install it safely.
func Extract(archive, digest, format, parent string, limits ExtractLimits) (string, error) {
	if limits.Entries <= 0 || limits.Bytes <= 0 {
		return "", fmt.Errorf("invalid extraction limits")
	}
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := Verify(f, digest); err != nil {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	root, err := os.MkdirTemp(parent, ".runtime-stage-*")
	if err != nil {
		return "", err
	}
	e := extractor{root: root, left: limits}
	switch format {
	case "zip":
		err = e.zip(f)
	case "tar.gz":
		err = e.tarGzip(f)
	default:
		err = fmt.Errorf("unsupported archive format")
	}
	if err != nil {
		os.RemoveAll(root)
		return "", err
	}
	return root, nil
}

func (e *extractor) zip(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return err
	}
	for _, item := range z.File {
		if item.UncompressedSize64 > uint64(e.left.Bytes) {
			return fmt.Errorf("expanded size limit exceeded")
		}
		r, err := item.Open()
		if err != nil {
			return err
		}
		err = e.entry(item.Name, item.Mode(), int64(item.UncompressedSize64), r)
		if err == nil {
			var extra [1]byte
			n, end := r.Read(extra[:])
			if n != 0 || end != io.EOF {
				err = fmt.Errorf("invalid ZIP entry length or checksum: %v", end)
			}
		}
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *extractor) tarGzip(f *os.File) error {
	g, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer g.Close()
	t := tar.NewReader(g)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			return fmt.Errorf("unsupported TAR entry type")
		}
		if err := e.entry(h.Name, h.FileInfo().Mode(), h.Size, t); err != nil {
			return err
		}
	}
}
