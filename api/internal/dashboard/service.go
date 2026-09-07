package dashboard

import (
	"context"
	"time"
)

type Service struct {
	reader Reader
	now    func() time.Time
}

func NewService(reader Reader) *Service { return &Service{reader: reader, now: time.Now} }

// Get capture une seule fois l'instant qui détermine toutes les promotions.
func (service *Service) Get(ctx context.Context) (Dashboard, error) {
	return service.reader.Load(ctx, service.now())
}
