package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/newnol/sbox-cli/pkg/api"
	"golang.org/x/term"
)

func cmdLogin(args []string) error {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	server := fs.String("server", "", "SBX Hub server URL (e.g. http://localhost:8080)")
	token := fs.String("token", "", "Personal API token (sbxh_...)")
	email := fs.String("email", "", "Email for password login")
	password := fs.String("password", "", "Password for password login (prompted if omitted)")
	_ = fs.Parse(args)

	srv := strings.TrimRight(strings.TrimSpace(*server), "/")
	if srv == "" {
		return errors.New("--server is required")
	}

	if *token != "" {
		cfg := cliConfig{Server: srv, Token: strings.TrimSpace(*token)}
		var me api.MeResponse
		if err := apiRequest(cfg, http.MethodGet, "/api/v1/auth/me", nil, &me); err != nil {
			return fmt.Errorf("verify token: %w", err)
		}
		if err := saveConfig(cfg); err != nil {
			return err
		}
		fmt.Printf("Logged in to %s as %s (%s)\n", srv, me.User.Email, me.User.Role)
		return nil
	}

	if *email == "" {
		return errors.New("specify either --token or --email")
	}
	pw := *password
	if pw == "" {
		fmt.Fprint(os.Stderr, "Password: ")
		if term.IsTerminal(int(os.Stdin.Fd())) {
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return err
			}
			pw = string(b)
		} else {
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			pw = strings.TrimSpace(line)
		}
	}

	var loginResp api.LoginResponse
	if err := apiRequest(cliConfig{Server: srv}, http.MethodPost, "/api/v1/auth/login", api.LoginRequest{
		Email:    strings.TrimSpace(*email),
		Password: pw,
	}, &loginResp); err != nil {
		return err
	}
	if err := saveConfig(cliConfig{Server: srv, Token: loginResp.AccessToken}); err != nil {
		return err
	}
	fmt.Printf("Logged in to %s as %s (%s)\n", srv, loginResp.User.Email, loginResp.User.Role)
	return nil
}

func cmdTemplates() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	var resp api.TemplatesResponse
	if err := apiRequest(cfg, http.MethodGet, "/api/v1/templates", nil, &resp); err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SLUG\tCATEGORY\tSHAPE\tNETWORK\tPORTS\tMIN_ROLE\tNAME")
	for _, t := range resp.Templates {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%v\t%s\t%s\n",
			t.Slug, t.Category, t.DefaultShape, t.NetworkMode, t.AllowPortPublish, t.MinRole, t.Name)
	}
	return tw.Flush()
}
