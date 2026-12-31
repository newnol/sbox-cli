package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/newnol/sbox-cli/pkg/api"
)

const (
	vaultEncMagic      = "SBXVENC1"
	vaultEncFrameBytes = 4 * 1024 * 1024 // 4 MiB authenticated frames
	tarBatchThreshold  = 16 * 1024 * 1024
)

func cmdVault(args []string) error {
	if len(args) == 0 {
		return cmdVaultList(nil)
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "ls", "list":
		return cmdVaultList(rest)
	case "create":
		return cmdVaultCreate(rest)
	case "keygen":
		return cmdVaultKeygen(rest)
	case "sync":
		return cmdVaultSync(rest)
	case "push":
		return cmdVaultPush(rest)
	case "pull":
		return cmdVaultPull(rest)
	default:
		return fmt.Errorf("unknown vault subcommand %q (expected: ls, create, keygen, sync, push, pull)", sub)
	}
}

func parseVaultURI(raw string) (vaultRef string, remotePath string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	rest, hasPrefix := strings.CutPrefix(trimmed, "vault://")
	if !hasPrefix {
		return "", "", false
	}
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return "", "/", false
	}
	idx := strings.IndexByte(rest, '/')
	if idx < 0 {
		return rest, "/", true
	}
	vRef := rest[:idx]
	rPath := path.Clean("/" + rest[idx+1:])
	return vRef, rPath, vRef != ""
}

func resolveVaultByRef(cfg cliConfig, ref string) (*api.Volume, error) {
	var resp api.VolumesResponse
	if err := apiRequest(cfg, http.MethodGet, "/api/v1/volumes", nil, &resp); err != nil {
		return nil, err
	}
	needle := strings.TrimSpace(ref)
	for i := range resp.Volumes {
		v := &resp.Volumes[i]
		if v.ID == needle || strings.EqualFold(v.Name, needle) || (v.DisplayName != "" && strings.EqualFold(v.DisplayName, needle)) {
			return v, nil
		}
	}
	return nil, fmt.Errorf("vault %q not found (run 'sbxh vault ls' or 'sbxh vault create')", ref)
}

func formatHumanBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTP"[exp])
}

func cmdVaultList(args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		var resp api.VolumesResponse
		if err := apiRequest(cfg, http.MethodGet, "/api/v1/volumes", nil, &resp); err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tLABEL\tUSED\tQUOTA\tFILES\tMOUNT\tSTATUS")
		for _, v := range resp.Volumes {
			label := v.DisplayName
			if label == "" {
				label = "-"
			}
			quota := fmt.Sprintf("%d GiB", v.SizeLimitGB)
			if v.SizeLimitGB >= 1024 {
				quota = fmt.Sprintf("%.1f TiB", float64(v.SizeLimitGB)/1024.0)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
				v.ID, v.Name, label, formatHumanBytes(v.UsedBytes), quota, v.FileCount, v.MountPath, v.Status)
		}
		return tw.Flush()
	}

	vRef, rPath, ok := parseVaultURI(args[0])
	if !ok {
		vRef = args[0]
		rPath = "/"
	}
	vol, err := resolveVaultByRef(cfg, vRef)
	if err != nil {
		return err
	}
	var resp api.VaultEntriesResponse
	ep := fmt.Sprintf("/api/v1/vaults/%s/entries?parent=%s", vol.ID, url.QueryEscape(rPath))
	if err := apiRequest(cfg, http.MethodGet, ep, nil, &resp); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "TYPE\tSIZE\tENCRYPTED\tMODIFIED\tPATH")
	for _, e := range resp.Entries {
		kind := "file"
		sz := formatHumanBytes(e.SizeBytes)
		if e.IsDir {
			kind = "dir"
			sz = "-"
		}
		enc := "no"
		if e.Encrypted {
			enc = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", kind, sz, enc, e.ModTime.Format(time.RFC3339), e.Path)
	}
	return tw.Flush()
}

