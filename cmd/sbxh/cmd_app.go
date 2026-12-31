package main

// sbxh app — Scale-to-Zero web app management (https://app-<slug>.shell2.tech).
//
// Phase 1 (skeleton): `sbxh app deploy` validates a local project directory,
// packages it as a tar archive (tar.zst when a zstd binary is available,
// tar.gz otherwise), creates the app via the existing POST /api/v1/apps
// endpoint, and uploads the archive to the app's source endpoint.
//
// NOTE: the source-upload endpoint (POST /api/v1/apps/{id}/source) is a
// PROPOSED contract — it does not exist on the backend yet. The CLI implements
// the client side and degrades gracefully (non-zero exit + guidance) when the
// server returns 404/405/501. See the deploy report for the full contract.

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/newnol/sbox-cli/pkg/api"
)

// appSlugRegex mirrors the server-side validation in internal/service/paas_service.go.
var appSlugRegex = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$`)

// errAppSourceEndpointMissing signals that the server does not yet implement
// the proposed POST /api/v1/apps/{id}/source endpoint.
var errAppSourceEndpointMissing = errors.New("source upload endpoint not implemented on this server")

// deploySkipDirNames are directory names never packed into a deploy archive
// (VCS internals, dependency caches, Python virtualenvs/caches).
var deploySkipDirNames = map[string]bool{
	".git":          true,
	".hg":           true,
	".svn":          true,
	"node_modules":  true,
	"__pycache__":   true,
	".venv":         true,
	"venv":          true,
	".mypy_cache":   true,
	".pytest_cache": true,
	".ruff_cache":   true,
}

func cmdApp(args []string) error {
	if len(args) == 0 {
		printAppUsage()
		return nil
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "deploy":
		return cmdAppDeploy(rest)
	case "-h", "--help", "help":
		printAppUsage()
		return nil
	default:
		return fmt.Errorf("unknown app subcommand %q (expected: deploy)", sub)
	}
}

func printAppUsage() {
	fmt.Println(`sbxh app — Scale-to-Zero web apps

Usage:
  sbxh app deploy <directory> --slug <slug> [options]

