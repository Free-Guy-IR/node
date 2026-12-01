package rpc

import (
	"context"

	"github.com/pasarguard/node/common"
)

func (s *Service) SetUserSpeeds(ctx context.Context, request *common.SetUserSpeedsRequest) (*common.SetUserSpeedsResponse, error) {
	return s.ApplyUserSpeeds(ctx, request)
}
