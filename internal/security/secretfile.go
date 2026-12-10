package security

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// ReadSecret lit un fichier régulier choisi dans la configuration locale du service.
func ReadSecret(path string, limit int64) ([]byte, error) {
	// O_NONBLOCK empêche qu’un tube utilisé par erreur bloque le démarrage.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("le secret doit être un fichier régulier de taille limitée")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("le fichier de secret dépasse la taille maximale")
	}
	return data, nil
}
