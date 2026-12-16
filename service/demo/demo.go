package demoService

import (
	"context"
	"game-third-api/repo"
	"game-third-api/svc"
)

type DemoService struct {
	svc  *svc.Context
	repo *repo.Repo
}

func NewDemoService(svc *svc.Context, repo *repo.Repo) *DemoService {
	return &DemoService{svc: svc, repo: repo}
}

// codegen:deletable
func (s *DemoService) Demo(ctx context.Context, req *DemoReq) (*DemoResp, error) {
	return &DemoResp{}, nil
}