func cmdVaultCreate(args []string) error {
	fs := flag.NewFlagSet("vault create", flag.ExitOnError)
	label := fs.String("name", "", "Human-readable Vault display name (e.g. homelab-raw)")
	mount := fs.String("mount", "/workspace/data", "Mount path when attached to a workspace")
	sizeGB := fs.Int("size-gb", 0, "Storage quota slice in GiB (admins up to 1024 GiB / 1 TiB)")
	encrypt := fs.Bool("encrypted", false, "Mark Vault as client-side AES-256-GCM encrypted")
	_ = fs.Parse(args)

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	encMode := "none"
	if *encrypt {
		encMode = "client_aes256gcm"
	}
	req := api.CreateVolumeRequest{
		AccountMode:    "pool",
		DisplayName:    strings.TrimSpace(*label),
		MountPath:      strings.TrimSpace(*mount),
		SizeLimitGB:    *sizeGB,
		EncryptionMode: encMode,
	}
	var resp api.VolumeResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/volumes", req, &resp); err != nil {
		return err
	}
	v := resp.Volume
	ref := v.Name
	if v.DisplayName != "" {
		ref = v.DisplayName
	}
	fmt.Printf("Created Vault %s (id=%s, name=%s, quota=%d GiB)\nSync command: sbxh vault sync ./local-folder vault://%s\n",
		ref, v.ID, v.Name, v.SizeLimitGB, ref)
	return nil
}

func defaultVaultKeyPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sbxh", "vault.key"), nil
}

func cmdVaultKeygen(args []string) error {
	defPath, _ := defaultVaultKeyPath()
	fs := flag.NewFlagSet("vault keygen", flag.ExitOnError)
	outPath := fs.String("out", defPath, "Destination file for 256-bit client-side encryption key")
	force := fs.Bool("force", false, "Overwrite existing key file")
	_ = fs.Parse(args)

	if *outPath == "" {
		return errors.New("key output path is required")
	}
	if !*force {
		if _, err := os.Stat(*outPath); err == nil {
			return fmt.Errorf("key file %s already exists (pass --force to overwrite)", *outPath)
		}
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o700); err != nil {
		return err
	}
	hexKey := hex.EncodeToString(raw[:]) + "\n"
	if err := os.WriteFile(*outPath, []byte(hexKey), 0o600); err != nil {
		return err
	}
	fmt.Printf("Generated 256-bit AES-GCM Vault key at %s (back this file up safely; server never sees it)\n", *outPath)
	return nil
}

func loadVaultCipherKey(keyFile string) ([]byte, error) {
	if envKey := strings.TrimSpace(os.Getenv("SBX_VAULT_KEY")); envKey != "" {
		if raw, err := hex.DecodeString(envKey); err == nil && len(raw) == 32 {
			return raw, nil
		}
		sum := sha256.Sum256([]byte(envKey))
		return sum[:], nil
	}
	p := strings.TrimSpace(keyFile)
	if p == "" {
		var err error
		p, err = defaultVaultKeyPath()
		if err != nil {
			return nil, err
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("encryption key not found at %s (run 'sbxh vault keygen' first or set SBX_VAULT_KEY): %w", p, err)
	}
	trimmed := strings.TrimSpace(string(b))
	if raw, err := hex.DecodeString(trimmed); err == nil && len(raw) == 32 {
		return raw, nil
	}
	sum := sha256.Sum256([]byte(trimmed))
	return sum[:], nil
}

// encryptVaultStream encrypts src into dst using framed AES-256-GCM (4 MiB frames, unique per-frame nonce).
func encryptVaultStream(key []byte, src io.Reader, dst io.Writer) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	var baseNonce [8]byte
	if _, err := rand.Read(baseNonce[:]); err != nil {
		return err
	}
	if _, err := dst.Write([]byte(vaultEncMagic)); err != nil {
		return err
	}
	if _, err := dst.Write(baseNonce[:]); err != nil {
		return err
	}
	buf := make([]byte, vaultEncFrameBytes)
	var seq uint32
	for {
		n, rErr := io.ReadFull(src, buf)
		if n > 0 {
			var nonce [12]byte
			copy(nonce[:8], baseNonce[:])
			binary.BigEndian.PutUint32(nonce[8:], seq)
			ct := gcm.Seal(nil, nonce[:], buf[:n], []byte(vaultEncMagic))
			var lenHdr [4]byte
			binary.BigEndian.PutUint32(lenHdr[:], uint32(len(ct)))
			if _, wErr := dst.Write(lenHdr[:]); wErr != nil {
				return wErr
			}
			if _, wErr := dst.Write(ct); wErr != nil {
				return wErr
			}
			seq++
		}
		if errors.Is(rErr, io.EOF) || errors.Is(rErr, io.ErrUnexpectedEOF) {
			break
		}
		if rErr != nil {
			return rErr
		}
	}
	return nil
}

