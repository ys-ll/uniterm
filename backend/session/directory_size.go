package session

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// LocalDirectorySize sums logical file sizes without following symlinks.
func LocalDirectorySize(ctx context.Context, dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if p == dir {
			return fmt.Errorf("not a directory: %s", dir)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

type remoteLister interface {
	ListRemote(string) (FileListResult, error)
}

// RemoteDirectorySize reads one directory at a time. SFTP and SCP normally
// update cwd on ListRemote, which would redirect subsequent pane operations.
func RemoteDirectorySize(ctx context.Context, remote remoteLister, dir string) (int64, error) {
	list := remote.ListRemote
	switch s := remote.(type) {
	case *LocalFileSession:
		return LocalDirectorySize(ctx, s.remoteOSPath(s.resolveRemote(dir)))
	case *SFTPSession:
		if err := s.requireClient(); err != nil {
			return 0, err
		}
		list = func(p string) (FileListResult, error) {
			readCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			entries, err := s.sftpClient.ReadDirContext(readCtx, p)
			if err != nil {
				return FileListResult{}, err
			}
			result := FileListResult{Dir: p}
			for _, e := range entries {
				if e.IsDir() || e.Mode().IsRegular() {
					result.Files = append(result.Files, FileItem{Name: e.Name(), IsDir: e.IsDir(), Size: e.Size()})
				}
			}
			return result, nil
		}
	case *SCPSession:
		list = func(p string) (FileListResult, error) { return s.listRemote(p, false) }
	}
	pending := []string{dir}
	var total int64
	for len(pending) > 0 {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		last := len(pending) - 1
		current := pending[last]
		pending = pending[:last]
		result, err := list(current)
		if err != nil {
			return 0, err
		}
		// Unmounted SMB shares and S3 buckets return the virtual root for any path.
		if result.Dir == "/" && current != "/" {
			return 0, fmt.Errorf("open the share or bucket before calculating its size")
		}
		for _, entry := range result.Files {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			if entry.Name == "." || entry.Name == ".." || strings.HasPrefix(entry.Mode, "l") || strings.HasPrefix(entry.Mode, "L") {
				continue
			}
			if entry.IsDir {
				if entry.Name == "" || strings.Contains(entry.Name, "/") {
					return 0, fmt.Errorf("invalid directory entry %q", entry.Name)
				}
				pending = append(pending, joinRemotePath(current, entry.Name))
			} else {
				total += entry.Size
			}
		}
	}
	return total, ctx.Err()
}
