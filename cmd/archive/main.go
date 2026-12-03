// Command archive packages a quiesced application data set for host backup scripts.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"kiettran.site/portfolio/internal/backupfile"
)

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 6 && args[0] == "pack":
		err = pack(args[1], args[2], args[3], args[4], args[5])
	case len(args) == 4 && args[0] == "unpack":
		err = unpack(args[1], args[2], args[3])
	default:
		err = errors.New("usage: portfolio-archive pack ROOT SNAPSHOT OUTPUT RELEASE COMPOSE | unpack ARCHIVE SHA256 NEW_DATA_DIR")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func pack(root, snapshot, output, release, compose string) error {
	stage, err := os.CreateTemp(filepath.Dir(output), ".archive-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	defer stage.Close()
	gz := gzip.NewWriter(stage)
	tw := tar.NewWriter(gz)
	for name, source := range map[string]string{"portfolio.db": snapshot, "compose.yaml": compose} {
		if err := writeFile(tw, name, source); err != nil {
			return err
		}
	}
	data := []byte(release + "\n")
	if err := tw.WriteHeader(&tar.Header{Name: "release.txt", Typeflag: tar.TypeReg, Mode: 0600, Size: int64(len(data))}); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	for _, group := range []string{"media", "private"} {
		sourceRoot := filepath.Join(root, group)
		if _, err := os.Lstat(sourceRoot); errors.Is(err, os.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(sourceRoot, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, name)
			if err != nil {
				return err
			}
			relative := filepath.ToSlash(rel)
			if !allowed(relative) {
				return fmt.Errorf("unsupported backup entry %q", relative)
			}
			return writeFile(tw, relative, name)
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	return backupfile.Publish(stage.Name(), output)
}

func writeFile(tw *tar.Writer, name, source string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("backup entry %q is not a regular file", name)
	}
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0600, Size: info.Size()}); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

func allowed(name string) bool {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00\r\n") {
		return false
	}
	switch name {
	case "portfolio.db", "release.txt", "compose.yaml":
		return true
	}
	return strings.HasPrefix(name, "media/") || strings.HasPrefix(name, "private/")
}

func unpack(archive, digest, destination string) error {
	expected, err := hex.DecodeString(digest)
	if err != nil || len(expected) != sha256.Size {
		return errors.New("invalid SHA-256 checksum")
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return errors.New("backup checksum mismatch")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	if err := os.Mkdir(destination, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || !allowed(header.Name) || seen[header.Name] {
			return fmt.Errorf("invalid backup entry %q", header.Name)
		}
		seen[header.Name] = true
		if err := root.MkdirAll(path.Dir(header.Name), 0700); err != nil {
			return err
		}
		if err := extract(root, tr, header.Name); err != nil {
			return err
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return err
	}
	if !seen["portfolio.db"] || !seen["release.txt"] || !seen["compose.yaml"] {
		return errors.New("backup is missing its database or release metadata")
	}
	return nil
}

func extract(root *os.Root, r io.Reader, name string) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}
