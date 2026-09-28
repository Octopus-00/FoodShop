package settings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"

	"foodshop/api/internal/storage"
)

var ErrInvalidSellerSettings = errors.New("invalid seller settings")

type SellerRepository interface {
	GetSellerSettings(context.Context) (SellerSettings, error)
	UpdateSellerSettings(context.Context, UpdateSellerSettingsInput) (SellerSettings, error)
	ReplaceLogo(context.Context, string, [32]byte) (SellerSettings, error)
	RemoveLogo(context.Context) (SellerSettings, error)
}

type ImageStore interface {
	SaveAsset(context.Context, string, string, io.Reader) (string, error)
	Open(context.Context, string) (storage.OpenedImage, error)
	Remove(context.Context, string) error
}

type Service struct {
	repository SellerRepository
	images     ImageStore
}

func NewService(repository SellerRepository, images ImageStore) *Service {
	return &Service{repository: repository, images: images}
}

func (service *Service) Get(ctx context.Context) (SellerSettings, error) {
	return service.repository.GetSellerSettings(ctx)
}

func (service *Service) Update(ctx context.Context, input UpdateSellerSettingsInput) (SellerSettings, error) {
	// Seller Settings décrit l'identité globale du vendeur FoodShop, jamais une
	// Company cliente. ExpectedUpdatedAt porte la version réellement observée.
	normalizeInput(&input)
	if err := validateInput(input); err != nil {
		return SellerSettings{}, err
	}
	return service.repository.UpdateSellerSettings(ctx, input)
}

func normalizeInput(input *UpdateSellerSettingsInput) {
	input.LegalName = strings.TrimSpace(input.LegalName)
	input.Address = strings.TrimSpace(input.Address)
	input.PostalCode = strings.TrimSpace(input.PostalCode)
	input.Locality = strings.TrimSpace(input.Locality)
	input.Country = strings.TrimSpace(input.Country)
	input.Email = strings.TrimSpace(input.Email)
	input.Phone = strings.TrimSpace(input.Phone)
	input.UID = normalizeOptional(input.UID)
	input.VATNumber = normalizeOptional(input.VATNumber)
}

func normalizeOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateInput(input UpdateSellerSettingsInput) error {
	for _, value := range []string{input.LegalName, input.Address, input.PostalCode, input.Locality, input.Country, input.Email, input.Phone} {
		if value == "" {
			return ErrInvalidSellerSettings
		}
	}
	if len(input.LegalName) > 255 || len(input.Address) > 255 || len(input.PostalCode) > 20 || len(input.Locality) > 100 || len(input.Country) > 100 || len(input.Email) > 255 || len(input.Phone) > 50 {
		return ErrInvalidSellerSettings
	}
	if input.UID != nil && len(*input.UID) > 50 || input.VATNumber != nil && len(*input.VATNumber) > 50 {
		return ErrInvalidSellerSettings
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		return ErrInvalidSellerSettings
	}
	if input.ExpectedUpdatedAt.IsZero() {
		return ErrInvalidSellerSettings
	}
	return nil
}

func (service *Service) ReplaceLogo(ctx context.Context, source io.Reader) (SellerSettings, error) {
	if source == nil || service.images == nil {
		return SellerSettings{}, ErrInvalidSellerSettings
	}
	// Le candidat est validé et écrit avant la mutation DB. Le repository publie
	// ensuite sa clé et coordonne l'ancienne ; si la DB refuse, la suppression du
	// candidat compense le fichier qui n'est jamais devenu officiel.
	data, err := io.ReadAll(io.LimitReader(source, storage.MaxImageBytes+1))
	if err != nil {
		return SellerSettings{}, fmt.Errorf("read seller logo: %w", err)
	}
	if len(data) == 0 || len(data) > storage.MaxImageBytes {
		return SellerSettings{}, ErrInvalidSellerSettings
	}
	extension, err := storage.ValidateImage(data)
	if err != nil {
		return SellerSettings{}, ErrInvalidSellerSettings
	}
	key, err := service.images.SaveAsset(ctx, "seller", extension, bytes.NewReader(data))
	if err != nil {
		return SellerSettings{}, fmt.Errorf("save seller logo: %w", err)
	}
	hash := sha256.Sum256(data)
	settings, repositoryErr := service.repository.ReplaceLogo(ctx, key, hash)
	if repositoryErr == nil {
		return settings, nil
	}
	if compensationErr := service.images.Remove(ctx, key); compensationErr != nil {
		return SellerSettings{}, fmt.Errorf("replace seller logo compensation: %w", compensationErr)
	}
	return SellerSettings{}, repositoryErr
}

func (service *Service) RemoveLogo(ctx context.Context) (SellerSettings, error) {
	return service.repository.RemoveLogo(ctx)
}

type LogoImage struct {
	ContentType string
	Content     io.ReadSeeker
	Size        int64
	ETag        string
	Close       func() error
}

func (service *Service) GetLogo(ctx context.Context) (LogoImage, error) {
	settings, err := service.Get(ctx)
	if err != nil {
		return LogoImage{}, err
	}
	if settings.LogoPath == nil || settings.LogoSHA256 == nil {
		return LogoImage{}, ErrSellerSettingsNotFound
	}
	opened, err := service.images.Open(ctx, *settings.LogoPath)
	if err != nil {
		return LogoImage{}, fmt.Errorf("open seller logo: %w", err)
	}
	header := make([]byte, 512)
	n, readErr := opened.Content.Read(header)
	if readErr != nil && readErr != io.EOF {
		opened.Content.Close()
		return LogoImage{}, readErr
	}
	if _, err = opened.Content.Seek(0, io.SeekStart); err != nil {
		opened.Content.Close()
		return LogoImage{}, err
	}
	contentType := http.DetectContentType(header[:n])
	if contentType != "image/png" && contentType != "image/jpeg" {
		opened.Content.Close()
		return LogoImage{}, errors.New("invalid stored seller logo")
	}
	return LogoImage{ContentType: contentType, Content: opened.Content, Size: opened.Size, ETag: fmt.Sprintf("\"%x\"", settings.LogoSHA256[:]), Close: opened.Content.Close}, nil
}
