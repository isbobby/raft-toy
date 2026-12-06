package raft

import (
	"context"

	"raft-toy/internal/config"
	"raft-toy/internal/entry"
	"raft-toy/internal/file"
	"raft-toy/internal/store"
	pb "raft-toy/pb/raft"
)

type service struct {
	pb.UnimplementedRaftServiceServer

	store store.Store
}

func (s *service) RequestVote(ctx context.Context, req *pb.RequestVoteRequest) (*pb.RequestVoteResponse, error) {
	return &pb.RequestVoteResponse{}, nil
}

func (s *service) AppendEntries(ctx context.Context, req *pb.AppendEntriesRequest) (*pb.AppendEntriesResponse, error) {
	entry := entry.New()
	entry.Term = s.term()
	entry.Index = s.logIndex()
	entry.Content = req.Content

	err := s.store.Write(ctx, entry)
	if err != nil {
		return &pb.AppendEntriesResponse{}, err
	}

	return &pb.AppendEntriesResponse{}, nil
}

func (s *service) InstallSnapshot(ctx context.Context, req *pb.InstallSnapshotRequest) (*pb.InstallSnapshotResponse, error) {
	return &pb.InstallSnapshotResponse{}, nil
}

func NewService(cfg *config.Config) (*service, error) {
	s, err := file.New(cfg.FileStoreConfig)
	if err != nil {
		return nil, err
	}

	return &service{store: s}, nil
}
