// Package and sign an application for the BliKVM local app installer.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"debug/elf"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxExpanded = 128 << 20
const maxArchive = 64 << 20
const controllerPath = "bin/controller"

var appID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(dev|rc)\.[1-9][0-9]*)?$`)

type member struct {
	name string
	mode int64
	body []byte
}

type manifestFile struct {
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	FormatVersion  int            `json:"format_version"`
	ReleaseVersion string         `json:"release_version"`
	BuildTime      string         `json:"build_time"`
	Channel        string         `json:"channel"`
	Target         string         `json:"target"`
	MinOSVersion   string         `json:"min_os_version"`
	Files          []manifestFile `json:"files"`
}

type appMetadata struct {
	API     int      `json:"api"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Targets []string `json:"targets"`
	MinApp  string   `json:"minApp"`
}

func signingKey(path string) (ed25519.PrivateKey, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Size() > 16<<10 {
			return nil, errors.New("the publisher key must be a regular PEM file")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		key, _ := pem.Decode(data)
		if key == nil || key.Type != "PRIVATE KEY" {
			return nil, errors.New("the publisher key must be a PKCS#8 PEM private key")
		}
		decoded, err := x509.ParsePKCS8PrivateKey(key.Bytes)
		if err != nil {
			return nil, err
		}
		private, ok := decoded.(ed25519.PrivateKey)
		if !ok {
			return nil, errors.New("the publisher key must use Ed25519")
		}
		return private, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	encoding, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := writeNew(path, 0o600, func(file *os.File) error {
		return pem.Encode(file, &pem.Block{Type: "PRIVATE KEY", Bytes: encoding})
	}); err != nil {
		return nil, err
	}
	return private, nil
}

func writeNew(path string, mode fs.FileMode, write func(*os.File) error) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	err = errors.Join(write(file), file.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func checkController(data []byte) error {
	executable, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return errors.New("bin/controller must be an ELF executable")
	}
	defer executable.Close()
	if executable.Machine != elf.EM_AARCH64 || executable.Class != elf.ELFCLASS64 ||
		executable.Data != elf.ELFDATA2LSB || executable.Entry == 0 {
		return errors.New("bin/controller must be a Linux ARM64 executable")
	}
	for _, program := range executable.Progs {
		if program.Type == elf.PT_INTERP {
			return errors.New("bin/controller must be statically linked")
		}
	}
	libraries, err := executable.ImportedLibraries()
	if err != nil || len(libraries) != 0 {
		return errors.New("bin/controller must be statically linked")
	}
	return nil
}

func readPayload(dir string) ([]member, appMetadata, error) {
	var metadata appMetadata
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, metadata, errors.New("the payload must be a directory")
	}
	var files []member
	var controller bool
	var total int64
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		top, _, _ := strings.Cut(name, "/")
		switch top {
		case "app-store.pub", "publisher.pub", "manifest.json", "manifest.minisig", ".publisher",
			"state", "run", "proc", "sys", "dev":
			return fmt.Errorf("reserved payload path %q", name)
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || strings.Contains(name, "\\") {
			return fmt.Errorf("unsupported payload file %q", name)
		}
		if info.Size() > maxExpanded-total {
			return errors.New("expanded payload exceeds 128 MiB")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		total += int64(len(data))
		if total > maxExpanded-1024 {
			return errors.New("expanded payload exceeds the package limit")
		}
		mode := int64(0o644)
		if strings.HasPrefix(name, "bin/") && (info.Mode().Perm()&0o111 != 0 || name == controllerPath) {
			mode = 0o755
		}
		switch name {
		case controllerPath:
			if err := checkController(data); err != nil {
				return err
			}
			controller = true
		case "app.json":
			if len(data) > 32<<10 || json.Unmarshal(data, &metadata) != nil {
				return errors.New("expected an app.json document of at most 32 KiB")
			}
		}
		files = append(files, member{name, mode, data})
		return nil
	})
	if err != nil {
		return nil, metadata, err
	}
	if !controller {
		return nil, metadata, errors.New("payload is missing bin/controller")
	}
	if metadata.API != 1 || !appID.MatchString(metadata.ID) || metadata.Name == "" ||
		len(metadata.Name) > 80 || len(metadata.Targets) == 0 || !versionPattern.MatchString(metadata.MinApp) {
		return nil, metadata, errors.New("app.json requires API 1, id, name, targets and minApp")
	}
	for _, target := range metadata.Targets {
		switch target {
		case "bcm2711", "sun50i", "rv1126b":
		default:
			return nil, metadata, fmt.Errorf("unknown target %q", target)
		}
	}
	return files, metadata, nil
}

