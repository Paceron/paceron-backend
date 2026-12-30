package services

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/restclients/storageclient"
)

// La base pública de storage se resuelve una sola vez: la config del proceso
// es inmutable después del arranque.
var (
	mediaPublicBaseOnce sync.Once
	mediaPublicBase     string
)

func mediaPublicBaseURL() string {
	mediaPublicBaseOnce.Do(func() {
		mediaPublicBase = storageclient.PublicBaseURL(config.MyStorage.Endpoint, config.MyStorage.Bucket, config.MyStorage.PublicBaseURL)
	})
	return mediaPublicBase
}

// buildMediaURL arma la URL pública de un objeto de storage a partir de su key
// y la fecha de última actualización (usada como parámetro de cache-busting).
// nil-safe: si key es nil (sin foto/ícono cargado), devuelve nil.
func buildMediaURL(key *string, updatedAt *time.Time) *string {
	if key == nil || *key == "" {
		return nil
	}

	version := int64(0)
	if updatedAt != nil {
		version = updatedAt.Unix()
	}

	base := mediaPublicBaseURL()
	url := fmt.Sprintf("%s/%s?v=%d", base, *key, version)
	return &url
}

// MaxPhotoSizeBytes acota fotos de perfil/ícono de equipo — no es un caso de uso
// de archivos grandes. 10 MB cubre una foto sin comprimir de un teléfono actual:
// lo que se guarda pesa mucho menos (ver OptimizePhoto).
const MaxPhotoSizeBytes = 10 * 1024 * 1024

// allowedPhotoTypes son los content-type aceptados, detectados por magic bytes y
// no por lo que declare el cliente.
var allowedPhotoTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

var (
	ErrPhotoTooLarge      = errors.New("el archivo supera el tamaño máximo permitido (10 MB)")
	ErrPhotoInvalidType   = errors.New("tipo de archivo no permitido, solo se aceptan imágenes JPEG, PNG o WEBP")
	ErrStorageUnavailable = errors.New("el servicio de almacenamiento no está disponible")
)

// requireStorageClient devuelve ErrStorageUnavailable si el cliente de storage
// no se pudo inicializar en el arranque (ver app.go) — evita panic por interfaz
// nil al primer Upload/Delete en vez de dejar que se propague sin control.
func requireStorageClient(client storageclient.StorageClientInterface) error {
	if client == nil {
		return ErrStorageUnavailable
	}
	return nil
}

// validatePhotoContent valida tamaño y tipo real (magic bytes) de una foto de
// perfil/ícono de equipo.
func validatePhotoContent(content []byte) error {
	if len(content) > MaxPhotoSizeBytes {
		return ErrPhotoTooLarge
	}
	if !allowedPhotoTypes[http.DetectContentType(content)] {
		return ErrPhotoInvalidType
	}
	return nil
}

// preparePhoto valida lo que llegó y devuelve lo que se guarda: la imagen
// optimizada, con su content-type y la extensión de la key.
func preparePhoto(content []byte) (out []byte, contentType, ext string, err error) {
	if err := validatePhotoContent(content); err != nil {
		return nil, "", "", err
	}
	return OptimizePhoto(content)
}
