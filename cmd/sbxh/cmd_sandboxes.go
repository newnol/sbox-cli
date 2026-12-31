package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/newnol/sbox-cli/pkg/api"
)

func cmdCreate(args []string) error {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	tpl := fs.String("template", "shell-lab", "Template slug")
	shape := fs.String("shape", "", "Sandbox shape (micro|small|medium|large|xl)")
	ttlStr := fs.String("ttl", "", "TTL duration (e.g. 2h, 30m)")
	onTimeout := fs.String("on-timeout", "", "Timeout action (stop|delete)")
	accountMode := fs.String("account-mode", "pool", "Managed account mode (pool)")
	_ = fs.Parse(args)

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	req := api.CreateSandboxRequest{
		TemplateSlug: *tpl,
		AccountMode:  *accountMode,
	}
	if *shape != "" {
		req.Shape = shape
	}
	if *ttlStr != "" {
		d, err := time.ParseDuration(*ttlStr)
		if err != nil {
			return fmt.Errorf("invalid --ttl duration: %w", err)
		}
		sec := int(d.Seconds())
		req.TTLSec = &sec
	}
	if *onTimeout != "" {
		req.OnTimeout = onTimeout
	}

	var resp api.SandboxResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/sandboxes", req, &resp); err != nil {
		return err
	}
	sb := resp.Sandbox
	fmt.Printf("Created sandbox %s (%s) status=%s shape=%s expires=%s\n",
		sb.ID, sb.Name, sb.Status, sb.Shape, sb.ExpiresAt.Format(time.RFC3339))
	return nil
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	all := fs.Bool("all", false, "Show sandboxes for all users (admin only)")
	_ = fs.Parse(args)

	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	endpoint := "/api/v1/sandboxes"
	if *all {
		endpoint += "?all=true"
	}
	var resp api.SandboxesResponse
	if err := apiRequest(cfg, http.MethodGet, endpoint, nil, &resp); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tTEMPLATE\tSTATUS\tSHAPE\tMODE\tEXPIRES")
	for _, s := range resp.Sandboxes {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			s.ID, s.Name, s.TemplateSlug, s.Status, s.Shape, s.AccountMode, s.ExpiresAt.Format(time.RFC3339))
	}
	return tw.Flush()
}

// isRemoteCopyPath distinguishes sandbox paths from Windows drive paths.
func isRemoteCopyPath(p string) bool {
	id, path, ok := strings.Cut(p, ":")
	if !ok || id == "" || !strings.HasPrefix(path, "/") {
		return false
	}
	if len(id) == 1 && ((id[0] >= 'A' && id[0] <= 'Z') || (id[0] >= 'a' && id[0] <= 'z')) {
		return false
	}
	return !strings.ContainsAny(id, "/\\")
}

func cmdCopy(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: sbxh cp <src> <dst> (one side must be <sandbox-id>:/abs/path)")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	src, dst := args[0], args[1]
	srcRemote := isRemoteCopyPath(src)
	dstRemote := isRemoteCopyPath(dst)
	if srcRemote == dstRemote {
		return errors.New("exactly one of SRC or DST must be <sandbox-id>:/absolute/path")
	}

	if dstRemote {
		parts := strings.SplitN(dst, ":", 2)
		sandboxID, remotePath := parts[0], parts[1]
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer f.Close()

		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		contentType := mw.FormDataContentType()
		errCh := make(chan error, 1)
		go func() {
			var writeErr error
			defer func() {
				if writeErr != nil {
					_ = pw.CloseWithError(writeErr)
				} else {
					_ = pw.Close()
				}
				errCh <- writeErr
			}()
			if err := mw.WriteField("dest_path", remotePath); err != nil {
				writeErr = err
				return
			}
			fw, err := mw.CreateFormFile("file", filepath.Base(src))
			if err != nil {
				writeErr = err
				return
			}
			if _, err := io.Copy(fw, f); err != nil {
				writeErr = err
				return
			}
			writeErr = mw.Close()
		}()

		req, err := http.NewRequest(http.MethodPost, cfg.Server+"/api/v1/sandboxes/"+sandboxID+"/files/upload", pr)
		if err != nil {
			_ = pr.Close()
			<-errCh
			return err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
		req.Header.Set("Content-Type", contentType)
		resp, err := apiHTTPClient.Do(req)
		pipeErr := <-errCh
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if pipeErr != nil {
			return pipeErr
		}
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(resp.Body)
			return fmt.Errorf("upload failed (%d): %s", resp.StatusCode, string(b))
		}
		var out api.FileUploadResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return err
		}
		fmt.Printf("Uploaded %d bytes to %s:%s\n", out.Bytes, sandboxID, out.Path)
		return nil
	}

	// Download
	parts := strings.SplitN(src, ":", 2)
	sandboxID, remotePath := parts[0], parts[1]
	req, err := http.NewRequest(http.MethodGet, cfg.Server+"/api/v1/sandboxes/"+sandboxID+"/files/download?path="+url.QueryEscape(remotePath), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	resp, err := apiHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("download failed (%d): %s", resp.StatusCode, string(b))
	}
	outFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer outFile.Close()
	n, err := io.Copy(outFile, resp.Body)
	if err != nil {
		return err
	}
	fmt.Printf("Downloaded %d bytes to %s\n", n, dst)
	return nil
}

func cmdTTL(args []string) error {
	if len(args) != 2 || !strings.HasPrefix(args[0], "+") {
		return errors.New("usage: sbxh ttl +<duration> <sandbox-id>")
	}
	d, err := time.ParseDuration(strings.TrimPrefix(args[0], "+"))
	if err != nil || d <= 0 {
		return fmt.Errorf("invalid positive duration: %s", args[0])
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	var resp api.SandboxResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/sandboxes/"+args[1]+"/ttl", api.ExtendTTLRequest{
		ExtendSeconds: int(d.Seconds()),
	}, &resp); err != nil {
		return err
	}
	fmt.Printf("Extended TTL for %s -> expires %s\n", resp.Sandbox.ID, resp.Sandbox.ExpiresAt.Format(time.RFC3339))
	return nil
}

func cmdSimpleAction(action string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: sbxh %s <sandbox-id>", action)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	var resp api.SandboxResponse
	if err := apiRequest(cfg, http.MethodPost, "/api/v1/sandboxes/"+args[0]+"/"+action, nil, &resp); err != nil {
		return err
	}
	fmt.Printf("Sandbox %s is now %s\n", resp.Sandbox.ID, resp.Sandbox.Status)
	return nil
}

func cmdRemove(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: sbxh rm <sandbox-id>")
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	var resp api.DeleteSandboxResponse
	if err := apiRequest(cfg, http.MethodDelete, "/api/v1/sandboxes/"+args[0], nil, &resp); err != nil {
		return err
	}
	fmt.Printf("Deleted sandbox %s\n", resp.ID)
	return nil
}
