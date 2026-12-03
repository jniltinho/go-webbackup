package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go-webbackup/internal/model"
	"go-webbackup/internal/service"
)

// actor is who the audit trail names for a change made from the shell.
func actor() *service.Principal {
	name := "unknown"
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return &service.Principal{Username: "cli:" + name, Role: "cli", IP: "local"}
}

// password comes from GO_WEBBACKUP_PASSWORD or the terminal — never from an argument, which the process list shows.
func password() (string, error) {
	if pw := os.Getenv("GO_WEBBACKUP_PASSWORD"); pw != "" {
		return pw, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("set GO_WEBBACKUP_PASSWORD or run in a terminal to type the password")
	}
	fmt.Fprint(os.Stderr, "Password: ")
	a, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprint(os.Stderr, "\nAgain: ")
	b, _ := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil || string(a) != string(b) {
		return "", errors.New("the passwords do not match")
	}
	return string(a), nil
}

func explain(err error) error {
	var se *service.Error
	if errors.As(err, &se) && len(se.Errors) > 0 {
		var parts []string
		for k, v := range se.Errors {
			parts = append(parts, k+": "+v)
		}
		return errors.New(strings.Join(parts, "; "))
	}
	return err
}

func init() {
	cmd := &cobra.Command{Use: "user", Short: "Manage console users"}
	var role, fullName string

	find := func(s *service.Service, name string) (*model.User, error) {
		for _, u := range s.Users() {
			if u.Username == strings.ToLower(name) {
				return &u, nil
			}
		}
		return nil, fmt.Errorf("user %q not found", name)
	}
	save := func(s *service.Service, action string, id uint, in service.UserInput) error {
		_, err := s.SaveUser(id, in)
		result, det := "ok", "role "+in.Role
		if err != nil {
			result, det = "error", explain(err).Error()
		}
		s.Audit(actor(), action, in.Username, result, det)
		return explain(err)
	}

	add := &cobra.Command{Use: "add <username>", Short: "Create a user", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, a []string) error {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			pw, err := password()
			if err != nil {
				return err
			}
			return save(s, "user.create", 0, service.UserInput{Username: a[0], FullName: fullName, Role: role, Enabled: true, Password: pw})
		}}
	add.Flags().StringVar(&role, "role", model.RoleAdmin, "admin, operator, read or report")
	add.Flags().StringVar(&fullName, "name", "", "full name")

	passwd := &cobra.Command{Use: "passwd <username>", Short: "Set a user's password (ends their sessions)", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, a []string) error {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			u, err := find(s, a[0])
			if err != nil {
				return err
			}
			pw, err := password()
			if err != nil {
				return err
			}
			return save(s, "user.password", u.ID, service.UserInput{Username: u.Username, FullName: u.FullName, Role: u.Role, Enabled: u.Enabled, Password: pw})
		}}

	setRole := &cobra.Command{Use: "role <username> <role>", Short: "Change a user's role", Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, a []string) error {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			u, err := find(s, a[0])
			if err != nil {
				return err
			}
			return save(s, "user.update", u.ID, service.UserInput{Username: u.Username, FullName: u.FullName, Role: a[1], Enabled: u.Enabled})
		}}

	del := &cobra.Command{Use: "del <username>", Short: "Delete a user", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, a []string) error {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			u, err := find(s, a[0])
			if err != nil {
				return err
			}
			_, err = s.DeleteUser(0, u.ID)
			result := "ok"
			if err != nil {
				result = "error"
			}
			s.Audit(actor(), "user.delete", u.Username, result, "")
			return err
		}}

	list := &cobra.Command{Use: "list", Short: "List the users", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			for _, u := range s.Users() {
				state := "enabled"
				if !u.Enabled {
					state = "disabled"
				}
				fmt.Printf("%-24s %-9s %-9s %s\n", u.Username, u.Role, state, u.FullName)
			}
			return nil
		}}

	cmd.AddCommand(add, passwd, setRole, del, list)
	root.AddCommand(cmd)
}
