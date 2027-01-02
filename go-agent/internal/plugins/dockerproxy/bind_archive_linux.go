package dockerproxy

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"golang.org/x/sys/unix"
)

var errBindArchive = errors.New("managed Docker bind could not be archived")

func bindToken(source string) string {
	return fmt.Sprintf("mount-%x", sha256.Sum256([]byte(filepath.Clean(source))))
}

// Resolve the opaque selector against the actual mounts of this Compose
// project (including stopped containers). Never open a path supplied by RPC.
func (h *handler) mountedSource(ctx context.Context, app, workspace, token string) (string, error) {
	if len(token) != len("mount-")+64 || !strings.HasPrefix(token, "mount-") {
		return "", errBindArchive
	}
	ids, err := h.runner.Run(ctx, "", "ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.project="+app, "--filter", "label=com.docker.compose.project.working_dir="+workspace)
	if err != nil {
		return "", errBindArchive
	}
	for _, id := range strings.Fields(string(ids)) {
		if _, err := hex.DecodeString(id); err != nil || len(id) != 64 {
			return "", errBindArchive
		}
		raw, err := h.runner.Run(ctx, "", "container", "inspect", "--format", `{{json .Mounts}}`, id)
		if err != nil {
			return "", errBindArchive
		}
		var mounts []struct{ Type, Source string }
		if json.Unmarshal(raw, &mounts) != nil {
			return "", errBindArchive
		}
		for _, m := range mounts {
			if m.Type != "bind" || !filepath.IsAbs(m.Source) {
				continue
			}
			src := filepath.Clean(m.Source)
			stage := filepath.Join(workspace, pluginsdk.DockerVolumeStagingDir)
			if src == "/" || src == stage || strings.HasPrefix(stage, src+"/") || strings.HasPrefix(src, stage+"/") {
				continue
			}
			if bindToken(src) == token {
				return src, nil
			}
			rel, err := filepath.Rel(workspace, src)
			if err == nil && filepath.IsLocal(rel) && bindToken(rel) == token {
				return src, nil
			}
		}
	}
	return "", errBindArchive
}

func (h *handler) archiveBind(ctx context.Context, app, workspace, token string) (Response, error) {
	source, err := h.mountedSource(ctx, app, workspace, token)
	if err != nil {
		return Response{}, err
	}
	// The plugin creates its own staging directory. Pin it below the managed
	// workspace and never open an existing archive for writing as root.
	fd, err := unix.Openat2(unix.AT_FDCWD, filepath.Join(workspace, pluginsdk.DockerVolumeStagingDir), &unix.OpenHow{Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return Response{}, errBindArchive
	}
	defer unix.Close(fd)
	stage, err := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return Response{}, errBindArchive
	}
	defer stage.Close()
	tmp := ".bind-" + rand.Text()
	out, err := stage.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Response{}, errBindArchive
	}
	defer stage.Remove(tmp)
	defer out.Close()
	tw := tar.NewWriter(out)
	if err := writeBindTree(ctx, tw, unix.AT_FDCWD, source, "data", true); err != nil {
		return Response{}, errBindArchive
	}
	if tw.Close() != nil || out.Sync() != nil {
		return Response{}, errBindArchive
	}
	if h.sandboxUID > 0 && out.Chown(h.sandboxUID, h.sandboxUID) != nil {
		return Response{}, errBindArchive
	}
	if out.Close() != nil || stage.Rename(tmp, token+".tar") != nil {
		return Response{}, errBindArchive
	}
	return Response{ArchivePath: filepath.Join(app, pluginsdk.DockerVolumeStagingDir, token+".tar")}, nil
}

// Traverse pinned descriptors. Never follow links or cross nested mounts.
func writeBindTree(ctx context.Context, tw *tar.Writer, parent int, name, member string, top bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	how := &unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC | unix.O_NOFOLLOW, Resolve: unix.RESOLVE_NO_SYMLINKS}
	if !top {
		how.Resolve |= unix.RESOLVE_BENEATH | unix.RESOLVE_NO_XDEV
	}
	fd, err := unix.Openat2(parent, name, how)
	if err != nil {
		return err
	}
	pinned := os.NewFile(uintptr(fd), name)
	defer pinned.Close()
	info, err := pinned.Stat()
	if err != nil {
		return err
	}
	var link string
	if info.Mode()&os.ModeSymlink != 0 && !top {
		buf := make([]byte, 4096)
		n, err := unix.Readlinkat(fd, "", buf)
		if err != nil || n == len(buf) {
			return errBindArchive
		}
		link = string(buf[:n])
		if filepath.IsAbs(link) || !strings.HasPrefix(filepath.Join(filepath.Dir(member), link), "data/") {
			return errBindArchive
		}
	} else if !info.IsDir() && !info.Mode().IsRegular() {
		return errBindArchive
	}
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	header.Name = member
	if err = tw.WriteHeader(header); err != nil {
		return err
	}
	if link != "" {
		return nil
	}
	file, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", fd))
	if err != nil {
		return err
	}
	defer file.Close()
	if info.IsDir() {
		for {
			names, err := file.Readdirnames(128)
			for _, child := range names {
				if e := writeBindTree(ctx, tw, fd, child, member+"/"+child, false); e != nil {
					return e
				}
			}
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
	for left := info.Size(); left > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.CopyN(tw, file, min(left, 4<<20))
		if err != nil {
			return err
		}
		left -= n
	}
	return nil
}