// decryptVaultStream verifies and decrypts a framed SBXVENC1 AES-256-GCM stream from src into dst.
func decryptVaultStream(key []byte, src io.Reader, dst io.Writer) error {
	var hdr [16]byte
	if _, err := io.ReadFull(src, hdr[:]); err != nil {
		return fmt.Errorf("invalid encrypted stream header: %w", err)
	}
	if string(hdr[:8]) != vaultEncMagic {
		return errors.New("input is not an SBXVENC1 encrypted vault file")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	var seq uint32
	var lenHdr [4]byte
	for {
		_, rErr := io.ReadFull(src, lenHdr[:])
		if errors.Is(rErr, io.EOF) {
			break
		}
		if rErr != nil {
			return fmt.Errorf("truncated encrypted frame header: %w", rErr)
		}
		frameLen := binary.BigEndian.Uint32(lenHdr[:])
		if frameLen == 0 || frameLen > vaultEncFrameBytes+1024 {
			return fmt.Errorf("corrupt encrypted frame length %d", frameLen)
		}
		ct := make([]byte, frameLen)
		if _, err := io.ReadFull(src, ct); err != nil {
			return fmt.Errorf("truncated encrypted frame payload: %w", err)
		}
		var nonce [12]byte
		copy(nonce[:8], hdr[8:16])
		binary.BigEndian.PutUint32(nonce[8:], seq)
		pt, err := gcm.Open(nil, nonce[:], ct, []byte(vaultEncMagic))
		if err != nil {
			return errors.New("AES-GCM authentication failed (wrong vault key or corrupted file)")
		}
		if _, err := dst.Write(pt); err != nil {
			return err
		}
		seq++
	}
	return nil
}

func sha256LocalFile(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func uploadFileChunkedToStreamer(stream *api.VaultStreamTicketResponse, localPath, remotePath string, encrypted bool) (int64, string, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	total := st.Size()
	chunkSize := stream.ChunkSizeBytes
	if chunkSize <= 0 {
		chunkSize = 8 * 1024 * 1024
	}
	buf := make([]byte, chunkSize)
	var offset int64
	var finalDigest string
	client := &http.Client{Timeout: 300 * time.Second}

	for {
		n, rErr := f.Read(buf)
		if rErr != nil && !errors.Is(rErr, io.EOF) {
			return 0, "", rErr
		}
		isFinal := offset+int64(n) >= total || errors.Is(rErr, io.EOF)
		endpoint := fmt.Sprintf("%s/v1/chunk?path=%s", strings.TrimRight(stream.StreamBaseURL, "/"), url.QueryEscape(remotePath))

		var lastHttpErr error
		for attempt := 0; attempt < 3; attempt++ {
			req, reqErr := http.NewRequest(http.MethodPut, endpoint, bytes.NewReader(buf[:n]))
			if reqErr != nil {
				return 0, "", reqErr
			}
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("X-Shell2-Stream-Ticket", stream.Ticket)
			req.Header.Set("X-Chunk-Offset", fmt.Sprintf("%d", offset))
			if isFinal {
				req.Header.Set("X-Chunk-Final", "true")
			} else {
				req.Header.Set("X-Chunk-Final", "false")
			}
			if encrypted {
				req.Header.Set("X-File-Encrypted", "true")
			}
			resp, doErr := client.Do(req)
			if doErr != nil {
				lastHttpErr = doErr
				time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
				continue
			}
			bodyBytes, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				var receipt struct {
					SHA256 string `json:"sha256"`
				}
				_ = json.Unmarshal(bodyBytes, &receipt)
				if receipt.SHA256 != "" {
					finalDigest = receipt.SHA256
				}
				lastHttpErr = nil
				break
			}
			lastHttpErr = fmt.Errorf("direct-stream HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
		}
		if lastHttpErr != nil {
			return offset, "", lastHttpErr
		}
		offset += int64(n)
		if isFinal {
			break
		}
	}
	return total, finalDigest, nil
}

func cmdVaultPush(args []string) error {
	fs := flag.NewFlagSet("vault push", flag.ExitOnError)
	encrypt := fs.Bool("encrypt", false, "Encrypt file locally with AES-256-GCM before leaving Homelab")
	keyFile := fs.String("key-file", "", "Path to 256-bit key file (default ~/.config/sbxh/vault.key)")
	_ = fs.Parse(args)
	if fs.NArg() != 2 {
		return errors.New("usage: sbxh vault push [--encrypt] <local-file> vault://<name-or-id>/<remote-path>")
	}
	localFile := fs.Arg(0)
	vRef, remotePath, ok := parseVaultURI(fs.Arg(1))
	if !ok {
		return errors.New("destination must use vault://<name-or-id>/<remote-path>")
	}
	st, err := os.Stat(localFile)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return errors.New("source is a directory; use 'sbxh vault sync <dir> vault://<name>' instead")
	}
	if remotePath == "/" || strings.HasSuffix(fs.Arg(1), "/") {
		remotePath = path.Join(remotePath, filepath.Base(localFile))
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	vol, err := resolveVaultByRef(cfg, vRef)
	if err != nil {
		return err
	}

	uploadSrc := localFile
	if *encrypt {
		key, kErr := loadVaultCipherKey(*keyFile)
		if kErr != nil {
			return kErr
		}
		inF, oErr := os.Open(localFile)
		if oErr != nil {
			return oErr
		}
		tmpEnc, tErr := os.CreateTemp("", "sbxh-enc-*")
		if tErr != nil {
			_ = inF.Close()
			return tErr
		}
		tmpName := tmpEnc.Name()
		defer os.Remove(tmpName)
		eErr := encryptVaultStream(key, inF, tmpEnc)
		_ = inF.Close()
		_ = tmpEnc.Close()
		if eErr != nil {
			return eErr
		}
		uploadSrc = tmpName
		if !strings.HasSuffix(remotePath, ".sbxenc") {
			remotePath += ".sbxenc"
		}
	}

	var ticket api.VaultStreamTicketResponse
	if err := apiRequest(cfg, http.MethodPost, fmt.Sprintf("/api/v1/vaults/%s/stream-ticket", vol.ID), api.VaultStreamTicketRequest{
		Mode:       "write",
		PathPrefix: path.Dir(remotePath),
	}, &ticket); err != nil {
		return err
	}

	started := time.Now()
	written, digest, err := uploadFileChunkedToStreamer(&ticket, uploadSrc, remotePath, *encrypt)
	if err != nil {
		return err
	}
	if digest == "" {
		digest, _, _ = sha256LocalFile(uploadSrc)
	}
	if err := apiRequest(cfg, http.MethodPost, fmt.Sprintf("/api/v1/vaults/%s/sync-complete", vol.ID), api.VaultSyncCompleteRequest{
		Upserts: []api.VaultSyncCompleteItem{{
			Path:      remotePath,
			IsDir:     false,
			SizeBytes: written,
			SHA256:    digest,
			Encrypted: *encrypt,
			ModTime:   st.ModTime().UTC(),
		}},
	}, nil); err != nil {
		return err
	}
	fmt.Printf("Pushed %s -> vault://%s%s (%s via %s in %s)\n",
		localFile, vol.Name, remotePath, formatHumanBytes(written), ticket.Transport, time.Since(started).Round(time.Millisecond))
	return nil
}

func cmdVaultPull(args []string) error {
	fs := flag.NewFlagSet("vault pull", flag.ExitOnError)
	decrypt := fs.Bool("decrypt", false, "Decrypt SBXVENC1 AES-256-GCM stream locally after download")
	keyFile := fs.String("key-file", "", "Path to 256-bit key file (default ~/.config/sbxh/vault.key)")
	_ = fs.Parse(args)
	if fs.NArg() != 2 {
		return errors.New("usage: sbxh vault pull [--decrypt] vault://<name-or-id>/<remote-path> <local-file>")
	}
	vRef, remotePath, ok := parseVaultURI(fs.Arg(0))
	if !ok || remotePath == "/" {
		return errors.New("source must be vault://<name-or-id>/<remote-file-path>")
	}
	localDest := fs.Arg(1)

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	vol, err := resolveVaultByRef(cfg, vRef)
	if err != nil {
		return err
	}
	var ticket api.VaultStreamTicketResponse
	if err := apiRequest(cfg, http.MethodPost, fmt.Sprintf("/api/v1/vaults/%s/stream-ticket", vol.ID), api.VaultStreamTicketRequest{
		Mode:       "read",
		PathPrefix: remotePath,
	}, &ticket); err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/v1/file?path=%s", strings.TrimRight(ticket.StreamBaseURL, "/"), url.QueryEscape(remotePath))
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Shell2-Stream-Ticket", ticket.Ticket)
	client := &http.Client{Timeout: 600 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("direct-stream download HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	if err := os.MkdirAll(filepath.Dir(localDest), 0o755); err != nil {
		return err
	}
	outF, err := os.Create(localDest)
	if err != nil {
		return err
	}
	autoDec := *decrypt || strings.HasSuffix(remotePath, ".sbxenc")
	if autoDec {
		key, kErr := loadVaultCipherKey(*keyFile)
		if kErr != nil {
			_ = outF.Close()
			return kErr
		}
		if dErr := decryptVaultStream(key, resp.Body, outF); dErr != nil {
			_ = outF.Close()
			return dErr
		}
	} else {
		if _, cErr := io.Copy(outF, resp.Body); cErr != nil {
			_ = outF.Close()
			return cErr
		}
	}
	_ = outF.Close()
	st, _ := os.Stat(localDest)
	sz := int64(0)
	if st != nil {
		sz = st.Size()
	}
	fmt.Printf("Pulled vault://%s%s -> %s (%s)\n", vol.Name, remotePath, localDest, formatHumanBytes(sz))
	return nil
}

func cmdVaultSync(args []string) error {
	fs := flag.NewFlagSet("vault sync", flag.ExitOnError)
	delMissing := fs.Bool("delete", false, "Delete files in Vault target prefix that no longer exist locally")
	compress := fs.String("compress", "auto", "Stream compression mode (auto|gzip|zstd|none)")
	encrypt := fs.Bool("encrypt", false, "Client-side AES-256-GCM encrypt every file before upload")
	keyFile := fs.String("key-file", "", "Path to 256-bit key file (default ~/.config/sbxh/vault.key)")
	_ = fs.Parse(args)
	if fs.NArg() != 2 {
		return errors.New("usage: sbxh vault sync [--delete] [--compress auto] [--encrypt] <local-dir> vault://<name-or-id>[/prefix]")
	}
	localDir := fs.Arg(0)
	vRef, targetPrefix, ok := parseVaultURI(fs.Arg(1))
	if !ok {
		return errors.New("destination must be vault://<name-or-id>[/prefix]")
	}
	dirInfo, err := os.Stat(localDir)
	if err != nil || !dirInfo.IsDir() {
		return fmt.Errorf("%q is not a readable directory", localDir)
	}

	var cipherKey []byte
	if *encrypt {
		cipherKey, err = loadVaultCipherKey(*keyFile)
		if err != nil {
			return err
		}
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	vol, err := resolveVaultByRef(cfg, vRef)
	if err != nil {
		return err
	}

	type localItem struct {
		absPath string
		relPath string
		size    int64
		sha256  string
		modTime time.Time
	}
	localByRel := make(map[string]localItem)
	manifest := make([]api.VaultSyncManifestItem, 0)

	err = filepath.Walk(localDir, func(cur string, info os.FileInfo, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		rel, rErr := filepath.Rel(localDir, cur)
		if rErr != nil || rel == "." {
			return nil
		}
		relPosix := "/" + filepath.ToSlash(rel)
		if strings.Contains(relPosix, "/.git/") || strings.HasSuffix(relPosix, "/.DS_Store") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			manifest = append(manifest, api.VaultSyncManifestItem{
				Path:    relPosix,
				IsDir:   true,
				ModTime: info.ModTime().UTC(),
			})
			return nil
		}
		remoteRel := relPosix
		digest := ""
		if *encrypt {
			remoteRel += ".sbxenc"
		} else if info.Size() <= 32*1024*1024 {
			digest, _, _ = sha256LocalFile(cur)
		}
		localByRel[remoteRel] = localItem{
			absPath: cur,
			relPath: remoteRel,
			size:    info.Size(),
			sha256:  digest,
			modTime: info.ModTime().UTC(),
		}
		manifest = append(manifest, api.VaultSyncManifestItem{
			Path:      remoteRel,
			IsDir:     false,
			SizeBytes: info.Size(),
			SHA256:    digest,
			Encrypted: *encrypt,
			ModTime:   info.ModTime().UTC(),
		})
		return nil
	})
	if err != nil {
		return err
	}

	var plan api.VaultSyncPlanResponse
	if err := apiRequest(cfg, http.MethodPost, fmt.Sprintf("/api/v1/vaults/%s/sync-plan", vol.ID), api.VaultSyncPlanRequest{
		TargetPrefix:  targetPrefix,
		Items:         manifest,
		DeleteMissing: *delMissing,
	}, &plan); err != nil {
		return err
	}

	if len(plan.UploadPaths) == 0 && len(plan.DeletePaths) == 0 {
		fmt.Printf("Vault %s is already up-to-date (%d files unchanged).\n", vol.Name, plan.SkipCount)
		return nil
	}
	if plan.Stream == nil {
		return errors.New("server returned delta paths without a stream ticket")
	}

	fmt.Printf("Syncing %d changed files (%s, skipped %d unchanged) -> vault://%s%s via %s...\n",
		len(plan.UploadPaths), formatHumanBytes(plan.TransferBytes), plan.SkipCount, vol.Name, targetPrefix, plan.Stream.Transport)

	started := time.Now()
	upserts := make([]api.VaultSyncCompleteItem, 0, len(plan.UploadPaths))
	smallFiles := make([]localItem, 0)
	var smallTotal int64

	useTarCompression := *compress != "none" && !*encrypt
	for _, upRel := range plan.UploadPaths {
		li, exists := localByRel[upRel]
		if !exists {
			continue
		}
		if !*encrypt && li.size <= 4*1024*1024 && smallTotal+li.size <= tarBatchThreshold {
			smallFiles = append(smallFiles, li)
			smallTotal += li.size
			continue
		}
		// Large or encrypted file: stream via resumable direct chunks!
		remoteDest := li.relPath
		if targetPrefix != "/" {
			remoteDest = path.Clean(targetPrefix + "/" + strings.TrimPrefix(li.relPath, "/"))
		}
		srcToUpload := li.absPath
		var cleanupTmp string
		if *encrypt {
			inF, oErr := os.Open(li.absPath)
			if oErr != nil {
				return oErr
			}
			tmpF, tErr := os.CreateTemp("", "sbxh-sync-enc-*")
			if tErr != nil {
				_ = inF.Close()
				return tErr
			}
			cleanupTmp = tmpF.Name()
			eErr := encryptVaultStream(cipherKey, inF, tmpF)
			_ = inF.Close()
			_ = tmpF.Close()
			if eErr != nil {
				os.Remove(cleanupTmp)
				return eErr
			}
			srcToUpload = cleanupTmp
		}
		written, digest, uErr := uploadFileChunkedToStreamer(plan.Stream, srcToUpload, remoteDest, *encrypt)
		if cleanupTmp != "" {
			os.Remove(cleanupTmp)
		}
		if uErr != nil {
			return fmt.Errorf("upload %s failed: %w", remoteDest, uErr)
		}
		upserts = append(upserts, api.VaultSyncCompleteItem{
			Path:      remoteDest,
			IsDir:     false,
			SizeBytes: written,
			SHA256:    digest,
			Encrypted: *encrypt,
			ModTime:   li.modTime,
		})
	}

	// Fast batch stream for small files in a single compressed tar POST!
	if len(smallFiles) > 0 {
		var tarBuf bytes.Buffer
		var tw *tar.Writer
		var gz *gzip.Writer
		compParam := "none"
		if useTarCompression {
			compParam = "gzip"
			gz = gzip.NewWriter(&tarBuf)
			tw = tar.NewWriter(gz)
		} else {
			tw = tar.NewWriter(&tarBuf)
		}
		for _, li := range smallFiles {
			data, rErr := os.ReadFile(li.absPath)
			if rErr != nil {
				return rErr
			}
			hdr := &tar.Header{
				Name:    strings.TrimPrefix(li.relPath, "/"),
				Mode:    0o644,
				Size:    int64(len(data)),
				ModTime: li.modTime,
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if _, err := tw.Write(data); err != nil {
				return err
			}
		}
		_ = tw.Close()
		if gz != nil {
			_ = gz.Close()
		}
		tarURL := fmt.Sprintf("%s/v1/tar?prefix=%s&compression=%s",
			strings.TrimRight(plan.Stream.StreamBaseURL, "/"),
			url.QueryEscape(targetPrefix),
			url.QueryEscape(compParam),
		)
		httpReq, err := http.NewRequest(http.MethodPost, tarURL, bytes.NewReader(tarBuf.Bytes()))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/octet-stream")
		httpReq.Header.Set("X-Shell2-Stream-Ticket", plan.Stream.Ticket)
		client := &http.Client{Timeout: 300 * time.Second}
		resp, err := client.Do(httpReq)
		if err != nil {
			return err
		}
		respBytes, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("batch tar stream HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}
		var tarRes struct {
			Entries []struct {
				Path      string `json:"path"`
				IsDir     bool   `json:"is_dir"`
				SizeBytes int64  `json:"size_bytes"`
				SHA256    string `json:"sha256"`
				ModTime   int64  `json:"mod_time"`
			} `json:"entries"`
		}
		_ = json.Unmarshal(respBytes, &tarRes)
		for _, item := range tarRes.Entries {
			upserts = append(upserts, api.VaultSyncCompleteItem{
				Path:        item.Path,
				IsDir:       item.IsDir,
				SizeBytes:   item.SizeBytes,
				Compression: compParam,
				SHA256:      item.SHA256,
				ModTime:     time.Unix(item.ModTime, 0).UTC(),
			})
		}
	}

	for _, delPath := range plan.DeletePaths {
		delURL := fmt.Sprintf("%s/v1/entry?path=%s", strings.TrimRight(plan.Stream.StreamBaseURL, "/"), url.QueryEscape(delPath))
		req, reqErr := http.NewRequest(http.MethodDelete, delURL, nil)
		if reqErr == nil {
			req.Header.Set("X-Shell2-Stream-Ticket", plan.Stream.Ticket)
			client := &http.Client{Timeout: 30 * time.Second}
			if resp, dErr := client.Do(req); dErr == nil && resp != nil {
				_ = resp.Body.Close()
			}
		}
	}

	var completedVol api.VolumeResponse
	if err := apiRequest(cfg, http.MethodPost, fmt.Sprintf("/api/v1/vaults/%s/sync-complete", vol.ID), api.VaultSyncCompleteRequest{
		Upserts: upserts,
		Deletes: plan.DeletePaths,
	}, &completedVol); err != nil {
		return err
	}

	fmt.Printf("Sync complete in %s! Vault %s now stores %d files (%s).\n",
		time.Since(started).Round(time.Millisecond),
		completedVol.Volume.Name,
		completedVol.Volume.FileCount,
		formatHumanBytes(completedVol.Volume.UsedBytes))
	return nil
}
