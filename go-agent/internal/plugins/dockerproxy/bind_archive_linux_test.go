package dockerproxy

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedBindArchiveDocker(t *testing.T) {
	image := os.Getenv("NRE_TEST_LOCAL_BIND_IMAGE")
	if image == "" {
		t.Skip("requires a local Docker fixture image")
	}
	root := t.TempDir()
	app := "nre-check-" + strings.ToLower(rand.Text())
	work := filepath.Join(root, app)
	if err := os.MkdirAll(filepath.Join(work, "backup-staging", "volumes"), 0700); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(work, "db")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "example"), []byte("isolated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(data, 999, 999); err != nil {
		t.Fatal(err)
	}
	runner := ExecRunner{}
	raw, err := runner.Run(t.Context(), "", "create", "--pull=never", "--label", "com.docker.compose.project="+app, "--label", "com.docker.compose.project.working_dir="+work, "--mount", "type=bind,src="+data+",dst=/fixture,readonly", image, "true")
	if err != nil {
		t.Fatal(err, string(raw))
	}
	id := strings.TrimSpace(string(raw))
	defer func() {
		if _, err := runner.Run(context.Background(), "", "rm", "-v", id); err != nil {
			t.Error(err)
		}
	}()
	h := handler{workspaceRoot: root, runner: runner, sandboxUID: 890067868}
	for _, src := range []string{"./db", data} {
		result, err := h.volumeOp(t.Context(), Request{AppID: app, Args: []string{"volume", "bind-archive", bindToken(src)}})
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(filepath.Join(root, result.ArchivePath))
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(f)
		head, err := tr.Next()
		if err != nil || head.Uid != 999 || head.Mode != 0700 {
			t.Fatal(head, err)
		}
		head, err = tr.Next()
		if err != nil || head.Name != "data/example" {
			t.Fatal(head, err)
		}
		body, err := io.ReadAll(tr)
		f.Close()
		if err != nil || string(body) != "isolated" {
			t.Fatal(err)
		}
	}
}

type bindInventory struct{ workspace, source string }

func (b bindInventory) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	id := strings.Repeat("a", 64)
	if strings.Join(args, " ") == "ps -aq --no-trunc --filter label=com.docker.compose.project=demo --filter label=com.docker.compose.project.working_dir="+b.workspace {
		return []byte(id), nil
	}
	if strings.Join(args, " ") == "container inspect --format {{json .Mounts}} "+id {
		return json.Marshal([]map[string]string{{"Type": "bind", "Source": b.source}, {"Type": "volume", "Source": "/not-a-bind"}})
	}
	return nil, errors.New("unexpected docker command")
}
func TestManagedBindArchive(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "demo")
	stage := filepath.Join(work, "backup-staging", "volumes")
	if err := os.MkdirAll(stage, 0700); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(work, "postgres")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(data, "example")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	h := handler{workspaceRoot: root, runner: bindInventory{work, data}}
	call := func(id string) (Response, error) {
		return h.volumeOp(t.Context(), Request{AppID: "demo", Args: []string{"volume", "bind-archive", id}})
	}
	for _, id := range []string{bindToken("/not-a-bind"), bindToken(root), bindToken(file), "../postgres"} {
		if _, err := call(id); err == nil {
			t.Fatalf("unexpected access for %s", id)
		}
	}
	for _, src := range []string{data, "./postgres/"} {
		r, err := call(bindToken(src))
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(filepath.Join(root, r.ArchivePath))
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(f)
		hdr, err := tr.Next()
		if err != nil || hdr.Name != "data" || hdr.Mode != 0700 {
			t.Fatalf("root %v %v", hdr, err)
		}
		hdr, err = tr.Next()
		if err != nil || hdr.Name != "data/example" {
			t.Fatalf("member %v %v", hdr, err)
		}
		v, err := io.ReadAll(tr)
		f.Close()
		if err != nil || string(v) != "fixture" {
			t.Fatal("wrong data")
		}
	}
	if err := os.Symlink("/etc", filepath.Join(data, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := call(bindToken(data)); err == nil {
		t.Fatal("escaping symlink allowed")
	}
	h.runner = bindInventory{work, file}
	if _, err := call(bindToken(file)); err != nil {
		t.Fatal(err)
	}
}
