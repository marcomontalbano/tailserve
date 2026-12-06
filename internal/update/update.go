// Package update replaces a tailserve installed with install.sh by the latest release.
package update

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ReleasesURL is where tailserve's releases are published.
const ReleasesURL = "https://github.com/marcomontalbano/tailserve/releases"

// InstallMethod is how tailserve was installed, which decides who updates it.
type InstallMethod string

const (
	// Homebrew updates its own install: `brew upgrade tailserve`.
	Homebrew InstallMethod = "Homebrew"
	// Package is a .deb or .rpm, which the system's package manager owns.
	Package InstallMethod = "package"
	// GoInstall is `go install`, which updates by running it again.
	GoInstall InstallMethod = "go install"
	// Script is install.sh, or a binary copied by hand: tailserve updates it itself.
	Script InstallMethod = "install.sh"
)

// InstallMethodOf infers how the tailserve at executablePath was installed from
// where it lives; executablePath has its symbolic links resolved, and goBinFolder
// is where `go install` puts programs.
func InstallMethodOf(executablePath, goBinFolder string) InstallMethod {
	switch {
	case strings.Contains(executablePath, "/Caskroom/") || strings.Contains(executablePath, "/Cellar/"):
		return Homebrew
	case executablePath == "/usr/bin/tailserve":
		return Package
	case goBinFolder != "" && filepath.Dir(executablePath) == goBinFolder:
		return GoInstall
	default:
		return Script
	}
}

// LatestVersion returns the version of the latest release, such as "0.3.0", read
// from where GitHub redirects releasesURL/latest, so it needs no GitHub API call.
func LatestVersion(ctx context.Context, client *http.Client, releasesURL string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, releasesURL+"/latest", nil)
	if err != nil {
		return "", err
	}
	withoutRedirects := *client
	withoutRedirects.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := withoutRedirects.Do(request)
	if err != nil {
		return "", fmt.Errorf("finding the latest release: %w", err)
	}
	response.Body.Close()
	location := response.Header.Get("Location")
	if location == "" {
		return "", fmt.Errorf("finding the latest release: %s answered %s without a redirect", releasesURL, response.Status)
	}
	return strings.TrimPrefix(path.Base(location), "v"), nil
}

// Install downloads tailserve version for goos and goarch from releasesURL, checks
// it against the release's checksums.txt, and replaces the binary at executablePath.
func Install(ctx context.Context, client *http.Client, releasesURL, version, goos, goarch, executablePath string) error {
	archiveName := fmt.Sprintf("tailserve_%s_%s_%s.tar.gz", version, goos, goarch)
	downloadURL := releasesURL + "/download/v" + version + "/"

	checksums, err := download(ctx, client, downloadURL+"checksums.txt")
	if err != nil {
		return err
	}
	expectedChecksum, err := checksumOf(checksums, archiveName)
	if err != nil {
		return err
	}
	archive, err := download(ctx, client, downloadURL+archiveName)
	if err != nil {
		return err
	}
	actualChecksum := sha256.Sum256(archive)
	if hex.EncodeToString(actualChecksum[:]) != expectedChecksum {
		return fmt.Errorf("the checksum of %s does not match checksums.txt: the download is corrupted, try again", archiveName)
	}

	binary, err := extractFile(archive, "tailserve")
	if err != nil {
		return fmt.Errorf("reading %s: %w", archiveName, err)
	}
	return replaceFile(executablePath, binary)
}

// download returns the body of url, failing on any status other than 200.
func download(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", url, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}

// checksumOf returns the sha256 of fileName in checksums, a list of "<sha256>  <file>" lines.
func checksumOf(checksums []byte, fileName string) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[1] == fileName {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", fileName)
}

// extractFile returns the content of the file named fileName at the top of a .tar.gz archive.
func extractFile(archive []byte, fileName string) ([]byte, error) {
	gzipReader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tarReader := tar.NewReader(gzipReader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("no %s in the archive", fileName)
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && path.Clean(header.Name) == fileName {
			return io.ReadAll(tarReader)
		}
	}
}

// replaceFile swaps the file at filePath for content in one step: a running
// tailserve keeps the old file open and is not disturbed.
func replaceFile(filePath string, content []byte) error {
	temporaryFile, err := os.CreateTemp(filepath.Dir(filePath), ".tailserve-*")
	if err != nil {
		return fmt.Errorf("writing next to %s: %w", filePath, err)
	}
	defer os.Remove(temporaryFile.Name())
	if _, err := temporaryFile.Write(content); err != nil {
		temporaryFile.Close()
		return err
	}
	if err := temporaryFile.Chmod(0o755); err != nil {
		temporaryFile.Close()
		return err
	}
	if err := temporaryFile.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryFile.Name(), filePath)
}
