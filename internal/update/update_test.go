package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallMethodOf(t *testing.T) {
	for executablePath, want := range map[string]InstallMethod{
		"/opt/homebrew/Caskroom/tailserve/0.3.0/tailserve": Homebrew,
		"/usr/local/Caskroom/tailserve/0.3.0/tailserve":    Homebrew,
		"/usr/bin/tailserve":                               Package,
		"/Users/me/go/bin/tailserve":                       GoInstall,
		"/home/me/.local/bin/tailserve":                    Script,
		"/opt/tools/tailserve":                             Script,
	} {
		if got := InstallMethodOf(executablePath, "/Users/me/go/bin"); got != want {
			t.Errorf("InstallMethodOf(%q) = %q, want %q", executablePath, got, want)
		}
	}
}

// archiveOf returns a .tar.gz holding a file named tailserve with content, like the release archives.
func archiveOf(t *testing.T, content string) []byte {
	t.Helper()
	var archive bytes.Buffer
	gzipWriter := gzip.NewWriter(&archive)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, fileContent := range map[string]string{"LICENSE": "MIT", "tailserve": content} {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(fileContent)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(fileContent)); err != nil {
			t.Fatal(err)
		}
	}
	tarWriter.Close()
	gzipWriter.Close()
	return archive.Bytes()
}

// releaseServer serves a fake GitHub release 1.2.3 holding archive, with checksum listed in checksums.txt.
func releaseServer(t *testing.T, archive []byte, checksum string) *httptest.Server {
	t.Helper()
	const archiveName = "tailserve_1.2.3_linux_arm64.tar.gz"
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/v1.2.3", http.StatusFound)
	})
	mux.HandleFunc("/releases/download/v1.2.3/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("0000  tailserve_1.2.3_darwin_arm64.tar.gz\n" + checksum + "  " + archiveName + "\n"))
	})
	mux.HandleFunc("/releases/download/v1.2.3/"+archiveName, func(w http.ResponseWriter, _ *http.Request) {
		w.Write(archive)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestLatestVersion(t *testing.T) {
	server := releaseServer(t, nil, "")
	version, err := LatestVersion(context.Background(), server.Client(), server.URL+"/releases")
	if err != nil || version != "1.2.3" {
		t.Errorf("LatestVersion() = %q, %v; want 1.2.3", version, err)
	}
}

func TestInstallReplacesTheBinary(t *testing.T) {
	archive := archiveOf(t, "new tailserve")
	checksum := sha256.Sum256(archive)
	server := releaseServer(t, archive, hex.EncodeToString(checksum[:]))

	executablePath := filepath.Join(t.TempDir(), "tailserve")
	if err := os.WriteFile(executablePath, []byte("old tailserve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Install(context.Background(), server.Client(), server.URL+"/releases", "1.2.3", "linux", "arm64", executablePath); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(executablePath)
	if err != nil || string(content) != "new tailserve" {
		t.Errorf("the binary holds %q, %v; want the new one", content, err)
	}
	if info, err := os.Stat(executablePath); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("the binary is not executable: %v, %v", info.Mode(), err)
	}
}

func TestInstallRefusesAWrongChecksum(t *testing.T) {
	server := releaseServer(t, archiveOf(t, "tampered tailserve"), strings.Repeat("0", 64))

	executablePath := filepath.Join(t.TempDir(), "tailserve")
	if err := os.WriteFile(executablePath, []byte("old tailserve"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := Install(context.Background(), server.Client(), server.URL+"/releases", "1.2.3", "linux", "arm64", executablePath)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("Install() = %v, want a checksum error", err)
	}
	if content, _ := os.ReadFile(executablePath); string(content) != "old tailserve" {
		t.Errorf("the binary changed to %q despite the wrong checksum", content)
	}
}
