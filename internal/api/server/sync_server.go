package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"connectrpc.com/connect"

	pb "umbela-server/internal/api/pb"
	"umbela-server/internal/faces"
	"umbela-server/internal/models"
	"umbela-server/internal/search"
	"umbela-server/internal/vault"
)

const (
	chunkSize = 64 * 1024

	defaultChanges = 500
	maxChanges     = 1000

	maxOps = 500
	// A photo with many faces carries one vector for each.
	maxBlob = 1024 * 1024
)

// SyncServer hands out and saves encrypted rows and files.
type SyncServer struct {
	vault *vault.Vault
}

func NewSyncServer(v *vault.Vault) *SyncServer {
	return &SyncServer{vault: v}
}

func rows(items []models.Item) []*pb.Row {
	out := make([]*pb.Row, len(items))
	for i, item := range items {
		out[i] = &pb.Row{Id: item.ID, Seq: item.Seq, Deleted: item.Deleted, Data: item.Data}
	}
	return out
}

func (s *SyncServer) Changes(ctx context.Context, req *connect.Request[pb.ChangesRequest]) (*connect.Response[pb.ChangesResponse], error) {
	limit := int(req.Msg.GetLimit())
	if limit <= 0 {
		limit = defaultChanges
	}
	items, last, more, err := s.vault.Changes(ctx, req.Msg.GetSince(), min(limit, maxChanges))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&pb.ChangesResponse{Rows: rows(items), LastSeq: last, More: more}), nil
}

func (s *SyncServer) Put(ctx context.Context, req *connect.Request[pb.PutRequest]) (*connect.Response[pb.PutResponse], error) {
	invalid := func(message string) error {
		return connect.NewError(connect.CodeInvalidArgument, errors.New(message))
	}
	if len(req.Msg.GetOps()) > maxOps {
		return nil, invalid("too many ops")
	}
	ops := make([]vault.Op, 0, len(req.Msg.GetOps()))
	seen := map[string]bool{}
	for _, op := range req.Msg.GetOps() {
		id := op.GetId()
		if s.vault.CheckName(id) != nil || seen[id] {
			return nil, invalid("invalid or repeated id")
		}
		seen[id] = true
		if len(op.GetData()) > maxBlob || (!op.GetDeleted() && len(op.GetData()) == 0) {
			return nil, invalid("invalid data")
		}
		ops = append(ops, vault.Op{
			ID:      id,
			BaseSeq: op.GetBaseSeq(),
			Deleted: op.GetDeleted(),
			Data:    op.GetData(),
			IsPhoto: op.GetIsPhoto(),
		})
	}
	// Checked before writing, so a bad name changes nothing.
	for _, name := range req.Msg.GetRemoveFiles() {
		if s.vault.CheckName(name) != nil {
			return nil, invalid("invalid file name")
		}
	}

	applied, conflicts, err := s.vault.Put(ctx, ops)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if len(conflicts) > 0 {
		return connect.NewResponse(&pb.PutResponse{Conflicts: rows(conflicts)}), nil
	}
	for _, name := range req.Msg.GetRemoveFiles() {
		if err := s.vault.RemoveFile(name); err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
	}

	response := &pb.PutResponse{}
	for _, item := range applied {
		response.Applied = append(response.Applied, &pb.Row{Id: item.ID, Seq: item.Seq, Deleted: item.Deleted})
	}
	return connect.NewResponse(response), nil
}

func (s *SyncServer) PutFile(ctx context.Context, req *connect.Request[pb.PutFileRequest]) (*connect.Response[pb.PutFileResponse], error) {
	if len(req.Msg.GetData()) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("empty file"))
	}
	if err := s.vault.WriteFile(req.Msg.GetName(), req.Msg.GetData()); err != nil {
		return nil, fileError(err)
	}
	return connect.NewResponse(&pb.PutFileResponse{}), nil
}

func (s *SyncServer) GetFile(ctx context.Context, req *connect.Request[pb.GetFileRequest], stream *connect.ServerStream[pb.Chunk]) error {
	data, err := s.vault.ReadFile(req.Msg.GetName())
	if err != nil {
		return fileError(err)
	}
	for i := 0; i < len(data); i += chunkSize {
		if err := stream.Send(&pb.Chunk{Data: data[i:min(i+chunkSize, len(data))]}); err != nil {
			return err
		}
	}
	return nil
}

// GetModel streams a model file from offset. Each chunk is read as it is sent:
// the files are large.
func (s *SyncServer) GetModel(ctx context.Context, req *connect.Request[pb.GetModelRequest], stream *connect.ServerStream[pb.Chunk]) error {
	model, size, err := openModel(req.Msg.GetName())
	if err != nil {
		return connect.NewError(connect.CodeNotFound, err)
	}
	defer model.Close()
	offset := req.Msg.GetOffset()
	if offset < 0 || offset > size {
		return connect.NewError(connect.CodeOutOfRange, errors.New("offset out of the file"))
	}

	rest := io.NewSectionReader(model, offset, size-offset)
	buffer := make([]byte, chunkSize)
	for {
		n, err := rest.Read(buffer)
		if n > 0 {
			if err := stream.Send(&pb.Chunk{Data: buffer[:n]}); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return connect.NewError(connect.CodeInternal, errors.New("could not read the model"))
		}
	}
}

type modelFile interface {
	io.ReaderAt
	io.Closer
}

type bundledModel struct{ *bytes.Reader }

func (bundledModel) Close() error { return nil }

// openModel only knows the names below, so a request cannot leave the models.
func openModel(name string) (modelFile, int64, error) {
	if data := faces.Bundled(name); data != nil {
		return bundledModel{bytes.NewReader(data)}, int64(len(data)), nil
	}
	switch name {
	case search.ImageModelFile, search.TextModelFile, search.TextDenseFile, search.VocabFile:
	default:
		return nil, 0, errors.New("no such model")
	}
	dir, err := search.ModelsDir()
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, 0, errors.New("no such model")
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, errors.New("no such model")
	}
	return file, info.Size(), nil
}

func fileError(err error) error {
	switch {
	case errors.Is(err, vault.ErrInvalidName):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, vault.ErrFileExists):
		return connect.NewError(connect.CodeAlreadyExists, err)
	case errors.Is(err, fs.ErrNotExist):
		return connect.NewError(connect.CodeNotFound, errors.New("no such file"))
	}
	return connect.NewError(connect.CodeInternal, errors.New("could not use the file"))
}