Deploy options:
  --slug <slug>          Required. URL slug: https://app-<slug>.shell2.tech
                         (2-40 lowercase letters, digits, hyphens)
  --name <name>          Display name (default: the slug)
  --port <port>          Internal port the app listens on (default: 3000)
  --shape <shape>        Sandbox shape: micro|small|medium|large|xl (default: small)
  --start-command <cmd>  Command that starts the web server, bound to 0.0.0.0:<port>.
                         Auto-detected from package.json / requirements.txt when omitted.
  --template <slug>      Sandbox template (default: fullstack-node for Node,
                         python-data-ml for Python, server default otherwise)
  --description <text>   Free-form app description
  --idle-timeout <sec>   Scale-to-zero idle timeout in seconds (default: 900)
  --wake                 Boot the app immediately after deploy instead of
                         letting the first request cold-start it`)
}

// splitMixedArgs separates positional arguments from flags so that
// `sbxh app deploy ./dir --slug x` parses identically to `--slug x ./dir`,
// working around the stdlib flag package's stop-at-first-positional behavior.
func splitMixedArgs(fs *flag.FlagSet, args []string) (flagArgs []string, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) > 1 && strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue // --flag=value is self-contained
			}
			f := fs.Lookup(name)
			if f == nil {
				continue // unknown flag; fs.Parse will report it
			}
			if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
				continue // bool flags take no separate value
			}
			if i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	return flagArgs, positional
}

type projectKind int

const (
	kindUnknown projectKind = iota
	kindNode
	kindPython
	kindDocker
)

func (k projectKind) String() string {
	switch k {
	case kindNode:
		return "node"
	case kindPython:
		return "python"
	case kindDocker:
		return "docker"
	default:
		return "unknown"
	}
}

type projectDetection struct {
	kind      projectKind
	markers   []string // marker filenames found in the project root
	hasAppPy  bool
	hasMainPy bool
}

// detectProject inspects the project root for well-known marker files.
// Validation requires at least one of: Dockerfile, package.json, requirements.txt.
func detectProject(root string) (*projectDetection, error) {
	has := func(name string) bool {
		fi, err := os.Stat(filepath.Join(root, name))
		return err == nil && !fi.IsDir()
	}
	d := &projectDetection{
		hasAppPy:  has("app.py"),
		hasMainPy: has("main.py"),
	}
	hasDockerfile := has("Dockerfile")
	hasPackageJSON := has("package.json")
	hasRequirements := has("requirements.txt")

	if hasDockerfile {
		d.markers = append(d.markers, "Dockerfile")
	}
	if hasPackageJSON {
		d.markers = append(d.markers, "package.json")
	}
	if hasRequirements {
		d.markers = append(d.markers, "requirements.txt")
	}
	if len(d.markers) == 0 {
		return nil, errors.New("no deployable project found: directory must contain at least one of Dockerfile, package.json, or requirements.txt")
	}

	// Kind priority drives start-command/template auto-detection. Dockerfile
	// image builds are Phase 2, so node/python hints win when both exist.
	switch {
	case hasPackageJSON:
		d.kind = kindNode
	case hasRequirements:
		d.kind = kindPython
	default:
		d.kind = kindDocker
	}
	return d, nil
}

// defaultTemplateForKind maps a detected project kind to a sane template slug.
// Returns "" to accept the server-side default (fullstack-node).
func defaultTemplateForKind(k projectKind) string {
	switch k {
	case kindNode:
		return "fullstack-node"
	case kindPython:
		return "python-data-ml"
	default:
		return ""
	}
}

// detectStartCommand picks a default start command for the detected project.
// The command MUST bind 0.0.0.0:<port> — this is printed so users can override.
func detectStartCommand(d *projectDetection, port int) (string, error) {
	switch d.kind {
	case kindNode:
		return "npm start", nil
	case kindPython:
		switch {
		case d.hasAppPy:
			return "python3 app.py", nil
		case d.hasMainPy:
			return "python3 main.py", nil
		default:
			// Static-fallback: serve the directory until the user provides a real command.
			return fmt.Sprintf("python3 -m http.server %d --bind 0.0.0.0", port), nil
		}
	case kindDocker:
		return "", errors.New("--start-command is required for Dockerfile-only projects " +
			"(Dockerfile image builds are planned for Phase 2; apps currently run inside the template container)")
	default:
		return "", errors.New("--start-command is required (could not auto-detect project type)")
	}
}

type packResult struct {
	tarPath  string
	files    int
	rawBytes int64
	skipped  int
}

// packDirectoryTar walks root and writes a tar archive to a temp file.
// Paths inside the archive are relative to root. Symlinks and other
// non-regular files are skipped (counted in result.skipped).
func packDirectoryTar(root string) (*packResult, error) {
	tmp, err := os.CreateTemp("", "sbxh-deploy-*.tar")
	if err != nil {
		return nil, err
	}
	res := &packResult{tarPath: tmp.Name()}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}

	tw := tar.NewWriter(tmp)
	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if deploySkipDirNames[d.Name()] {
				return filepath.SkipDir
			}
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() {
			if !info.Mode().IsRegular() {
				res.skipped++ // symlinks, sockets, fifos, etc.
				return nil
			}
			if d.Name() == ".DS_Store" {
				res.skipped++
				return nil
			}
		}

		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if d.IsDir() {
			hdr.Name += "/"
		}
		// Normalize ownership for reproducible archives.
		hdr.Uid, hdr.Gid = 0, 0
		hdr.Uname, hdr.Gname = "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		n, err := io.Copy(tw, f)
		if err != nil {
			return err
		}
		res.files++
		res.rawBytes += n
		return nil
	})
	if walkErr != nil {
		_ = tw.Close()
		cleanup()
		return nil, walkErr
	}
	if err := tw.Close(); err != nil {
		cleanup()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return nil, err
	}
	return res, nil
}

type archiveFormat struct {
	ext         string // "tar.zst" | "tar.gz"
	contentType string
}

// compressArchive compresses the tar at tarPath into a new temp file.
// Prefers the zstd binary (tar.zst); falls back to stdlib gzip (tar.gz) when
// zstd is unavailable. klauspost/compress is intentionally NOT imported: it is
// not in go.mod and Phase 1 file ownership forbids touching it.
func compressArchive(tarPath string) (archivePath string, format archiveFormat, err error) {
	if zstdPath, lookErr := exec.LookPath("zstd"); lookErr == nil {
		out, cErr := os.CreateTemp("", "sbxh-deploy-*.tar.zst")
		if cErr != nil {
			return "", archiveFormat{}, cErr
		}
		defer func() {
			_ = out.Close()
			if err != nil {
				_ = os.Remove(out.Name())
			}
		}()
		in, oErr := os.Open(tarPath)
		if oErr != nil {
			return "", archiveFormat{}, oErr
		}
		defer in.Close()
		cmd := exec.Command(zstdPath, "-q", "-c")
		cmd.Stdin = in
		cmd.Stdout = out
		if runErr := cmd.Run(); runErr != nil {
			return "", archiveFormat{}, fmt.Errorf("zstd compression failed: %w", runErr)
		}
		if cErr := out.Close(); cErr != nil {
			return "", archiveFormat{}, cErr
		}
		return out.Name(), archiveFormat{ext: "tar.zst", contentType: "application/zstd"}, nil
	}

	// Fallback: gzip via stdlib.
	fmt.Fprintln(os.Stderr, "warning: zstd binary not found; falling back to tar.gz (install zstd for tar.zst)")
	out, cErr := os.CreateTemp("", "sbxh-deploy-*.tar.gz")
	if cErr != nil {
		return "", archiveFormat{}, cErr
	}
	defer func() {
		_ = out.Close()
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	in, oErr := os.Open(tarPath)
	if oErr != nil {
		return "", archiveFormat{}, oErr
	}
	defer in.Close()
	gz := gzip.NewWriter(out)
	if _, cpErr := io.Copy(gz, in); cpErr != nil {
		_ = gz.Close()
		return "", archiveFormat{}, cpErr
	}
	if cErr := gz.Close(); cErr != nil {
		return "", archiveFormat{}, cErr
	}
	if cErr := out.Close(); cErr != nil {
		return "", archiveFormat{}, cErr
	}
	return out.Name(), archiveFormat{ext: "tar.gz", contentType: "application/gzip"}, nil
}

// uploadAppSource streams the archive to the PROPOSED endpoint
// POST /api/v1/apps/{id}/source. The backend is expected to unpack the archive
// into the app's attached volume (or snapshot staging area) before first wake.
//
// Proposed contract:
//
//	POST /api/v1/apps/{id}/source
//	Authorization: Bearer <token>
//	Content-Type: application/zstd | application/gzip
//	X-Sbxh-Archive-Format: tar.zst | tar.gz
//	<body: raw archive bytes>
//	-> 200 {"app": {...}, "files": <int>, "bytes": <int>}
func uploadAppSource(cfg cliConfig, appID, archivePath string, format archiveFormat) (int64, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequest(http.MethodPost, cfg.Server+"/api/v1/apps/"+appID+"/source", f)
	if err != nil {
		return 0, err
	}
	req.ContentLength = fi.Size()
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", format.contentType)
	req.Header.Set("X-Sbxh-Archive-Format", format.ext)

	resp, err := apiHTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		var out struct {
			Files int   `json:"files"`
			Bytes int64 `json:"bytes"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out) // tolerant: body optional
		return fi.Size(), nil
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return 0, errAppSourceEndpointMissing
	default:
		b, _ := io.ReadAll(resp.Body)
		var errEnv api.ErrorResponse
		if json.Unmarshal(b, &errEnv) == nil && errEnv.Error.Code != "" {
			return 0, fmt.Errorf("%s (%d): %s", errEnv.Error.Code, resp.StatusCode, errEnv.Error.Message)
		}
		return 0, fmt.Errorf("source upload failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
}

