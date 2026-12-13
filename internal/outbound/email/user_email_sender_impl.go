package email

import (
	"context"

	"github.com/Hidayathamir/golang-clean-architecture/internal/dto"
)

func (s *UserEmailSenderImpl) SendVerificationEmail(ctx context.Context, req dto.SendVerificationEmailRequest) error {
	return s.engine.SendVerificationEmail(ctx, req)
}
