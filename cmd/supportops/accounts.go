package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/alexandrebouttierdev/supportaps/internal/security"
	"github.com/alexandrebouttierdev/supportaps/internal/server"
	"golang.org/x/term"
	"gorm.io/gorm"
)

func manageAccount(db *gorm.DB, args []string, environment string, vault *security.Vault) error {
	isAdd := args[0] == "account-add"
	if (isAdd && len(args) != 3) || (!isAdd && len(args) != 2) {
		return errors.New("usage : supportops account-add adresse-email rôle | supportops account-reset adresse-email")
	}
	if isAdd && vault == nil && environment != "development" {
		return errors.New("TOTP_KEY_FILE requis")
	}
	password, err := readPassword("Nouveau mot de passe : ")
	if err != nil {
		return err
	}
	defer clear(password)
	confirmation, err := readPassword("Confirmez le mot de passe : ")
	if err != nil {
		return err
	}
	defer clear(confirmation)
	if !bytes.Equal(password, confirmation) {
		return errors.New("les mots de passe diffèrent")
	}
	if !isAdd {
		return server.ResetAccountPassword(db, args[1], string(password))
	}
	secret, codes, err := server.ProvisionAccount(db, args[1], string(password), args[2], vault)
	if err != nil {
		return err
	}
	printFactors(secret, codes)
	return nil
}

func readPassword(prompt string) ([]byte, error) {
	fmt.Fprint(os.Stderr, prompt)
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return password, err
}

func printFactors(secret string, codes []string) {
	if secret == "" {
		return
	}
	fmt.Fprintln(os.Stderr, "Secret TOTP à ajouter à votre authentificateur :", secret)
	fmt.Fprintln(os.Stderr, "Codes de récupération à conserver hors ligne :")
	for _, code := range codes {
		fmt.Fprintln(os.Stderr, code)
	}
}