func cmdAppDeploy(args []string) error {
	fs := flag.NewFlagSet("app deploy", flag.ExitOnError)
	slug := fs.String("slug", "", "URL slug (required): https://app-<slug>.shell2.tech")
	name := fs.String("name", "", "Display name (default: slug)")
	port := fs.Int("port", 3000, "Internal port the app listens on")
	shape := fs.String("shape", "small", "Sandbox shape (micro|small|medium|large|xl)")
	startCmd := fs.String("start-command", "", "Command to start the web server (auto-detected if omitted)")
	template := fs.String("template", "", "Sandbox template slug (auto-selected per project type if omitted)")
	description := fs.String("description", "", "App description")
	idleTimeout := fs.Int("idle-timeout", 0, "Scale-to-zero idle timeout in seconds (default: server-side 900)")
	wake := fs.Bool("wake", false, "Boot the app immediately after deploy")

	flagArgs, positional := splitMixedArgs(fs, args)
	_ = fs.Parse(flagArgs)

	if len(positional) > 1 {
		return errors.New("usage: sbxh app deploy <directory> --slug <slug> [options]")
	}
	dir := "."
	if len(positional) == 1 {
		dir = positional[0]
	}

	// --- Validate slug (mirrors server-side regex) ---
	slugVal := strings.ToLower(strings.TrimSpace(*slug))
	if slugVal == "" {
		return errors.New("--slug is required (e.g. --slug my-api)")
	}
	if !appSlugRegex.MatchString(slugVal) {
		return fmt.Errorf("invalid --slug %q: must be 2-40 lowercase letters, digits, or hyphens (start/end alphanumeric)", *slug)
	}

	// --- Validate port / idle timeout ---
	if *port < 1 || *port > 65535 {
		return fmt.Errorf("invalid --port %d: must be between 1 and 65535", *port)
	}
	if *idleTimeout < 0 {
		return fmt.Errorf("invalid --idle-timeout %d: must be >= 0", *idleTimeout)
	}

	// --- Validate local directory + detect project type ---
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("invalid directory %q: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("invalid directory %q: not a directory", dir)
	}
	det, err := detectProject(root)
	if err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	fmt.Printf("Detected project: %s (markers: %s)\n", det.kind, strings.Join(det.markers, ", "))

	// --- Resolve start command ---
	startVal := strings.TrimSpace(*startCmd)
	if startVal == "" {
		startVal, err = detectStartCommand(det, *port)
		if err != nil {
			return err
		}
	}
	fmt.Printf("Start command: %s (must bind 0.0.0.0:%d)\n", startVal, *port)

	// --- Resolve template ---
	tplVal := strings.TrimSpace(*template)
	if tplVal == "" {
		tplVal = defaultTemplateForKind(det.kind)
	}

	// --- Auth check before the expensive packing step ---
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// --- Package directory as tar, then compress ---
	pack, err := packDirectoryTar(root)
	if err != nil {
		return fmt.Errorf("pack %s: %w", dir, err)
	}
	defer os.Remove(pack.tarPath)
	if pack.files == 0 {
		return fmt.Errorf("no files to deploy in %s (everything was skipped)", dir)
	}
	archivePath, format, err := compressArchive(pack.tarPath)
	if err != nil {
		return fmt.Errorf("compress archive: %w", err)
	}
	defer os.Remove(archivePath)
	archiveFI, err := os.Stat(archivePath)
	if err != nil {
		return err
	}
	fmt.Printf("Packed %d files (%s) -> %s archive (%s)",
		pack.files, formatHumanBytes(pack.rawBytes), format.ext, formatHumanBytes(archiveFI.Size()))
	if pack.skipped > 0 {
		fmt.Printf(" (skipped %d non-regular files)", pack.skipped)
	}
	fmt.Println()

	// --- Create the app via the existing endpoint ---
	createReq := api.CreatePaaSAppRequest{
		Name:           strings.TrimSpace(*name),
		Slug:           slugVal,
		Description:    strings.TrimSpace(*description),
		StartCommand:   startVal,
		InternalPort:   *port,
		Shape:          strings.TrimSpace(*shape),
		IdleTimeoutSec: *idleTimeout,
		// WakeNow stays false: the app must not boot before its source is
		// uploaded. Wake explicitly below (--wake) or on first request.
		WakeNow: false,
	}
	if createReq.Name == "" {
		createReq.Name = slugVal
	}
	if tplVal != "" {
		createReq.TemplateSlug = tplVal
	}

	var createResp api.PaaSAppResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/apps", createReq, &createResp); err != nil {
		return fmt.Errorf("create app: %w", err)
	}
	app := createResp.App
	appURL := app.PublicURL
	if appURL == "" {
		appURL = "https://app-" + app.Slug + ".shell2.tech"
	}
	fmt.Printf("Created app %s (id: %s, status: %s)\n", app.Slug, app.ID, app.Status)
	fmt.Printf("App URL: %s\n", appURL)

	// --- Upload source archive (PROPOSED endpoint — see file header) ---
	fmt.Printf("Uploading source (%s, %s)...\n", format.ext, formatHumanBytes(archiveFI.Size()))
	if _, err := uploadAppSource(cfg, app.ID, archivePath, format); err != nil {
		if errors.Is(err, errAppSourceEndpointMissing) {
			fmt.Fprintf(os.Stderr, `warning: app %q was created but this server does not yet accept source uploads.
The proposed endpoint POST /api/v1/apps/%s/source is not implemented (HTTP 404/405/501).
The app will boot EMPTY until backend support lands (ROADMAP Phase 2) —
re-run 'sbxh app deploy' afterwards, or attach a snapshot/volume via the API.
`, app.Slug, app.ID)
		}
		return fmt.Errorf("app %s created (%s) but source upload failed: %w", app.Slug, appURL, err)
	}
	fmt.Println("Source uploaded.")

	// --- Optional immediate wake ---
	if *wake {
		var wakeResp api.PaaSAppResponse
		if err := apiRequest(cfg, http.MethodPost, "/api/v1/apps/"+app.ID+"/wake", nil, &wakeResp); err != nil {
			return fmt.Errorf("app created and source uploaded, but wake failed: %w", err)
		}
		fmt.Printf("App is now %s\n", wakeResp.App.Status)
	} else {
		fmt.Printf("App is %s — it will cold-start on the first request to %s (or re-run with --wake)\n", app.Status, appURL)
	}
	return nil
}