func writeArchive(output io.Writer, members []member) error {
	compressed := gzip.NewWriter(output)
	archive := tar.NewWriter(compressed)
	for _, item := range members {
		if err := archive.WriteHeader(&tar.Header{
			Name: "extension/" + item.name, Mode: item.mode, Size: int64(len(item.body)), Typeflag: tar.TypeReg,
		}); err != nil {
			return err
		}
		if _, err := archive.Write(item.body); err != nil {
			return err
		}
	}
	return errors.Join(archive.Close(), compressed.Close())
}

func packageApp(files []member, metadata appMetadata, version, minOS, output string, private ed25519.PrivateKey) (string, error) {
	public := private.Public().(ed25519.PublicKey)
	digest := sha256.Sum256(public)
	keyBytes := append([]byte("Ed"), digest[:8]...)
	publicLine := base64.StdEncoding.EncodeToString(append(append([]byte{}, keyBytes...), public...))
	files = append(files, member{"publisher.pub", 0o644, []byte("untrusted comment: BliKVM local app publisher\n" + publicLine + "\n")})
	list := make([]manifestFile, 0, len(files))
	for _, item := range files {
		hash := sha256.Sum256(item.body)
		list = append(list, manifestFile{item.name, fmt.Sprintf("%04o", item.mode), len(item.body), hex.EncodeToString(hash[:])})
	}
	data, err := json.MarshalIndent(manifest{1, version, time.Unix(0, 0).UTC().Format(time.RFC3339), "stable",
		"extension-" + metadata.ID, minOS, list}, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	label := "timestamp:0\tfile:manifest.json"
	signed := ed25519.Sign(private, data)
	signature := fmt.Sprintf("untrusted comment: BliKVM local app signature\n%s\ntrusted comment: %s\n%s\n",
		base64.StdEncoding.EncodeToString(append(keyBytes, signed...)), label,
		base64.StdEncoding.EncodeToString(ed25519.Sign(private, append(append([]byte{}, signed...), label...))))
	members := append([]member{{"manifest.json", 0o644, data}, {"manifest.minisig", 0o644, []byte(signature)}}, files...)
	err = writeNew(output, 0o644, func(file *os.File) error {
		if err := writeArchive(file, members); err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.Size() > maxArchive {
			return errors.New("compressed package exceeds 64 MiB")
		}
		return nil
	})
	return hex.EncodeToString(digest[:]), err
}

func run() error {
	dir := flag.String("payload", "", "directory with app.json, bin/controller, and optional resources")
	version := flag.String("version", "", "application version")
	minOS := flag.String("min-os", "", "oldest supported BliKVM system version")
	key := flag.String("key", "", "reusable Ed25519 PEM key (created if missing)")
	output := flag.String("out", "", "output package file (must not already exist)")
	flag.Parse()
	if *dir == "" || !versionPattern.MatchString(*version) || !versionPattern.MatchString(*minOS) || flag.NArg() != 0 {
		return errors.New("provide -payload, -version and -min-os")
	}
	files, metadata, err := readPayload(*dir)
	if err != nil {
		return err
	}
	if *output == "" {
		*output = fmt.Sprintf("blikvm-%s-%s-arm64.tar.gz", metadata.ID, *version)
	}
	if *key == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		*key = filepath.Join(config, "blikvm-apps", "publisher.pem")
	}
	payload, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	for _, path := range []string{*key, *output} {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if absolute == payload || strings.HasPrefix(absolute, payload+string(filepath.Separator)) {
			return errors.New("keep the private key and output outside the payload directory")
		}
	}
	private, err := signingKey(*key)
	if err != nil {
		return err
	}
	fingerprint, err := packageApp(files, metadata, *version, *minOS, *output, private)
	if err == nil {
		fmt.Printf("Package: %s\nPublisher fingerprint: %s\n", *output, fingerprint)
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
