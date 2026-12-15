package server

import "game-third-api/svc"

type Server struct {
	svc *svc.Context
}

func NewServer(svc *svc.Context) *Server {
	return &Server{
		svc: svc,
	}
}

func (m *Server) Start() {
}

func (m *Server) Stop() {
}
